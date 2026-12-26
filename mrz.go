package idcardapi

import (
	"strings"
	"time"
)

var (
	toDigit  = strings.NewReplacer("O", "0", "Q", "0", "D", "0", "I", "1", "L", "1", "Z", "2", "S", "5", "G", "6", "B", "8")
	toLetter = strings.NewReplacer("0", "O", "1", "I", "2", "Z", "5", "S", "6", "G", "8", "B")
)

// Parse [Public]: reads the text of the "<<<" lines of an ID card (3 lines) or a passport (2 lines).
func Parse(text string) (Person, error) {
	var lines []string
	for line := range strings.Lines(strings.ToUpper(strings.ReplaceAll(text, "«", "<<"))) {
		line = strings.Map(func(r rune) rune {
			switch {
			case r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '<':
				return r
			}
			return -1
		}, line)
		if len(line) >= 15 {
			lines = append(lines, line)
		}
	}
	for i, line := range lines {
		// A mark on the left can become a letter.
		for skip := range min(4, len(line)) {
			l := line[skip:]
			if i > 0 && len(l) >= 28 {
				p := Person{Kind: "passport", Country: country(l[10:13]), Number: number(l[:10])}
				if p.dates(l[13:28]) && p.names(lines[i-1], 5) {
					return p, nil
				}
			}
			if i > 0 && i+1 < len(lines) && len(l) >= 15 {
				p := Person{Kind: "id_card"}
				if !p.dates(l[:15]) || !p.names(lines[i+1], 0) {
					continue
				}
				if len(l) >= 18 {
					p.Country = country(l[15:18])
				}
				for skip := 0; skip < 4 && len(lines[i-1]) >= skip+15 && p.Number == ""; skip++ {
					p.Number = number(lines[i-1][skip+5 : skip+15])
				}
				return p, nil
			}
		}
	}
	return Person{}, ErrPicture
}

// digit [Private]: the check digit of ICAO 9303.
func digit(text string) byte {
	sum := 0
	for i := range len(text) {
		value := 0
		switch c := text[i]; {
		case c >= '0' && c <= '9':
			value = int(c - '0')
		case c >= 'A' && c <= 'Z':
			value = int(c-'A') + 10
		}
		sum += value * [3]int{7, 3, 1}[i%3]
	}
	return byte('0' + sum%10)
}

// number [Private]: 9 letters and their check digit, "" when it is wrong.
func number(text string) string {
	for _, try := range []string{text[:9], toDigit.Replace(text[:9])} {
		if digit(try) == toDigit.Replace(text[9:10])[0] && strings.Trim(try, "<") != "" {
			return strings.Trim(try, "<")
		}
	}
	return ""
}

// country [Private]: "KHM", or "D" for Germany.
func country(text string) string { return strings.Trim(toLetter.Replace(text), "<") }

// dates [Private]: reads birthday, sex and last day with both check digits: "0012310M3012310".
func (p *Person) dates(text string) bool {
	born, ends := toDigit.Replace(text[:7]), toDigit.Replace(text[8:15])
	if digit(born[:6]) != born[6] || digit(ends[:6]) != ends[6] {
		return false
	}
	switch text[7] {
	case 'M':
		p.Sex = "male"
	case 'F':
		p.Sex = "female"
	case 'X', '<':
	default:
		return false
	}
	birthday, err := time.Parse("20060102", "20"+born[:6])
	if birthday.After(time.Now()) || err != nil {
		if birthday, err = time.Parse("20060102", "19"+born[:6]); err != nil {
			return false
		}
	}
	last, err := time.Parse("20060102", "20"+ends[:6])
	p.Birthday, p.Expires = birthday.Format(time.DateOnly), last.Format(time.DateOnly)
	return err == nil
}

// names [Private]: reads "SOK<<DARA<CHAN<<<<".
func (p *Person) names(line string, skip int) bool {
	if len(line) < skip {
		return false
	}
	last, rest, ok := strings.Cut(toLetter.Replace(line[skip:]), "<<")
	first, _, _ := strings.Cut(rest, "<<")
	p.LastName, p.FirstName = title(last), title(first)
	return ok && p.LastName != ""
}

// title [Private]: "DARA<CHAN" -> "Dara Chan".
func title(text string) string {
	words := strings.FieldsFunc(text, func(r rune) bool { return r == '<' })
	for i, word := range words {
		words[i] = word[:1] + strings.ToLower(word[1:])
	}
	return strings.Join(words, " ")
}

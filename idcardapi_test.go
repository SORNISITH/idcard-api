package idcardapi

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The people of the examples in ICAO 9303.
const (
	card     = "I<UTOD231458907<<<<<<<<<<<<<<<\n7408122F1204159UTO<<<<<<<<<<<6\nERIKSSON<<ANNA<MARIA<<<<<<<<<<\n"
	passport = "P<UTOERIKSSON<<ANNA<MARIA<<<<<<<<<<<<<<<<<<<\nL898902C36UTO7408122F1204159ZE184226B<<<<<10\n"
)

func TestParse(t *testing.T) {
	anna := Person{Kind: "id_card", Country: "UTO", Number: "D23145890", FirstName: "Anna Maria", LastName: "Eriksson", Birthday: "1974-08-12", Sex: "female", Expires: "2012-04-15"}
	travel := anna
	travel.Kind, travel.Number = "passport", "L898902C3"
	unsure := anna
	unsure.Number = ""
	for text, want := range map[string]Person{
		card:     anna,
		passport: travel,
		"Height 165 cm\n\n" + strings.ToLower(card):                  anna,
		strings.Replace(card, "7408122F12", "|K74O8I22FI2", 1):       anna, // letters for digits and a mark on the left
		strings.Replace(card, "D231458907", "D231458997", 1):         unsure,
		strings.Replace(passport, "<<ANNA<", " « ANNA < ", 1):        travel,
		strings.Replace(card, "ERIKSSON<<ANNA", "ER1K5SON<<ANNA", 1): anna,
	} {
		if got, err := Parse(text); err != nil || got != want {
			t.Errorf("%s\n%+v %v", text, got, err)
		}
	}
	for _, wrong := range []string{"", "hello", "\n\n\n", strings.Replace(card, "7408122", "7408132", 1), strings.Replace(card, "1204159", "1204169", 1), strings.Repeat("<", 90), strings.Repeat(strings.Repeat("0", 30)+"\n", 3), card[:40]} {
		if got, err := Parse(wrong); err != ErrPicture {
			t.Errorf("%q: %+v", wrong, got)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add(card)
	f.Add(passport)
	f.Fuzz(func(_ *testing.T, text string) { _, _ = Parse(text) })
}

func TestRead(t *testing.T) {
	if err := New(Config{Command: "no-such-program"}).Init(); err != ErrMissing {
		t.Error(err)
	}
	fake := filepath.Join(t.TempDir(), "tesseract")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\ncat > /dev/null\ntest -s \"$4/mrz.traineddata\" && printf '"+card+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", t.TempDir())
	m := New(Config{Command: fake})
	if err := m.Init(); err != nil {
		t.Fatal(err)
	}
	picture := func(size int) *bytes.Buffer {
		var out bytes.Buffer
		_ = png.Encode(&out, image.NewGray(image.Rect(0, 0, size, size)))
		return &out
	}
	if p, err := m.Read(t.Context(), picture(100)); err != nil || p.FirstName != "Anna Maria" {
		t.Error(p, err)
	}
	if left, _ := os.ReadDir(os.Getenv("TMPDIR")); len(left) != 0 {
		t.Error("files stay: ", left)
	}
	for _, wrong := range []*bytes.Buffer{picture(4000), bytes.NewBufferString("hello")} {
		if _, err := m.Read(t.Context(), wrong); !errors.Is(err, ErrPicture) {
			t.Error(err)
		}
	}
}

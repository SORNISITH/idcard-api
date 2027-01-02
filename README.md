# idcard-api: Reads ID cards and passports

**[Example](https://sornisith.github.io/example/idcard-api)**

Reads name, birthday, sex and number from a photo. It uses the lines with `<<<` on the document, so it works for every country with such lines. Everything runs on your own server with [Tesseract](https://github.com/tesseract-ocr/tesseract), no picture goes to another company.

## Configuration

```go
cards := idcardapi.New(idcardapi.Config{})
err := cards.Init() // idcardapi.ErrMissing: install tesseract

person, err := cards.Read(ctx, picture) // JPEG or PNG, 8 million pixels at most
fmt.Println(person.LastName, person.FirstName, person.Birthday, person.Sex)
```

```bash
apk add tesseract-ocr          # Alpine, Docker
apt install tesseract-ocr      # Debian, Ubuntu
xbps-install -S tesseract-ocr  # Void
```

### Config

| Field | Type | Default |
| --- | --- | --- |
| `Command` | `string` | `"tesseract"`, or `"tesseract-ocr"` on Void Linux |
| `Many` | `int` | `2` pictures at the same time |
| `Timeout` | `time.Duration` | `15 * time.Second` for one picture |

## Custom

```go
r.POST("/api/id", auth.RequireAuth(), guardapi.Limit(5, 10), func(c *gin.Context) {
	person, err := cards.Read(c.Request.Context(), c.Request.Body)
	if err != nil {
		c.JSON(400, gin.H{"error": idcardapi.ErrPicture.Error()})
		return
	}
	c.JSON(200, person)
})
```

## API

- `idcardapi.New(config Config) *Module`, `(m *Module) Init() error`
- `Read(ctx, picture io.Reader) (Person, error)`
- `idcardapi.Parse(text string) (Person, error)`: the lines as text, without Tesseract
- `Person{Kind, Country, Number, FirstName, LastName, Birthday, Sex, Expires}`
- `idcardapi.ErrPicture`, `idcardapi.ErrMissing`

## Limits

- It reads, it does not prove that a document is real: a person must look at it.
- Birthday, last day and number have check digits. Names have none: ask the user if the name is right.
- `Number` is empty when its check digit is wrong.
- Only documents with the `<<<` lines, tilted 6 degrees at most, not upside down.
- The model is from [tesseractMRZ](https://github.com/DoubangoTelecom/tesseractMRZ), see [THIRD_PARTY.md](THIRD_PARTY.md).

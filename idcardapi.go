// Package idcardapi:
//
//	cards := idcardapi.New(idcardapi.Config{})
//	err := cards.Init()
//	person, err := cards.Read(ctx, picture) // JPEG or PNG
//
// Custom: Config{Command: "/usr/local/bin/tesseract", Many: 4}
package idcardapi

import (
	"bytes"
	"context"
	_ "embed" // model
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // Read
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// model [Private]: knows only the letters of the lines with "<<<", see THIRD_PARTY.md.
//
//go:embed model/mrz.traineddata
var model []byte

// Config [Public]: settings.
type Config struct {
	Command string        // "tesseract" (default), or "tesseract-ocr" on Void Linux
	Many    int           // 2 (default), pictures at the same time, the others wait
	Timeout time.Duration // 15 * time.Second (default), for one picture with waiting
}

// Person [Public]: what the machine-readable lines of a document say.
type Person struct {
	Kind      string `json:"kind"`       // "id_card" | "passport"
	Country   string `json:"country"`    // "KHM"
	Number    string `json:"number"`     // "" when its check digit is wrong
	FirstName string `json:"first_name"` // "Dara", names have no check digit: ask the person
	LastName  string `json:"last_name"`  // "Sok"
	Birthday  string `json:"birthday"`   // "2000-12-31"
	Sex       string `json:"sex"`        // "male" | "female" | ""
	Expires   string `json:"expires"`    // "2030-12-31"
}

// ErrMissing [Public]: Tesseract is not installed.
var ErrMissing = errors.New("idcard-api: tesseract is not installed")

// ErrPicture [Public]: the picture has no lines that we can read.
var ErrPicture = errors.New("we cannot read this picture, make a sharp photo of the whole card without reflections")

// Module [Public]: reads ID cards and passports.
type Module struct {
	config Config
	turn   chan struct{}
}

// New [Public]: creates the module.
func New(config Config) *Module {
	if config.Command == "" {
		config.Command = "tesseract"
		// Void Linux names the program tesseract-ocr.
		if _, err := exec.LookPath(config.Command); err != nil {
			if path, err := exec.LookPath("tesseract-ocr"); err == nil {
				config.Command = path
			}
		}
	}
	if config.Many <= 0 {
		config.Many = 2
	}
	if config.Timeout <= 0 {
		config.Timeout = 15 * time.Second
	}
	return &Module{config: config, turn: make(chan struct{}, config.Many)}
}

// Init [Public]: looks for Tesseract, else ErrMissing.
func (m *Module) Init() error {
	if _, err := exec.LookPath(m.config.Command); err != nil {
		return ErrMissing
	}
	return nil
}

// Read [Public]: reads a picture of the side with the "<<<" lines; the picture is never written to the disk.
func (m *Module) Read(ctx context.Context, picture io.Reader) (Person, error) {
	content, err := io.ReadAll(io.LimitReader(picture, 8<<20))
	if err != nil {
		return Person{}, err
	}
	// The size first, a small file can be a huge picture.
	if size, _, err := image.DecodeConfig(bytes.NewReader(content)); err != nil || size.Width*size.Height > 8_000_000 {
		return Person{}, ErrPicture
	}
	photo, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return Person{}, ErrPicture
	}
	ctx, cancel := context.WithTimeout(ctx, m.config.Timeout)
	defer cancel()
	select {
	case m.turn <- struct{}{}:
		defer func() { <-m.turn }()
	case <-ctx.Done():
		return Person{}, ctx.Err()
	}
	folder, err := os.MkdirTemp("", "idcard-")
	if err != nil {
		return Person{}, err
	}
	defer os.RemoveAll(folder)
	if err := os.WriteFile(filepath.Join(folder, "mrz.traineddata"), model, 0o600); err != nil {
		return Person{}, err
	}
	b := photo.Bounds()
	gray := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(gray, gray.Bounds(), photo, b.Min, draw.Src)
	// The lines are at the bottom of the card; then the whole picture, then less and more tilted.
	best := Person{}
	for _, part := range []func() image.Image{
		func() image.Image { return gray.SubImage(image.Rect(0, b.Dy()/2, b.Dx(), b.Dy())) },
		func() image.Image { return gray },
		func() image.Image { return tilt(gray, 0.05) }, func() image.Image { return tilt(gray, -0.05) },
		func() image.Image { return tilt(gray, 0.09) }, func() image.Image { return tilt(gray, -0.09) },
	} {
		text, err := m.scan(ctx, folder, part())
		if err != nil {
			return Person{}, err
		}
		person, err := Parse(text)
		if err != nil {
			continue
		}
		if person.FirstName != "" && person.Number != "" {
			return person, nil
		}
		if best.Kind == "" {
			best = person
		}
	}
	if best.Kind == "" {
		return best, ErrPicture
	}
	return best, nil
}

// tilt [Private]: moves each column down by slope * x, for small angles the same as turning.
func tilt(from *image.Gray, slope float64) *image.Gray {
	wide, high := from.Rect.Dx(), from.Rect.Dy()
	to := image.NewGray(from.Rect)
	for x := range wide {
		move := int(slope * float64(x-wide/2))
		for y := range high {
			to.Pix[y*to.Stride+x] = from.Pix[min(max(y-move, 0), high-1)*from.Stride+x]
		}
	}
	return to
}

// scan [Private]: gives a picture to Tesseract and returns the text.
func (m *Module) scan(ctx context.Context, folder string, part image.Image) (string, error) {
	var in, out, bad bytes.Buffer
	if err := png.Encode(&in, part); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, m.config.Command, "stdin", "stdout", "--tessdata-dir", folder, "-l", "mrz", "--psm", "6")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = &in, &out, &bad
	cmd.Env = append(os.Environ(), "OMP_THREAD_LIMIT=1")
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("idcard-api: tesseract: %w: %.200s", err, bad.String())
	}
	return out.String(), nil
}

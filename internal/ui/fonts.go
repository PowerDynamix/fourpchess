package ui

import (
	"archive/zip"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	openSansZipPath   = "assets/fonts/Open_Sans.zip"
	openSansEntryName = "static/OpenSans-Regular.ttf"
	openSansSpacing   = 0.5
)

type uiFontStore struct {
	data  []byte
	fonts map[int32]rl.Font
}

var uiFonts uiFontStore

// loadOpenSansFontData reads OpenSans-Regular.ttf from assets/fonts/Open_Sans.zip
// (or an extracted .ttf if present).
func loadOpenSansFontData() ([]byte, error) {
	extracted := filepath.Join("assets", "fonts", "OpenSans-Regular.ttf")
	if b, err := os.ReadFile(extracted); err == nil && len(b) > 0 {
		return b, nil
	}

	zr, err := zip.OpenReader(openSansZipPath)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", openSansZipPath, err)
	}
	defer zr.Close()

	for _, f := range zr.File {
		if f.Name == openSansEntryName {
			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("open %s in zip: %w", f.Name, err)
			}
			defer rc.Close()
			data, err := io.ReadAll(rc)
			if err != nil {
				return nil, fmt.Errorf("read %s in zip: %w", f.Name, err)
			}
			return data, nil
		}
	}
	return nil, fmt.Errorf("%s not found in %s", openSansEntryName, openSansZipPath)
}

func loadUIFonts() {
	data, err := loadOpenSansFontData()
	if err != nil {
		return
	}
	uiFonts = uiFontStore{
		data:  data,
		fonts: make(map[int32]rl.Font),
	}
}

func unloadUIFonts() {
	for _, f := range uiFonts.fonts {
		rl.UnloadFont(f)
	}
	uiFonts = uiFontStore{}
}

func (s *uiFontStore) get(fontSize int32) (rl.Font, bool) {
	if len(s.data) == 0 {
		return rl.Font{}, false
	}
	if fontSize <= 0 {
		fontSize = 16
	}
	if f, ok := s.fonts[fontSize]; ok {
		return f, true
	}
	f := rl.LoadFontFromMemory(".ttf", s.data, fontSize, nil)
	rl.SetTextureFilter(f.Texture, rl.FilterBilinear)
	if s.fonts == nil {
		s.fonts = make(map[int32]rl.Font)
	}
	s.fonts[fontSize] = f
	return f, true
}

func drawText(text string, x, y, fontSize int32, col rl.Color) {
	if f, ok := uiFonts.get(fontSize); ok {
		rl.DrawTextEx(f, text, rl.Vector2{X: float32(x), Y: float32(y)}, float32(fontSize), openSansSpacing, col)
		return
	}
	rl.DrawText(text, x, y, fontSize, col)
}

func measureText(text string, fontSize int32) int32 {
	if f, ok := uiFonts.get(fontSize); ok {
		sz := rl.MeasureTextEx(f, text, float32(fontSize), openSansSpacing)
		return int32(math.Ceil(float64(sz.X)))
	}
	return rl.MeasureText(text, fontSize)
}

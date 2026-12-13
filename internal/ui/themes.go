package ui

import rl "github.com/gen2brain/raylib-go/raylib"

// BoardTheme defines colors for the board and highlights.
type BoardTheme struct {
	Name       string
	LightSq    rl.Color
	DarkSq     rl.Color
	LastMove   rl.Color
	Selected   rl.Color
	LegalDot   rl.Color
	CheckGlow  rl.Color
	BorderLine rl.Color
}

var boardThemes = []BoardTheme{
	{
		Name:       "Classic",
		LightSq:    rl.Color{R: 238, G: 238, B: 210, A: 255},
		DarkSq:     rl.Color{R: 118, G: 150, B: 86, A: 255},
		LastMove:   rl.Color{R: 246, G: 246, B: 105, A: 140},
		Selected:   rl.Color{R: 255, G: 215, B: 64, A: 170},
		LegalDot:   rl.Color{R: 20, G: 20, B: 20, A: 85},
		CheckGlow:  rl.Color{R: 220, G: 40, B: 40, A: 165},
		BorderLine: rl.Color{R: 55, G: 60, B: 70, A: 255},
	},
	{
		Name:       "Slate",
		LightSq:    rl.Color{R: 222, G: 227, B: 230, A: 255},
		DarkSq:     rl.Color{R: 120, G: 142, B: 168, A: 255},
		LastMove:   rl.Color{R: 170, G: 215, B: 255, A: 140},
		Selected:   rl.Color{R: 90, G: 185, B: 255, A: 165},
		LegalDot:   rl.Color{R: 15, G: 25, B: 40, A: 90},
		CheckGlow:  rl.Color{R: 230, G: 55, B: 65, A: 175},
		BorderLine: rl.Color{R: 48, G: 56, B: 68, A: 255},
	},
	{
		Name:       "Wood",
		LightSq:    rl.Color{R: 240, G: 217, B: 181, A: 255},
		DarkSq:     rl.Color{R: 181, G: 136, B: 99, A: 255},
		LastMove:   rl.Color{R: 245, G: 220, B: 95, A: 135},
		Selected:   rl.Color{R: 255, G: 190, B: 60, A: 170},
		LegalDot:   rl.Color{R: 45, G: 25, B: 10, A: 90},
		CheckGlow:  rl.Color{R: 215, G: 35, B: 35, A: 175},
		BorderLine: rl.Color{R: 78, G: 56, B: 38, A: 255},
	},
}

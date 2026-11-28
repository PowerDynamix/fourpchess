package ui

import (
	"fmt"
	"runtime"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/game"
)

const (
	defaultWidth  int32 = 1080
	defaultHeight int32 = 1080
	windowTitle         = "Four Player Chess"
)

// App manages the Raylib window, input loop, and rendering for the game.
type App struct {
	width  int32
	height int32
	game   *game.Game
}

// NewApp creates a new desktop UI application instance.
func NewApp(g *game.Game) *App {
	if g == nil {
		g = game.NewGame(game.ModeFFA)
	}
	return &App{
		width:  defaultWidth,
		height: defaultHeight,
		game:   g,
	}
}

// Run initializes the window on the main OS thread and runs the frame loop.
func (a *App) Run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	rl.InitWindow(a.width, a.height, windowTitle)
	defer rl.CloseWindow()
	defer a.Unload()

	rl.SetTargetFPS(60)

	for !rl.WindowShouldClose() {
		dt := rl.GetFrameTime()
		a.Update(dt)
		a.Draw()
	}
}

// Update advances frame-rate-independent UI state.
func (a *App) Update(dt float32) {
	_ = dt
}

// Draw renders the current frame between BeginDrawing and EndDrawing.
func (a *App) Draw() {
	rl.BeginDrawing()
	defer rl.EndDrawing()

	rl.ClearBackground(rl.Color{R: 30, G: 32, B: 38, A: 255})
	a.drawBoardPreview()
	rl.DrawText(
		fmt.Sprintf("Four Player Chess | Mode: %s | Turn: %s", a.game.Mode, a.game.Turn),
		24, 20, 22, rl.RayWhite,
	)
}

func (a *App) drawBoardPreview() {
	const margin int32 = 80
	boardPx := a.height - margin*2
	if a.width-margin*2 < boardPx {
		boardPx = a.width - margin*2
	}
	cell := boardPx / game.BoardSize
	startX := (a.width - cell*game.BoardSize) / 2
	startY := (a.height - cell*game.BoardSize) / 2

	light := rl.Color{R: 238, G: 238, B: 210, A: 255}
	dark := rl.Color{R: 118, G: 150, B: 86, A: 255}

	for row := 0; row < game.BoardSize; row++ {
		for col := 0; col < game.BoardSize; col++ {
			if !game.IsValidSquare(row, col) {
				continue
			}
			c := light
			if (row+col)%2 == 1 {
				c = dark
			}
			x := startX + int32(col)*cell
			y := startY + int32(row)*cell
			rl.DrawRectangle(x, y, cell, cell, c)
		}
	}
}

// Unload releases any GPU/audio resources loaded by the UI.
func (a *App) Unload() {}

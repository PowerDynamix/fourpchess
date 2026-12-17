package ui

import (
	"fmt"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
)

// PieceSprites stores loaded Raylib textures (colored and grayscale) for all 4 colors and 6 piece types.
type PieceSprites struct {
	textures     [game.PlayerCount][7]rl.Texture2D
	grayTextures [game.PlayerCount][7]rl.Texture2D
	loaded       [game.PlayerCount][7]bool
}

var colorFileNames = [game.PlayerCount]string{"red", "blue", "yellow", "green"}

var pieceFileNames = [7]string{
	game.Empty:  "",
	game.Pawn:   "pawn",
	game.Knight: "knight",
	game.Bishop: "bishop",
	game.Rook:   "rook",
	game.Queen:  "queen",
	game.King:   "king",
}

// Load loads all 24 piece PNGs from assets/pieces/ and creates grayscale variants for dead pieces.
func (ps *PieceSprites) Load() {
	for p := game.Player(0); p < game.PlayerCount; p++ {
		for pt := game.Pawn; pt <= game.King; pt++ {
			path := fmt.Sprintf("assets/pieces/%s_%s.png", colorFileNames[p], pieceFileNames[pt])
			img := rl.LoadImage(path)
			if img == nil || img.Data == nil {
				continue
			}
			tex := rl.LoadTextureFromImage(img)
			rl.ImageColorGrayscale(img)
			grayTex := rl.LoadTextureFromImage(img)
			rl.UnloadImage(img)

			if tex.ID != 0 {
				rl.SetTextureFilter(tex, rl.FilterBilinear)
				ps.textures[p][pt] = tex
				if grayTex.ID != 0 {
					rl.SetTextureFilter(grayTex, rl.FilterBilinear)
					ps.grayTextures[p][pt] = grayTex
				}
				ps.loaded[p][pt] = true
			}
		}
	}
}

// Unload frees all loaded piece textures.
func (ps *PieceSprites) Unload() {
	for p := game.Player(0); p < game.PlayerCount; p++ {
		for pt := game.Pawn; pt <= game.King; pt++ {
			if ps.loaded[p][pt] {
				rl.UnloadTexture(ps.textures[p][pt])
				if ps.grayTextures[p][pt].ID != 0 {
					rl.UnloadTexture(ps.grayTextures[p][pt])
				}
				ps.loaded[p][pt] = false
			}
		}
	}
}

// Draw renders a piece centered inside dstRect, using a grayscale sprite if dead.
func (ps *PieceSprites) Draw(pc game.Piece, dstRect rl.Rectangle, dead bool) {
	if pc.IsEmpty() {
		return
	}
	if ps.loaded[pc.Owner][pc.Type] {
		tex := ps.textures[pc.Owner][pc.Type]
		tint := rl.White
		if dead && ps.grayTextures[pc.Owner][pc.Type].ID != 0 {
			tex = ps.grayTextures[pc.Owner][pc.Type]
			tint = rl.Color{R: 215, G: 215, B: 215, A: 210}
		}
		src := rl.Rectangle{X: 0, Y: 0, Width: float32(tex.Width), Height: float32(tex.Height)}
		rl.DrawTexturePro(tex, src, dstRect, rl.Vector2{}, 0, tint)
		return
	}
	// Fallback if texture was not found from current working directory
	c := playerColor(pc.Owner)
	if dead {
		c = rl.Gray
	}
	cx := int32(dstRect.X + dstRect.Width/2)
	cy := int32(dstRect.Y + dstRect.Height/2)
	rl.DrawCircle(cx, cy, dstRect.Width*0.35, c)
	drawText(pc.Type.Notation(), cx-6, cy-10, 20, rl.White)
}

func playerColor(p game.Player) rl.Color {
	switch p {
	case game.Red:
		return rl.Color{R: 220, G: 55, B: 60, A: 255}
	case game.Blue:
		return rl.Color{R: 50, G: 110, B: 230, A: 255}
	case game.Yellow:
		return rl.Color{R: 230, G: 185, B: 35, A: 255}
	case game.Green:
		return rl.Color{R: 45, G: 175, B: 85, A: 255}
	default:
		return rl.Gray
	}
}

// ReviewIcons stores loaded Raylib textures for the 10 move-review ranks from assets/icons/.
type ReviewIcons struct {
	textures [11]rl.Texture2D
	loaded   [11]bool
}

// Load loads all move-review icon PNGs from assets/icons/.
func (ri *ReviewIcons) Load() {
	for _, rk := range bot.AllMoveRanks {
		path := fmt.Sprintf("assets/icons/%s.png", strings.ToLower(rk.String()))
		img := rl.LoadImage(path)
		if img == nil || img.Data == nil {
			continue
		}
		tex := rl.LoadTextureFromImage(img)
		rl.UnloadImage(img)
		if tex.ID != 0 {
			rl.SetTextureFilter(tex, rl.FilterBilinear)
			ri.textures[rk] = tex
			ri.loaded[rk] = true
		}
	}
}

// Unload frees all loaded review icon textures.
func (ri *ReviewIcons) Unload() {
	for i := range ri.textures {
		if ri.loaded[i] {
			rl.UnloadTexture(ri.textures[i])
			ri.loaded[i] = false
		}
	}
}

// Draw renders the icon for rk inside dstRect, returning true if a texture was drawn.
func (ri *ReviewIcons) Draw(rk bot.MoveRank, dstRect rl.Rectangle, alpha uint8) bool {
	if int(rk) >= len(ri.loaded) || !ri.loaded[rk] {
		return false
	}
	tex := ri.textures[rk]
	src := rl.Rectangle{X: 0, Y: 0, Width: float32(tex.Width), Height: float32(tex.Height)}
	tint := rl.Color{R: 255, G: 255, B: 255, A: alpha}
	rl.DrawTexturePro(tex, src, dstRect, rl.Vector2{}, 0, tint)
	return true
}

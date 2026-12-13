package ui

import (
	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/game"
)

var (
	tutorialOpening     = game.NewGame(game.ModeFFA)
	tutorialRedKing     = game.Coord{Row: 11, Col: 7}
	tutorialBlueRook    = game.Coord{Row: 5, Col: 7}
	tutorialRedRook     = game.Coord{Row: 7, Col: 7}
	tutorialGrayBishop  = game.Coord{Row: 7, Col: 3}
	tutorialGreenBishop = game.Coord{Row: 7, Col: 10}
)

func tutorialCheckPosition() *game.Game {
	g := &game.Game{Turn: game.Red}
	g.Board[tutorialRedKing.Row][tutorialRedKing.Col] = game.Piece{Owner: game.Red, Type: game.King}
	g.Board[tutorialBlueRook.Row][tutorialBlueRook.Col] = game.Piece{Owner: game.Blue, Type: game.Rook}
	g.Board[4][0] = game.Piece{Owner: game.Blue, Type: game.King}
	g.Board[0][6] = game.Piece{Owner: game.Yellow, Type: game.King}
	g.Board[8][13] = game.Piece{Owner: game.Green, Type: game.King}
	return g
}

func tutorialCapturePosition() *game.Game {
	g := &game.Game{Turn: game.Red}
	g.Board[13][7] = game.Piece{Owner: game.Red, Type: game.King}
	g.Board[0][6] = game.Piece{Owner: game.Yellow, Type: game.King}
	g.Board[8][13] = game.Piece{Owner: game.Green, Type: game.King}
	g.Board[tutorialRedRook.Row][tutorialRedRook.Col] = game.Piece{Owner: game.Red, Type: game.Rook}
	g.Board[tutorialGrayBishop.Row][tutorialGrayBishop.Col] = game.Piece{Owner: game.Blue, Type: game.Bishop}
	g.Board[tutorialGreenBishop.Row][tutorialGreenBishop.Col] = game.Piece{Owner: game.Green, Type: game.Bishop}
	g.Eliminated[game.Blue] = true
	return g
}

func (a *App) drawTutorialBoard(bl boardLayout, g *game.Game, highlights map[game.Coord]rl.Color) {
	theme := boardThemes[a.lobby.ThemeIdx]
	edge := bl.cell * game.BoardSize
	frame := rl.Rectangle{X: bl.startX - 21, Y: bl.startY - 21, Width: edge + 42, Height: edge + 42}
	rl.DrawRectangleRounded(frame, 0.06, 6, rl.Color{R: 25, G: 29, B: 37, A: 255})
	for row := 0; row < game.BoardSize; row++ {
		for col := 0; col < game.BoardSize; col++ {
			if !game.IsValidSquare(row, col) {
				continue
			}
			sq := game.Coord{Row: int8(row), Col: int8(col)}
			rect := bl.rectFor(sq)
			color := theme.LightSq
			if (row+col)%2 == 1 {
				color = theme.DarkSq
			}
			rl.DrawRectangleRec(rect, color)
			if highlight, ok := highlights[sq]; ok {
				rl.DrawRectangleRec(rect, highlight)
			}
			rl.DrawRectangleLinesEx(rect, 1, theme.BorderLine)
			pc := g.Board[row][col]
			if !pc.IsEmpty() {
				a.sprites.Draw(pc, rect, g.Eliminated[pc.Owner])
			}
		}
	}
}

func (a *App) drawTutorialSeats(bl boardLayout) {
	a.drawTutorialBoard(bl, tutorialOpening, nil)
	x, y := int32(bl.startX), int32(bl.startY)
	size := int32(bl.cell * game.BoardSize)
	labels := [...]struct {
		seat game.Player
		x, y int32
	}{
		{game.Red, x + size/2, y + size + 6},
		{game.Blue, x + 33, y + 61},
		{game.Yellow, x + size/2, y - 18},
		{game.Green, x + size - 35, y + 61},
	}
	for _, label := range labels {
		name := label.seat.String()
		left := label.x - rl.MeasureText(name, 15)/2
		rl.DrawCircle(left-9, label.y+7, 4, playerColor(label.seat))
		rl.DrawText(name, left, label.y, 15, rl.RayWhite)
	}
}

func (a *App) drawTutorialPractice(bl boardLayout, button, hover, text rl.Color) {
	t := &a.tutorial
	s := t.practice
	theme := boardThemes[a.lobby.ThemeIdx]
	highlights := make(map[game.Coord]rl.Color)
	var moves []game.Move
	message := "Select the highlighted pawn."
	if len(s.History) == 0 {
		highlights[tutorialFirstPawn] = theme.Selected
		if t.selected {
			moves = legalMovesFrom(s.Game, tutorialFirstPawn)
			message = "Choose either dot."
		}
	} else {
		last := s.History[0].Move
		highlights[last.From] = theme.LastMove
		highlights[last.To] = theme.LastMove
		message = "Red moved. Blue is next."
	}
	a.drawTutorialBoard(bl, s.Game, highlights)
	drawLegalDestinations(bl, s.Game, moves, theme.LegalDot)

	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		if sq, ok := bl.squareAt(rl.GetMousePosition()); ok && len(s.History) == 0 {
			t.selected = sq == tutorialFirstPawn
			for _, mv := range moves {
				if sq == mv.To {
					_ = s.PlayMove(mv)
					break
				}
			}
		}
	}

	x, y := int32(bl.startX), int32(bl.startY+bl.cell*game.BoardSize)+34
	rl.DrawText(message, x, y+9, 17, text)
	if len(s.History) > 0 && drawButton(rl.Rectangle{X: float32(x + 263), Y: float32(y), Width: 129, Height: 36}, "Undo Move", button, hover, rl.RayWhite, 17) {
		s.Undo()
		t.selected = true
	}
}

func (a *App) drawTutorialPawns(bl boardLayout, text rl.Color) {
	g := &game.Game{}
	steps := [...]boardArrow{
		{from: game.Coord{Row: 7, Col: 8}, to: game.Coord{Row: 6, Col: 8}},
		{from: game.Coord{Row: 4, Col: 6}, to: game.Coord{Row: 4, Col: 7}},
		{from: game.Coord{Row: 6, Col: 5}, to: game.Coord{Row: 7, Col: 5}},
		{from: game.Coord{Row: 9, Col: 7}, to: game.Coord{Row: 9, Col: 6}},
	}
	for i, step := range steps {
		g.Board[step.from.Row][step.from.Col] = game.Piece{Owner: game.Player(i), Type: game.Pawn}
	}
	a.drawTutorialBoard(bl, g, nil)
	mid, edge := bl.cell*7, bl.cell*game.BoardSize
	line := rl.Color{R: 36, G: 43, B: 54, A: 255}
	rl.DrawLineEx(rl.Vector2{X: bl.startX, Y: bl.startY + mid}, rl.Vector2{X: bl.startX + edge, Y: bl.startY + mid}, 3, line)
	rl.DrawLineEx(rl.Vector2{X: bl.startX + mid, Y: bl.startY}, rl.Vector2{X: bl.startX + mid, Y: bl.startY + edge}, 3, line)
	for i, step := range steps {
		drawBoardArrow(bl, step.from, step.to, playerColor(game.Player(i)))
	}
	drawTutorialParagraph("Each arrow crosses that pawn's promotion line.", int32(bl.startX), int32(bl.startY+edge)+34, int32(edge), text)
}

func (a *App) drawTutorialCheck(bl boardLayout, text rl.Color) {
	g := tutorialCheckPosition()
	theme := boardThemes[a.lobby.ThemeIdx]
	a.drawTutorialBoard(bl, g, map[game.Coord]rl.Color{tutorialRedKing: theme.CheckGlow})
	drawBoardArrow(bl, tutorialBlueRook, tutorialRedKing, playerColor(game.Blue))
	drawLegalDestinations(bl, g, legalMovesFrom(g, tutorialRedKing), theme.LegalDot)
	drawTutorialParagraph("The dots show safe squares for Red's king.", int32(bl.startX), int32(bl.startY+bl.cell*game.BoardSize)+34, 392, text)
}

func (a *App) drawTutorialCaptures(bl boardLayout, text rl.Color) {
	g := tutorialCapturePosition()
	theme := boardThemes[a.lobby.ThemeIdx]
	a.drawTutorialBoard(bl, g, map[game.Coord]rl.Color{tutorialRedRook: theme.Selected})
	drawLegalDestinations(bl, g, []game.Move{
		{From: tutorialRedRook, To: tutorialGrayBishop},
		{From: tutorialRedRook, To: tutorialGreenBishop},
	}, theme.LegalDot)
	drawTutorialParagraph("The bishop on the left earns 0 points. The one on the right earns 5.", int32(bl.startX), int32(bl.startY+bl.cell*game.BoardSize)+34, 392, text)
}

package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

type boardLayout struct {
	startX float32
	startY float32
	cell   float32
	view   game.Player
}

func (a *App) boardLayout() boardLayout {
	const margin float32 = 36
	const hudWidth float32 = 340
	availW := float32(a.width) - hudWidth - margin*2
	availH := float32(a.height) - margin*2
	boardPx := availH
	if availW < boardPx {
		boardPx = availW
	}
	cell := float32(int32(boardPx / game.BoardSize))
	startX := margin + (availW-cell*game.BoardSize)/2
	startY := (float32(a.height) - cell*game.BoardSize) / 2
	return boardLayout{startX: startX, startY: startY, cell: cell, view: a.boardView}
}

// rotateSquare brings the chosen seat to the bottom of the screen.
func rotateSquare(sq game.Coord, view game.Player) game.Coord {
	const last = game.BoardSize - 1
	switch view {
	case game.Blue:
		return game.Coord{Row: last - sq.Col, Col: sq.Row}
	case game.Yellow:
		return game.Coord{Row: last - sq.Row, Col: last - sq.Col}
	case game.Green:
		return game.Coord{Row: sq.Col, Col: last - sq.Row}
	default:
		return sq
	}
}

func (bl boardLayout) squareAt(pos rl.Vector2) (game.Coord, bool) {
	col := int((pos.X - bl.startX) / bl.cell)
	row := int((pos.Y - bl.startY) / bl.cell)
	if pos.X < bl.startX || pos.Y < bl.startY || !game.IsValidSquare(row, col) {
		return game.Coord{}, false
	}
	unrotate := (game.PlayerCount - bl.view) % game.PlayerCount
	return rotateSquare(game.Coord{Row: int8(row), Col: int8(col)}, unrotate), true
}

func (bl boardLayout) rectFor(sq game.Coord) rl.Rectangle {
	sq = rotateSquare(sq, bl.view)
	return rl.Rectangle{
		X:      bl.startX + float32(sq.Col)*bl.cell,
		Y:      bl.startY + float32(sq.Row)*bl.cell,
		Width:  bl.cell,
		Height: bl.cell,
	}
}

func (bl boardLayout) viewButton() rl.Rectangle {
	return rl.Rectangle{X: bl.startX + 12, Y: bl.startY + 12, Width: 146, Height: 38}
}

func (a *App) drawViewButton(bl boardLayout) {
	button := bl.viewButton()
	label := a.boardView.String() + " at bottom"
	x := int32(button.X) + (int32(button.Width)-rl.MeasureText(label, 15))/2
	rl.DrawText(label, x, int32(button.Y+button.Height)+8, 15, rl.LightGray)
	if drawButton(button, "Change View", rl.Color{R: 54, G: 60, B: 74, A: 255}, rl.Color{R: 74, G: 84, B: 102, A: 255}, rl.RayWhite, 17) {
		a.boardView = (a.boardView + 1) % game.PlayerCount
		a.dragging = false
		a.rightDragging = false
	}
}

func (a *App) updatePlay(dt float32) {
	if a.session == nil {
		return
	}
	g := a.session.Game

	if a.statusMsgTimer > 0 {
		a.statusMsgTimer -= dt
		if a.statusMsgTimer < 0 {
			a.statusMsgTimer = 0
			a.statusMsg = ""
		}
	}

	if a.anim.active {
		a.anim.elapsed += dt
		if a.anim.elapsed >= a.anim.duration {
			a.anim.active = false
		}
	}

	// Tick active player's clock
	if a.session.Clock != nil && !g.GameOver {
		active := g.Turn
		if _, flagged := a.session.Clock.Tick(float64(dt), g); flagged {
			if g.GameOver {
				a.sounds.Play(sndGameEnd)
			} else {
				a.sounds.Play(sndCheckmated)
			}
		} else if !a.session.Clock.Control.Untimed && !g.Eliminated[active] {
			if a.session.Clock.Remaining[active] <= 10*time.Second && !a.lowTimeWarned[active] {
				a.lowTimeWarned[active] = true
				a.sounds.Play(sndTenSeconds)
			}
		}
	}

	if g.GameOver {
		a.hasSelection = false
		a.dragging = false
		a.promoPending = false
		return
	}

	// Drive Bot or Resigned (zombie king) turn
	if (a.lobby.Seats[g.Turn].Kind == bot.SeatBot || g.Resigned[g.Turn]) && !a.promoPending && !a.anim.active {
		a.botThinkTimer += dt
		if a.botThinkTimer >= 0.25 {
			a.botThinkTimer = 0
			b := a.bots[g.Turn]
			if b == nil {
				b = bot.NewRandomBot(time.Now().UnixNano())
				a.bots[g.Turn] = b
			}
			if mv, err := b.ChooseMove(g); err == nil {
				a.executeMove(mv, true)
				a.hasSelection = false
				a.dragging = false
			}
		}
		return
	}

	// Human input (blocked while promotion modal is open)
	if a.promoPending {
		return
	}

	bl := a.boardLayout()
	mouse := rl.GetMousePosition()

	// Right-click square marking and arrow drawing
	if rl.IsMouseButtonPressed(rl.MouseButtonRight) {
		if sq, ok := bl.squareAt(mouse); ok {
			a.rightDragging = true
			a.rightStartSq = sq
		}
	}
	if a.rightDragging && rl.IsMouseButtonReleased(rl.MouseButtonRight) {
		a.rightDragging = false
		if sq, ok := bl.squareAt(mouse); ok {
			if sq == a.rightStartSq {
				a.toggleMarkedSquare(sq)
			} else {
				a.toggleArrow(a.rightStartSq, sq)
			}
		}
	}

	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) &&
		!rl.CheckCollisionPointRec(mouse, a.matchTutorialButton()) &&
		!rl.CheckCollisionPointRec(mouse, bl.viewButton()) {
		a.clearAnnotations()
		if sq, ok := bl.squareAt(mouse); ok {
			pc := g.Board[sq.Row][sq.Col]
			if a.hasSelection {
				// If clicking a legal destination, attempt move (animated)
				if a.tryHumanMove(a.selectedSq, sq, true) {
					return
				}
			}
			// Otherwise select own piece if valid
			if !pc.IsEmpty() && pc.Owner == g.Turn && !g.Eliminated[g.Turn] {
				a.hasSelection = true
				a.selectedSq = sq
				a.legalFromSel = legalMovesFrom(g, sq)
				a.dragging = true
			} else {
				a.hasSelection = false
				a.legalFromSel = nil
				a.dragging = false
			}
		} else {
			a.hasSelection = false
			a.legalFromSel = nil
			a.dragging = false
		}
	}

	if a.dragging && rl.IsMouseButtonReleased(rl.MouseButtonLeft) {
		a.dragging = false
		if sq, ok := bl.squareAt(mouse); ok && sq != a.selectedSq {
			a.tryHumanMove(a.selectedSq, sq, false)
		}
	}
}

func legalMovesFrom(g *game.Game, from game.Coord) []game.Move {
	all := g.LegalMoves()
	var out []game.Move
	for _, mv := range all {
		if mv.From == from {
			out = append(out, mv)
		}
	}
	return out
}

func (a *App) tryHumanMove(from, to game.Coord, animate bool) bool {
	var matches []game.Move
	for _, mv := range a.session.Game.LegalMoves() {
		if mv.From == from && mv.To == to {
			matches = append(matches, mv)
		}
	}
	if len(matches) == 0 {
		return false
	}
	if len(matches) == 1 {
		a.executeMove(matches[0], animate)
		a.hasSelection = false
		a.legalFromSel = nil
		a.dragging = false
		return true
	}
	// Multiple matches -> promotion choices
	a.promoPending = true
	a.promoFrom = from
	a.promoTo = to
	a.hasSelection = false
	a.legalFromSel = nil
	a.dragging = false
	return true
}

func (a *App) executeMove(mv game.Move, animate bool) {
	g := a.session.Game
	movedPiece := g.Board[mv.From.Row][mv.From.Col]
	target := g.Board[mv.To.Row][mv.To.Col]
	isCapture := !target.IsEmpty() || (movedPiece.Type == game.Pawn && mv.From.Row != mv.To.Row && mv.From.Col != mv.To.Col)
	isCastle := movedPiece.Type == game.King && (absInt8(mv.To.Row-mv.From.Row) == 2 || absInt8(mv.To.Col-mv.From.Col) == 2)
	prevElim := g.Eliminated
	prevOver := g.GameOver
	var prevInCheck [game.PlayerCount]bool
	for p := game.Player(0); p < game.PlayerCount; p++ {
		prevInCheck[p] = g.InCheck(p)
	}

	if err := a.session.PlayMove(mv); err != nil {
		return
	}

	if animate {
		finalPiece := g.Board[mv.To.Row][mv.To.Col]
		a.anim = moveAnim{
			active:   true,
			piece:    finalPiece,
			from:     mv.From,
			to:       mv.To,
			elapsed:  0,
			duration: 0.15,
		}
	}

	// Select appropriate sound effect
	checkmatedAny := false
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if !prevElim[p] && g.Eliminated[p] {
			checkmatedAny = true
			break
		}
	}
	if checkmatedAny {
		a.sounds.Play(sndCheck)
		a.sounds.Play(sndCheckmated)
		return
	}
	if !prevOver && g.GameOver {
		if !g.IsDraw {
			a.sounds.Play(sndCheck)
			a.sounds.Play(sndCheckmated)
		}
		a.sounds.Play(sndGameEnd)
		return
	}
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if !g.Eliminated[p] && !prevInCheck[p] && g.InCheck(p) {
			a.sounds.Play(sndCheck)
			return
		}
	}
	switch {
	case mv.Promotion != game.Empty:
		a.sounds.Play(sndPromote)
	case isCastle:
		a.sounds.Play(sndCastle)
	case isCapture:
		a.sounds.Play(sndCapture)
	default:
		a.sounds.Play(sndMove)
	}
}

func absInt8(v int8) int8 {
	if v < 0 {
		return -v
	}
	return v
}

func (a *App) toggleMarkedSquare(sq game.Coord) {
	if a.markedSquares == nil {
		a.markedSquares = make(map[game.Coord]bool)
	}
	if a.markedSquares[sq] {
		delete(a.markedSquares, sq)
	} else {
		a.markedSquares[sq] = true
	}
}

func (a *App) toggleArrow(from, to game.Coord) {
	for i, arr := range a.arrows {
		if arr.from == from && arr.to == to {
			a.arrows = append(a.arrows[:i], a.arrows[i+1:]...)
			return
		}
	}
	a.arrows = append(a.arrows, boardArrow{from: from, to: to})
}

func (a *App) clearAnnotations() {
	for k := range a.markedSquares {
		delete(a.markedSquares, k)
	}
	a.arrows = nil
}

func drawBoardArrow(bl boardLayout, from, to game.Coord, col rl.Color) {
	rFrom := bl.rectFor(from)
	rTo := bl.rectFor(to)
	p1 := rl.Vector2{X: rFrom.X + rFrom.Width/2, Y: rFrom.Y + rFrom.Height/2}
	p2 := rl.Vector2{X: rTo.X + rTo.Width/2, Y: rTo.Y + rTo.Height/2}

	headLen := bl.cell * 0.34
	headHalfW := bl.cell * 0.22
	shaftThick := bl.cell * 0.14

	dr := absInt8(to.Row - from.Row)
	dc := absInt8(to.Col - from.Col)
	isKnight := (dr == 2 && dc == 1) || (dr == 1 && dc == 2)

	headStart := p1
	if isKnight {
		// L-shaped knight arrow: long leg first, then 90-degree turn to target.
		var mid rl.Vector2
		if p2.Y-p1.Y > bl.cell*1.5 || p1.Y-p2.Y > bl.cell*1.5 {
			mid = rl.Vector2{X: p1.X, Y: p2.Y}
		} else {
			mid = rl.Vector2{X: p2.X, Y: p1.Y}
		}
		rl.DrawLineEx(p1, mid, shaftThick, col)
		rl.DrawCircleV(mid, shaftThick/2, col)
		headStart = mid
	}

	dx := p2.X - headStart.X
	dy := p2.Y - headStart.Y
	dist := float32(rl.Vector2Distance(headStart, p2))
	if dist < 1 {
		return
	}
	ux, uy := dx/dist, dy/dist
	px, py := -uy, ux

	shaftEnd := rl.Vector2{
		X: p2.X - ux*headLen*0.85,
		Y: p2.Y - uy*headLen*0.85,
	}
	rl.DrawLineEx(headStart, shaftEnd, shaftThick, col)

	tip := p2
	left := rl.Vector2{X: p2.X - ux*headLen + px*headHalfW, Y: p2.Y - uy*headLen + py*headHalfW}
	right := rl.Vector2{X: p2.X - ux*headLen - px*headHalfW, Y: p2.Y - uy*headLen - py*headHalfW}

	// Draw both windings so backface culling only keeps the visible front-facing triangle.
	rl.DrawTriangle(tip, left, right, col)
	rl.DrawTriangle(tip, right, left, col)
}

func (a *App) drawPlay() {
	rl.BeginDrawing()
	defer rl.EndDrawing()

	rl.ClearBackground(rl.Color{R: 26, G: 28, B: 34, A: 255})

	a.drawBoardAndPieces()
	a.drawHUD()

	if a.promoPending {
		a.drawPromotionModal()
	}
	if a.session != nil && a.session.Game.GameOver {
		a.drawGameOverOverlay()
	}
	a.drawViewButton(a.boardLayout())
}

func (a *App) drawBoardAndPieces() {
	g := a.session.Game
	th := boardThemes[a.lobby.ThemeIdx]
	bl := a.boardLayout()

	// Last move highlight lookup
	var hasLast bool
	var lastMove game.Move
	if len(a.session.History) > 0 {
		hasLast = true
		lastMove = a.session.History[len(a.session.History)-1].Move
	}

	// Draw squares
	for r := 0; r < game.BoardSize; r++ {
		for c := 0; c < game.BoardSize; c++ {
			if !game.IsValidSquare(r, c) {
				continue
			}
			sq := game.Coord{Row: int8(r), Col: int8(c)}
			rect := bl.rectFor(sq)

			col := th.LightSq
			if (r+c)%2 == 1 {
				col = th.DarkSq
			}
			rl.DrawRectangleRec(rect, col)

			if hasLast && (sq == lastMove.From || sq == lastMove.To) {
				rl.DrawRectangleRec(rect, th.LastMove)
			}
			if a.hasSelection && sq == a.selectedSq {
				rl.DrawRectangleRec(rect, th.Selected)
			}
			if a.markedSquares[sq] {
				rl.DrawRectangleRec(rect, rl.Color{R: 235, G: 85, B: 65, A: 145})
			}

			// Check glow on any king in check
			pc := g.Board[r][c]
			if pc.Type == game.King && !g.Eliminated[pc.Owner] && g.InCheck(pc.Owner) {
				rl.DrawRectangleRec(rect, th.CheckGlow)
			}

			rl.DrawRectangleLinesEx(rect, 1, th.BorderLine)
		}
	}

	// Draw pieces (skipping currently dragged piece so it renders on top)
	pad := bl.cell * 0.08
	for r := 0; r < game.BoardSize; r++ {
		for c := 0; c < game.BoardSize; c++ {
			if !game.IsValidSquare(r, c) {
				continue
			}
			sq := game.Coord{Row: int8(r), Col: int8(c)}
			if a.dragging && sq == a.selectedSq {
				continue
			}
			if a.anim.active && sq == a.anim.to {
				continue
			}
			pc := g.Board[r][c]
			if pc.IsEmpty() {
				continue
			}
			rect := bl.rectFor(sq)
			dst := rl.Rectangle{
				X:      rect.X + pad,
				Y:      rect.Y + pad,
				Width:  rect.Width - pad*2,
				Height: rect.Height - pad*2,
			}
			isGray := g.Eliminated[pc.Owner] || (g.Resigned[pc.Owner] && pc.Type != game.King)
			a.sprites.Draw(pc, dst, isGray)
		}
	}

	// Draw legal move indicators
	if a.hasSelection {
		drawLegalDestinations(bl, g, a.legalFromSel, th.LegalDot)
	}

	// Draw animated piece sliding from -> to
	if a.anim.active {
		t := a.anim.elapsed / a.anim.duration
		if t > 1 {
			t = 1
		}
		// Ease-out cubic
		inv := 1 - t
		ease := 1 - inv*inv*inv
		rFrom := bl.rectFor(a.anim.from)
		rTo := bl.rectFor(a.anim.to)
		dst := rl.Rectangle{
			X:      rFrom.X + (rTo.X-rFrom.X)*ease + pad,
			Y:      rFrom.Y + (rTo.Y-rFrom.Y)*ease + pad,
			Width:  bl.cell - pad*2,
			Height: bl.cell - pad*2,
		}
		isGray := g.Eliminated[a.anim.piece.Owner] || (g.Resigned[a.anim.piece.Owner] && a.anim.piece.Type != game.King)
		a.sprites.Draw(a.anim.piece, dst, isGray)
	}

	// Draw right-click arrows (and live preview while right-dragging)
	arrowColor := rl.Color{R: 255, G: 170, B: 30, A: 200}
	for _, arr := range a.arrows {
		drawBoardArrow(bl, arr.from, arr.to, arrowColor)
	}
	if a.rightDragging {
		if sq, ok := bl.squareAt(rl.GetMousePosition()); ok && sq != a.rightStartSq {
			drawBoardArrow(bl, a.rightStartSq, sq, rl.Color{R: 255, G: 170, B: 30, A: 130})
		}
	}

	// Draw dragged piece following cursor
	if a.dragging {
		pc := g.Board[a.selectedSq.Row][a.selectedSq.Col]
		if !pc.IsEmpty() {
			mouse := rl.GetMousePosition()
			size := bl.cell - pad*2
			dst := rl.Rectangle{
				X:      mouse.X - size/2,
				Y:      mouse.Y - size/2,
				Width:  size,
				Height: size,
			}
			a.sprites.Draw(pc, dst, false)
		}
	}
}

func drawLegalDestinations(bl boardLayout, g *game.Game, moves []game.Move, color rl.Color) {
	seen := make(map[game.Coord]bool)
	for _, mv := range moves {
		if seen[mv.To] {
			continue
		}
		seen[mv.To] = true
		rect := bl.rectFor(mv.To)
		center := rl.Vector2{X: rect.X + rect.Width/2, Y: rect.Y + rect.Height/2}
		if g.Board[mv.To.Row][mv.To.Col].IsEmpty() {
			rl.DrawCircleV(center, bl.cell*0.16, color)
		} else {
			rl.DrawRing(center, bl.cell*0.36, bl.cell*0.46, 0, 360, 24, color)
		}
	}
}

func (a *App) matchTutorialButton() rl.Rectangle {
	return rl.Rectangle{X: float32(a.width) - 146, Y: 36, Width: 106, Height: 32}
}

func (a *App) drawHUD() {
	g := a.session.Game
	hudX := float32(a.width) - 340
	hudW := float32(316)

	rl.DrawRectangleRounded(
		rl.Rectangle{X: hudX, Y: 24, Width: hudW, Height: float32(a.height) - 48},
		0.03, 6, rl.Color{R: 34, G: 38, B: 46, A: 255},
	)

	y := int32(44)
	rl.DrawText(g.Mode.String(), int32(hudX)+20, y, 22, rl.RayWhite)
	if !a.promoPending && !g.GameOver && drawButton(a.matchTutorialButton(), "How to Play", rl.Color{R: 54, G: 60, B: 74, A: 255}, rl.Color{R: 74, G: 82, B: 99, A: 255}, rl.RayWhite, 15) {
		a.openTutorial()
	}
	y += 30
	rl.DrawCircle(int32(hudX)+30, y+10, 9, playerColor(g.Turn))
	turnText := fmt.Sprintf("%s's Turn (Ply %d)", g.Turn, g.Ply)
	if g.GameOver {
		turnText = "Game Over"
	}
	rl.DrawText(turnText, int32(hudX)+48, y, 18, rl.Color{R: 210, G: 218, B: 230, A: 255})
	y += 42

	missing := computeMissingPieces(g)

	// Per-player cards
	for p := game.Player(0); p < game.PlayerCount; p++ {
		cardRect := rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 108}
		cardBg := rl.Color{R: 44, G: 49, B: 60, A: 255}
		if !g.GameOver && g.Turn == p {
			cardBg = rl.Color{R: 56, G: 66, B: 84, A: 255}
		}
		if g.Eliminated[p] {
			cardBg = rl.Color{R: 38, G: 38, B: 42, A: 220}
		} else if g.Resigned[p] {
			cardBg = rl.Color{R: 40, G: 40, B: 46, A: 230}
		}
		rl.DrawRectangleRounded(cardRect, 0.12, 6, cardBg)
		if !g.GameOver && g.Turn == p {
			rl.DrawRectangleRoundedLinesEx(cardRect, 0.12, 6, 2, playerColor(p))
		}

		// Name + Seat kind
		seatTag := "Human"
		if a.lobby.Seats[p].Kind == bot.SeatBot {
			seatTag = "Bot"
		}
		status := ""
		if g.Eliminated[p] {
			status = " [OUT]"
		} else if g.Resigned[p] {
			status = " [RESIGNED]"
		} else if g.InCheck(p) {
			status = " [CHECK]"
		}
		rl.DrawCircle(int32(cardRect.X)+18, int32(cardRect.Y)+20, 7, playerColor(p))
		rl.DrawText(fmt.Sprintf("%s (%s)%s", p, seatTag, status), int32(cardRect.X)+32, int32(cardRect.Y)+11, 17, rl.RayWhite)

		// Clock
		clockStr := "--:--"
		if a.session.Clock != nil && !a.session.Clock.Control.Untimed {
			rem := a.session.Clock.Remaining[p]
			secs := int(rem.Seconds())
			if secs < 0 {
				secs = 0
			}
			clockStr = fmt.Sprintf("%02d:%02d", secs/60, secs%60)
			if !g.GameOver && g.Turn == p && a.session.Clock.DelayRemaining > 0 {
				dSecs := int(a.session.Clock.DelayRemaining.Seconds()) + 1
				clockStr = fmt.Sprintf("%02d:%02d (+%ds)", secs/60, secs%60, dSecs)
			}
		}
		cw := rl.MeasureText(clockStr, 20)
		rl.DrawText(clockStr, int32(cardRect.X+cardRect.Width)-cw-12, int32(cardRect.Y)+10, 20, rl.RayWhite)

		// Score (FFA) or Team
		if g.Mode == game.ModeFFA {
			rl.DrawText(fmt.Sprintf("Points: %d", g.Scores[p]), int32(cardRect.X)+14, int32(cardRect.Y)+38, 16, rl.Color{R: 185, G: 195, B: 210, A: 255})
		} else {
			team := "Team A"
			if p == game.Blue || p == game.Green {
				team = "Team B"
			}
			rl.DrawText(team, int32(cardRect.X)+14, int32(cardRect.Y)+38, 16, rl.Color{R: 185, G: 195, B: 210, A: 255})
		}

		// Lost/captured pieces summary
		if len(missing[p]) > 0 {
			rl.DrawText("Lost: "+missing[p], int32(cardRect.X)+14, int32(cardRect.Y)+64, 15, rl.Color{R: 165, G: 175, B: 190, A: 255})
		}
		y += 118
	}

	y += 12
	btnBg := rl.Color{R: 54, G: 60, B: 74, A: 255}
	btnHv := rl.Color{R: 74, G: 84, B: 102, A: 255}

	if drawButton(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 40}, "Undo Move", btnBg, btnHv, rl.RayWhite, 18) {
		a.session.Undo()
		a.hasSelection = false
		a.legalFromSel = nil
		a.promoPending = false
	}
	y += 50

	if drawButton(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 40}, "Theme: "+boardThemes[a.lobby.ThemeIdx].Name, btnBg, btnHv, rl.RayWhite, 18) {
		a.lobby.ThemeIdx = (a.lobby.ThemeIdx + 1) % len(boardThemes)
	}
	y += 50

	halfW := (hudW - 40) / 2
	if drawButton(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: halfW, Height: 40}, "Save .json", btnBg, btnHv, rl.RayWhite, 17) {
		a.saveCurrentReplay(false)
	}
	if drawButton(rl.Rectangle{X: hudX + 24 + halfW, Y: float32(y), Width: halfW, Height: 40}, "Save .pgn4", btnBg, btnHv, rl.RayWhite, 17) {
		a.saveCurrentReplay(true)
	}
	y += 50

	targetSeat := g.Turn
	if a.lobby.Seats[targetSeat].Kind != bot.SeatHuman || g.Resigned[targetSeat] {
		for p := game.Player(0); p < game.PlayerCount; p++ {
			if a.lobby.Seats[p].Kind == bot.SeatHuman && !g.Eliminated[p] && !g.Resigned[p] {
				targetSeat = p
				break
			}
		}
	}
	resignLabel := "Resign / Quit Seat"
	resignBg := rl.Color{R: 130, G: 82, B: 50, A: 255}
	resignHv := rl.Color{R: 162, G: 102, B: 62, A: 255}
	if g.CanResignToWin(targetSeat) {
		resignLabel = "Claim Win (Resign)"
		resignBg = rl.Color{R: 46, G: 145, B: 86, A: 255}
		resignHv = rl.Color{R: 62, G: 172, B: 104, A: 255}
	}
	if drawButton(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 40}, resignLabel, resignBg, resignHv, rl.RayWhite, 18) {
		if !g.GameOver && !g.Eliminated[targetSeat] && !g.Resigned[targetSeat] {
			a.session.Resign(targetSeat)
			a.hasSelection = false
			a.legalFromSel = nil
			a.dragging = false
			a.promoPending = false
			if g.GameOver {
				a.sounds.Play(sndGameEnd)
			}
		}
	}
	y += 50

	if drawButton(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 40}, "Back to Lobby", rl.Color{R: 120, G: 58, B: 62, A: 255}, rl.Color{R: 150, G: 72, B: 76, A: 255}, rl.RayWhite, 18) {
		a.screen = screenLobby
		a.promoPending = false
	}

	if a.statusMsg != "" {
		rl.DrawText(a.statusMsg, int32(hudX)+16, int32(a.height)-48, 15, rl.Color{R: 120, G: 220, B: 150, A: 255})
	}
}

func (a *App) drawPromotionModal() {
	rl.DrawRectangle(0, 0, a.width, a.height, rl.Color{R: 0, G: 0, B: 0, A: 140})

	mw, mh := float32(380), float32(160)
	mx := float32(a.width)/2 - mw/2
	my := float32(a.height)/2 - mh/2

	rl.DrawRectangleRounded(rl.Rectangle{X: mx, Y: my, Width: mw, Height: mh}, 0.1, 8, rl.Color{R: 38, G: 42, B: 52, A: 255})
	rl.DrawRectangleRoundedLinesEx(rl.Rectangle{X: mx, Y: my, Width: mw, Height: mh}, 0.1, 8, 2, rl.RayWhite)

	title := "Choose Promotion"
	tw := rl.MeasureText(title, 22)
	rl.DrawText(title, int32(mx+mw/2)-tw/2, int32(my)+16, 22, rl.RayWhite)

	promos := [4]game.PieceType{game.Queen, game.Rook, game.Bishop, game.Knight}
	turn := a.session.Game.Turn

	for i, pt := range promos {
		bx := mx + 24 + float32(i)*86
		by := my + 58
		rect := rl.Rectangle{X: bx, Y: by, Width: 74, Height: 74}
		if drawButton(rect, "", rl.Color{R: 58, G: 64, B: 78, A: 255}, rl.Color{R: 82, G: 92, B: 112, A: 255}, rl.RayWhite, 16) {
			a.executeMove(game.Move{From: a.promoFrom, To: a.promoTo, Promotion: pt}, true)
			a.promoPending = false
			return
		}
		pad := float32(8)
		a.sprites.Draw(game.Piece{Type: pt, Owner: turn}, rl.Rectangle{
			X: rect.X + pad, Y: rect.Y + pad, Width: rect.Width - pad*2, Height: rect.Height - pad*2,
		}, false)
	}
}

func (a *App) drawGameOverOverlay() {
	g := a.session.Game
	rl.DrawRectangle(0, 0, a.width, a.height, rl.Color{R: 0, G: 0, B: 0, A: 140})

	mw, mh := float32(440), float32(230)
	mx := float32(a.width)/2 - mw/2
	my := float32(a.height)/2 - mh/2

	rl.DrawRectangleRounded(rl.Rectangle{X: mx, Y: my, Width: mw, Height: mh}, 0.08, 8, rl.Color{R: 36, G: 40, B: 50, A: 255})
	rl.DrawRectangleRoundedLinesEx(rl.Rectangle{X: mx, Y: my, Width: mw, Height: mh}, 0.08, 8, 2, rl.Color{R: 255, G: 215, B: 80, A: 255})

	headline := "Game Over — Draw"
	if g.HasWinner {
		if g.Mode == game.ModeTeams {
			if g.WinnerTeam == 0 {
				headline = "Red & Yellow Win!"
			} else {
				headline = "Blue & Green Win!"
			}
		} else {
			headline = fmt.Sprintf("%s Wins! (%d pts)", g.Winner, g.Scores[g.Winner])
		}
	}

	hw := rl.MeasureText(headline, 28)
	rl.DrawText(headline, int32(mx+mw/2)-hw/2, int32(my)+34, 28, rl.RayWhite)

	sub := fmt.Sprintf("Scores: R:%d  B:%d  Y:%d  G:%d", g.Scores[0], g.Scores[1], g.Scores[2], g.Scores[3])
	sw := rl.MeasureText(sub, 18)
	rl.DrawText(sub, int32(mx+mw/2)-sw/2, int32(my)+88, 18, rl.Color{R: 195, G: 205, B: 220, A: 255})

	if drawButton(rl.Rectangle{X: mx + 40, Y: my + 145, Width: 165, Height: 48}, "Play Again", rl.Color{R: 46, G: 155, B: 92, A: 255}, rl.Color{R: 62, G: 180, B: 110, A: 255}, rl.RayWhite, 20) {
		a.startMatchFromLobby()
	}
	if drawButton(rl.Rectangle{X: mx + 235, Y: my + 145, Width: 165, Height: 48}, "Lobby", rl.Color{R: 65, G: 72, B: 88, A: 255}, rl.Color{R: 88, G: 96, B: 116, A: 255}, rl.RayWhite, 20) {
		a.screen = screenLobby
	}
}

func (a *App) saveCurrentReplay(asPGN4 bool) {
	if a.session == nil {
		return
	}
	if err := os.MkdirAll("replays", 0o755); err != nil {
		a.statusMsg = "Save failed"
		a.statusMsgTimer = 3
		return
	}
	var seats [4]string
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if a.lobby.Seats[p].Kind == bot.SeatBot {
			id := a.lobby.Seats[p].BotID
			if id == "" {
				id = "random"
			}
			seats[p] = "bot:" + id
		} else {
			seats[p] = "human"
		}
	}
	rec := storage.RecordFromSession(a.session, seats)
	ts := time.Now().Format("20060102_150405")
	if asPGN4 {
		name := fmt.Sprintf("game_%s.pgn4", ts)
		path := filepath.Join("replays", name)
		if err := storage.SavePGN4File(path, rec); err != nil {
			a.statusMsg = "Save failed"
		} else {
			a.statusMsg = "Saved " + name
		}
	} else {
		name := fmt.Sprintf("game_%s.json", ts)
		path := filepath.Join("replays", name)
		if err := storage.SaveGameRecordFile(path, rec); err != nil {
			a.statusMsg = "Save failed"
		} else {
			a.statusMsg = "Saved " + name
		}
	}
	a.statusMsgTimer = 3
}

func computeMissingPieces(g *game.Game) [game.PlayerCount]string {
	var counts [game.PlayerCount][7]int
	for r := 0; r < game.BoardSize; r++ {
		for c := 0; c < game.BoardSize; c++ {
			pc := g.Board[r][c]
			if !pc.IsEmpty() {
				counts[pc.Owner][pc.Type]++
			}
		}
	}
	startCounts := [7]int{
		game.Queen:  1,
		game.Rook:   2,
		game.Bishop: 2,
		game.Knight: 2,
		game.Pawn:   8,
	}
	order := []game.PieceType{game.Queen, game.Rook, game.Bishop, game.Knight, game.Pawn}
	syms := [7]string{game.Queen: "Q", game.Rook: "R", game.Bishop: "B", game.Knight: "N", game.Pawn: "P"}

	var out [game.PlayerCount]string
	for p := game.Player(0); p < game.PlayerCount; p++ {
		s := ""
		for _, pt := range order {
			diff := startCounts[pt] - counts[p][pt]
			for i := 0; i < diff; i++ {
				s += syms[pt]
			}
		}
		out[p] = s
	}
	return out
}

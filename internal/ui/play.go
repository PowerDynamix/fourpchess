package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
	view := a.boardView
	if a.screen == screenPlay && a.followTurn && a.session != nil {
		view = a.session.Game.Turn
	}
	return boardLayout{startX: startX, startY: startY, cell: cell, view: view}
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

func (bl boardLayout) unrotateScreen(row, col int) game.Coord {
	unrotate := (game.PlayerCount - bl.view) % game.PlayerCount
	return rotateSquare(game.Coord{Row: int8(row), Col: int8(col)}, unrotate)
}

func (bl boardLayout) squareAt(pos rl.Vector2) (game.Coord, bool) {
	col := int((pos.X - bl.startX) / bl.cell)
	row := int((pos.Y - bl.startY) / bl.cell)
	if pos.X < bl.startX || pos.Y < bl.startY || !game.IsValidSquare(row, col) {
		return game.Coord{}, false
	}
	return bl.unrotateScreen(row, col), true
}

func drawBoardCoordinates(bl boardLayout) {
	fontSize := int32(13)
	if bl.cell < 44 {
		fontSize = 11
	}
	col := rl.Color{R: 165, G: 175, B: 192, A: 220}

	// File labels along the bottom-most valid square of each screen column.
	for sc := 0; sc < game.BoardSize; sc++ {
		maxSR := -1
		for sr := game.BoardSize - 1; sr >= 0; sr-- {
			if game.IsValidSquare(sr, sc) {
				maxSR = sr
				break
			}
		}
		if maxSR < 0 {
			continue
		}
		sq := bl.unrotateScreen(maxSR, sc)
		label := string(byte('a' + sq.Col))
		if bl.view == game.Blue || bl.view == game.Green {
			label = fmt.Sprintf("%d", game.BoardSize-int(sq.Row))
		}
		tw := measureText(label, fontSize)
		lx := int32(bl.startX+float32(sc)*bl.cell+bl.cell/2) - tw/2
		ly := int32(bl.startY+float32(maxSR+1)*bl.cell) + 3
		drawText(label, lx, ly, fontSize, col)
	}

	// Rank labels along the left-most valid square of each screen row.
	for sr := 0; sr < game.BoardSize; sr++ {
		minSC := -1
		for sc := 0; sc < game.BoardSize; sc++ {
			if game.IsValidSquare(sr, sc) {
				minSC = sc
				break
			}
		}
		if minSC < 0 {
			continue
		}
		sq := bl.unrotateScreen(sr, minSC)
		label := fmt.Sprintf("%d", game.BoardSize-int(sq.Row))
		if bl.view == game.Blue || bl.view == game.Green {
			label = string(byte('a' + sq.Col))
		}
		tw := measureText(label, fontSize)
		lx := int32(bl.startX+float32(minSC)*bl.cell) - tw - 5
		ly := int32(bl.startY+float32(sr)*bl.cell+bl.cell/2) - fontSize/2
		drawText(label, lx, ly, fontSize, col)
	}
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

func (bl boardLayout) followTurnButton() rl.Rectangle {
	button := bl.viewButton()
	button.Y += 70
	button.Height = 32
	return button
}

func (a *App) drawViewButton(bl boardLayout) {
	button := bl.viewButton()
	label := bl.view.String() + " at bottom"
	x := int32(button.X) + (int32(button.Width)-measureText(label, 15))/2
	drawText(label, x, int32(button.Y+button.Height)+8, 15, rl.LightGray)
	bg := rl.Color{R: 54, G: 60, B: 74, A: 255}
	hover := rl.Color{R: 74, G: 84, B: 102, A: 255}
	if drawButton(button, "Change View", bg, hover, rl.RayWhite, 17) {
		a.boardView = (bl.view + 1) % game.PlayerCount
		if a.screen == screenPlay {
			a.followTurn = false
		}
		a.dragging = false
		a.rightDragging = false
	}
	if a.screen == screenPlay {
		followLabel := "Follow Turn Off"
		if a.followTurn {
			followLabel = "Follow Turn On"
		}
		if drawButton(bl.followTurnButton(), followLabel, bg, hover, rl.RayWhite, 15) {
			a.boardView = bl.view
			a.followTurn = !a.followTurn
			a.dragging = false
			a.rightDragging = false
		}
	}
}

func (a *App) updatePlay(dt float32) {
	if a.session == nil || a.settingsOpen {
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

	if a.netClient != nil {
		for _, st := range a.netClient.PollStates() {
			a.applyNetState(st)
		}
		g = a.session.Game
	}

	// Tick active player's clock (local hotseat only; host ticks online clocks)
	if a.netClient == nil && a.session.Clock != nil && !g.GameOver && !a.settings.DisableTimers {
		active := g.Turn
		if _, flagged := a.session.Clock.Tick(float64(dt), g); flagged {
			if g.GameOver {
				a.sounds.Play(sndGameEnd)
			} else {
				a.sounds.Play(sndCheckmated)
			}
		} else if !a.session.Clock.Control.Untimed && !g.Eliminated[active] && !g.Resigned[active] {
			if a.session.Clock.Remaining[active] <= 10*time.Second && !a.lowTimeWarned[active] {
				a.lowTimeWarned[active] = true
				a.sounds.Play(sndTenSeconds)
			}
		}
	}

	if g.GameOver {
		if !a.matchRecorded {
			a.matchRecorded = true
			a.recordMatchStats()
			a.recordGauntletGameResult()
			if a.settings.AutoSaveReplays && len(a.session.History) > 0 {
				a.saveCurrentReplay(true)
			}
		}
		a.hasSelection = false
		a.dragging = false
		a.promoPending = false
		a.clearPremove()
		return
	}

	// Execute queued premove as soon as our turn arrives (pure bot or LAN/Online games only).
	if a.tryExecutePremove() {
		return
	}

	// Drive Bot or Resigned (zombie king) turn (local hotseat only; host drives online)
	if a.netClient == nil && (a.lobby.Seats[g.Turn].Kind == bot.SeatBot || g.Resigned[g.Turn]) && !a.promoPending && !a.anim.active {
		a.handlePremoveInput()
		a.botThinkTimer += dt
		if a.botThinkTimer >= a.settings.BotThinkDelay {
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
			} else if g.Resigned[g.Turn] {
				g.HandleTimeout(g.Turn)
				a.hasSelection = false
				a.dragging = false
				if g.GameOver {
					a.sounds.Play(sndGameEnd)
				}
			}
		}
		return
	}

	// Human input (blocked while promotion modal is open, or waiting for remote turn in online mode)
	if a.promoPending {
		return
	}
	if a.netClient != nil && (a.netLocalSeat >= game.PlayerCount || g.Turn != a.netLocalSeat) {
		a.handlePremoveInput()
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
		!rl.CheckCollisionPointRec(mouse, bl.viewButton()) &&
		!rl.CheckCollisionPointRec(mouse, bl.followTurnButton()) {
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
	if a.netClient != nil {
		_ = a.netClient.SendMove(mv)
		return
	}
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

	if animate && a.settings.MoveAnimDuration > 0 {
		finalPiece := g.Board[mv.To.Row][mv.To.Col]
		a.anim = moveAnim{
			active:   true,
			piece:    finalPiece,
			from:     mv.From,
			to:       mv.To,
			elapsed:  0,
			duration: a.settings.MoveAnimDuration,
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

func teamOf(p game.Player) int {
	if p == game.Blue || p == game.Green {
		return 1
	}
	return 0
}

func (a *App) activeAnnotationTeam() int {
	if a.session == nil || a.session.Game.Mode != game.ModeTeams {
		return 0
	}
	g := a.session.Game
	if a.lobby.Seats[g.Turn].Kind == bot.SeatHuman && !g.Resigned[g.Turn] {
		return teamOf(g.Turn)
	}
	return teamOf(a.boardLayout().view)
}

func (a *App) toggleMarkedSquare(sq game.Coord) {
	team := a.activeAnnotationTeam()
	if a.teamMarks[team] == nil {
		a.teamMarks[team] = make(map[game.Coord]bool)
	}
	if a.teamMarks[team][sq] {
		delete(a.teamMarks[team], sq)
	} else {
		a.teamMarks[team][sq] = true
	}
}

func (a *App) toggleArrow(from, to game.Coord) {
	team := a.activeAnnotationTeam()
	for i, arr := range a.arrows {
		if arr.from == from && arr.to == to && arr.team == team {
			a.arrows = append(a.arrows[:i], a.arrows[i+1:]...)
			return
		}
	}
	a.arrows = append(a.arrows, boardArrow{from: from, to: to, team: team})
}

func (a *App) clearAnnotations() {
	team := a.activeAnnotationTeam()
	for k := range a.teamMarks[team] {
		delete(a.teamMarks[team], k)
	}
	kept := a.arrows[:0]
	for _, arr := range a.arrows {
		if arr.team != team {
			kept = append(kept, arr)
		}
	}
	a.arrows = kept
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
	if a.settingsOpen {
		a.drawSettingsModal()
	}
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
			if a.hasPremove && (sq == a.premove.From || sq == a.premove.To) {
				rl.DrawRectangleRec(rect, rl.Color{R: 190, G: 72, B: 82, A: 145})
			}
			if (a.hasSelection && sq == a.selectedSq) || (a.hasPremoveSel && sq == a.premoveSelSq) {
				rl.DrawRectangleRec(rect, th.Selected)
			}
			visTeam := a.activeAnnotationTeam()
			if a.teamMarks[visTeam][sq] {
				markCol := rl.Color{R: 235, G: 85, B: 65, A: 145}
				if g.Mode == game.ModeTeams && visTeam == 1 {
					markCol = rl.Color{R: 65, G: 185, B: 235, A: 145}
				}
				rl.DrawRectangleRec(rect, markCol)
			}

			// Check glow on any king in check
			pc := g.Board[r][c]
			if pc.Type == game.King && !g.Eliminated[pc.Owner] && g.InCheck(pc.Owner) {
				rl.DrawRectangleRec(rect, th.CheckGlow)
			}

			rl.DrawRectangleLinesEx(rect, 1, th.BorderLine)
		}
	}
	drawBoardCoordinates(bl)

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
	if a.hasSelection && a.settings.ShowLegalMoves {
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

	// Draw right-click arrows (teammate-only in 2v2 Teams mode)
	visTeam := a.activeAnnotationTeam()
	arrowColor := rl.Color{R: 255, G: 170, B: 30, A: 200}
	if g.Mode == game.ModeTeams && visTeam == 1 {
		arrowColor = rl.Color{R: 70, G: 210, B: 230, A: 200}
	}
	for _, arr := range a.arrows {
		if arr.team == visTeam {
			drawBoardArrow(bl, arr.from, arr.to, arrowColor)
		}
	}
	if a.rightDragging {
		if sq, ok := bl.squareAt(rl.GetMousePosition()); ok && sq != a.rightStartSq {
			previewCol := arrowColor
			previewCol.A = 130
			drawBoardArrow(bl, a.rightStartSq, sq, previewCol)
		}
	}

	// Draw dragged piece following cursor
	if a.dragging || a.premoveDragging {
		dragSq := a.selectedSq
		if a.premoveDragging {
			dragSq = a.premoveSelSq
		}
		pc := g.Board[dragSq.Row][dragSq.Col]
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

func (a *App) premoveSeat() (game.Player, bool) {
	if a.session == nil || a.session.Game.GameOver {
		return 0, false
	}
	g := a.session.Game
	if a.netClient != nil {
		if a.netLocalSeat >= game.PlayerCount || g.Eliminated[a.netLocalSeat] || g.Resigned[a.netLocalSeat] {
			return 0, false
		}
		return a.netLocalSeat, true
	}
	seat, ok := a.soloSeat()
	if !ok || g.Eliminated[seat] || g.Resigned[seat] {
		return 0, false
	}
	return seat, true
}

func (a *App) clearPremove() {
	a.hasPremove = false
	a.premove = game.Move{}
	a.hasPremoveSel = false
	a.premoveDragging = false
}

func (a *App) tryExecutePremove() bool {
	if !a.hasPremove || a.session == nil || a.anim.active || a.promoPending {
		return false
	}
	seat, ok := a.premoveSeat()
	if !ok {
		a.clearPremove()
		return false
	}
	g := a.session.Game
	if g.Turn != seat {
		return false
	}
	mv := a.premove
	a.clearPremove()
	for _, lm := range g.LegalMovesFor(seat) {
		if lm == mv {
			a.executeMove(mv, true)
			return true
		}
	}
	return false
}

func (a *App) handlePremoveInput() {
	seat, ok := a.premoveSeat()
	if !ok {
		return
	}
	g := a.session.Game
	if g.Turn == seat {
		return
	}
	bl := a.boardLayout()
	mouse := rl.GetMousePosition()

	if rl.IsMouseButtonPressed(rl.MouseButtonRight) {
		a.clearPremove()
		return
	}

	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) &&
		!rl.CheckCollisionPointRec(mouse, a.matchTutorialButton()) &&
		!rl.CheckCollisionPointRec(mouse, bl.viewButton()) &&
		!rl.CheckCollisionPointRec(mouse, bl.followTurnButton()) {
		if sq, ok := bl.squareAt(mouse); ok {
			pc := g.Board[sq.Row][sq.Col]
			if a.hasPremoveSel && sq != a.premoveSelSq {
				if a.queuePremove(seat, a.premoveSelSq, sq) {
					return
				}
			}
			if !pc.IsEmpty() && pc.Owner == seat {
				a.hasPremoveSel = true
				a.premoveSelSq = sq
				a.premoveDragging = true
			} else {
				a.hasPremoveSel = false
				a.premoveDragging = false
			}
		}
	}

	if a.premoveDragging && rl.IsMouseButtonReleased(rl.MouseButtonLeft) {
		a.premoveDragging = false
		if sq, ok := bl.squareAt(mouse); ok && sq != a.premoveSelSq {
			a.queuePremove(seat, a.premoveSelSq, sq)
		}
	}
}

func (a *App) queuePremove(seat game.Player, from, to game.Coord) bool {
	g := a.session.Game
	pc := g.Board[from.Row][from.Col]
	if pc.IsEmpty() || pc.Owner != seat || from == to {
		return false
	}
	if !isPlausiblePremove(pc, from, to) {
		return false
	}
	var promo game.PieceType
	if pc.Type == game.Pawn && isPromoCoordForPlayer(seat, to) {
		promo = game.Queen
	}
	a.hasPremove = true
	a.premove = game.Move{From: from, To: to, Promotion: promo}
	a.hasPremoveSel = false
	a.premoveDragging = false
	a.sounds.Play(sndPremove)
	return true
}

func isPromoCoordForPlayer(p game.Player, to game.Coord) bool {
	switch p {
	case game.Red:
		return to.Row == 3
	case game.Blue:
		return to.Col == 10
	case game.Yellow:
		return to.Row == 10
	case game.Green:
		return to.Col == 3
	default:
		return false
	}
}

func isPlausiblePremove(pc game.Piece, from, to game.Coord) bool {
	dr := int(to.Row - from.Row)
	dc := int(to.Col - from.Col)
	adr := dr
	if adr < 0 {
		adr = -adr
	}
	adc := dc
	if adc < 0 {
		adc = -adc
	}
	switch pc.Type {
	case game.Pawn:
		switch pc.Owner {
		case game.Red:
			return (dr == -1 || dr == -2) && dc == 0 || (dr == -1 && adc == 1)
		case game.Yellow:
			return (dr == 1 || dr == 2) && dc == 0 || (dr == 1 && adc == 1)
		case game.Blue:
			return (dc == 1 || dc == 2) && dr == 0 || (dc == 1 && adr == 1)
		case game.Green:
			return (dc == -1 || dc == -2) && dr == 0 || (dc == -1 && adr == 1)
		}
	case game.Knight:
		return (adr == 2 && adc == 1) || (adr == 1 && adc == 2)
	case game.Bishop:
		return adr == adc && adr > 0
	case game.Rook:
		return (adr == 0 || adc == 0) && (adr+adc > 0)
	case game.Queen:
		return (adr == adc || adr == 0 || adc == 0) && (adr+adc > 0)
	case game.King:
		return (adr <= 1 && adc <= 1 && (adr+adc > 0)) || (adr == 0 && adc == 2) || (adc == 0 && adr == 2)
	}
	return false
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
	drawText(g.Mode.String(), int32(hudX)+20, y, 22, rl.RayWhite)
	if !a.promoPending && !g.GameOver && drawButton(a.matchTutorialButton(), "How to Play", rl.Color{R: 54, G: 60, B: 74, A: 255}, rl.Color{R: 74, G: 82, B: 99, A: 255}, rl.RayWhite, 15) {
		a.openTutorial()
	}
	y += 30
	rl.DrawCircle(int32(hudX)+30, y+10, 9, playerColor(g.Turn))
	turnText := fmt.Sprintf("%s's Turn (Ply %d)", g.Turn, g.Ply)
	if g.GameOver {
		turnText = "Game Over"
	}
	drawText(turnText, int32(hudX)+48, y, 18, rl.Color{R: 210, G: 218, B: 230, A: 255})
	if a.gauntlet.active {
		drawText(a.gauntletSummaryLine(), int32(hudX)+20, y+22, 13, rl.Color{R: 240, G: 195, B: 95, A: 255})
	}
	if g.Mode == game.ModeTeams {
		y += 26
		teamAPts := g.Scores[game.Red] + g.Scores[game.Yellow]
		teamBPts := g.Scores[game.Blue] + g.Scores[game.Green]
		barRect := rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 24}
		rl.DrawRectangleRounded(barRect, 0.25, 4, rl.Color{R: 44, G: 49, B: 60, A: 255})
		drawText(fmt.Sprintf("Team A (R+Y): %d", teamAPts), int32(barRect.X)+10, int32(barRect.Y)+5, 13, rl.Color{R: 240, G: 175, B: 90, A: 255})
		bStr := fmt.Sprintf("Team B (B+G): %d", teamBPts)
		bw := measureText(bStr, 13)
		drawText(bStr, int32(barRect.X+barRect.Width)-bw-10, int32(barRect.Y)+5, 13, rl.Color{R: 95, G: 205, B: 235, A: 255})
		y += 30
	} else {
		y += 42
	}

	matSummary := computeMaterialSummary(g)

	// Per-player cards (compact to leave room for live move list)
	for p := game.Player(0); p < game.PlayerCount; p++ {
		cardRect := rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 76}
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
		rl.DrawCircle(int32(cardRect.X)+16, int32(cardRect.Y)+18, 6, playerColor(p))
		drawText(fmt.Sprintf("%s (%s)%s", p, seatTag, status), int32(cardRect.X)+28, int32(cardRect.Y)+9, 16, rl.RayWhite)

		// Clock
		clockStr := "--:--"
		if a.session.Clock != nil && !a.session.Clock.Control.Untimed && !a.settings.DisableTimers {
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
		cw := measureText(clockStr, 18)
		drawText(clockStr, int32(cardRect.X+cardRect.Width)-cw-10, int32(cardRect.Y)+9, 18, rl.RayWhite)

		// Score (FFA) or Team + Point Breakdown + Material Diff on second line
		infoStr := fmt.Sprintf("Pts: %d", g.Scores[p])
		if bd := g.FormatScoreBreakdown(p); bd != "" {
			infoStr = fmt.Sprintf("Pts: %d (%s)", g.Scores[p], bd)
		}
		if g.Mode == game.ModeTeams {
			if p == game.Blue || p == game.Green {
				infoStr = "Team B"
			} else {
				infoStr = "Team A"
			}
		}
		drawText(infoStr, int32(cardRect.X)+14, int32(cardRect.Y)+33, 13, rl.Color{R: 185, G: 195, B: 210, A: 255})
		if !g.Eliminated[p] && matSummary[p].Diff != 0 {
			diffStr := fmt.Sprintf("%+d", matSummary[p].Diff)
			diffCol := rl.Color{R: 110, G: 220, B: 150, A: 255}
			if matSummary[p].Diff < 0 {
				diffCol = rl.Color{R: 225, G: 120, B: 120, A: 255}
			}
			dw := measureText(diffStr, 13)
			drawText(diffStr, int32(cardRect.X+cardRect.Width)-dw-12, int32(cardRect.Y)+33, 13, diffCol)
		}
		if len(matSummary[p].Missing) > 0 {
			a.drawLostPiecesTray(p, matSummary[p].Missing, cardRect.X+14, cardRect.Y+51, cardRect.Width-28, 15)
		}
		y += 82
	}

	// Compact scrollable live move list
	y += 4
	moveBox := rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 122}
	a.drawPlayMoveList(moveBox)
	y += 130

	btnBg := rl.Color{R: 54, G: 60, B: 74, A: 255}
	btnHv := rl.Color{R: 74, G: 84, B: 102, A: 255}
	halfW := (hudW - 40) / 2

	if a.netClient != nil {
		a.drawNetChatPanel(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 142}, btnBg, btnHv)
		y += 150
	} else {
		undoLabel := "Undo Move"
		if _, solo := a.soloSeat(); solo {
			undoLabel = "Undo My Turn"
		}
		if drawButton(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 40}, undoLabel, btnBg, btnHv, rl.RayWhite, 18) && !a.settingsOpen {
			a.undoMatchMove()
		}
		y += 50

		if drawButton(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: halfW, Height: 40}, "Save .json", btnBg, btnHv, rl.RayWhite, 17) && !a.settingsOpen {
			a.saveCurrentReplay(false)
		}
		if drawButton(rl.Rectangle{X: hudX + 24 + halfW, Y: float32(y), Width: halfW, Height: 40}, "Save .pgn4", btnBg, btnHv, rl.RayWhite, 17) && !a.settingsOpen {
			a.saveCurrentReplay(true)
		}
		y += 50
	}

	if drawButton(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: halfW, Height: 40}, "Theme: "+boardThemes[a.lobby.ThemeIdx].Name, btnBg, btnHv, rl.RayWhite, 16) && !a.settingsOpen {
		a.lobby.ThemeIdx = (a.lobby.ThemeIdx + 1) % len(boardThemes)
		a.settings.ThemeIdx = a.lobby.ThemeIdx
		a.saveAndApplySettings()
	}
	if drawButton(rl.Rectangle{X: hudX + 24 + halfW, Y: float32(y), Width: halfW, Height: 40}, "Settings", btnBg, btnHv, rl.RayWhite, 17) && !a.settingsOpen {
		a.settingsOpen = true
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
	if a.netClient != nil && a.netLocalSeat >= game.PlayerCount {
		specText := "SPECTATOR MODE"
		if a.netSpectators > 1 {
			specText = fmt.Sprintf("SPECTATOR MODE (%d)", a.netSpectators)
		}
		rl.DrawRectangleRounded(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 40}, 0.16, 6, rl.Color{R: 50, G: 66, B: 92, A: 255})
		sw := measureText(specText, 16)
		drawText(specText, int32(hudX+hudW/2)-sw/2, int32(y)+11, 16, rl.Color{R: 155, G: 210, B: 255, A: 255})
	} else if drawButton(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 40}, resignLabel, resignBg, resignHv, rl.RayWhite, 18) && !a.settingsOpen {
		if a.netClient != nil {
			_ = a.netClient.SendResign()
		} else if !g.GameOver && !g.Eliminated[targetSeat] && !g.Resigned[targetSeat] {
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

	if drawButton(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 40}, "Back to Lobby", rl.Color{R: 120, G: 58, B: 62, A: 255}, rl.Color{R: 150, G: 72, B: 76, A: 255}, rl.RayWhite, 18) && !a.settingsOpen {
		a.closeNetplay()
		a.gauntlet.active = false
		a.screen = screenLobby
		a.promoPending = false
	}

	y += 50
	if g.GameOver {
		if drawButton(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 40}, "Open in Analysis", rl.Color{R: 50, G: 95, B: 165, A: 255}, rl.Color{R: 68, G: 122, B: 202, A: 255}, rl.RayWhite, 17) && !a.settingsOpen {
			a.openSessionInAnalysis()
		}
	} else if !a.promoPending && drawButton(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: hudW - 32, Height: 40}, "Save Match", btnBg, btnHv, rl.RayWhite, 18) && !a.settingsOpen {
		a.saveMatch()
	}
	y += 46
	if !a.promoPending {
		halfW := (hudW - 38) / 2
		if drawButton(rl.Rectangle{X: hudX + 16, Y: float32(y), Width: halfW, Height: 34}, "Copy FEN4", btnBg, btnHv, rl.RayWhite, 14) && !a.settingsOpen {
			fen := storage.EncodeVariantFEN4(g)
			rl.SetClipboardText(fmt.Sprintf("[FEN %q]", fen))
			a.statusMsg = "Copied FEN4 to clipboard!"
			a.statusMsgTimer = 2.5
		}
		if drawButton(rl.Rectangle{X: hudX + 22 + halfW, Y: float32(y), Width: halfW, Height: 34}, "Copy PGN4", btnBg, btnHv, rl.RayWhite, 14) && !a.settingsOpen {
			pgn := storage.ExportPGN4(storage.RecordFromSession(a.session, a.replaySeats()))
			rl.SetClipboardText(pgn)
			a.statusMsg = "Copied PGN4 to clipboard!"
			a.statusMsgTimer = 2.5
		}
	}
	if a.statusMsg != "" {
		drawText(a.statusMsg, int32(hudX)+16, int32(a.height)-48, 15, rl.Color{R: 120, G: 220, B: 150, A: 255})
	}
}

func (a *App) drawPlayMoveList(rect rl.Rectangle) {
	rl.DrawRectangleRec(rect, rl.Color{R: 26, G: 30, B: 38, A: 255})
	rl.DrawRectangleLinesEx(rect, 1, rl.Color{R: 50, G: 56, B: 68, A: 255})

	hist := a.session.History
	total := len(hist)
	if total == 0 {
		drawText("Moves will appear here...", int32(rect.X)+8, int32(rect.Y)+8, 13, rl.Color{R: 130, G: 138, B: 152, A: 220})
		return
	}

	const rowH = int32(18)
	visRows := int(rect.Height-6) / int(rowH)
	if visRows < 1 {
		visRows = 1
	}
	maxOff := total - visRows
	if maxOff < 0 {
		maxOff = 0
	}

	mouse := rl.GetMousePosition()
	if !a.settingsOpen && rl.CheckCollisionPointRec(mouse, rect) {
		wheel := rl.GetMouseWheelMove()
		a.playMoveScroll -= int(wheel * 2)
	} else {
		// Auto-scroll to latest move when not manually scrolling
		a.playMoveScroll = maxOff
	}
	if a.playMoveScroll < 0 {
		a.playMoveScroll = 0
	} else if a.playMoveScroll > maxOff {
		a.playMoveScroll = maxOff
	}

	rl.BeginScissorMode(int32(rect.X), int32(rect.Y), int32(rect.Width), int32(rect.Height))
	for i := 0; i < visRows; i++ {
		idx := i + a.playMoveScroll
		if idx >= total {
			break
		}
		entry := hist[idx]
		note := entry.Move.Algebraic()
		if entry.IsResign {
			note = "resign"
		}
		ry := int32(rect.Y) + 4 + int32(i)*rowH
		if idx == total-1 {
			rl.DrawRectangle(int32(rect.X)+1, ry-1, int32(rect.Width)-2, rowH, rl.Color{R: 54, G: 72, B: 98, A: 255})
		}
		rl.DrawCircle(int32(rect.X)+12, ry+7, 4, playerColor(entry.Player))
		line := fmt.Sprintf("%d. %s: %s", idx+1, entry.Player.String()[:1], note)
		col := rl.Color{R: 185, G: 194, B: 208, A: 255}
		if idx == total-1 {
			col = rl.RayWhite
		}
		drawText(line, int32(rect.X)+22, ry, 13, col)
	}
	rl.EndScissorMode()
}

func (a *App) drawNetChatPanel(rect rl.Rectangle, btnBg, btnHv rl.Color) {
	// Quick Pings row
	pings := []string{"Help!", "Attack!", "Nice!", "Watch out!"}
	pw := (rect.Width - 12) / 4
	for i, p := range pings {
		pr := rl.Rectangle{X: rect.X + float32(i)*(pw+4), Y: rect.Y, Width: pw, Height: 26}
		if drawButton(pr, p, rl.Color{R: 58, G: 78, B: 108, A: 255}, rl.Color{R: 76, G: 102, B: 140, A: 255}, rl.RayWhite, 11) && !a.settingsOpen {
			_ = a.netClient.SendChat(p, true)
		}
	}

	// Chat feed box
	feedRect := rl.Rectangle{X: rect.X, Y: rect.Y + 32, Width: rect.Width, Height: rect.Height - 66}
	rl.DrawRectangleRec(feedRect, rl.Color{R: 26, G: 30, B: 38, A: 255})
	rl.DrawRectangleLinesEx(feedRect, 1, rl.Color{R: 50, G: 56, B: 68, A: 255})

	chats := a.netClient.Chats()
	rl.BeginScissorMode(int32(feedRect.X), int32(feedRect.Y), int32(feedRect.Width), int32(feedRect.Height))
	if len(chats) == 0 {
		drawText("Chat / quick pings appear here...", int32(feedRect.X)+6, int32(feedRect.Y)+6, 12, rl.Color{R: 120, G: 128, B: 142, A: 210})
	} else {
		maxVis := int(feedRect.Height-4) / 16
		start := 0
		if len(chats) > maxVis {
			start = len(chats) - maxVis
		}
		for i, ch := range chats[start:] {
			cy := int32(feedRect.Y) + 4 + int32(i)*16
			col := rl.Color{R: 205, G: 212, B: 224, A: 255}
			if ch.Seat < game.PlayerCount {
				col = playerColor(ch.Seat)
			}
			prefix := ch.Sender
			if len(prefix) > 10 {
				prefix = prefix[:9] + "."
			}
			msg := fmt.Sprintf("%s: %s", prefix, ch.Text)
			if ch.IsPing {
				msg = fmt.Sprintf("[%s] %s", prefix, ch.Text)
			}
			drawText(msg, int32(feedRect.X)+6, cy, 12, col)
		}
	}
	rl.EndScissorMode()

	// Chat input + Send button
	inRect := rl.Rectangle{X: rect.X, Y: rect.Y + rect.Height - 28, Width: rect.Width - 54, Height: 28}
	sendRect := rl.Rectangle{X: inRect.X + inRect.Width + 4, Y: inRect.Y, Width: 50, Height: 28}

	mouse := rl.GetMousePosition()
	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) && !a.settingsOpen {
		a.chatFocused = rl.CheckCollisionPointRec(mouse, inRect)
	}
	bg := rl.Color{R: 32, G: 36, B: 46, A: 255}
	border := rl.Color{R: 70, G: 80, B: 98, A: 255}
	if a.chatFocused && !a.settingsOpen {
		bg = rl.Color{R: 42, G: 48, B: 62, A: 255}
		border = rl.Color{R: 90, G: 150, B: 230, A: 255}
		for {
			ch := rl.GetCharPressed()
			if ch == 0 {
				break
			}
			if len(a.chatInput) < 120 {
				a.chatInput += string(rune(ch))
			}
		}
		if rl.IsKeyPressed(rl.KeyBackspace) && len(a.chatInput) > 0 {
			runes := []rune(a.chatInput)
			a.chatInput = string(runes[:len(runes)-1])
		}
		if rl.IsKeyPressed(rl.KeyEnter) && strings.TrimSpace(a.chatInput) != "" {
			_ = a.netClient.SendChat(a.chatInput, false)
			a.chatInput = ""
		}
	}
	rl.DrawRectangleRec(inRect, bg)
	rl.DrawRectangleLinesEx(inRect, 1, border)

	disp := a.chatInput
	col := rl.RayWhite
	if disp == "" {
		disp = "Type message..."
		col = rl.Color{R: 105, G: 112, B: 125, A: 200}
	} else if len(disp) > 26 {
		disp = disp[len(disp)-26:]
	}
	drawText(disp, int32(inRect.X)+6, int32(inRect.Y)+7, 13, col)

	if drawButton(sendRect, "Send", btnBg, btnHv, rl.RayWhite, 13) && !a.settingsOpen {
		if strings.TrimSpace(a.chatInput) != "" {
			_ = a.netClient.SendChat(a.chatInput, false)
			a.chatInput = ""
		}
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
	tw := measureText(title, 22)
	drawText(title, int32(mx+mw/2)-tw/2, int32(my)+16, 22, rl.RayWhite)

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

	mw, mh := float32(500), float32(230)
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

	hw := measureText(headline, 28)
	drawText(headline, int32(mx+mw/2)-hw/2, int32(my)+34, 28, rl.RayWhite)

	sub := fmt.Sprintf("Scores: R:%d  B:%d  Y:%d  G:%d", g.Scores[0], g.Scores[1], g.Scores[2], g.Scores[3])
	if a.gauntlet.active {
		sub = a.gauntletSummaryLine()
	}
	sw := measureText(sub, 18)
	drawText(sub, int32(mx+mw/2)-sw/2, int32(my)+88, 18, rl.Color{R: 195, G: 205, B: 220, A: 255})

	if a.netClient == nil {
		againLabel := "Play Again"
		if a.gauntlet.active {
			if a.gauntlet.gameIndex+1 < a.gauntlet.totalGames {
				againLabel = fmt.Sprintf("Next (%d/%d)", a.gauntlet.gameIndex+2, a.gauntlet.totalGames)
			} else {
				againLabel = "New Gauntlet"
			}
		}
		if drawButton(rl.Rectangle{X: mx + 26, Y: my + 145, Width: 142, Height: 48}, againLabel, rl.Color{R: 46, G: 155, B: 92, A: 255}, rl.Color{R: 62, G: 180, B: 110, A: 255}, rl.RayWhite, 18) && !a.settingsOpen {
			if a.gauntlet.active {
				if a.gauntlet.gameIndex+1 < a.gauntlet.totalGames {
					a.launchGauntletGame(a.gauntlet.gameIndex + 1)
				} else {
					a.startGauntletFromLobby()
				}
			} else {
				a.startMatchFromLobby()
			}
		}
	} else if a.netLocalSeat < game.PlayerCount {
		votedCount := 0
		for p := game.Player(0); p < game.PlayerCount; p++ {
			if a.netRematchVotes[p] {
				votedCount++
			}
		}
		needed := a.netRematchNeeded
		if needed <= 0 {
			needed = 1
		}
		alreadyVoted := a.netRematchVotes[a.netLocalSeat]
		rLabel := fmt.Sprintf("Rematch (%d/%d)", votedCount, needed)
		rBg := rl.Color{R: 46, G: 155, B: 92, A: 255}
		rHv := rl.Color{R: 62, G: 180, B: 110, A: 255}
		if alreadyVoted {
			rLabel = fmt.Sprintf("Voted (%d/%d)", votedCount, needed)
			rBg = rl.Color{R: 58, G: 110, B: 82, A: 255}
			rHv = rBg
		}
		if drawButton(rl.Rectangle{X: mx + 26, Y: my + 145, Width: 142, Height: 48}, rLabel, rBg, rHv, rl.RayWhite, 16) && !a.settingsOpen && !alreadyVoted {
			_ = a.netClient.SendRematchVote()
		}
	}
	if drawButton(rl.Rectangle{X: mx + 179, Y: my + 145, Width: 142, Height: 48}, "Review Game", rl.Color{R: 50, G: 95, B: 165, A: 255}, rl.Color{R: 68, G: 122, B: 202, A: 255}, rl.RayWhite, 18) && !a.settingsOpen {
		a.closeNetplay()
		a.gauntlet.active = false
		a.openSessionInAnalysis()
	}
	if drawButton(rl.Rectangle{X: mx + 332, Y: my + 145, Width: 142, Height: 48}, "Lobby", rl.Color{R: 65, G: 72, B: 88, A: 255}, rl.Color{R: 88, G: 96, B: 116, A: 255}, rl.RayWhite, 19) && !a.settingsOpen {
		a.closeNetplay()
		a.gauntlet.active = false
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
	rec := storage.RecordFromSession(a.session, a.replaySeats())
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

func (a *App) replaySeats() [game.PlayerCount]string {
	var seats [game.PlayerCount]string
	for p, seat := range a.lobby.Seats {
		seats[p] = "human"
		if seat.Kind == bot.SeatBot {
			id := seat.BotID
			if id == "" {
				id = "random"
			}
			seats[p] = "bot:" + id
		}
	}
	return seats
}

type playerMaterialSummary struct {
	Missing []game.PieceType
	Value   int
	Diff    int
}

func computeMaterialSummary(g *game.Game) [game.PlayerCount]playerMaterialSummary {
	var out [game.PlayerCount]playerMaterialSummary
	if g == nil {
		return out
	}
	var counts [game.PlayerCount][7]int
	for r := 0; r < game.BoardSize; r++ {
		for c := 0; c < game.BoardSize; c++ {
			pc := g.Board[r][c]
			if !pc.IsEmpty() {
				counts[pc.Owner][pc.Type]++
				if pc.Type != game.King && !g.IsGray(pc.Owner) {
					out[pc.Owner].Value += pc.PointValue()
				}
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
	for p := game.Player(0); p < game.PlayerCount; p++ {
		for _, pt := range order {
			diff := startCounts[pt] - counts[p][pt]
			for i := 0; i < diff; i++ {
				out[p].Missing = append(out[p].Missing, pt)
			}
		}
	}
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if g.Eliminated[p] {
			continue
		}
		oppSum, oppCount := 0, 0
		for q := game.Player(0); q < game.PlayerCount; q++ {
			if q == p || g.IsGray(q) || g.AreAllies(p, q) {
				continue
			}
			oppSum += out[q].Value
			oppCount++
		}
		if oppCount > 0 {
			out[p].Diff = out[p].Value - (oppSum / oppCount)
		}
	}
	return out
}

func (a *App) drawLostPiecesTray(p game.Player, missing []game.PieceType, x, y, maxW, iconSize float32) {
	step := iconSize - 2
	if step < 10 {
		step = 10
	}
	maxIcons := int(maxW / step)
	if maxIcons < 1 {
		return
	}
	limit := len(missing)
	overflow := 0
	if limit > maxIcons {
		limit = maxIcons - 1
		if limit < 1 {
			limit = 1
		}
		overflow = len(missing) - limit
	}
	for i := 0; i < limit; i++ {
		dst := rl.Rectangle{
			X:      x + float32(i)*step,
			Y:      y,
			Width:  iconSize,
			Height: iconSize,
		}
		a.sprites.Draw(game.Piece{Type: missing[i], Owner: p}, dst, false)
	}
	if overflow > 0 {
		drawText(fmt.Sprintf("+%d", overflow), int32(x+float32(limit)*step)+2, int32(y)+1, 11, rl.Color{R: 165, G: 175, B: 192, A: 255})
	}
}

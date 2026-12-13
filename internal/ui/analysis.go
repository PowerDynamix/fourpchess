package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

// analysisState holds the loaded game and viewer position.
type analysisState struct {
	rec            storage.GameRecord
	snapshots      []*game.Game // snapshots[i] = board state after move i (snapshots[0] = initial)
	curPly         int
	filename       string
	statusMsg      string
	pathInput      string
	pathCursor     int
	moveListOffset int // first visible move index in the move list panel
	loaded         bool
}

// buildSnapshots replays every MoveRecord from a GameRecord and returns
// a snapshot of the game state after each ply (index 0 = initial board).
func buildSnapshots(rec storage.GameRecord) ([]*game.Game, error) {
	g := game.NewGame(rec.Mode)
	g.DisableAutoDraw = true
	g.AllowResignedSelfCapture = rec.AllowResignedSelfCapture

	snaps := make([]*game.Game, 0, len(rec.Moves)+1)
	snaps = append(snaps, g.Clone())

	advancePastElim := func(from game.Player) {
		if g.GameOver {
			return
		}
		for g.Eliminated[g.Turn] {
			next := (g.Turn + 1) % game.PlayerCount
			if next == from {
				break
			}
			g.Turn = next
		}
	}

	for _, mr := range rec.Moves {
		if g.GameOver {
			snaps = append(snaps, g.Clone())
			continue
		}

		if mr.IsResign {
			g.Resign(mr.Player)
			if g.Turn == mr.Player {
				advancePastElim(mr.Player)
			}
		} else {
			if err := g.MakeMove(mr.Move); err != nil {
				// Non-fatal: append current state and stop replaying further
				snaps = append(snaps, g.Clone())
				return snaps, fmt.Errorf("ply %d: %w", len(snaps), err)
			}
			if mr.IsCheckmate && !g.GameOver {
				for opp := game.Player(0); opp < game.PlayerCount; opp++ {
					if opp != mr.Player && !g.Eliminated[opp] &&
						g.InCheck(opp) && len(g.LegalMovesFor(opp)) == 0 {
						g.Eliminated[opp] = true
						g.Resigned[opp] = true
						advancePastElim(opp)
					}
				}
			}
			if mr.ResignAfter && !g.GameOver {
				g.Resign(mr.Player)
				if g.Turn == mr.Player {
					advancePastElim(mr.Player)
				}
			}
		}
		snaps = append(snaps, g.Clone())
	}
	return snaps, nil
}

// loadAnalysisFile detects the file type, loads it, and builds board snapshots.
func (a *App) loadAnalysisFile(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	ext := strings.ToLower(filepath.Ext(path))
	var rec storage.GameRecord
	var err error
	switch ext {
	case ".pgn4":
		rec, err = storage.LoadPGN4File(path)
	case ".json":
		rec, err = storage.LoadGameRecordFile(path)
	default:
		a.analysis.statusMsg = "Unsupported file type (use .json or .pgn4)"
		return
	}
	if err != nil {
		a.analysis.statusMsg = "Load error: " + err.Error()
		return
	}

	snaps, err := buildSnapshots(rec)
	if err != nil {
		// Partial load: show what we have with a warning
		a.analysis.statusMsg = "Partial replay: " + err.Error()
	} else {
		a.analysis.statusMsg = fmt.Sprintf("Loaded %d plies — use ← → to navigate", len(rec.Moves))
	}

	a.analysis.rec = rec
	a.analysis.snapshots = snaps
	a.analysis.curPly = 0
	a.analysis.moveListOffset = 0
	a.analysis.filename = filepath.Base(path)
	a.analysis.loaded = true
}

// startAnalysis transitions to the analysis screen.
func (a *App) startAnalysis() {
	a.analysis = analysisState{}
	a.screen = screenAnalysis
}

// updateAndDrawAnalysis handles input and renders the analysis screen each frame.
func (a *App) updateAndDrawAnalysis() {
	// --- Input ---

	// Drag-and-drop file loading
	if rl.IsFileDropped() {
		files := rl.LoadDroppedFiles()
		if len(files) > 0 {
			a.loadAnalysisFile(files[0])
			a.analysis.pathInput = files[0]
			a.analysis.pathCursor = len(files[0])
		}
		rl.UnloadDroppedFiles()
	}

	// Keyboard navigation
	if a.analysis.loaded {
		total := len(a.analysis.snapshots) - 1 // = len(rec.Moves)
		if rl.IsKeyPressed(rl.KeyLeft) || rl.IsKeyPressed(rl.KeyComma) {
			if a.analysis.curPly > 0 {
				a.analysis.curPly--
			}
		}
		if rl.IsKeyPressed(rl.KeyRight) || rl.IsKeyPressed(rl.KeyPeriod) {
			if a.analysis.curPly < total {
				a.analysis.curPly++
			}
		}
		if rl.IsKeyPressed(rl.KeyHome) {
			a.analysis.curPly = 0
		}
		if rl.IsKeyPressed(rl.KeyEnd) {
			a.analysis.curPly = total
		}
		// Scroll move list to keep curPly in view
		a.clampMoveListScroll()
	}

	// --- Draw ---
	rl.BeginDrawing()
	rl.ClearBackground(rl.Color{R: 24, G: 26, B: 32, A: 255})

	a.drawAnalysisBoard()
	a.drawAnalysisHUD()
	a.drawViewButton(a.boardLayout())

	rl.EndDrawing()
}

// drawAnalysisBoard renders the chess board for the current analysis ply.
func (a *App) drawAnalysisBoard() {
	th := boardThemes[a.lobby.ThemeIdx]
	bl := a.boardLayout()

	var g *game.Game
	if a.analysis.loaded && len(a.analysis.snapshots) > 0 {
		idx := a.analysis.curPly
		if idx >= len(a.analysis.snapshots) {
			idx = len(a.analysis.snapshots) - 1
		}
		g = a.analysis.snapshots[idx]
	}

	// Last-move highlight squares
	var hasLast bool
	var lastMove game.Move
	if a.analysis.loaded && a.analysis.curPly > 0 {
		mr := a.analysis.rec.Moves[a.analysis.curPly-1]
		if !mr.IsResign {
			hasLast = true
			lastMove = mr.Move
		}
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

			if g != nil {
				pc := g.Board[r][c]
				if pc.Type == game.King && !g.Eliminated[pc.Owner] && g.InCheck(pc.Owner) {
					rl.DrawRectangleRec(rect, th.CheckGlow)
				}
			}

			rl.DrawRectangleLinesEx(rect, 1, th.BorderLine)
		}
	}

	// Draw pieces
	if g != nil {
		pad := bl.cell * 0.08
		for r := 0; r < game.BoardSize; r++ {
			for c := 0; c < game.BoardSize; c++ {
				if !game.IsValidSquare(r, c) {
					continue
				}
				pc := g.Board[r][c]
				if pc.IsEmpty() {
					continue
				}
				sq := game.Coord{Row: int8(r), Col: int8(c)}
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
	}

	// "Drop a file here" overlay when no game is loaded
	if !a.analysis.loaded {
		bl2 := a.boardLayout()
		boardW := bl2.cell * game.BoardSize
		boardH := bl2.cell * game.BoardSize
		cx := int32(bl2.startX + boardW/2)
		cy := int32(bl2.startY + boardH/2)

		msg1 := "Drop a .json or .pgn4 file onto"
		msg2 := "this window to load a game,"
		msg3 := "or type a path in the panel."
		w1 := rl.MeasureText(msg1, 20)
		w2 := rl.MeasureText(msg2, 20)
		w3 := rl.MeasureText(msg3, 20)
		rl.DrawText(msg1, cx-w1/2, cy-36, 20, rl.Color{R: 140, G: 148, B: 164, A: 200})
		rl.DrawText(msg2, cx-w2/2, cy-10, 20, rl.Color{R: 140, G: 148, B: 164, A: 200})
		rl.DrawText(msg3, cx-w3/2, cy+16, 20, rl.Color{R: 140, G: 148, B: 164, A: 200})
	}
}

// drawAnalysisHUD renders the right-side panel with file input, player cards,
// move list, and navigation controls.
func (a *App) drawAnalysisHUD() {
	const hudWidth float32 = 340
	hudX := float32(a.width) - hudWidth
	hudW := float32(316)
	panelBg := rl.Color{R: 34, G: 38, B: 46, A: 255}
	btnBg := rl.Color{R: 54, G: 60, B: 74, A: 255}
	btnHv := rl.Color{R: 74, G: 84, B: 102, A: 255}
	textDim := rl.Color{R: 170, G: 178, B: 192, A: 255}

	// Panel background
	rl.DrawRectangleRounded(
		rl.Rectangle{X: hudX, Y: 24, Width: hudW, Height: float32(a.height) - 48},
		0.03, 6, panelBg,
	)

	y := int32(44)

	// Title
	title := "ANALYSIS"
	if a.analysis.loaded && a.analysis.filename != "" {
		title = "ANALYSIS — " + a.analysis.filename
		if len(title) > 32 {
			title = "ANALYSIS — " + a.analysis.filename[:28] + "…"
		}
	}
	rl.DrawText(title, int32(hudX)+14, y, 18, rl.RayWhite)
	y += 34

	// ── File path input ──────────────────────────────────────────────────
	inputRect := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 32 - 68, Height: 32}
	loadRect := rl.Rectangle{X: inputRect.X + inputRect.Width + 6, Y: float32(y), Width: 62, Height: 32}

	// Text box background — highlight when mouse is over it
	inputBg := rl.Color{R: 44, G: 49, B: 60, A: 255}
	mouse := rl.GetMousePosition()
	if rl.CheckCollisionPointRec(mouse, inputRect) {
		inputBg = rl.Color{R: 54, G: 60, B: 74, A: 255}
		// Character input
		for {
			ch := rl.GetCharPressed()
			if ch == 0 {
				break
			}
			ins := string(rune(ch))
			before := a.analysis.pathInput[:a.analysis.pathCursor]
			after := a.analysis.pathInput[a.analysis.pathCursor:]
			a.analysis.pathInput = before + ins + after
			a.analysis.pathCursor++
		}
		// Backspace
		if rl.IsKeyPressed(rl.KeyBackspace) && a.analysis.pathCursor > 0 {
			before := []rune(a.analysis.pathInput)
			newStr := string(before[:a.analysis.pathCursor-1]) + string(before[a.analysis.pathCursor:])
			a.analysis.pathInput = newStr
			a.analysis.pathCursor--
		}
	}
	rl.DrawRectangleRec(inputRect, inputBg)
	rl.DrawRectangleLinesEx(inputRect, 1, rl.Color{R: 80, G: 90, B: 110, A: 255})

	// Truncate display text from left so it shows the end of the path
	displayPath := a.analysis.pathInput
	maxChars := int(inputRect.Width/8) - 1
	if maxChars < 1 {
		maxChars = 1
	}
	runes := []rune(displayPath)
	if len(runes) > maxChars {
		displayPath = "…" + string(runes[len(runes)-maxChars:])
	}
	pathColor := rl.RayWhite
	if a.analysis.pathInput == "" {
		displayPath = "path/to/file.pgn4"
		pathColor = rl.Color{R: 100, G: 108, B: 120, A: 200}
	}
	rl.DrawText(displayPath, int32(inputRect.X)+6, int32(inputRect.Y)+8, 15, pathColor)

	// Blinking cursor inside input when mouse is over
	if rl.CheckCollisionPointRec(mouse, inputRect) {
		if (int32(rl.GetTime()*2) % 2) == 0 {
			cursorX := int32(inputRect.X) + 6 + rl.MeasureText(displayPath, 15)
			rl.DrawRectangle(cursorX, int32(inputRect.Y)+6, 2, 20, rl.RayWhite)
		}
	}

	// Load button
	if drawButton(loadRect, "Load", rl.Color{R: 50, G: 100, B: 160, A: 255}, rl.Color{R: 70, G: 125, B: 190, A: 255}, rl.RayWhite, 16) {
		a.loadAnalysisFile(a.analysis.pathInput)
	}
	y += 42

	// Drop hint
	rl.DrawText("or drag & drop a .json / .pgn4 file", int32(hudX)+14, y, 13, textDim)
	y += 24

	// Status message
	if a.analysis.statusMsg != "" {
		msgColor := rl.Color{R: 120, G: 220, B: 150, A: 255}
		if strings.HasPrefix(a.analysis.statusMsg, "Load error") ||
			strings.HasPrefix(a.analysis.statusMsg, "Unsupported") {
			msgColor = rl.Color{R: 230, G: 100, B: 100, A: 255}
		} else if strings.HasPrefix(a.analysis.statusMsg, "Partial") {
			msgColor = rl.Color{R: 230, G: 180, B: 60, A: 255}
		}
		rl.DrawText(a.analysis.statusMsg, int32(hudX)+14, y, 13, msgColor)
	}
	y += 20

	// ── Player cards (compact) ───────────────────────────────────────────
	if a.analysis.loaded && len(a.analysis.snapshots) > 0 {
		idx := a.analysis.curPly
		if idx >= len(a.analysis.snapshots) {
			idx = len(a.analysis.snapshots) - 1
		}
		g := a.analysis.snapshots[idx]

		for p := game.Player(0); p < game.PlayerCount; p++ {
			cardH := float32(58)
			cardRect := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 28, Height: cardH}

			cardBg := rl.Color{R: 44, G: 49, B: 60, A: 255}
			if !g.GameOver && g.Turn == p {
				cardBg = rl.Color{R: 56, G: 66, B: 84, A: 255}
			}
			if g.Eliminated[p] {
				cardBg = rl.Color{R: 36, G: 36, B: 40, A: 220}
			} else if g.Resigned[p] {
				cardBg = rl.Color{R: 40, G: 40, B: 46, A: 230}
			}
			rl.DrawRectangleRounded(cardRect, 0.12, 6, cardBg)
			if !g.GameOver && g.Turn == p {
				rl.DrawRectangleRoundedLinesEx(cardRect, 0.12, 6, 2, playerColor(p))
			}

			rl.DrawCircle(int32(cardRect.X)+14, int32(cardRect.Y)+16, 6, playerColor(p))
			name := a.analysis.rec.Seats[p]
			if name == "" {
				name = p.String()
			}
			status := ""
			if g.Eliminated[p] {
				status = " [OUT]"
			} else if g.Resigned[p] {
				status = " [RESIGNED]"
			} else if g.InCheck(p) {
				status = " [CHECK]"
			}
			rl.DrawText(name+status, int32(cardRect.X)+26, int32(cardRect.Y)+8, 15, rl.RayWhite)

			// Score
			scoreStr := fmt.Sprintf("Points: %d", g.Scores[p])
			if a.analysis.rec.Mode == game.ModeTeams {
				if p == game.Blue || p == game.Green {
					scoreStr = "Team B"
				} else {
					scoreStr = "Team A"
				}
			}
			rl.DrawText(scoreStr, int32(cardRect.X)+26, int32(cardRect.Y)+30, 14, textDim)

			y += int32(cardH) + 4
		}

		y += 8

		// ── Move list ────────────────────────────────────────────────────
		moveListH := float32(a.height) - float32(y) - 48 - 100 // leave room for nav + back btn
		if moveListH < 60 {
			moveListH = 60
		}
		moveListRect := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 28, Height: moveListH}
		rl.DrawRectangleRec(moveListRect, rl.Color{R: 28, G: 32, B: 40, A: 255})
		rl.DrawRectangleLinesEx(moveListRect, 1, rl.Color{R: 50, G: 56, B: 68, A: 255})

		rowH := int32(20)
		visibleRows := int(moveListH) / int(rowH)
		moves := a.analysis.rec.Moves
		total := len(moves)

		// Scroll move list via mouse wheel when hovered
		if rl.CheckCollisionPointRec(mouse, moveListRect) {
			wheel := rl.GetMouseWheelMove()
			a.analysis.moveListOffset -= int(wheel * 3)
			a.clampMoveListScroll()
		}

		// Draw visible rows
		rl.BeginScissorMode(
			int32(moveListRect.X), int32(moveListRect.Y),
			int32(moveListRect.Width), int32(moveListRect.Height),
		)
		for i := 0; i < visibleRows; i++ {
			mi := i + a.analysis.moveListOffset
			if mi >= total {
				break
			}
			mr := moves[mi]
			notation := mr.Notation
			if notation == "" {
				if mr.IsResign {
					notation = mr.Player.String() + " resigned"
				} else {
					notation = fmt.Sprintf("Ply %d", mi+1)
				}
			}
			rowLabel := fmt.Sprintf("%d. %s", mi+1, notation)
			rowY := int32(moveListRect.Y) + int32(i)*rowH + 2

			// Highlight currently shown ply
			if mi == a.analysis.curPly-1 {
				rl.DrawRectangle(int32(moveListRect.X), rowY-1, int32(moveListRect.Width), rowH, rl.Color{R: 60, G: 80, B: 110, A: 255})
			}
			rowColor := textDim
			if mi == a.analysis.curPly-1 {
				rowColor = rl.RayWhite
			}
			// Clickable row: click to jump to that ply
			rowRect := rl.Rectangle{X: moveListRect.X, Y: float32(rowY) - 1, Width: moveListRect.Width, Height: float32(rowH)}
			if rl.CheckCollisionPointRec(mouse, rowRect) && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
				a.analysis.curPly = mi + 1
				a.clampMoveListScroll()
			}
			rl.DrawText(rowLabel, int32(moveListRect.X)+6, rowY, 14, rowColor)
		}
		rl.EndScissorMode()

		y = int32(moveListRect.Y+moveListRect.Height) + 8

		// ── Navigation row ───────────────────────────────────────────────
		navW := (hudW - 28) / 4
		navY := float32(y)

		navButtons := []struct {
			label  string
			action func()
		}{
			{"|<", func() { a.analysis.curPly = 0; a.clampMoveListScroll() }},
			{"<", func() {
				if a.analysis.curPly > 0 {
					a.analysis.curPly--
					a.clampMoveListScroll()
				}
			}},
			{">", func() {
				if a.analysis.curPly < total {
					a.analysis.curPly++
					a.clampMoveListScroll()
				}
			}},
			{">|", func() { a.analysis.curPly = total; a.clampMoveListScroll() }},
		}

		for i, nb := range navButtons {
			bx := hudX + 14 + float32(i)*navW
			br := rl.Rectangle{X: bx, Y: navY, Width: navW - 4, Height: 34}
			if drawButton(br, nb.label, btnBg, btnHv, rl.RayWhite, 18) {
				nb.action()
			}
		}

		// Ply counter
		plyLabel := fmt.Sprintf("Ply %d / %d", a.analysis.curPly, total)
		pw := rl.MeasureText(plyLabel, 14)
		rl.DrawText(plyLabel, int32(hudX+14+hudW/2)-pw/2, int32(navY)+38, 14, textDim)
		y = int32(navY) + 56
	}

	y = int32(float32(a.height) - 48 - 44)

	// Theme toggle
	themeRect := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 28, Height: 34}
	if drawButton(themeRect, "Theme: "+boardThemes[a.lobby.ThemeIdx].Name, btnBg, btnHv, rl.RayWhite, 16) {
		a.lobby.ThemeIdx = (a.lobby.ThemeIdx + 1) % len(boardThemes)
	}
	y += 42

	// Back to Lobby button (always at bottom)
	backRect := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 28, Height: 34}
	if drawButton(backRect, "← Back to Lobby", rl.Color{R: 120, G: 58, B: 62, A: 255}, rl.Color{R: 150, G: 72, B: 76, A: 255}, rl.RayWhite, 16) {
		a.screen = screenLobby
	}
}

// clampMoveListScroll keeps moveListOffset in a valid range so the current
// ply is always visible.
func (a *App) clampMoveListScroll() {
	total := len(a.analysis.rec.Moves)
	if total == 0 {
		a.analysis.moveListOffset = 0
		return
	}

	// Approximate visible rows (same calculation as drawAnalysisHUD)
	// We use a rough constant here; the exact value depends on window height.
	const approxRowH = 20
	// Recalculate same y offset logic from drawAnalysisHUD
	// y starts at ~44+34+42+24+20 = 164 for panel top, then 4 player cards at 62px each = 248 more → ~412
	// moveListH = height - 412 - 48 - 100
	moveListH := int(a.height) - 412 - 48 - 100
	if moveListH < 60 {
		moveListH = 60
	}
	visibleRows := moveListH / approxRowH

	// Keep curPly-1 (the highlighted row) in view
	target := a.analysis.curPly - 1
	if target < 0 {
		target = 0
	}
	if a.analysis.moveListOffset > target {
		a.analysis.moveListOffset = target
	}
	if a.analysis.moveListOffset < target-visibleRows+1 {
		a.analysis.moveListOffset = target - visibleRows + 1
	}
	// Clamp to [0, total-1]
	if a.analysis.moveListOffset < 0 {
		a.analysis.moveListOffset = 0
	}
	maxOffset := total - visibleRows
	if maxOffset < 0 {
		maxOffset = 0
	}
	if a.analysis.moveListOffset > maxOffset {
		a.analysis.moveListOffset = maxOffset
	}
}

package ui

import (
	"fmt"
	"sync"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
)

const (
	puzzleRushDuration   float32 = 180.0
	puzzleRushMaxStrikes         = 3
)

type puzzlesState struct {
	puzzles      []bot.Puzzle
	index        int
	step         int
	board        *game.Game
	solved       []bool
	solvedCount  int
	streak       int
	statusText   string
	statusGood   bool
	showHint     bool
	showSolution bool

	hasSelection bool
	selectedSq   game.Coord
	legalFromSel []game.Move
	dragging     bool
	promoPending bool
	promoFrom    game.Coord
	promoTo      game.Coord
	hasLast      bool
	lastMove     game.Move

	mineMu    sync.Mutex
	mining    bool
	mineFiles int
	mineFound int
	mined     []bot.Puzzle
	mineReady bool

	rushActive   bool
	rushOver     bool
	rushTimeLeft float32
	rushScore    int
	rushStrikes  int
}

func (a *App) startPuzzles() {
	builtins := bot.BuiltinPuzzles()
	customs, _ := bot.LoadCustomPuzzles(bot.DefaultCustomPuzzlesPath)
	all := make([]bot.Puzzle, 0, len(customs)+len(builtins))
	all = append(all, customs...)
	all = append(all, builtins...)
	a.puzzles = puzzlesState{
		puzzles: all,
		solved:  make([]bool, len(all)),
		streak:  a.stats.CurrentPuzzleStreak,
	}
	a.loadPuzzleAt(0)
	a.screen = screenPuzzles
	a.startPuzzleMining()
}

func (a *App) loadPuzzleAt(idx int) {
	if len(a.puzzles.puzzles) == 0 {
		return
	}
	if idx < 0 {
		idx = 0
	} else if idx >= len(a.puzzles.puzzles) {
		idx = len(a.puzzles.puzzles) - 1
	}
	a.puzzles.index = idx
	a.puzzles.step = 0
	pz := a.puzzles.puzzles[idx]
	a.puzzles.board = pz.Position.Clone()
	a.puzzles.hasSelection = false
	a.puzzles.legalFromSel = nil
	a.puzzles.dragging = false
	a.puzzles.promoPending = false
	a.puzzles.hasLast = false
	a.puzzles.showHint = false
	a.puzzles.showSolution = false
	if pz.TotalSteps() > 1 {
		a.puzzles.statusText = fmt.Sprintf("Find the %d-ply winning line for %s!", pz.TotalSteps(), pz.SideToMove)
	} else {
		a.puzzles.statusText = fmt.Sprintf("Find the best move for %s!", pz.SideToMove)
	}
	a.puzzles.statusGood = false
	a.boardView = pz.SideToMove
}

func (a *App) startPuzzleMining() {
	a.puzzles.mineMu.Lock()
	if a.puzzles.mining {
		a.puzzles.mineMu.Unlock()
		return
	}
	a.puzzles.mining = true
	a.puzzles.mineFiles = 0
	a.puzzles.mineFound = 0
	a.puzzles.mineReady = false
	a.puzzles.mineMu.Unlock()

	go func() {
		model := bot.LoadReviewModel()
		mined, _ := bot.LoadPuzzlesFromDir("replays", model, 24, func(filesDone, found int) {
			a.puzzles.mineMu.Lock()
			a.puzzles.mineFiles = filesDone
			a.puzzles.mineFound = found
			a.puzzles.mineMu.Unlock()
		})
		a.puzzles.mineMu.Lock()
		a.puzzles.mined = mined
		a.puzzles.mining = false
		a.puzzles.mineReady = true
		a.puzzles.mineMu.Unlock()
	}()
}

func (a *App) mergeMinedPuzzlesIfReady() {
	a.puzzles.mineMu.Lock()
	ready := a.puzzles.mineReady
	var mined []bot.Puzzle
	if ready {
		mined = a.puzzles.mined
		a.puzzles.mined = nil
		a.puzzles.mineReady = false
	}
	a.puzzles.mineMu.Unlock()

	if !ready || len(mined) == 0 {
		return
	}
	existing := make(map[string]bool, len(a.puzzles.puzzles))
	for _, pz := range a.puzzles.puzzles {
		existing[pz.ID] = true
	}
	for _, pz := range mined {
		if existing[pz.ID] {
			continue
		}
		existing[pz.ID] = true
		a.puzzles.puzzles = append(a.puzzles.puzzles, pz)
		a.puzzles.solved = append(a.puzzles.solved, false)
	}
}

func (a *App) startPuzzleRush() {
	if len(a.puzzles.puzzles) == 0 {
		return
	}
	a.puzzles.rushActive = true
	a.puzzles.rushOver = false
	a.puzzles.rushTimeLeft = puzzleRushDuration
	a.puzzles.rushScore = 0
	a.puzzles.rushStrikes = 0
	a.puzzles.solved = make([]bool, len(a.puzzles.puzzles))
	a.loadPuzzleAt(0)
	a.puzzles.statusText = "Puzzle Rush! Solve as many as you can in 3:00!"
	a.puzzles.statusGood = true
	a.sounds.Play(sndGameStart)
}

func (a *App) stopPuzzleRush() {
	a.puzzles.rushActive = false
	a.puzzles.rushOver = false
	a.loadPuzzleAt(a.puzzles.index)
}

func (a *App) tickPuzzleRush(dt float32) {
	if !a.puzzles.rushActive || a.puzzles.rushOver {
		return
	}
	a.puzzles.rushTimeLeft -= dt
	if a.puzzles.rushTimeLeft <= 0 {
		a.puzzles.rushTimeLeft = 0
		a.puzzles.rushOver = true
		a.puzzles.promoPending = false
		a.puzzles.hasSelection = false
		a.puzzles.dragging = false
		a.stats.RecordPuzzleRush(a.puzzles.rushScore)
		a.saveStats()
		a.puzzles.statusGood = false
		a.puzzles.statusText = fmt.Sprintf("Time's up! Final Rush Score: %d (Best: %d)", a.puzzles.rushScore, a.stats.BestPuzzleRush)
		a.sounds.Play(sndGameEnd)
	}
}

func (a *App) updateAndDrawPuzzles() {
	a.mergeMinedPuzzlesIfReady()

	if !a.settingsOpen {
		a.tickPuzzleRush(rl.GetFrameTime())
		if a.puzzles.promoPending {
			// handled in modal
		} else if !a.puzzles.rushOver {
			if !a.puzzles.rushActive {
				if rl.IsKeyPressed(rl.KeyLeft) && a.puzzles.index > 0 {
					a.loadPuzzleAt(a.puzzles.index - 1)
				}
				if rl.IsKeyPressed(rl.KeyRight) && a.puzzles.index < len(a.puzzles.puzzles)-1 {
					a.loadPuzzleAt(a.puzzles.index + 1)
				}
			}
			a.handlePuzzleBoardInput()
		}
	}

	rl.BeginDrawing()
	rl.ClearBackground(rl.Color{R: 24, G: 26, B: 32, A: 255})

	a.drawPuzzleBoard()
	a.drawPuzzleHUD()
	a.drawViewButton(a.boardLayout())
	if a.puzzles.promoPending {
		a.drawPuzzlePromotionModal()
	}
	if a.settingsOpen {
		a.drawSettingsModal()
	}

	rl.EndDrawing()
}

func (a *App) handlePuzzleBoardInput() {
	if len(a.puzzles.puzzles) == 0 || a.puzzles.board == nil {
		return
	}
	if a.puzzles.solved[a.puzzles.index] || (a.puzzles.rushActive && a.puzzles.rushOver) {
		return
	}
	pz := a.puzzles.puzzles[a.puzzles.index]
	g := a.puzzles.board
	bl := a.boardLayout()
	mouse := rl.GetMousePosition()

	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) &&
		!rl.CheckCollisionPointRec(mouse, bl.viewButton()) {
		if sq, ok := bl.squareAt(mouse); ok {
			pc := g.Board[sq.Row][sq.Col]
			if a.puzzles.hasSelection {
				if matches, ok := a.puzzleMatchingMoves(a.puzzles.selectedSq, sq); ok {
					a.attemptPuzzleMove(matches)
					return
				}
			}
			if !pc.IsEmpty() && pc.Owner == pz.SideToMove {
				a.puzzles.hasSelection = true
				a.puzzles.selectedSq = sq
				var fromSq []game.Move
				for _, mv := range g.LegalMovesFor(pz.SideToMove) {
					if mv.From == sq {
						fromSq = append(fromSq, mv)
					}
				}
				a.puzzles.legalFromSel = fromSq
				a.puzzles.dragging = true
			} else {
				a.puzzles.hasSelection = false
				a.puzzles.legalFromSel = nil
				a.puzzles.dragging = false
			}
		}
	}

	if a.puzzles.dragging && rl.IsMouseButtonReleased(rl.MouseButtonLeft) {
		a.puzzles.dragging = false
		if sq, ok := bl.squareAt(mouse); ok && sq != a.puzzles.selectedSq {
			if matches, ok := a.puzzleMatchingMoves(a.puzzles.selectedSq, sq); ok {
				a.attemptPuzzleMove(matches)
			}
		}
	}
}

func (a *App) puzzleMatchingMoves(from, to game.Coord) ([]game.Move, bool) {
	var out []game.Move
	for _, mv := range a.puzzles.legalFromSel {
		if mv.From == from && mv.To == to {
			out = append(out, mv)
		}
	}
	return out, len(out) > 0
}

func (a *App) attemptPuzzleMove(matches []game.Move) {
	if len(matches) > 1 {
		a.puzzles.promoPending = true
		a.puzzles.promoFrom = matches[0].From
		a.puzzles.promoTo = matches[0].To
		a.puzzles.dragging = false
		return
	}
	a.submitPuzzleMove(matches[0])
}

func (a *App) submitPuzzleMove(mv game.Move) {
	pz := a.puzzles.puzzles[a.puzzles.index]
	a.puzzles.hasSelection = false
	a.puzzles.legalFromSel = nil
	a.puzzles.dragging = false

	if pz.IsStepSolution(a.puzzles.step, mv) {
		isCapture := !a.puzzles.board.Board[mv.To.Row][mv.To.Col].IsEmpty()
		_ = a.puzzles.board.MakeMove(mv)
		a.puzzles.hasLast = true
		a.puzzles.lastMove = mv
		a.puzzles.step++

		// If this is a multi-move puzzle and more plies remain, auto-play the opponent's forced reply.
		if a.puzzles.step < pz.TotalSteps() {
			if replies, ok := pz.ExpectedMoveAt(a.puzzles.step); ok && len(replies) > 0 {
				reply := replies[0]
				_ = a.puzzles.board.MakeMove(reply)
				a.puzzles.lastMove = reply
				a.puzzles.step++
				a.puzzles.showHint = false
				a.puzzles.showSolution = false
				a.puzzles.statusGood = true
				a.puzzles.statusText = fmt.Sprintf("Good (%s)! Opponent played %s — finish it!", mv.Algebraic(), reply.Algebraic())
				a.sounds.Play(sndCheck)
				return
			}
		}

		if !a.puzzles.solved[a.puzzles.index] {
			a.puzzles.solved[a.puzzles.index] = true
			a.puzzles.solvedCount++
			a.stats.RecordPuzzle(pz.Title, string(pz.Kind), true)
			a.puzzles.streak = a.stats.CurrentPuzzleStreak
			if a.puzzles.rushActive {
				a.puzzles.rushScore++
				a.stats.RecordPuzzleRush(a.puzzles.rushScore)
			}
			a.saveStats()
		}
		if a.puzzles.rushActive {
			a.sounds.Play(sndCheck)
			nextIdx := (a.puzzles.index + 1) % len(a.puzzles.puzzles)
			a.puzzles.solved[nextIdx] = false
			a.loadPuzzleAt(nextIdx)
			a.puzzles.statusGood = true
			a.puzzles.statusText = fmt.Sprintf("Solved! Rush Score: %d — Next!", a.puzzles.rushScore)
			return
		}
		a.puzzles.statusGood = true
		if pz.Kind == bot.PuzzleCheckmate {
			a.puzzles.statusText = "Checkmate! Solved (" + mv.Algebraic() + ")"
			a.sounds.Play(sndCheck)
			a.sounds.Play(sndCheckmated)
		} else {
			a.puzzles.statusText = "Correct! Best move (" + mv.Algebraic() + ")"
			if mv.Promotion != game.Empty {
				a.sounds.Play(sndPromote)
			} else if isCapture {
				a.sounds.Play(sndCapture)
			} else {
				a.sounds.Play(sndCheck)
			}
		}
		return
	}

	a.stats.RecordPuzzle(pz.Title, string(pz.Kind), false)
	a.puzzles.streak = a.stats.CurrentPuzzleStreak
	if a.puzzles.rushActive {
		a.puzzles.rushStrikes++
		if a.puzzles.rushStrikes >= puzzleRushMaxStrikes {
			a.puzzles.rushOver = true
			a.stats.RecordPuzzleRush(a.puzzles.rushScore)
			a.saveStats()
			a.puzzles.statusGood = false
			a.puzzles.statusText = fmt.Sprintf("3 Strikes — Rush Over! Score: %d (Best: %d)", a.puzzles.rushScore, a.stats.BestPuzzleRush)
			a.sounds.Play(sndGameEnd)
			return
		}
		a.saveStats()
		a.puzzles.statusGood = false
		a.puzzles.statusText = fmt.Sprintf("Strike %d/%d (%s) — Next!", a.puzzles.rushStrikes, puzzleRushMaxStrikes, mv.Algebraic())
		a.sounds.Play(sndMove)
		nextIdx := (a.puzzles.index + 1) % len(a.puzzles.puzzles)
		a.puzzles.solved[nextIdx] = false
		a.loadPuzzleAt(nextIdx)
		return
	}
	a.saveStats()
	a.puzzles.statusGood = false
	a.puzzles.statusText = fmt.Sprintf("Not quite (%s) — try again!", mv.Algebraic())
	a.sounds.Play(sndMove)
}

func (a *App) drawPuzzleBoard() {
	th := boardThemes[a.lobby.ThemeIdx]
	bl := a.boardLayout()
	g := a.puzzles.board
	if g == nil {
		return
	}
	pz := a.puzzles.puzzles[a.puzzles.index]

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

			if a.puzzles.hasLast && (sq == a.puzzles.lastMove.From || sq == a.puzzles.lastMove.To) {
				rl.DrawRectangleRec(rect, th.LastMove)
			}
			if exp, ok := pz.ExpectedMoveAt(a.puzzles.step); a.puzzles.showHint && ok && len(exp) > 0 && sq == exp[0].From {
				rl.DrawRectangleRec(rect, rl.Color{R: 90, G: 215, B: 130, A: 120})
			}
			if a.puzzles.hasSelection && sq == a.puzzles.selectedSq {
				rl.DrawRectangleRec(rect, th.Selected)
			}
			pc := g.Board[r][c]
			if pc.Type == game.King && !g.Eliminated[pc.Owner] && g.InCheck(pc.Owner) {
				rl.DrawRectangleRec(rect, th.CheckGlow)
			}
			rl.DrawRectangleLinesEx(rect, 1, th.BorderLine)
		}
	}
	drawBoardCoordinates(bl)

	pad := bl.cell * 0.08
	for r := 0; r < game.BoardSize; r++ {
		for c := 0; c < game.BoardSize; c++ {
			if !game.IsValidSquare(r, c) {
				continue
			}
			sq := game.Coord{Row: int8(r), Col: int8(c)}
			if a.puzzles.dragging && sq == a.puzzles.selectedSq {
				continue
			}
			pc := g.Board[r][c]
			if pc.IsEmpty() {
				continue
			}
			rect := bl.rectFor(sq)
			dst := rl.Rectangle{X: rect.X + pad, Y: rect.Y + pad, Width: rect.Width - pad*2, Height: rect.Height - pad*2}
			isGray := g.Eliminated[pc.Owner] || (g.Resigned[pc.Owner] && pc.Type != game.King)
			a.sprites.Draw(pc, dst, isGray)
		}
	}

	if a.puzzles.hasSelection && a.settings.ShowLegalMoves {
		drawLegalDestinations(bl, g, a.puzzles.legalFromSel, th.LegalDot)
	}

	if exp, ok := pz.ExpectedMoveAt(a.puzzles.step); a.puzzles.showSolution && ok && len(exp) > 0 {
		drawBoardArrow(bl, exp[0].From, exp[0].To, rl.Color{R: 90, G: 215, B: 130, A: 215})
	}

	if a.puzzles.solved[a.puzzles.index] && a.puzzles.hasLast {
		destRect := bl.rectFor(a.puzzles.lastMove.To)
		rk := bot.RankBest
		if pz.Kind == bot.PuzzleCheckmate {
			rk = bot.RankBrilliant
		}
		iconSize := bl.cell * 0.42
		if iconSize < 16 {
			iconSize = 16
		}
		a.reviewIcons.Draw(rk, rl.Rectangle{
			X: destRect.X + destRect.Width - iconSize + 2,
			Y: destRect.Y - 2, Width: iconSize, Height: iconSize,
		}, 255)
	}

	if a.puzzles.dragging {
		pc := g.Board[a.puzzles.selectedSq.Row][a.puzzles.selectedSq.Col]
		if !pc.IsEmpty() {
			mouse := rl.GetMousePosition()
			size := bl.cell - pad*2
			a.sprites.Draw(pc, rl.Rectangle{X: mouse.X - size/2, Y: mouse.Y - size/2, Width: size, Height: size}, false)
		}
	}
}

func (a *App) drawPuzzleHUD() {
	const hudWidth float32 = 340
	hudX := float32(a.width) - hudWidth
	hudW := float32(316)
	panelBg := rl.Color{R: 34, G: 38, B: 46, A: 255}
	btnBg := rl.Color{R: 54, G: 60, B: 74, A: 255}
	btnHv := rl.Color{R: 74, G: 84, B: 102, A: 255}
	textDim := rl.Color{R: 170, G: 178, B: 192, A: 255}

	rl.DrawRectangleRounded(
		rl.Rectangle{X: hudX, Y: 24, Width: hudW, Height: float32(a.height) - 48},
		0.03, 6, panelBg,
	)

	pz := a.puzzles.puzzles[a.puzzles.index]
	y := int32(44)
	drawText("PUZZLES & DRILLS", int32(hudX)+14, y, 20, rl.RayWhite)
	y += 30

	counter := fmt.Sprintf("Puzzle %d / %d", a.puzzles.index+1, len(a.puzzles.puzzles))
	drawText(counter, int32(hudX)+14, y, 15, textDim)
	stats := fmt.Sprintf("Solved: %d   Streak: %d", a.puzzles.solvedCount, a.puzzles.streak)
	sw := measureText(stats, 15)
	drawText(stats, int32(hudX+hudW)-14-sw, y, 15, rl.Color{R: 120, G: 220, B: 150, A: 255})
	y += 28

	// Puzzle info card
	cardRect := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 28, Height: 120}
	rl.DrawRectangleRounded(cardRect, 0.10, 6, rl.Color{R: 44, G: 49, B: 60, A: 255})
	rl.DrawRectangleRoundedLinesEx(cardRect, 0.10, 6, 1.5, playerColor(pz.SideToMove))

	rl.DrawCircle(int32(cardRect.X)+16, int32(cardRect.Y)+18, 7, playerColor(pz.SideToMove))
	drawText(pz.Title, int32(cardRect.X)+30, int32(cardRect.Y)+10, 16, rl.RayWhite)
	drawText(string(pz.Kind), int32(cardRect.X)+14, int32(cardRect.Y)+36, 14, rl.Color{R: 235, G: 195, B: 95, A: 255})
	src := pz.SourceFile
	if pz.Ply > 0 {
		src = fmt.Sprintf("%s (Ply %d)", pz.SourceFile, pz.Ply)
	}
	drawText("Source: "+src, int32(cardRect.X)+14, int32(cardRect.Y)+58, 13, textDim)
	if pz.PlayedNote != "" {
		drawText("Game played: "+pz.PlayedNote, int32(cardRect.X)+14, int32(cardRect.Y)+78, 13, textDim)
	}
	y += 134

	// Feedback / Hint box
	fbBg := rl.Color{R: 40, G: 44, B: 54, A: 255}
	fbCol := rl.Color{R: 235, G: 195, B: 95, A: 255}
	if a.puzzles.statusGood {
		fbBg = rl.Color{R: 34, G: 68, B: 48, A: 255}
		fbCol = rl.Color{R: 130, G: 235, B: 160, A: 255}
	}
	fbRect := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 28, Height: 90}
	rl.DrawRectangleRounded(fbRect, 0.10, 6, fbBg)
	drawWrappedText(a.puzzles.statusText, int32(fbRect.X)+12, int32(fbRect.Y)+12, 36, 15, 2, fbCol)
	if a.puzzles.showHint && pz.Hint != "" {
		drawWrappedText("Hint: "+pz.Hint, int32(fbRect.X)+12, int32(fbRect.Y)+48, 40, 13, 2, textDim)
	} else if a.puzzles.showSolution && pz.BestNote != "" {
		drawText("Solution: "+pz.BestNote, int32(fbRect.X)+12, int32(fbRect.Y)+52, 14, rl.Color{R: 130, G: 235, B: 160, A: 255})
	}
	y += 106

	// Hint / Solution / Retry row
	thirdW := (hudW - 36) / 3
	if drawButton(rl.Rectangle{X: hudX + 14, Y: float32(y), Width: thirdW, Height: 36}, "Hint", btnBg, btnHv, rl.RayWhite, 15) && !a.settingsOpen {
		a.puzzles.showHint = true
	}
	if drawButton(rl.Rectangle{X: hudX + 18 + thirdW, Y: float32(y), Width: thirdW, Height: 36}, "Solution", btnBg, btnHv, rl.RayWhite, 15) && !a.settingsOpen {
		a.puzzles.showSolution = true
	}
	if drawButton(rl.Rectangle{X: hudX + 22 + thirdW*2, Y: float32(y), Width: thirdW, Height: 36}, "Retry", btnBg, btnHv, rl.RayWhite, 15) && !a.settingsOpen {
		a.loadPuzzleAt(a.puzzles.index)
	}
	y += 46

	// Prev / Next row
	halfW := (hudW - 34) / 2
	if drawButton(rl.Rectangle{X: hudX + 14, Y: float32(y), Width: halfW, Height: 38}, "< Prev", btnBg, btnHv, rl.RayWhite, 16) && !a.settingsOpen {
		if a.puzzles.index > 0 {
			a.loadPuzzleAt(a.puzzles.index - 1)
		}
	}
	if drawButton(rl.Rectangle{X: hudX + 20 + halfW, Y: float32(y), Width: halfW, Height: 38}, "Next >", rl.Color{R: 50, G: 100, B: 160, A: 255}, rl.Color{R: 70, G: 125, B: 190, A: 255}, rl.RayWhite, 16) && !a.settingsOpen {
		if a.puzzles.index < len(a.puzzles.puzzles)-1 {
			a.loadPuzzleAt(a.puzzles.index + 1)
		}
	}
	y += 50

	// Mine Training Data status/button
	a.puzzles.mineMu.Lock()
	mining := a.puzzles.mining
	mineFiles := a.puzzles.mineFiles
	mineFound := a.puzzles.mineFound
	a.puzzles.mineMu.Unlock()

	mineRect := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 28, Height: 36}
	if mining {
		rl.DrawRectangleRounded(mineRect, 0.15, 6, rl.Color{R: 44, G: 49, B: 60, A: 255})
		msg := fmt.Sprintf("Scanning %d files (%d found)...", mineFiles, mineFound)
		mw := measureText(msg, 13)
		drawText(msg, int32(mineRect.X+mineRect.Width/2)-mw/2, int32(mineRect.Y)+11, 13, rl.RayWhite)
	} else {
		if drawButton(mineRect, "Re-scan Training Replays", btnBg, btnHv, rl.RayWhite, 15) && !a.settingsOpen {
			a.startPuzzleMining()
		}
	}
	y += 48

	// 3-Minute Puzzle Rush panel
	rushBox := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 28, Height: 92}
	rl.DrawRectangleRounded(rushBox, 0.10, 6, rl.Color{R: 38, G: 43, B: 54, A: 255})
	rl.DrawRectangleRoundedLinesEx(rushBox, 0.10, 6, 1, rl.Color{R: 80, G: 92, B: 118, A: 255})
	if a.puzzles.rushActive {
		secs := int(a.puzzles.rushTimeLeft + 0.99)
		if secs < 0 {
			secs = 0
		}
		timeStr := fmt.Sprintf("%d:%02d", secs/60, secs%60)
		timeCol := rl.Color{R: 120, G: 220, B: 150, A: 255}
		if secs <= 20 {
			timeCol = rl.Color{R: 235, G: 105, B: 105, A: 255}
		}
		drawText("PUZZLE RUSH", int32(rushBox.X)+12, int32(rushBox.Y)+10, 14, rl.Color{R: 245, G: 195, B: 90, A: 255})
		tw := measureText(timeStr, 20)
		drawText(timeStr, int32(rushBox.X+rushBox.Width)-12-tw, int32(rushBox.Y)+8, 20, timeCol)
		drawText(fmt.Sprintf("Score: %d   Strikes: %d/%d   Best: %d", a.puzzles.rushScore, a.puzzles.rushStrikes, puzzleRushMaxStrikes, a.stats.BestPuzzleRush),
			int32(rushBox.X)+12, int32(rushBox.Y)+32, 13, rl.RayWhite)
		if a.puzzles.rushOver {
			if drawButton(rl.Rectangle{X: rushBox.X + 12, Y: rushBox.Y + 54, Width: halfW - 12, Height: 30}, "Play Again", rl.Color{R: 46, G: 155, B: 92, A: 255}, rl.Color{R: 62, G: 180, B: 110, A: 255}, rl.RayWhite, 14) && !a.settingsOpen {
				a.startPuzzleRush()
			}
			if drawButton(rl.Rectangle{X: rushBox.X + 16 + halfW - 12, Y: rushBox.Y + 54, Width: halfW - 12, Height: 30}, "Exit Rush", btnBg, btnHv, rl.RayWhite, 14) && !a.settingsOpen {
				a.stopPuzzleRush()
			}
		} else if drawButton(rl.Rectangle{X: rushBox.X + 12, Y: rushBox.Y + 54, Width: rushBox.Width - 24, Height: 30}, "Exit Rush", rl.Color{R: 120, G: 58, B: 62, A: 255}, rl.Color{R: 150, G: 72, B: 76, A: 255}, rl.RayWhite, 14) && !a.settingsOpen {
			a.stopPuzzleRush()
		}
	} else {
		drawText(fmt.Sprintf("3-Min Puzzle Rush  |  Best: %d", a.stats.BestPuzzleRush), int32(rushBox.X)+12, int32(rushBox.Y)+12, 15, rl.RayWhite)
		if drawButton(rl.Rectangle{X: rushBox.X + 12, Y: rushBox.Y + 42, Width: rushBox.Width - 24, Height: 38}, "Start Puzzle Rush (3:00)", rl.Color{R: 165, G: 108, B: 42, A: 255}, rl.Color{R: 196, G: 132, B: 54, A: 255}, rl.RayWhite, 16) && !a.settingsOpen {
			a.startPuzzleRush()
		}
	}

	// Bottom Theme / Settings / Back
	botY := float32(a.height) - 92
	if drawButton(rl.Rectangle{X: hudX + 14, Y: botY, Width: halfW, Height: 34}, "Theme: "+boardThemes[a.lobby.ThemeIdx].Name, btnBg, btnHv, rl.RayWhite, 15) && !a.settingsOpen {
		a.lobby.ThemeIdx = (a.lobby.ThemeIdx + 1) % len(boardThemes)
		a.settings.ThemeIdx = a.lobby.ThemeIdx
		a.saveAndApplySettings()
	}
	if drawButton(rl.Rectangle{X: hudX + 20 + halfW, Y: botY, Width: halfW, Height: 34}, "Settings", btnBg, btnHv, rl.RayWhite, 15) && !a.settingsOpen {
		a.settingsOpen = true
	}
	if drawButton(rl.Rectangle{X: hudX + 14, Y: botY + 42, Width: hudW - 28, Height: 34}, "<- Back to Lobby", rl.Color{R: 120, G: 58, B: 62, A: 255}, rl.Color{R: 150, G: 72, B: 76, A: 255}, rl.RayWhite, 16) && !a.settingsOpen {
		a.screen = screenLobby
	}
}

func (a *App) drawPuzzlePromotionModal() {
	rl.DrawRectangle(0, 0, a.width, a.height, rl.Color{R: 0, G: 0, B: 0, A: 140})
	mw, mh := float32(380), float32(160)
	mx := float32(a.width)/2 - mw/2
	my := float32(a.height)/2 - mh/2

	rl.DrawRectangleRounded(rl.Rectangle{X: mx, Y: my, Width: mw, Height: mh}, 0.08, 8, rl.Color{R: 36, G: 40, B: 50, A: 255})
	drawText("Choose Promotion", int32(mx)+95, int32(my)+18, 22, rl.RayWhite)

	options := []game.PieceType{game.Queen, game.Rook, game.Bishop, game.Knight}
	pz := a.puzzles.puzzles[a.puzzles.index]
	for i, pt := range options {
		bx := mx + 22 + float32(i)*86
		by := my + 60
		rect := rl.Rectangle{X: bx, Y: by, Width: 74, Height: 74}
		if drawButton(rect, "", rl.Color{R: 54, G: 60, B: 74, A: 255}, rl.Color{R: 78, G: 88, B: 108, A: 255}, rl.RayWhite, 16) {
			mv := game.Move{From: a.puzzles.promoFrom, To: a.puzzles.promoTo, Promotion: pt}
			a.puzzles.promoPending = false
			a.submitPuzzleMove(mv)
		}
		a.sprites.Draw(game.Piece{Type: pt, Owner: pz.SideToMove}, rl.Rectangle{X: bx + 9, Y: by + 9, Width: 56, Height: 56}, false)
	}
}

package ui

import (
	"fmt"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

type sandboxState struct {
	board        *game.Game
	paletteOwner game.Player
	palettePiece game.PieceType
	statusMsg    string
}

func (a *App) startSandbox() {
	if a.sandbox.board == nil {
		a.sandbox = sandboxState{
			board:        game.NewGame(a.lobby.Mode),
			paletteOwner: game.Red,
			palettePiece: game.Queen,
		}
	}
	a.sandbox.statusMsg = "Left-click/drag to place, right-click to erase"
	a.screen = screenSandbox
}

func (a *App) updateAndDrawSandbox() {
	if a.sandbox.board == nil {
		a.sandbox.board = game.NewGame(a.lobby.Mode)
	}

	if !a.settingsOpen {
		a.handleSandboxBoardInput()
	}

	rl.BeginDrawing()
	rl.ClearBackground(rl.Color{R: 24, G: 26, B: 32, A: 255})

	a.drawSandboxBoard()
	a.drawSandboxHUD()
	a.drawViewButton(a.boardLayout())
	if a.settingsOpen {
		a.drawSettingsModal()
	}

	rl.EndDrawing()
}

func (a *App) handleSandboxBoardInput() {
	bl := a.boardLayout()
	mouse := rl.GetMousePosition()
	if rl.CheckCollisionPointRec(mouse, bl.viewButton()) {
		return
	}
	sq, ok := bl.squareAt(mouse)
	if !ok {
		return
	}
	if rl.IsMouseButtonDown(rl.MouseButtonRight) {
		a.sandbox.board.Board[sq.Row][sq.Col] = game.Piece{}
		return
	}
	if rl.IsMouseButtonDown(rl.MouseButtonLeft) {
		if a.sandbox.palettePiece == game.Empty {
			a.sandbox.board.Board[sq.Row][sq.Col] = game.Piece{}
		} else {
			a.sandbox.board.Board[sq.Row][sq.Col] = game.Piece{
				Type:  a.sandbox.palettePiece,
				Owner: a.sandbox.paletteOwner,
			}
		}
	}
}

func (a *App) drawSandboxBoard() {
	th := boardThemes[a.lobby.ThemeIdx]
	bl := a.boardLayout()
	g := a.sandbox.board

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
			pc := g.Board[r][c]
			if pc.IsEmpty() {
				continue
			}
			rect := bl.rectFor(game.Coord{Row: int8(r), Col: int8(c)})
			dst := rl.Rectangle{
				X:      rect.X + pad,
				Y:      rect.Y + pad,
				Width:  rect.Width - pad*2,
				Height: rect.Height - pad*2,
			}
			a.sprites.Draw(pc, dst, false)
		}
	}
}

func (a *App) drawSandboxHUD() {
	const hudWidth float32 = 340
	hudX := float32(a.width) - hudWidth
	hudW := float32(316)
	panelBg := rl.Color{R: 34, G: 38, B: 46, A: 255}
	btnBg := rl.Color{R: 54, G: 60, B: 74, A: 255}
	btnHv := rl.Color{R: 74, G: 84, B: 102, A: 255}
	activeBg := rl.Color{R: 60, G: 130, B: 210, A: 255}
	activeHv := rl.Color{R: 75, G: 148, B: 230, A: 255}
	textDim := rl.Color{R: 170, G: 178, B: 192, A: 255}

	rl.DrawRectangleRounded(
		rl.Rectangle{X: hudX, Y: 24, Width: hudW, Height: float32(a.height) - 48},
		0.03, 6, panelBg,
	)

	y := int32(44)
	drawText("BOARD EDITOR / FEN4", int32(hudX)+14, y, 20, rl.RayWhite)
	y += 32

	// 1. Color selector
	drawText("Piece Color", int32(hudX)+14, y, 15, textDim)
	y += 22
	colW := (hudW - 40) / 4
	for p := game.Player(0); p < game.PlayerCount; p++ {
		bx := hudX + 14 + float32(p)*(colW+4)
		bg, hv := btnBg, btnHv
		if a.sandbox.paletteOwner == p {
			bg, hv = activeBg, activeHv
		}
		r := rl.Rectangle{X: bx, Y: float32(y), Width: colW, Height: 32}
		if drawButton(r, p.String(), bg, hv, rl.RayWhite, 14) && !a.settingsOpen {
			a.sandbox.paletteOwner = p
		}
		rl.DrawRectangle(int32(r.X)+4, int32(r.Y)+26, int32(r.Width)-8, 3, playerColor(p))
	}
	y += 44

	// 2. Piece palette (P, N, B, R, Q, K, Erase)
	drawText("Piece Brush", int32(hudX)+14, y, 15, textDim)
	y += 22
	tools := []game.PieceType{game.Pawn, game.Knight, game.Bishop, game.Rook, game.Queen, game.King, game.Empty}
	cellW := float32(40)
	for i, pt := range tools {
		bx := hudX + 14 + float32(i)*(cellW+2)
		bg, hv := btnBg, btnHv
		if a.sandbox.palettePiece == pt {
			bg, hv = activeBg, activeHv
		}
		r := rl.Rectangle{X: bx, Y: float32(y), Width: cellW, Height: 42}
		label := ""
		if pt == game.Empty {
			label = "Del"
		}
		if drawButton(r, label, bg, hv, rl.RayWhite, 13) && !a.settingsOpen {
			a.sandbox.palettePiece = pt
		}
		if pt != game.Empty {
			a.sprites.Draw(game.Piece{Type: pt, Owner: a.sandbox.paletteOwner}, rl.Rectangle{
				X: r.X + 4, Y: r.Y + 4, Width: r.Width - 8, Height: r.Height - 8,
			}, false)
		}
	}
	y += 54

	// 3. Mode & Side to Move
	drawText("Mode & Side to Move", int32(hudX)+14, y, 15, textDim)
	y += 22
	halfW := (hudW - 34) / 2
	for m := game.Mode(0); m <= game.ModeTeams; m++ {
		bx := hudX + 14 + float32(m)*(halfW+6)
		bg, hv := btnBg, btnHv
		if a.sandbox.board.Mode == m {
			bg, hv = activeBg, activeHv
		}
		if drawButton(rl.Rectangle{X: bx, Y: float32(y), Width: halfW, Height: 32}, m.String(), bg, hv, rl.RayWhite, 15) && !a.settingsOpen {
			a.sandbox.board.Mode = m
		}
	}
	y += 38
	for p := game.Player(0); p < game.PlayerCount; p++ {
		bx := hudX + 14 + float32(p)*(colW+4)
		bg, hv := btnBg, btnHv
		if a.sandbox.board.Turn == p {
			bg, hv = activeBg, activeHv
		}
		if drawButton(rl.Rectangle{X: bx, Y: float32(y), Width: colW, Height: 30}, p.String()[:1]+" Turn", bg, hv, rl.RayWhite, 13) && !a.settingsOpen {
			a.sandbox.board.Turn = p
		}
	}
	y += 44

	// 4. Presets
	drawText("Presets", int32(hudX)+14, y, 15, textDim)
	y += 22
	thirdW := (hudW - 36) / 3
	if drawButton(rl.Rectangle{X: hudX + 14, Y: float32(y), Width: thirdW, Height: 32}, "Start", btnBg, btnHv, rl.RayWhite, 14) && !a.settingsOpen {
		m := a.sandbox.board.Mode
		a.sandbox.board = game.NewGame(m)
		a.sandbox.statusMsg = "Reset to standard starting board"
	}
	if drawButton(rl.Rectangle{X: hudX + 18 + thirdW, Y: float32(y), Width: thirdW, Height: 32}, "Kings", btnBg, btnHv, rl.RayWhite, 14) && !a.settingsOpen {
		a.sandbox.board = kingsOnlyBoard(a.sandbox.board.Mode)
		a.sandbox.statusMsg = "Placed 4 Kings only"
	}
	if drawButton(rl.Rectangle{X: hudX + 22 + thirdW*2, Y: float32(y), Width: thirdW, Height: 32}, "Clear", btnBg, btnHv, rl.RayWhite, 14) && !a.settingsOpen {
		a.sandbox.board = &game.Game{Mode: a.sandbox.board.Mode, Turn: game.Red, WinnerTeam: -1, PositionCounts: make(map[uint64]int)}
		a.sandbox.statusMsg = "Cleared board"
	}
	y += 46

	// 5. FEN4 Export / Import
	drawText("FEN4 Clipboard", int32(hudX)+14, y, 15, textDim)
	y += 22
	if drawButton(rl.Rectangle{X: hudX + 14, Y: float32(y), Width: halfW, Height: 34}, "Copy [FEN]", btnBg, btnHv, rl.RayWhite, 15) && !a.settingsOpen {
		fen := storage.EncodeVariantFEN4(a.sandbox.board)
		rl.SetClipboardText(fmt.Sprintf("[FEN \"%s\"]", fen))
		a.sandbox.statusMsg = "Copied [FEN \"...\"] to clipboard!"
	}
	if drawButton(rl.Rectangle{X: hudX + 20 + halfW, Y: float32(y), Width: halfW, Height: 34}, "Paste FEN", btnBg, btnHv, rl.RayWhite, 15) && !a.settingsOpen {
		raw := strings.TrimSpace(rl.GetClipboardText())
		if strings.HasPrefix(raw, "[FEN ") && strings.HasSuffix(raw, "]") {
			raw = strings.Trim(raw[5:len(raw)-1], "\" ")
		}
		if g, err := storage.ParseFEN4(raw, a.sandbox.board.Mode); err != nil {
			a.sandbox.statusMsg = "FEN error: " + err.Error()
		} else {
			a.sandbox.board = g
			a.sandbox.statusMsg = "Loaded FEN4 from clipboard"
		}
	}
	y += 48

	// 6. Launch into Play / Analysis / Puzzles
	drawText("Launch Position", int32(hudX)+14, y, 15, textDim)
	y += 22
	if drawButton(rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 28, Height: 38}, "Play This Position", rl.Color{R: 46, G: 145, B: 86, A: 255}, rl.Color{R: 62, G: 172, B: 104, A: 255}, rl.RayWhite, 17) && !a.settingsOpen {
		a.launchSandboxInPlay()
	}
	y += 46
	if drawButton(rl.Rectangle{X: hudX + 14, Y: float32(y), Width: halfW, Height: 36}, "Analyze", rl.Color{R: 50, G: 95, B: 165, A: 255}, rl.Color{R: 68, G: 122, B: 202, A: 255}, rl.RayWhite, 16) && !a.settingsOpen {
		a.launchSandboxInAnalysis()
	}
	if drawButton(rl.Rectangle{X: hudX + 20 + halfW, Y: float32(y), Width: halfW, Height: 36}, "As Puzzle", rl.Color{R: 130, G: 86, B: 42, A: 255}, rl.Color{R: 160, G: 108, B: 54, A: 255}, rl.RayWhite, 16) && !a.settingsOpen {
		a.launchSandboxAsPuzzle()
	}
	y += 46

	if a.sandbox.statusMsg != "" {
		drawWrappedText(a.sandbox.statusMsg, int32(hudX)+14, y, 40, 13, 2, rl.Color{R: 130, G: 225, B: 155, A: 255})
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

func kingsOnlyBoard(mode game.Mode) *game.Game {
	g := &game.Game{Mode: mode, Turn: game.Red, WinnerTeam: -1, PositionCounts: make(map[uint64]int)}
	g.Board[13][7] = game.Piece{Type: game.King, Owner: game.Red}
	g.Board[7][0] = game.Piece{Type: game.King, Owner: game.Blue}
	g.Board[0][6] = game.Piece{Type: game.King, Owner: game.Yellow}
	g.Board[6][13] = game.Piece{Type: game.King, Owner: game.Green}
	return g
}

func (a *App) launchSandboxInPlay() {
	a.closeNetplay()
	g := a.sandbox.board.Clone()
	sess := game.NewSession(g.Mode, game.TimeUntimed())
	sess.Game = g
	lobby := a.lobby
	lobby.Mode = g.Mode
	if err := a.enterMatch(sess, lobby); err != nil {
		a.sandbox.statusMsg = err.Error()
		return
	}
	a.sounds.Play(sndGameStart)
}

func (a *App) launchSandboxInAnalysis() {
	fen := storage.EncodeVariantFEN4(a.sandbox.board)
	rec := storage.GameRecord{
		Version:  1,
		Mode:     a.sandbox.board.Mode,
		StartFEN: fen,
		Outcome:  storage.Outcome{WinnerTeam: -1},
	}
	a.analysis = analysisState{activeTab: tabMoves}
	a.refreshReplayList()
	a.applyLoadedRecord(rec, "custom_setup.fen4")
	a.screen = screenAnalysis
}

func (a *App) launchSandboxAsPuzzle() {
	g := a.sandbox.board.Clone()
	legal := g.LegalMoves()
	if len(legal) == 0 {
		a.sandbox.statusMsg = "No legal moves for " + g.Turn.String()
		return
	}
	model := bot.LoadReviewModel()
	mcts := bot.NewMCTSBot(model, bot.MCTSConfig{Iterations: 64, ExplorationC: 1.4, QuiescenceDepth: 3}, 1)
	bestMv, err := mcts.ChooseMove(g)
	if err != nil {
		bestMv = legal[0]
	}
	pz := bot.Puzzle{
		ID:         "sandbox-custom",
		Title:      "Custom Sandbox Position",
		Kind:       bot.PuzzleBestMove,
		SourceFile: "Board Editor",
		SideToMove: g.Turn,
		Position:   g,
		Solutions:  []game.Move{bestMv},
		BestNote:   bestMv.Algebraic(),
		Hint:       fmt.Sprintf("Look at %s.", bestMv.From.Algebraic()),
	}
	a.puzzles = puzzlesState{
		puzzles: []bot.Puzzle{pz},
		solved:  []bool{false},
	}
	a.loadPuzzleAt(0)
	a.screen = screenPuzzles
}

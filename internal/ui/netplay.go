package ui

import (
	"fmt"
	"strings"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
	"fourpchess/internal/netplay"
)

type netplayUIState struct {
	nameInput   string
	hostPort    string
	joinAddr    string
	activeField int // 1=name, 2=hostPort, 3=joinAddr
	statusMsg   string
}

func (a *App) startNetplayScreen() {
	if a.netUI.nameInput == "" {
		a.netUI.nameInput = "Player"
	}
	if a.netUI.hostPort == "" {
		a.netUI.hostPort = "4444"
	}
	if a.netUI.joinAddr == "" {
		a.netUI.joinAddr = "127.0.0.1:4444"
	}
	a.netUI.statusMsg = ""
	a.screen = screenNetplay
}

func (a *App) closeNetplay() {
	if a.netClient != nil {
		a.netClient.Close()
		a.netClient = nil
	}
	if a.netServer != nil {
		a.netServer.Close()
		a.netServer = nil
	}
	a.netLocalSeat = game.PlayerCount
}

func (a *App) updateAndDrawNetplay() {
	if a.netClient != nil {
		lob, _, mySeat, _ := a.netClient.Lobby()
		if lob != nil && lob.Started {
			states := a.netClient.PollStates()
			if len(states) > 0 {
				a.enterOnlineMatch(states[len(states)-1], mySeat)
				return
			}
		}
	}

	rl.BeginDrawing()
	defer rl.EndDrawing()
	rl.ClearBackground(rl.Color{R: 24, G: 26, B: 32, A: 255})

	cx := float32(a.width) / 2
	panelW := float32(680)
	panelX := cx - panelW/2
	panelY := float32(70)

	rl.DrawRectangleRounded(
		rl.Rectangle{X: panelX, Y: panelY, Width: panelW, Height: 780},
		0.04, 8, rl.Color{R: 34, G: 38, B: 46, A: 255},
	)

	title := "LAN / ONLINE MULTIPLAYER"
	tw := measureText(title, 30)
	drawText(title, int32(cx)-tw/2, int32(panelY)+28, 30, rl.RayWhite)

	btnBg := rl.Color{R: 52, G: 58, B: 70, A: 255}
	btnHover := rl.Color{R: 72, G: 80, B: 96, A: 255}
	activeBg := rl.Color{R: 60, G: 130, B: 210, A: 255}
	activeHover := rl.Color{R: 75, G: 148, B: 230, A: 255}
	textDim := rl.Color{R: 175, G: 185, B: 200, A: 255}

	y := panelY + 90

	if a.netClient == nil {
		// Player Name
		drawText("Your Name", int32(panelX)+40, int32(y)+8, 18, rl.RayWhite)
		a.drawNetTextField(rl.Rectangle{X: panelX + 200, Y: y, Width: 280, Height: 36}, 1, &a.netUI.nameInput, "Player")
		y += 60

		// Host Section
		rl.DrawRectangleRounded(rl.Rectangle{X: panelX + 36, Y: y, Width: panelW - 72, Height: 220}, 0.05, 6, rl.Color{R: 42, G: 47, B: 58, A: 255})
		drawText("Host a Match", int32(panelX)+54, int32(y)+16, 22, rl.RayWhite)
		drawText("Listen Port", int32(panelX)+54, int32(y)+60, 17, textDim)
		a.drawNetTextField(rl.Rectangle{X: panelX + 200, Y: y + 52, Width: 140, Height: 34}, 2, &a.netUI.hostPort, "4444")

		// Mode toggle
		drawText("Mode", int32(panelX)+54, int32(y)+106, 17, textDim)
		for m := game.Mode(0); m <= game.ModeTeams; m++ {
			bx := panelX + 200 + float32(m)*150
			bg, hv := btnBg, btnHover
			if a.lobby.Mode == m {
				bg, hv = activeBg, activeHover
			}
			if drawButton(rl.Rectangle{X: bx, Y: y + 98, Width: 140, Height: 36}, m.String(), bg, hv, rl.RayWhite, 16) {
				a.lobby.Mode = m
			}
		}

		if drawButton(rl.Rectangle{X: panelX + 54, Y: y + 154, Width: 240, Height: 44}, "Host Lobby", rl.Color{R: 46, G: 155, B: 92, A: 255}, rl.Color{R: 62, G: 180, B: 110, A: 255}, rl.RayWhite, 19) {
			a.hostNetplayLobby()
		}
		y += 245

		// Join Section
		rl.DrawRectangleRounded(rl.Rectangle{X: panelX + 36, Y: y, Width: panelW - 72, Height: 170}, 0.05, 6, rl.Color{R: 42, G: 47, B: 58, A: 255})
		drawText("Join a Match", int32(panelX)+54, int32(y)+16, 22, rl.RayWhite)
		drawText("Host IP:Port", int32(panelX)+54, int32(y)+62, 17, textDim)
		a.drawNetTextField(rl.Rectangle{X: panelX + 200, Y: y + 54, Width: 300, Height: 34}, 3, &a.netUI.joinAddr, "127.0.0.1:4444")

		if drawButton(rl.Rectangle{X: panelX + 54, Y: y + 108, Width: 240, Height: 44}, "Join Lobby", activeBg, activeHover, rl.RayWhite, 19) {
			a.joinNetplayLobby()
		}
		y += 195
	} else {
		// Connected Lobby View
		lob, _, mySeat, netErr := a.netClient.Lobby()
		if netErr != "" {
			a.netUI.statusMsg = netErr
		}
		if a.netServer != nil {
			ip := netplay.LocalIPHint()
			port := strings.TrimSpace(a.netUI.hostPort)
			if port == "" {
				port = "4444"
			}
			drawText(fmt.Sprintf("Hosting on %s:%s  (Share with LAN players)", ip, port), int32(panelX)+44, int32(y), 17, rl.Color{R: 120, G: 220, B: 150, A: 255})
		} else {
			drawText("Connected to "+a.netUI.joinAddr+"  (Waiting for host to start)", int32(panelX)+44, int32(y), 17, textDim)
		}
		y += 36

		if lob != nil {
			specStr := fmt.Sprintf("Mode: %s   |   Time: %s", lob.Mode, lob.TimeLabel)
			if lob.Spectators > 0 {
				specStr += fmt.Sprintf("   |   Spectators: %d", lob.Spectators)
			}
			drawText(specStr, int32(panelX)+44, int32(y), 18, rl.RayWhite)
			if mySeat < game.PlayerCount {
				if drawButton(rl.Rectangle{X: panelX + panelW - 164, Y: y - 4, Width: 120, Height: 30}, "Spectate", btnBg, btnHover, rl.RayWhite, 14) {
					_ = a.netClient.Spectate()
				}
			}
			y += 38

			drawText("Seats (Click an Open seat to claim):", int32(panelX)+44, int32(y), 17, textDim)
			y += 30

			for p := game.Player(0); p < game.PlayerCount; p++ {
				st := lob.Seats[p]
				rowRect := rl.Rectangle{X: panelX + 44, Y: y, Width: panelW - 88, Height: 54}
				rl.DrawRectangleRounded(rowRect, 0.14, 6, rl.Color{R: 42, G: 47, B: 58, A: 255})
				if p == mySeat {
					rl.DrawRectangleRoundedLinesEx(rowRect, 0.14, 6, 2, playerColor(p))
				}

				rl.DrawCircle(int32(rowRect.X)+24, int32(rowRect.Y)+27, 9, playerColor(p))
				label := fmt.Sprintf("%s: %s", p, st.Name)
				if p == mySeat {
					label += "  [YOU]"
				}
				drawText(label, int32(rowRect.X)+44, int32(rowRect.Y)+17, 19, rl.RayWhite)

				if st.Kind == netplay.SeatOpen {
					if drawButton(rl.Rectangle{X: rowRect.X + rowRect.Width - 210, Y: rowRect.Y + 9, Width: 95, Height: 36}, "Claim", activeBg, activeHover, rl.RayWhite, 15) {
						_ = a.netClient.ClaimSeat(p)
					}
					if a.netServer != nil {
						if drawButton(rl.Rectangle{X: rowRect.X + rowRect.Width - 108, Y: rowRect.Y + 9, Width: 95, Height: 36}, "Set Bot", btnBg, btnHover, rl.RayWhite, 15) {
							a.netServer.SetSeatBot(p, "greedy")
						}
					}
				} else if st.Kind == netplay.SeatBot && a.netServer != nil {
					if drawButton(rl.Rectangle{X: rowRect.X + rowRect.Width - 120, Y: rowRect.Y + 9, Width: 105, Height: 36}, "Make Open", btnBg, btnHover, rl.RayWhite, 15) {
						a.netServer.SetSeatOpen(p)
					}
				}
				y += 66
			}

			y += 20
			if a.netServer != nil {
				if drawButton(rl.Rectangle{X: cx - 140, Y: y, Width: 280, Height: 50}, "Start Online Match", rl.Color{R: 46, G: 155, B: 92, A: 255}, rl.Color{R: 62, G: 180, B: 110, A: 255}, rl.RayWhite, 22) {
					_ = a.netServer.StartMatch()
				}
			}
		}
		y = panelY + 650
	}

	if a.netUI.statusMsg != "" {
		drawText(a.netUI.statusMsg, int32(panelX)+44, int32(panelY)+688, 15, rl.Color{R: 235, G: 120, B: 120, A: 255})
	}

	if drawButton(rl.Rectangle{X: panelX + 44, Y: panelY + 718, Width: 200, Height: 40}, "<- Back to Lobby", rl.Color{R: 120, G: 58, B: 62, A: 255}, rl.Color{R: 150, G: 72, B: 76, A: 255}, rl.RayWhite, 17) {
		a.closeNetplay()
		a.screen = screenLobby
	}
}

func (a *App) drawNetTextField(rect rl.Rectangle, fieldID int, val *string, placeholder string) {
	mouse := rl.GetMousePosition()
	if rl.CheckCollisionPointRec(mouse, rect) && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		a.netUI.activeField = fieldID
	}
	focused := a.netUI.activeField == fieldID
	bg := rl.Color{R: 28, G: 32, B: 40, A: 255}
	border := rl.Color{R: 75, G: 85, B: 105, A: 255}
	if focused {
		bg = rl.Color{R: 36, G: 42, B: 54, A: 255}
		border = rl.Color{R: 90, G: 150, B: 230, A: 255}
		if (rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)) && rl.IsKeyPressed(rl.KeyV) {
			if clip := rl.GetClipboardText(); clip != "" {
				*val += strings.TrimSpace(clip)
			}
		}
		for {
			ch := rl.GetCharPressed()
			if ch == 0 {
				break
			}
			*val += string(rune(ch))
		}
		if rl.IsKeyPressed(rl.KeyBackspace) && len(*val) > 0 {
			runes := []rune(*val)
			*val = string(runes[:len(runes)-1])
		}
	}
	rl.DrawRectangleRec(rect, bg)
	rl.DrawRectangleLinesEx(rect, 1.5, border)
	disp := *val
	col := rl.RayWhite
	if disp == "" {
		disp = placeholder
		col = rl.Color{R: 100, G: 108, B: 120, A: 200}
	}
	drawText(disp, int32(rect.X)+10, int32(rect.Y)+8, 17, col)
}

func (a *App) hostNetplayLobby() {
	a.closeNetplay()
	port := strings.TrimSpace(a.netUI.hostPort)
	if port == "" {
		port = "4444"
	}
	tcEntry := lobbyTimeControls[a.lobby.TimeIndex]
	tc := tcEntry.Control
	label := tcEntry.Label
	if a.settings.DisableTimers {
		tc = game.TimeUntimed()
		label = "Untimed"
	}
	srv, err := netplay.StartServer(":"+port, a.lobby.Mode, tc, label, a.settings.DisableTimers)
	if err != nil {
		a.netUI.statusMsg = "Host error: " + err.Error()
		return
	}
	cl, err := netplay.Dial("127.0.0.1:"+port, a.netUI.nameInput)
	if err != nil {
		srv.Close()
		a.netUI.statusMsg = "Local connect error: " + err.Error()
		return
	}
	a.netServer = srv
	a.netClient = cl
	a.netUI.statusMsg = ""
}

func (a *App) joinNetplayLobby() {
	a.closeNetplay()
	addr := strings.TrimSpace(a.netUI.joinAddr)
	if addr == "" {
		a.netUI.statusMsg = "Enter host IP:port"
		return
	}
	cl, err := netplay.Dial(addr, a.netUI.nameInput)
	if err != nil {
		a.netUI.statusMsg = "Join error: " + err.Error()
		return
	}
	a.netClient = cl
	a.netUI.statusMsg = ""
}

func (a *App) enterOnlineMatch(st *netplay.StateSync, mySeat game.Player) {
	tc := lobbyTimeControls[a.lobby.TimeIndex].Control
	if st.Untimed {
		tc = game.TimeUntimed()
	}
	sess := game.NewSession(st.Game.Mode, tc)
	sess.Game = st.Game.Clone()
	sess.History = append([]game.HistoryEntry(nil), st.History...)
	if sess.Clock != nil && !st.Untimed {
		for p := game.Player(0); p < game.PlayerCount; p++ {
			sess.Clock.Remaining[p] = time.Duration(st.RemainingNs[p]) * time.Nanosecond
		}
	}

	var lobby LobbyConfig
	lobby.Mode = st.Game.Mode
	lobby.ThemeIdx = a.lobby.ThemeIdx
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if st.Seats[p].Kind == netplay.SeatBot {
			lobby.Seats[p] = seatOption{Kind: bot.SeatBot, BotID: st.Seats[p].BotID}
		} else {
			lobby.Seats[p] = seatOption{Kind: bot.SeatHuman}
		}
	}

	a.lobby = lobby
	a.session = sess
	a.netLocalSeat = mySeat
	a.hasSelection = false
	a.legalFromSel = nil
	a.dragging = false
	a.promoPending = false
	a.anim = moveAnim{}
	a.markedSquares = make(map[game.Coord]bool)
	a.teamMarks = [2]map[game.Coord]bool{make(map[game.Coord]bool), make(map[game.Coord]bool)}
	a.arrows = nil
	a.rightDragging = false
	a.playMoveScroll = 0
	a.matchRecorded = sess != nil && sess.Game != nil && sess.Game.GameOver
	a.netRematchVotes = st.RematchVotes
	a.netRematchNeeded = st.RematchNeeded
	a.netSpectators = st.Spectators
	a.clearPremove()
	if mySeat < game.PlayerCount {
		a.boardView = mySeat
	}
	a.followTurn = false
	a.screen = screenPlay
	a.sounds.Play(sndGameStart)
}

func (a *App) applyNetState(st *netplay.StateSync) {
	if a.session == nil || st == nil || st.Game == nil {
		return
	}
	prev := a.session.Game
	prevOver := prev.GameOver
	var prevElim [game.PlayerCount]bool
	var prevInCheck [game.PlayerCount]bool
	for p := game.Player(0); p < game.PlayerCount; p++ {
		prevElim[p] = prev.Eliminated[p]
		prevInCheck[p] = prev.InCheck(p)
	}

	a.session.Game = st.Game.Clone()
	a.session.History = append([]game.HistoryEntry(nil), st.History...)
	a.netRematchVotes = st.RematchVotes
	a.netRematchNeeded = st.RematchNeeded
	a.netSpectators = st.Spectators
	if prevOver && !st.Game.GameOver && st.Game.Ply == 0 {
		a.matchRecorded = false
		a.clearPremove()
		a.sounds.Play(sndGameStart)
	}
	if a.session.Clock != nil && !st.Untimed {
		for p := game.Player(0); p < game.PlayerCount; p++ {
			a.session.Clock.Remaining[p] = time.Duration(st.RemainingNs[p]) * time.Nanosecond
		}
	}
	a.hasSelection = false
	a.legalFromSel = nil
	a.dragging = false
	a.promoPending = false

	g := a.session.Game
	if st.LastMove != nil && a.settings.MoveAnimDuration > 0 {
		mv := *st.LastMove
		pc := g.Board[mv.To.Row][mv.To.Col]
		if !pc.IsEmpty() {
			a.anim = moveAnim{
				active:   true,
				piece:    pc,
				from:     mv.From,
				to:       mv.To,
				duration: a.settings.MoveAnimDuration,
			}
		}
	}

	// Sound effects on synced state transitions
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if !prevElim[p] && g.Eliminated[p] {
			a.sounds.Play(sndCheck)
			a.sounds.Play(sndCheckmated)
			return
		}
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
	if st.LastMove != nil {
		mv := *st.LastMove
		if mv.Promotion != game.Empty {
			a.sounds.Play(sndPromote)
		} else if !prev.Board[mv.To.Row][mv.To.Col].IsEmpty() {
			a.sounds.Play(sndCapture)
		} else {
			a.sounds.Play(sndMove)
		}
	}
}

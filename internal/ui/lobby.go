package ui

import (
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
)

type seatOption struct {
	Kind  bot.SeatKind
	BotID string
}

// LobbyConfig holds the user's match setup selections.
type LobbyConfig struct {
	Mode      game.Mode
	TimeIndex int
	ThemeIdx  int
	Seats     [game.PlayerCount]seatOption
}

var lobbyTimeControls = []struct {
	Label   string
	Control game.TimeControl
}{
	{"1+5", game.Time1Plus5()},
	{"Untimed", game.TimeUntimed()},
	{"5+3", game.Time5Plus3()},
	{"10+0", game.Time10Plus0()},
	{"3+2", game.TimeControl{Initial: 3 * time.Minute, Increment: 2 * time.Second}},
}

func defaultLobbyConfig() LobbyConfig {
	return LobbyConfig{
		Mode:      game.ModeFFA,
		TimeIndex: 0, // 1+5 (1 min base + 5s increment)
		ThemeIdx:  0,
		Seats: [game.PlayerCount]seatOption{
			{Kind: bot.SeatHuman},
			{Kind: bot.SeatBot, BotID: "greedy"},
			{Kind: bot.SeatBot, BotID: "random"},
			{Kind: bot.SeatBot, BotID: "greedy"},
		},
	}
}

func drawButton(rect rl.Rectangle, label string, bg, hover, textCol rl.Color, fontSize int32) bool {
	mouse := rl.GetMousePosition()
	isHover := rl.CheckCollisionPointRec(mouse, rect)
	fill := bg
	if isHover {
		fill = hover
	}
	rl.DrawRectangleRounded(rect, 0.18, 6, fill)
	rl.DrawRectangleRoundedLinesEx(rect, 0.18, 6, 2, rl.Color{R: 255, G: 255, B: 255, A: 40})

	tw := rl.MeasureText(label, fontSize)
	tx := int32(rect.X) + (int32(rect.Width)-tw)/2
	ty := int32(rect.Y) + (int32(rect.Height)-fontSize)/2
	rl.DrawText(label, tx, ty, fontSize, textCol)

	return isHover && rl.IsMouseButtonPressed(rl.MouseButtonLeft)
}

func (a *App) updateAndDrawLobby() {
	rl.BeginDrawing()
	defer rl.EndDrawing()

	rl.ClearBackground(rl.Color{R: 24, G: 26, B: 32, A: 255})

	cx := float32(a.width) / 2
	panelW := float32(680)
	panelX := cx - panelW/2
	panelY := float32(70)

	rl.DrawRectangleRounded(
		rl.Rectangle{X: panelX, Y: panelY, Width: panelW, Height: 810},
		0.04, 8, rl.Color{R: 34, G: 38, B: 46, A: 255},
	)

	title := "FOUR PLAYER CHESS"
	tw := rl.MeasureText(title, 36)
	rl.DrawText(title, int32(cx)-tw/2, int32(panelY)+32, 36, rl.RayWhite)

	sub := "Local Multiplayer & Trainable Bots"
	sw := rl.MeasureText(sub, 18)
	rl.DrawText(sub, int32(cx)-sw/2, int32(panelY)+78, 18, rl.Color{R: 170, G: 180, B: 195, A: 255})

	y := panelY + 130
	btnBg := rl.Color{R: 52, G: 58, B: 70, A: 255}
	btnHover := rl.Color{R: 72, G: 80, B: 96, A: 255}
	activeBg := rl.Color{R: 60, G: 130, B: 210, A: 255}
	activeHover := rl.Color{R: 75, G: 148, B: 230, A: 255}

	// Mode selector
	rl.DrawText("Game Mode", int32(panelX)+40, int32(y)+10, 20, rl.RayWhite)
	for m := game.Mode(0); m <= game.ModeTeams; m++ {
		bx := panelX + 240 + float32(m)*200
		bg, hv := btnBg, btnHover
		if a.lobby.Mode == m {
			bg, hv = activeBg, activeHover
		}
		if drawButton(rl.Rectangle{X: bx, Y: y, Width: 185, Height: 42}, m.String(), bg, hv, rl.RayWhite, 18) {
			a.lobby.Mode = m
		}
	}
	y += 66

	// Time control selector
	rl.DrawText("Time Control", int32(panelX)+40, int32(y)+10, 20, rl.RayWhite)
	for i, tc := range lobbyTimeControls {
		bx := panelX + 240 + float32(i)*82
		bg, hv := btnBg, btnHover
		if a.lobby.TimeIndex == i {
			bg, hv = activeBg, activeHover
		}
		if drawButton(rl.Rectangle{X: bx, Y: y, Width: 76, Height: 42}, tc.Label, bg, hv, rl.RayWhite, 16) {
			a.lobby.TimeIndex = i
		}
	}
	y += 66

	// Board theme selector
	rl.DrawText("Board Theme", int32(panelX)+40, int32(y)+10, 20, rl.RayWhite)
	for i, th := range boardThemes {
		bx := panelX + 240 + float32(i)*135
		bg, hv := btnBg, btnHover
		if a.lobby.ThemeIdx == i {
			bg, hv = activeBg, activeHover
		}
		if drawButton(rl.Rectangle{X: bx, Y: y, Width: 125, Height: 42}, th.Name, bg, hv, rl.RayWhite, 18) {
			a.lobby.ThemeIdx = i
		}
	}
	y += 84

	// Seat assignments
	rl.DrawText("Player Seats (Click to toggle Human / Bot)", int32(panelX)+40, int32(y), 20, rl.RayWhite)
	y += 38
	for p := game.Player(0); p < game.PlayerCount; p++ {
		rowRect := rl.Rectangle{X: panelX + 40, Y: y, Width: panelW - 80, Height: 54}
		rl.DrawRectangleRounded(rowRect, 0.15, 6, rl.Color{R: 42, G: 47, B: 58, A: 255})
		rl.DrawCircle(int32(rowRect.X)+28, int32(rowRect.Y)+27, 12, playerColor(p))

		seatTitle := p.String()
		if a.lobby.Mode == game.ModeTeams {
			if p == game.Red || p == game.Yellow {
				seatTitle += " (Team A)"
			} else {
				seatTitle += " (Team B)"
			}
		}
		rl.DrawText(seatTitle, int32(rowRect.X)+52, int32(rowRect.Y)+16, 20, rl.RayWhite)

		label := "Human (Local)"
		tBg := rl.Color{R: 46, G: 138, B: 86, A: 255}
		tHv := rl.Color{R: 60, G: 160, B: 102, A: 255}
		specs := bot.List()
		if a.lobby.Seats[p].Kind == bot.SeatBot {
			botName := a.lobby.Seats[p].BotID
			for _, sp := range specs {
				if sp.ID == a.lobby.Seats[p].BotID {
					botName = sp.Name
					break
				}
			}
			label = "Bot: " + botName
			tBg = rl.Color{R: 130, G: 85, B: 175, A: 255}
			tHv = rl.Color{R: 152, G: 104, B: 200, A: 255}
		}
		toggleRect := rl.Rectangle{X: rowRect.X + rowRect.Width - 265, Y: rowRect.Y + 8, Width: 250, Height: 38}
		if drawButton(toggleRect, label, tBg, tHv, rl.RayWhite, 16) {
			if a.lobby.Seats[p].Kind == bot.SeatHuman {
				a.lobby.Seats[p].Kind = bot.SeatBot
				if len(specs) > 0 {
					a.lobby.Seats[p].BotID = specs[0].ID
				}
			} else {
				idx := -1
				for i, sp := range specs {
					if sp.ID == a.lobby.Seats[p].BotID {
						idx = i
						break
					}
				}
				if idx >= 0 && idx+1 < len(specs) {
					a.lobby.Seats[p].BotID = specs[idx+1].ID
				} else {
					a.lobby.Seats[p].Kind = bot.SeatHuman
				}
			}
		}
		y += 66
	}

	y += 26
	startRect := rl.Rectangle{X: cx - 140, Y: y, Width: 280, Height: 56}
	if drawButton(startRect, "Start Match", rl.Color{R: 46, G: 155, B: 92, A: 255}, rl.Color{R: 62, G: 180, B: 110, A: 255}, rl.RayWhite, 24) {
		a.startMatchFromLobby()
	}

	analyzeRect := rl.Rectangle{X: cx - 184, Y: startRect.Y + 66, Width: 178, Height: 42}
	if drawButton(analyzeRect, "Analyze Replay", rl.Color{R: 50, G: 85, B: 145, A: 255}, rl.Color{R: 68, G: 110, B: 178, A: 255}, rl.RayWhite, 20) {
		a.startAnalysis()
	}
	helpRect := rl.Rectangle{X: cx + 6, Y: analyzeRect.Y, Width: 178, Height: 42}
	if drawButton(helpRect, "How to Play", btnBg, btnHover, rl.RayWhite, 20) {
		a.openTutorial()
	}
}

package ui

import (
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
)

type botStrengthPreset struct {
	Label        string
	Iterations   int
	ExplorationC float64
}

var botStrengthPresets = []botStrengthPreset{
	{Label: "Standard (140)", Iterations: 140, ExplorationC: 1.4},
	{Label: "Casual (45)", Iterations: 45, ExplorationC: 1.7},
	{Label: "Club (220)", Iterations: 220, ExplorationC: 1.35},
	{Label: "Master (400)", Iterations: 400, ExplorationC: 1.25},
}

func applySeatStrength(b bot.Bot, strengthIdx int) {
	applySeatConfig(b, seatOption{Strength: strengthIdx})
}

var botPersonalities = []struct {
	Label       string
	Personality bot.BotPersonality
}{
	{"Balanced", bot.PersonalityBalanced},
	{"Aggro", bot.PersonalityAggressive},
	{"Defend", bot.PersonalityDefensive},
}

func applySeatConfig(b bot.Bot, seat seatOption) {
	mcts, ok := b.(*bot.MCTSBot)
	if !ok {
		return
	}
	strengthIdx := seat.Strength
	if strengthIdx < 0 || strengthIdx >= len(botStrengthPresets) {
		strengthIdx = 0
	}
	p := botStrengthPresets[strengthIdx]
	mcts.Config.Iterations = p.Iterations
	mcts.Config.ExplorationC = p.ExplorationC

	pIdx := seat.Personality
	if pIdx < 0 || pIdx >= len(botPersonalities) {
		pIdx = 0
	}
	bot.ApplyPersonality(mcts.Model, botPersonalities[pIdx].Personality)
}

type seatOption struct {
	Kind        bot.SeatKind
	BotID       string
	Strength    int
	Personality int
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

	tw := measureText(label, fontSize)
	tx := int32(rect.X) + (int32(rect.Width)-tw)/2
	ty := int32(rect.Y) + (int32(rect.Height)-fontSize)/2
	drawText(label, tx, ty, fontSize, textCol)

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
		rl.Rectangle{X: panelX, Y: panelY, Width: panelW, Height: 832},
		0.04, 8, rl.Color{R: 34, G: 38, B: 46, A: 255},
	)

	title := "FOUR PLAYER CHESS"
	tw := measureText(title, 36)
	drawText(title, int32(cx)-tw/2, int32(panelY)+32, 36, rl.RayWhite)

	statsBtn := rl.Rectangle{X: panelX + 24, Y: panelY + 24, Width: 98, Height: 34}
	if drawButton(statsBtn, "Stats", rl.Color{R: 52, G: 58, B: 70, A: 255}, rl.Color{R: 72, G: 80, B: 96, A: 255}, rl.RayWhite, 16) && !a.settingsOpen {
		a.openStatsScreen()
	}

	settingsBtn := rl.Rectangle{X: panelX + panelW - 122, Y: panelY + 24, Width: 98, Height: 34}
	if drawButton(settingsBtn, "Settings", rl.Color{R: 52, G: 58, B: 70, A: 255}, rl.Color{R: 72, G: 80, B: 96, A: 255}, rl.RayWhite, 16) && !a.settingsOpen {
		a.settingsOpen = true
	}

	sub := "Local Multiplayer & Trainable Bots"
	sw := measureText(sub, 18)
	drawText(sub, int32(cx)-sw/2, int32(panelY)+78, 18, rl.Color{R: 170, G: 180, B: 195, A: 255})

	y := panelY + 130
	btnBg := rl.Color{R: 52, G: 58, B: 70, A: 255}
	btnHover := rl.Color{R: 72, G: 80, B: 96, A: 255}
	activeBg := rl.Color{R: 60, G: 130, B: 210, A: 255}
	activeHover := rl.Color{R: 75, G: 148, B: 230, A: 255}

	// Mode selector
	drawText("Game Mode", int32(panelX)+40, int32(y)+10, 20, rl.RayWhite)
	for m := game.Mode(0); m <= game.ModeTeams; m++ {
		bx := panelX + 240 + float32(m)*200
		bg, hv := btnBg, btnHover
		if a.lobby.Mode == m {
			bg, hv = activeBg, activeHover
		}
		if drawButton(rl.Rectangle{X: bx, Y: y, Width: 185, Height: 42}, m.String(), bg, hv, rl.RayWhite, 18) && !a.settingsOpen {
			a.lobby.Mode = m
			a.saveLobbyConfig()
		}
	}
	y += 66

	// Time control selector
	drawText("Time Control", int32(panelX)+40, int32(y)+10, 20, rl.RayWhite)
	if a.settings.DisableTimers {
		drawText("Disabled in Settings (Untimed)", int32(panelX)+240, int32(y)+12, 18, rl.Color{R: 235, G: 195, B: 95, A: 255})
	} else {
		for i, tc := range lobbyTimeControls {
			bx := panelX + 240 + float32(i)*82
			bg, hv := btnBg, btnHover
			if a.lobby.TimeIndex == i {
				bg, hv = activeBg, activeHover
			}
			if drawButton(rl.Rectangle{X: bx, Y: y, Width: 76, Height: 42}, tc.Label, bg, hv, rl.RayWhite, 16) && !a.settingsOpen {
				a.lobby.TimeIndex = i
				a.saveLobbyConfig()
			}
		}
	}
	y += 66

	// Board theme selector
	drawText("Board Theme", int32(panelX)+40, int32(y)+10, 20, rl.RayWhite)
	for i, th := range boardThemes {
		bx := panelX + 240 + float32(i)*135
		bg, hv := btnBg, btnHover
		if a.lobby.ThemeIdx == i {
			bg, hv = activeBg, activeHover
		}
		if drawButton(rl.Rectangle{X: bx, Y: y, Width: 125, Height: 42}, th.Name, bg, hv, rl.RayWhite, 18) && !a.settingsOpen {
			a.lobby.ThemeIdx = i
			a.settings.ThemeIdx = i
			a.saveAndApplySettings()
		}
	}
	y += 84

	// Seat assignments
	drawText("Player Seats (Click to toggle Human / Bot)", int32(panelX)+40, int32(y), 20, rl.RayWhite)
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
		drawText(seatTitle, int32(rowRect.X)+52, int32(rowRect.Y)+16, 20, rl.RayWhite)

		label := "Human (Local)"
		tBg := rl.Color{R: 46, G: 138, B: 86, A: 255}
		tHv := rl.Color{R: 60, G: 160, B: 102, A: 255}
		specs := bot.List()
		isMCTS := false
		if a.lobby.Seats[p].Kind == bot.SeatBot {
			botName := a.lobby.Seats[p].BotID
			for _, sp := range specs {
				if sp.ID == a.lobby.Seats[p].BotID {
					botName = sp.Name
					isMCTS = sp.Tier >= 1
					break
				}
			}
			label = "Bot: " + botName
			tBg = rl.Color{R: 130, G: 85, B: 175, A: 255}
			tHv = rl.Color{R: 152, G: 104, B: 200, A: 255}
		}

		toggleW := float32(250)
		toggleX := rowRect.X + rowRect.Width - 265
		if isMCTS {
			toggleW = 185
			toggleX = rowRect.X + rowRect.Width - 395
			sIdx := a.lobby.Seats[p].Strength
			if sIdx < 0 || sIdx >= len(botStrengthPresets) {
				sIdx = 0
			}
			strRect := rl.Rectangle{X: toggleX + toggleW + 6, Y: rowRect.Y + 8, Width: 112, Height: 38}
			if drawButton(strRect, botStrengthPresets[sIdx].Label, rl.Color{R: 58, G: 98, B: 145, A: 255}, rl.Color{R: 76, G: 122, B: 178, A: 255}, rl.RayWhite, 13) && !a.settingsOpen {
				a.lobby.Seats[p].Strength = (sIdx + 1) % len(botStrengthPresets)
				a.saveLobbyConfig()
			}
			pIdx := a.lobby.Seats[p].Personality
			if pIdx < 0 || pIdx >= len(botPersonalities) {
				pIdx = 0
			}
			pBg := rl.Color{R: 62, G: 72, B: 88, A: 255}
			pHv := rl.Color{R: 82, G: 94, B: 114, A: 255}
			switch botPersonalities[pIdx].Personality {
			case bot.PersonalityAggressive:
				pBg = rl.Color{R: 155, G: 64, B: 64, A: 255}
				pHv = rl.Color{R: 185, G: 80, B: 80, A: 255}
			case bot.PersonalityDefensive:
				pBg = rl.Color{R: 46, G: 125, B: 112, A: 255}
				pHv = rl.Color{R: 62, G: 152, B: 136, A: 255}
			}
			persRect := rl.Rectangle{X: strRect.X + strRect.Width + 6, Y: rowRect.Y + 8, Width: 74, Height: 38}
			if drawButton(persRect, botPersonalities[pIdx].Label, pBg, pHv, rl.RayWhite, 13) && !a.settingsOpen {
				a.lobby.Seats[p].Personality = (pIdx + 1) % len(botPersonalities)
				a.saveLobbyConfig()
			}
		}

		toggleRect := rl.Rectangle{X: toggleX, Y: rowRect.Y + 8, Width: toggleW, Height: 38}
		if drawButton(toggleRect, label, tBg, tHv, rl.RayWhite, 15) && !a.settingsOpen {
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
			a.saveLobbyConfig()
		}
		y += 66
	}

	y += 26
	startRect := rl.Rectangle{X: cx - 311, Y: y, Width: 198, Height: 56}
	if drawButton(startRect, "Start Match", rl.Color{R: 46, G: 155, B: 92, A: 255}, rl.Color{R: 62, G: 180, B: 110, A: 255}, rl.RayWhite, 21) && !a.settingsOpen {
		a.startMatchFromLobby()
	}
	gauntletRect := rl.Rectangle{X: startRect.X + 212, Y: y, Width: 198, Height: 56}
	if drawButton(gauntletRect, "Gauntlet (4G)", rl.Color{R: 150, G: 102, B: 44, A: 255}, rl.Color{R: 182, G: 126, B: 56, A: 255}, rl.RayWhite, 20) && !a.settingsOpen {
		a.startGauntletFromLobby()
	}
	netRect := rl.Rectangle{X: gauntletRect.X + 212, Y: y, Width: 198, Height: 56}
	if drawButton(netRect, "LAN / Online", rl.Color{R: 50, G: 110, B: 175, A: 255}, rl.Color{R: 68, G: 135, B: 205, A: 255}, rl.RayWhite, 20) && !a.settingsOpen {
		a.startNetplayScreen()
	}

	analyzeRect := rl.Rectangle{X: cx - 311, Y: startRect.Y + 66, Width: 118, Height: 42}
	if drawButton(analyzeRect, "Analyze", rl.Color{R: 50, G: 85, B: 145, A: 255}, rl.Color{R: 68, G: 110, B: 178, A: 255}, rl.RayWhite, 16) && !a.settingsOpen {
		a.startAnalysis()
	}
	resumeRect := rl.Rectangle{X: analyzeRect.X + 126, Y: analyzeRect.Y, Width: 118, Height: 42}
	if drawButton(resumeRect, "Resume", btnBg, btnHover, rl.RayWhite, 16) && !a.settingsOpen {
		a.resumeMatch()
	}
	puzzlesRect := rl.Rectangle{X: resumeRect.X + 126, Y: analyzeRect.Y, Width: 118, Height: 42}
	if drawButton(puzzlesRect, "Puzzles", rl.Color{R: 130, G: 86, B: 42, A: 255}, rl.Color{R: 160, G: 108, B: 54, A: 255}, rl.RayWhite, 16) && !a.settingsOpen {
		a.startPuzzles()
	}
	sandboxRect := rl.Rectangle{X: puzzlesRect.X + 126, Y: analyzeRect.Y, Width: 118, Height: 42}
	if drawButton(sandboxRect, "Board Editor", rl.Color{R: 86, G: 72, B: 135, A: 255}, rl.Color{R: 108, G: 92, B: 165, A: 255}, rl.RayWhite, 15) && !a.settingsOpen {
		a.startSandbox()
	}
	helpRect := rl.Rectangle{X: sandboxRect.X + 126, Y: analyzeRect.Y, Width: 118, Height: 42}
	if drawButton(helpRect, "How to Play", btnBg, btnHover, rl.RayWhite, 16) && !a.settingsOpen {
		a.openTutorial()
	}
	if a.lobbyStatus != "" {
		width := measureText(a.lobbyStatus, 16)
		drawText(a.lobbyStatus, int32(cx)-width/2, int32(analyzeRect.Y)+54, 16, rl.LightGray)
	}
	if a.settingsOpen {
		a.drawSettingsModal()
	}
}

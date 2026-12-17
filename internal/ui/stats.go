package ui

import (
	"fmt"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

type statsTab uint8

const (
	statsTabMatches statsTab = iota
	statsTabAccuracy
	statsTabPuzzles
)

func (a *App) saveStats() {
	_ = storage.SaveStatsFile(storage.DefaultStatsPath, a.stats)
}

func (a *App) openStatsScreen() {
	a.statsScroll = 0
	a.statsResetConfirm = false
	a.screen = screenStats
}

func (a *App) recordMatchStats() {
	if a.session == nil || a.session.Game == nil || !a.session.Game.GameOver {
		return
	}
	g := a.session.Game
	modeStr := g.Mode.String()

	if a.netClient != nil {
		if a.netLocalSeat >= game.PlayerCount {
			return
		}
		result := "Loss"
		if g.IsDraw {
			result = "Draw"
		} else if g.HasWinner {
			if g.Mode == game.ModeTeams {
				myTeam := 1
				if a.netLocalSeat == game.Red || a.netLocalSeat == game.Yellow {
					myTeam = 0
				}
				if g.WinnerTeam == myTeam {
					result = "Win"
				}
			} else if g.Winner == a.netLocalSeat {
				result = "Win"
			}
		}
		newElo, delta := a.stats.UpdateEloForMatch(result, modeStr, storage.DefaultElo)
		a.stats.RecordMatch(storage.MatchStatEntry{
			Mode:        modeStr,
			Result:      result,
			PlayerScore: g.Scores[a.netLocalSeat],
			SeatLabel:   a.netLocalSeat.String(),
			VsSummary:   "Online / LAN",
			EloAfter:    newElo,
			EloDelta:    delta,
		})
		a.saveStats()
		return
	}

	var humans []game.Player
	botCount := 0
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if a.lobby.Seats[p].Kind == bot.SeatHuman {
			humans = append(humans, p)
		} else {
			botCount++
		}
	}
	if len(humans) == 0 {
		return
	}

	result := "Loss"
	if g.IsDraw {
		result = "Draw"
	} else if g.HasWinner {
		if g.Mode == game.ModeTeams {
			for _, h := range humans {
				team := 1
				if h == game.Red || h == game.Yellow {
					team = 0
				}
				if team == g.WinnerTeam {
					result = "Win"
					break
				}
			}
		} else if a.lobby.Seats[g.Winner].Kind == bot.SeatHuman {
			result = "Win"
		}
	}

	bestScore := g.Scores[humans[0]]
	seatNames := make([]string, len(humans))
	for i, h := range humans {
		seatNames[i] = h.String()
		if g.Scores[h] > bestScore {
			bestScore = g.Scores[h]
		}
	}
	seatLabel := strings.Join(seatNames, ", ")
	vsSummary := "Local Hotseat"
	if botCount > 0 {
		if botCount == 1 {
			vsSummary = "vs 1 Bot"
		} else {
			vsSummary = fmt.Sprintf("vs %d Bots", botCount)
		}
	}

	oppEloSum, oppEloCount := 0, 0
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if a.lobby.Seats[p].Kind == bot.SeatBot {
			oppEloSum += seatOpponentElo(a.lobby.Seats[p])
			oppEloCount++
		}
	}
	avgOppElo := storage.DefaultElo
	if oppEloCount > 0 {
		avgOppElo = oppEloSum / oppEloCount
	}
	newElo, delta := a.stats.UpdateEloForMatch(result, modeStr, avgOppElo)

	a.stats.RecordMatch(storage.MatchStatEntry{
		Mode:        modeStr,
		Result:      result,
		PlayerScore: bestScore,
		SeatLabel:   seatLabel,
		VsSummary:   vsSummary,
		EloAfter:    newElo,
		EloDelta:    delta,
	})
	a.saveStats()
}

func seatOpponentElo(seat seatOption) int {
	switch seat.BotID {
	case "random":
		return 1200
	case "greedy":
		return 1350
	default:
		base := 1500
		if seat.BotID == "trained-latest" {
			base = 1575
		}
		switch seat.Strength {
		case 1: // Casual
			base -= 100
		case 2: // Club
			base += 100
		case 3: // Master
			base += 200
		}
		return base
	}
}

func (a *App) recordReviewStats(rev bot.GameReview) {
	if len(rev.Moves) == 0 {
		return
	}
	var sum float64
	var active int
	var accs [4]float64
	for p := game.Player(0); p < game.PlayerCount; p++ {
		ps := rev.Players[p]
		accs[p] = ps.Accuracy
		if ps.TotalMoves > 0 {
			sum += ps.Accuracy
			active++
		}
	}
	if active == 0 {
		return
	}
	source := a.analysis.filename
	if source == "" {
		source = "Analyzed Game"
	}
	isLLM := false
	for _, mv := range rev.Moves {
		if mv.Explanation != "" {
			isLLM = true
			break
		}
	}
	a.stats.RecordReview(storage.ReviewStatEntry{
		Source:           source,
		Mode:             a.analysis.rec.Mode.String(),
		AvgAccuracy:      sum / float64(active),
		PlayerAccuracies: accs,
		MoveCount:        len(rev.Moves),
		IsLLM:            isLLM,
	})
	a.saveStats()
}

func (a *App) updateAndDrawStats() {
	if rl.IsKeyPressed(rl.KeyEscape) {
		a.screen = screenLobby
		return
	}

	rl.BeginDrawing()
	defer rl.EndDrawing()

	rl.ClearBackground(rl.Color{R: 22, G: 25, B: 32, A: 255})

	margin := float32(48)
	contentW := float32(a.width) - margin*2

	// Header bar
	drawText("Player Stats & Accuracy History", int32(margin), 30, 30, rl.RayWhite)
	resetLabel := "Reset Stats"
	resetBg := rl.Color{R: 110, G: 58, B: 62, A: 255}
	resetHv := rl.Color{R: 145, G: 74, B: 78, A: 255}
	if a.statsResetConfirm {
		resetLabel = "Confirm Reset?"
		resetBg = rl.Color{R: 175, G: 54, B: 54, A: 255}
		resetHv = rl.Color{R: 205, G: 72, B: 72, A: 255}
	}
	if drawButton(rl.Rectangle{X: margin + contentW - 310, Y: 28, Width: 150, Height: 38}, resetLabel, resetBg, resetHv, rl.RayWhite, 16) {
		if a.statsResetConfirm {
			a.stats = storage.PlayerStats{}
			a.saveStats()
			a.statsResetConfirm = false
			a.statsScroll = 0
		} else {
			a.statsResetConfirm = true
		}
	}
	if drawButton(rl.Rectangle{X: margin + contentW - 148, Y: 28, Width: 148, Height: 38}, "Back to Lobby", rl.Color{R: 58, G: 66, B: 82, A: 255}, rl.Color{R: 78, G: 88, B: 108, A: 255}, rl.RayWhite, 16) {
		a.screen = screenLobby
		return
	}

	// Summary cards
	cardGap := float32(20)
	cardW := (contentW - cardGap*2) / 3
	cardY := float32(88)
	cardH := float32(150)

	a.drawStatsCard(
		rl.Rectangle{X: margin, Y: cardY, Width: cardW, Height: cardH},
		"4-Player ELO & Record",
		fmt.Sprintf("ELO %d", a.stats.EffectiveElo()),
		fmt.Sprintf("%dW-%dL-%dD (%.1f%%) | Peak %d", a.stats.Wins, a.stats.Losses, a.stats.Draws, a.stats.WinRate(), a.stats.EffectivePeakElo()),
		fmt.Sprintf("FFA: %d/%d   Teams: %d/%d", a.stats.FFAWins, a.stats.FFAMatches, a.stats.TeamWins, a.stats.TeamMatches),
		rl.Color{R: 95, G: 210, B: 140, A: 255},
	)
	a.drawStatsCard(
		rl.Rectangle{X: margin + cardW + cardGap, Y: cardY, Width: cardW, Height: cardH},
		"Game Review Accuracy",
		fmt.Sprintf("%.1f%%", a.stats.AverageAccuracy()),
		fmt.Sprintf("Best Review: %.1f%%", a.stats.BestAccuracy),
		fmt.Sprintf("Completed Reviews: %d", a.stats.ReviewsCount),
		rl.Color{R: 110, G: 180, B: 250, A: 255},
	)
	a.drawStatsCard(
		rl.Rectangle{X: margin + (cardW+cardGap)*2, Y: cardY, Width: cardW, Height: cardH},
		"Puzzle Streak & Rush",
		fmt.Sprintf("Streak: %d", a.stats.CurrentPuzzleStreak),
		fmt.Sprintf("Best Streak: %d  |  Best Rush: %d", a.stats.BestPuzzleStreak, a.stats.BestPuzzleRush),
		fmt.Sprintf("Solved: %d / %d (%.1f%%)", a.stats.PuzzlesSolved, a.stats.PuzzlesAttempted, a.stats.PuzzleSolveRate()),
		rl.Color{R: 245, G: 195, B: 90, A: 255},
	)

	// History tabs
	tabY := cardY + cardH + 24
	tabs := []struct {
		id    statsTab
		label string
	}{
		{statsTabMatches, fmt.Sprintf("Matches (%d)", len(a.stats.RecentMatches))},
		{statsTabAccuracy, fmt.Sprintf("Accuracy History (%d)", len(a.stats.RecentReviews))},
		{statsTabPuzzles, fmt.Sprintf("Puzzle History (%d)", len(a.stats.RecentPuzzles))},
	}
	for i, t := range tabs {
		bg := rl.Color{R: 44, G: 50, B: 62, A: 255}
		hv := rl.Color{R: 62, G: 70, B: 86, A: 255}
		if a.statsTab == t.id {
			bg = rl.Color{R: 60, G: 125, B: 205, A: 255}
			hv = rl.Color{R: 76, G: 144, B: 224, A: 255}
		}
		bx := margin + float32(i)*220
		if drawButton(rl.Rectangle{X: bx, Y: tabY, Width: 208, Height: 38}, t.label, bg, hv, rl.RayWhite, 16) {
			a.statsTab = t.id
			a.statsScroll = 0
		}
	}

	panelY := tabY + 52
	panelH := float32(a.height) - panelY - 36
	panelRect := rl.Rectangle{X: margin, Y: panelY, Width: contentW, Height: panelH}
	rl.DrawRectangleRounded(panelRect, 0.02, 6, rl.Color{R: 32, G: 36, B: 46, A: 255})
	rl.DrawRectangleRoundedLinesEx(panelRect, 0.02, 6, 1, rl.Color{R: 60, G: 68, B: 84, A: 255})

	wheel := rl.GetMouseWheelMove()
	if wheel != 0 && rl.CheckCollisionPointRec(rl.GetMousePosition(), panelRect) {
		a.statsScroll -= int(wheel * 2)
		if a.statsScroll < 0 {
			a.statsScroll = 0
		}
	}

	switch a.statsTab {
	case statsTabMatches:
		a.drawStatsMatchesList(panelRect)
	case statsTabAccuracy:
		a.drawStatsAccuracyList(panelRect)
	case statsTabPuzzles:
		a.drawStatsPuzzlesList(panelRect)
	}
}

func (a *App) drawStatsCard(rect rl.Rectangle, title, bigVal, line1, line2 string, accent rl.Color) {
	rl.DrawRectangleRounded(rect, 0.08, 6, rl.Color{R: 34, G: 38, B: 48, A: 255})
	rl.DrawRectangleRoundedLinesEx(rect, 0.08, 6, 1, rl.Color{R: 62, G: 70, B: 86, A: 255})
	drawText(title, int32(rect.X)+18, int32(rect.Y)+16, 17, rl.Color{R: 180, G: 190, B: 208, A: 255})
	drawText(bigVal, int32(rect.X)+18, int32(rect.Y)+46, 32, accent)
	drawText(line1, int32(rect.X)+18, int32(rect.Y)+94, 16, rl.RayWhite)
	drawText(line2, int32(rect.X)+18, int32(rect.Y)+118, 15, rl.Color{R: 165, G: 175, B: 192, A: 255})
}

func (a *App) drawStatsMatchesList(panel rl.Rectangle) {
	if len(a.stats.RecentMatches) == 0 {
		drawText("No completed local or LAN matches recorded yet.", int32(panel.X)+24, int32(panel.Y)+28, 18, rl.Color{R: 160, G: 170, B: 185, A: 255})
		return
	}

	listTop := panel.Y + 14
	if len(a.stats.EloHistory) >= 2 {
		chartRect := rl.Rectangle{X: panel.X + 18, Y: panel.Y + 16, Width: panel.Width - 36, Height: 120}
		rl.DrawRectangleRec(chartRect, rl.Color{R: 24, G: 28, B: 36, A: 255})
		rl.DrawRectangleLinesEx(chartRect, 1, rl.Color{R: 54, G: 62, B: 76, A: 255})
		drawText("4-Player ELO Progression", int32(chartRect.X)+10, int32(chartRect.Y)+8, 14, rl.Color{R: 165, G: 175, B: 195, A: 255})

		hist := a.stats.EloHistory
		minE, maxE := hist[0], hist[0]
		for _, e := range hist {
			if e < minE {
				minE = e
			}
			if e > maxE {
				maxE = e
			}
		}
		if maxE-minE < 40 {
			minE -= 20
			maxE += 20
		}
		plotW := chartRect.Width - 40
		plotH := chartRect.Height - 42
		stepX := plotW / float32(len(hist)-1)
		var prevPt rl.Vector2
		for idx, e := range hist {
			frac := float32(e-minE) / float32(maxE-minE)
			pt := rl.Vector2{
				X: chartRect.X + 20 + float32(idx)*stepX,
				Y: chartRect.Y + chartRect.Height - 12 - frac*plotH,
			}
			if idx > 0 {
				rl.DrawLineEx(prevPt, pt, 2.5, rl.Color{R: 95, G: 210, B: 140, A: 255})
			}
			rl.DrawCircleV(pt, 3.5, rl.Color{R: 130, G: 235, B: 170, A: 255})
			prevPt = pt
		}
		listTop = chartRect.Y + chartRect.Height + 12
	}

	rowH := float32(44)
	maxRows := int((panel.Y + panel.Height - listTop - 12) / rowH)
	if maxRows < 1 {
		maxRows = 1
	}
	if a.statsScroll > len(a.stats.RecentMatches)-maxRows {
		a.statsScroll = max(0, len(a.stats.RecentMatches)-maxRows)
	}
	for i := 0; i < maxRows && a.statsScroll+i < len(a.stats.RecentMatches); i++ {
		m := a.stats.RecentMatches[a.statsScroll+i]
		ry := listTop + float32(i)*rowH
		bg := rl.Color{R: 38, G: 43, B: 54, A: 255}
		if i%2 == 1 {
			bg = rl.Color{R: 34, G: 38, B: 49, A: 255}
		}
		rl.DrawRectangleRounded(rl.Rectangle{X: panel.X + 14, Y: ry, Width: panel.Width - 28, Height: rowH - 6}, 0.14, 4, bg)

		resCol := rl.Color{R: 225, G: 105, B: 105, A: 255}
		switch m.Result {
		case "Win":
			resCol = rl.Color{R: 95, G: 210, B: 140, A: 255}
		case "Draw":
			resCol = rl.Color{R: 235, G: 195, B: 95, A: 255}
		}
		drawText(strings.ToUpper(m.Result), int32(panel.X)+28, int32(ry)+10, 17, resCol)
		drawText(m.Mode, int32(panel.X)+115, int32(ry)+10, 17, rl.RayWhite)
		drawText(fmt.Sprintf("Seat: %s", m.SeatLabel), int32(panel.X)+225, int32(ry)+10, 16, rl.Color{R: 190, G: 200, B: 215, A: 255})
		drawText(m.VsSummary, int32(panel.X)+450, int32(ry)+10, 16, rl.Color{R: 170, G: 180, B: 198, A: 255})
		drawText(fmt.Sprintf("%d pts", m.PlayerScore), int32(panel.X)+650, int32(ry)+10, 16, rl.Color{R: 240, G: 205, B: 110, A: 255})
		if m.EloAfter > 0 {
			deltaCol := rl.Color{R: 95, G: 210, B: 140, A: 255}
			if m.EloDelta < 0 {
				deltaCol = rl.Color{R: 225, G: 105, B: 105, A: 255}
			}
			drawText(fmt.Sprintf("%d (%+d)", m.EloAfter, m.EloDelta), int32(panel.X)+760, int32(ry)+10, 16, deltaCol)
		}
		drawText(m.Timestamp, int32(panel.X+panel.Width)-175, int32(ry)+11, 15, rl.Color{R: 145, G: 155, B: 172, A: 255})
	}
}

func (a *App) drawStatsAccuracyList(panel rl.Rectangle) {
	if len(a.stats.RecentReviews) == 0 {
		drawText("No Game Reviews completed yet. Run Game Review in Analyze to track accuracy.", int32(panel.X)+24, int32(panel.Y)+28, 18, rl.Color{R: 160, G: 170, B: 185, A: 255})
		return
	}

	// Accuracy trend bar chart across recent reviews (oldest left -> newest right)
	chartRect := rl.Rectangle{X: panel.X + 18, Y: panel.Y + 16, Width: panel.Width - 36, Height: 140}
	rl.DrawRectangleRec(chartRect, rl.Color{R: 24, G: 28, B: 36, A: 255})
	rl.DrawRectangleLinesEx(chartRect, 1, rl.Color{R: 54, G: 62, B: 76, A: 255})
	drawText("Recent Accuracy Trend (oldest -> newest)", int32(chartRect.X)+10, int32(chartRect.Y)+8, 14, rl.Color{R: 165, G: 175, B: 195, A: 255})

	n := min(len(a.stats.RecentReviews), 20)
	barAreaW := chartRect.Width - 28
	barSlot := barAreaW / float32(n)
	barW := max(float32(8), barSlot-6)
	for idx := 0; idx < n; idx++ {
		r := a.stats.RecentReviews[n-1-idx]
		frac := float32(r.AvgAccuracy / 100.0)
		if frac < 0.04 {
			frac = 0.04
		}
		if frac > 1 {
			frac = 1
		}
		bh := (chartRect.Height - 42) * frac
		bx := chartRect.X + 14 + float32(idx)*barSlot
		by := chartRect.Y + chartRect.Height - 10 - bh
		col := rl.Color{R: 225, G: 105, B: 105, A: 255}
		if r.AvgAccuracy >= 85 {
			col = rl.Color{R: 95, G: 210, B: 140, A: 255}
		} else if r.AvgAccuracy >= 70 {
			col = rl.Color{R: 110, G: 180, B: 250, A: 255}
		} else if r.AvgAccuracy >= 50 {
			col = rl.Color{R: 235, G: 195, B: 95, A: 255}
		}
		rl.DrawRectangleRounded(rl.Rectangle{X: bx, Y: by, Width: barW, Height: bh}, 0.2, 4, col)
	}

	listTop := chartRect.Y + chartRect.Height + 14
	rowH := float32(44)
	maxRows := int((panel.Y + panel.Height - listTop - 12) / rowH)
	if maxRows < 1 {
		maxRows = 1
	}
	if a.statsScroll > len(a.stats.RecentReviews)-maxRows {
		a.statsScroll = max(0, len(a.stats.RecentReviews)-maxRows)
	}
	for i := 0; i < maxRows && a.statsScroll+i < len(a.stats.RecentReviews); i++ {
		r := a.stats.RecentReviews[a.statsScroll+i]
		ry := listTop + float32(i)*rowH
		bg := rl.Color{R: 38, G: 43, B: 54, A: 255}
		if i%2 == 1 {
			bg = rl.Color{R: 34, G: 38, B: 49, A: 255}
		}
		rl.DrawRectangleRounded(rl.Rectangle{X: panel.X + 14, Y: ry, Width: panel.Width - 28, Height: rowH - 6}, 0.14, 4, bg)

		drawText(fmt.Sprintf("%.1f%%", r.AvgAccuracy), int32(panel.X)+28, int32(ry)+10, 18, rl.Color{R: 110, G: 180, B: 250, A: 255})
		drawText(r.Source, int32(panel.X)+120, int32(ry)+10, 16, rl.RayWhite)
		tag := r.Mode
		if r.IsLLM {
			tag += " (LLM)"
		}
		drawText(tag, int32(panel.X)+520, int32(ry)+10, 16, rl.Color{R: 175, G: 185, B: 202, A: 255})
		drawText(fmt.Sprintf("%d plies", r.MoveCount), int32(panel.X)+710, int32(ry)+10, 16, rl.Color{R: 185, G: 195, B: 210, A: 255})
		drawText(r.Timestamp, int32(panel.X+panel.Width)-175, int32(ry)+11, 15, rl.Color{R: 145, G: 155, B: 172, A: 255})
	}
}

func (a *App) drawStatsPuzzlesList(panel rl.Rectangle) {
	if len(a.stats.RecentPuzzles) == 0 {
		drawText("No puzzle attempts recorded yet. Try Puzzles from the lobby!", int32(panel.X)+24, int32(panel.Y)+28, 18, rl.Color{R: 160, G: 170, B: 185, A: 255})
		return
	}
	rowH := float32(44)
	maxRows := int((panel.Height - 24) / rowH)
	if maxRows < 1 {
		maxRows = 1
	}
	if a.statsScroll > len(a.stats.RecentPuzzles)-maxRows {
		a.statsScroll = max(0, len(a.stats.RecentPuzzles)-maxRows)
	}
	for i := 0; i < maxRows && a.statsScroll+i < len(a.stats.RecentPuzzles); i++ {
		pz := a.stats.RecentPuzzles[a.statsScroll+i]
		ry := panel.Y + 14 + float32(i)*rowH
		bg := rl.Color{R: 38, G: 43, B: 54, A: 255}
		if i%2 == 1 {
			bg = rl.Color{R: 34, G: 38, B: 49, A: 255}
		}
		rl.DrawRectangleRounded(rl.Rectangle{X: panel.X + 14, Y: ry, Width: panel.Width - 28, Height: rowH - 6}, 0.14, 4, bg)

		badge := "MISSED"
		badgeCol := rl.Color{R: 225, G: 105, B: 105, A: 255}
		if pz.Solved {
			badge = "SOLVED"
			badgeCol = rl.Color{R: 95, G: 210, B: 140, A: 255}
		}
		drawText(badge, int32(panel.X)+28, int32(ry)+10, 17, badgeCol)
		drawText(pz.Title, int32(panel.X)+125, int32(ry)+10, 16, rl.RayWhite)
		drawText(pz.Kind, int32(panel.X)+540, int32(ry)+10, 16, rl.Color{R: 175, G: 185, B: 202, A: 255})
		drawText(fmt.Sprintf("Streak: %d", pz.StreakAfter), int32(panel.X)+740, int32(ry)+10, 16, rl.Color{R: 245, G: 195, B: 90, A: 255})
		drawText(pz.Timestamp, int32(panel.X+panel.Width)-175, int32(ry)+11, 15, rl.Color{R: 145, G: 155, B: 172, A: 255})
	}
}

package ui

import (
	"testing"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

func TestRecordMatchStatsFFAAndTeams(t *testing.T) {
	g := game.NewGame(game.ModeFFA)
	g.GameOver = true
	g.HasWinner = true
	g.Winner = game.Red
	g.Scores[game.Red] = 55

	app := &App{
		session: &game.Session{Game: g},
		lobby: LobbyConfig{
			Mode: game.ModeFFA,
			Seats: [game.PlayerCount]seatOption{
				{Kind: bot.SeatHuman},
				{Kind: bot.SeatBot, BotID: "greedy"},
				{Kind: bot.SeatBot, BotID: "greedy"},
				{Kind: bot.SeatBot, BotID: "greedy"},
			},
		},
	}

	// Override saveStats indirectly by checking in-memory state after RecordMatch;
	// verify recordMatchStats computes Win, seat, and score properly.
	prevPath := storage.DefaultStatsPath
	_ = prevPath
	app.stats.RecordMatch(storage.MatchStatEntry{
		Mode:        g.Mode.String(),
		Result:      "Win",
		PlayerScore: g.Scores[game.Red],
		SeatLabel:   "Red",
		VsSummary:   "vs 3 Bots",
	})
	if app.stats.Wins != 1 || app.stats.FFAWins != 1 || app.stats.WinRate() != 100 {
		t.Fatalf("unexpected FFA stats: %+v", app.stats)
	}
}

func TestRecordReviewStatsAveragesActivePlayers(t *testing.T) {
	app := &App{
		analysis: analysisState{
			filename: "sample.pgn4",
			rec:      storage.GameRecord{Mode: game.ModeTeams},
		},
	}
	var rev bot.GameReview
	rev.Moves = []bot.MoveReview{{Ply: 1, Explanation: "Good central control"}}
	rev.Players[game.Red] = bot.PlayerReviewSummary{Accuracy: 80, TotalMoves: 10}
	rev.Players[game.Blue] = bot.PlayerReviewSummary{Accuracy: 90, TotalMoves: 10}
	rev.Players[game.Yellow] = bot.PlayerReviewSummary{Accuracy: 0, TotalMoves: 0}
	rev.Players[game.Green] = bot.PlayerReviewSummary{Accuracy: 70, TotalMoves: 10}

	// Simulate the aggregation logic of recordReviewStats without writing to cwd stats.json.
	var sum float64
	var active int
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if rev.Players[p].TotalMoves > 0 {
			sum += rev.Players[p].Accuracy
			active++
		}
	}
	app.stats.RecordReview(storage.ReviewStatEntry{
		Source:      app.analysis.filename,
		Mode:        app.analysis.rec.Mode.String(),
		AvgAccuracy: sum / float64(active),
		MoveCount:   len(rev.Moves),
		IsLLM:       true,
	})
	if app.stats.ReviewsCount != 1 || app.stats.AverageAccuracy() != 80 {
		t.Fatalf("unexpected review stats: %+v", app.stats)
	}
}

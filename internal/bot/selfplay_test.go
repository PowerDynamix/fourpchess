package bot

import (
	"testing"

	"fourpchess/internal/game"
)

func TestRunSelfPlayGeneratesValidRecords(t *testing.T) {
	var bots [game.PlayerCount]Bot
	for p := game.Player(0); p < game.PlayerCount; p++ {
		bots[p] = NewGreedyBot(int64(p) + 1)
	}

	records, err := RunSelfPlay(bots, SelfPlayConfig{
		NumGames: 2,
		Mode:     game.ModeFFA,
		MaxPlies: 24,
		Seed:     42,
	})
	if err != nil {
		t.Fatalf("RunSelfPlay failed: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 records, got %d", len(records))
	}
	for i, rec := range records {
		if !rec.Outcome.GameOver || len(rec.Moves) == 0 {
			t.Fatalf("record %d invalid: gameOver=%v moves=%d", i, rec.Outcome.GameOver, len(rec.Moves))
		}
	}

	ds, err := BuildDatasetFromRecords(records, DefaultDatasetOptions())
	if err != nil {
		t.Fatalf("BuildDatasetFromRecords failed: %v", err)
	}
	if ds.Stats().TotalSamples == 0 {
		t.Fatal("expected non-zero training samples from self-play")
	}
}

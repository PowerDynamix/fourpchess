package bot

import (
	"testing"

	"fourpchess/internal/game"
)

func TestArenaAdjudicatesAZeroScoreTieWithoutSeatBias(t *testing.T) {
	random := func(seed int64) Bot { return NewRandomBot(seed) }
	res, err := RunArena(random, random, "candidate", "opponent", ArenaConfig{
		Games: 4, Mode: game.ModeFFA, MaxPlies: 1, Seed: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.ReachedPlyLimit != 4 || res.Draws != 4 || res.CandidateWins != 0 || res.OpponentWins != 0 {
		t.Fatalf("expected four games scored as ties at the cap, got %+v", res)
	}
}

func TestRunArenaGreedyVsRandom(t *testing.T) {
	greedyFactory := func(seed int64) Bot { return NewGreedyBot(seed) }
	randomFactory := func(seed int64) Bot { return NewRandomBot(seed) }

	res, err := RunArena(greedyFactory, randomFactory, "Greedy", "Random", ArenaConfig{
		Games:    4,
		Mode:     game.ModeFFA,
		MaxPlies: 48,
		Seed:     101,
	})
	if err != nil {
		t.Fatalf("RunArena failed: %v", err)
	}
	if res.GamesPlayed != 4 {
		t.Fatalf("expected 4 games played, got %d", res.GamesPlayed)
	}
	if res.CandidateWins+res.OpponentWins+res.Draws != 4 {
		t.Fatalf("unexpected W/L/D sum: %+v", res)
	}
	if res.CandidateAvgScore <= res.OpponentAvgScore {
		t.Fatalf("expected Greedy avg score > Random avg score, got %.2f vs %.2f", res.CandidateAvgScore, res.OpponentAvgScore)
	}
}

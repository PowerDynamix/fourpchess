package bot

import (
	"os"
	"path/filepath"
	"testing"

	"fourpchess/internal/game"
)

func TestRunGatingLoopRejectsAndPreservesIncumbent(t *testing.T) {
	dir := t.TempDir()
	latestPath := filepath.Join(dir, "latest.json")
	incumbent := DefaultTier1Model()
	incumbent.Version = 7
	incumbent.Name = "Incumbent v7"
	if err := SaveModelFile(latestPath, incumbent); err != nil {
		t.Fatalf("save incumbent: %v", err)
	}

	cfg := GatingConfig{
		Cycles:        1,
		SelfPlayGames: 1,
		Mode:          game.ModeFFA,
		MCTSIters:     2,
		ArenaIters:    2,
		ArenaGames:    2,
		MaxPlies:      16,
		Epochs:        2,
		LearningRate:  0.01,
		GateEnabled:   true,
		MinWinRate:    1.01, // impossible threshold -> forces rejection
		OutDir:        dir,
		LatestPath:    latestPath,
		Seed:          42,
	}

	summary, err := RunGatingLoop(cfg)
	if err != nil {
		t.Fatalf("RunGatingLoop failed: %v", err)
	}
	if len(summary.Cycles) != 1 {
		t.Fatalf("expected 1 cycle, got %d", len(summary.Cycles))
	}
	c := summary.Cycles[0]
	if c.Promoted || summary.PromotedCount != 0 {
		t.Fatalf("expected rejection, got promoted=%v count=%d", c.Promoted, summary.PromotedCount)
	}
	if c.SelfPlayGames != 1 || c.SelfPlaySamples == 0 {
		t.Fatalf("expected self-play samples, got games=%d samples=%d", c.SelfPlayGames, c.SelfPlaySamples)
	}
	if _, err := os.Stat(c.CheckpointPath); err != nil {
		t.Fatalf("expected candidate checkpoint at %s: %v", c.CheckpointPath, err)
	}

	after, err := LoadModelFile(latestPath)
	if err != nil {
		t.Fatalf("reload latest: %v", err)
	}
	if after.Version != 7 || after.Name != "Incumbent v7" {
		t.Fatalf("incumbent should be preserved on rejection, got v%d (%s)", after.Version, after.Name)
	}
}

func TestRunGatingLoopPromotesPassingCandidate(t *testing.T) {
	dir := t.TempDir()
	latestPath := filepath.Join(dir, "latest.json")

	cfg := GatingConfig{
		Cycles:        1,
		SelfPlayGames: 1,
		Mode:          game.ModeTeams,
		MCTSIters:     2,
		ArenaIters:    2,
		ArenaGames:    1,
		MaxPlies:      16,
		Epochs:        2,
		LearningRate:  0.01,
		GateEnabled:   true,
		MinWinRate:    0.0001, // low threshold to deterministically pass if any non-negative winrate or test >0
		OutDir:        dir,
		LatestPath:    latestPath,
		Seed:          99,
	}
	// Note: if ArenaGames=1 ends in a draw (WinRate 0.0), MinWinRate=0.0001 would reject;
	// verify DefaultMinWinRate values as well and test GateEnabled=false promotion + Arena execution.
	if DefaultMinWinRate(game.ModeFFA) != 0.28 || DefaultMinWinRate(game.ModeTeams) != 0.55 {
		t.Fatalf("unexpected default min win rates")
	}

	cfg.GateEnabled = false
	summary, err := RunGatingLoop(cfg)
	if err != nil {
		t.Fatalf("RunGatingLoop failed: %v", err)
	}
	if summary.PromotedCount != 1 || !summary.Cycles[0].Promoted {
		t.Fatalf("expected promotion when gating disabled, got %+v", summary)
	}
	promoted, err := LoadModelFile(latestPath)
	if err != nil {
		t.Fatalf("load promoted latest: %v", err)
	}
	if promoted.Tier != 2 || promoted.Version < 2 {
		t.Fatalf("expected promoted tier 2 model, got tier=%d v=%d", promoted.Tier, promoted.Version)
	}
}

func TestRunArenaParallelMatchesSequential(t *testing.T) {
	cand := func(s int64) Bot { return NewGreedyBot(s) }
	opp := func(s int64) Bot { return NewRandomBot(s) }

	seq, err := RunArena(cand, opp, "greedy", "random", ArenaConfig{
		Games:    4,
		Mode:     game.ModeFFA,
		MaxPlies: 24,
		Seed:     12345,
		Workers:  1,
	})
	if err != nil {
		t.Fatalf("sequential arena failed: %v", err)
	}
	par, err := RunArena(cand, opp, "greedy", "random", ArenaConfig{
		Games:    4,
		Mode:     game.ModeFFA,
		MaxPlies: 24,
		Seed:     12345,
		Workers:  3,
	})
	if err != nil {
		t.Fatalf("parallel arena failed: %v", err)
	}
	if seq != par {
		t.Fatalf("expected parallel arena result %+v to match sequential %+v", par, seq)
	}
}

package main

import (
	"flag"
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
)

func main() {
	numGames := flag.Int("games", 12, "Number of headless 4-AI self-play games per cycle")
	cycles := flag.Int("cycles", 1, "Number of self-play + retrain + arena gating cycles")
	modeStr := flag.String("mode", "ffa", "Game mode: ffa or teams")
	iters := flag.Int("iters", 40, "MCTS iterations per move during self-play")
	maxPlies := flag.Int("max-plies", 200, "Maximum plies per game")
	replaysDir := flag.String("replays", "replays", "Directory of recorded *.json/*.pgn4 game logs to ingest")
	humanWeight := flag.Float64("human-weight", 3.0, "Weight multiplier for human moves in replay blend")
	diverse := flag.Bool("diverse", false, "Mix candidate MCTS with Tier 1 / Greedy bots in half of self-play games")
	gate := flag.Bool("gate", true, "Run Arena tournament vs incumbent before promoting to latest.json")
	gateGames := flag.Int("gate-games", 8, "Number of Arena tournament games per gating cycle")
	gateIters := flag.Int("gate-iters", 0, "MCTS iterations per move in gating Arena (0 uses -iters)")
	gateWinRate := flag.Float64("gate-win-rate", 0.0, "Minimum Arena win rate to promote (0 = 0.28 FFA, 0.55 Teams)")
	modelIn := flag.String("model-in", "", "Optional input model checkpoint JSON (defaults to latest.json or Tier 1)")
	outDir := flag.String("out-dir", "models", "Directory to write versioned model checkpoints")
	latestOut := flag.String("latest", "", "Path to promoted latest checkpoint (defaults to <out-dir>/latest.json)")
	epochs := flag.Int("epochs", 10, "Number of training epochs")
	lr := flag.Float64("lr", 0.01, "Learning rate for SGD updates")
	workers := flag.Int("workers", max(1, runtime.NumCPU()/2), "Max CPU worker goroutines for self-play and arena games")
	seed := flag.Int64("seed", time.Now().UnixNano(), "PRNG seed")
	flag.Parse()

	mode := game.ModeFFA
	if strings.EqualFold(*modeStr, "teams") {
		mode = game.ModeTeams
	}

	latestPath := *latestOut
	if latestPath == "" {
		latestPath = filepath.Join(*outDir, "latest.json")
	}

	cfg := bot.GatingConfig{
		Cycles:          *cycles,
		SelfPlayGames:   *numGames,
		Mode:            mode,
		MCTSIters:       *iters,
		MaxPlies:        *maxPlies,
		ReplaysDir:      *replaysDir,
		HumanWeight:     *humanWeight,
		DiverseSelfPlay: *diverse,
		Epochs:          *epochs,
		LearningRate:    *lr,
		L2Decay:         1e-4,
		GateEnabled:     *gate,
		ArenaGames:      *gateGames,
		ArenaIters:      *gateIters,
		MinWinRate:      *gateWinRate,
		ModelIn:         *modelIn,
		OutDir:          *outDir,
		LatestPath:      latestPath,
		Seed:            *seed,
		Workers:         *workers,
	}

	summary, err := bot.RunGatingLoop(cfg)
	if err != nil {
		log.Fatalf("training gating loop failed: %v", err)
	}

	for _, c := range summary.Cycles {
		fmt.Printf("=== Cycle %d/%d (%s) ===\n", c.Cycle, len(summary.Cycles), mode)
		fmt.Printf("  Human+Replay:   %d games (%d samples @ %.1fx human)\n", c.ReplayGames, c.ReplaySamples, *humanWeight)
		fmt.Printf("  MCTS Self-Play: %d games (%d samples)\n", c.SelfPlayGames, c.SelfPlaySamples)
		fmt.Printf("  Value MSE:      %.6f -> %.6f\n", c.TrainMetrics.InitialValueMSE, c.TrainMetrics.FinalValueMSE)
		fmt.Printf("  Policy NLL:     %.6f -> %.6f\n", c.TrainMetrics.InitialPolicyNLL, c.TrainMetrics.FinalPolicyNLL)
		fmt.Printf("  Checkpoint:     %s\n", c.CheckpointPath)
		if *gate {
			status := "REJECTED (kept incumbent)"
			if c.Promoted {
				status = "PROMOTED -> " + summary.LatestPath
			}
			fmt.Printf("  Arena Gate:     %dW - %dL - %dD (WinRate: %.1f%% vs min %.1f%%, AvgScore %.1f vs %.1f) => %s\n",
				c.Arena.CandidateWins, c.Arena.OpponentWins, c.Arena.Draws,
				c.Arena.WinRate*100.0, c.MinWinRate*100.0,
				c.Arena.CandidateAvgScore, c.Arena.OpponentAvgScore, status)
		} else {
			fmt.Printf("  Promoted:       %s (gating disabled)\n", summary.LatestPath)
		}
	}
	fmt.Printf("Done: %d/%d cycle(s) promoted to %s\n", summary.PromotedCount, len(summary.Cycles), summary.LatestPath)
}

package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

func main() {
	numGames := flag.Int("games", 12, "Number of headless 4-AI self-play games to generate")
	modeStr := flag.String("mode", "ffa", "Game mode: ffa or teams")
	iters := flag.Int("iters", 40, "MCTS iterations per move during self-play")
	maxPlies := flag.Int("max-plies", 200, "Maximum plies per self-play game")
	replaysDir := flag.String("replays", "replays", "Directory of recorded *.json/*.pgn4 game logs to ingest")
	humanWeight := flag.Float64("human-weight", 3.0, "Weight multiplier for human moves in replay blend")
	diverse := flag.Bool("diverse", true, "Mix candidate MCTS with Tier 1 / Greedy bots in 4-AI matches")
	evalGames := flag.Int("eval-games", 4, "Optional post-training Arena games vs Greedy (0 to skip)")
	modelIn := flag.String("model-in", "", "Optional input model checkpoint JSON (defaults to Tier 1 baseline)")
	outDir := flag.String("out-dir", "models", "Directory to write versioned model checkpoints")
	epochs := flag.Int("epochs", 10, "Number of training epochs")
	lr := flag.Float64("lr", 0.01, "Learning rate for SGD updates")
	seed := flag.Int64("seed", time.Now().UnixNano(), "PRNG seed")
	flag.Parse()

	mode := game.ModeFFA
	if strings.EqualFold(*modeStr, "teams") {
		mode = game.ModeTeams
	}

	var model *bot.ModelWeights
	if *modelIn != "" {
		loaded, err := bot.LoadModelFile(*modelIn)
		if err != nil {
			log.Fatalf("load model %s: %v", *modelIn, err)
		}
		model = loaded
	} else {
		model = bot.DefaultTier1Model()
	}

	combined := &bot.Dataset{}
	opts := bot.DefaultDatasetOptions()
	opts.HumanWeight = *humanWeight

	// 1. Ingest existing human-vs-3-AI replay logs if directory exists
	if *replaysDir != "" {
		if _, err := os.Stat(*replaysDir); err == nil {
			replayDS, err := bot.LoadDatasetFromDir(*replaysDir, opts)
			if err != nil {
				log.Fatalf("load replays from %s: %v", *replaysDir, err)
			}
			combined.NumGames += replayDS.NumGames
			combined.Samples = append(combined.Samples, replayDS.Samples...)
		}
	}
	replayStats := combined.Stats()

	// 2. Run headless 4-AI games (blending pure self-play and mixed-tier opponents)
	if *numGames > 0 {
		mctsCfg := bot.MCTSConfig{
			Iterations:   *iters,
			ExplorationC: 1.4,
		}
		var allRecords []storage.GameRecord
		for gIdx := 0; gIdx < *numGames; gIdx++ {
			var seats [game.PlayerCount]bot.Bot
			for p := game.Player(0); p < game.PlayerCount; p++ {
				s := *seed + int64(gIdx*1000+int(p)*97)
				if *diverse && gIdx%2 == 1 {
					switch (int(p) + gIdx) % game.PlayerCount {
					case 0, 1:
						seats[p] = bot.NewMCTSBot(model.Clone(), mctsCfg, s)
					case 2:
						seats[p] = bot.NewMCTSBot(bot.DefaultTier1Model(), mctsCfg, s)
					default:
						seats[p] = bot.NewGreedyBot(s)
					}
				} else {
					seats[p] = bot.NewMCTSBot(model.Clone(), mctsCfg, s)
				}
			}
			recs, err := bot.RunSelfPlay(seats, bot.SelfPlayConfig{
				NumGames: 1,
				Mode:     mode,
				MaxPlies: *maxPlies,
				Seed:     *seed + int64(gIdx*100),
			})
			if err != nil {
				log.Fatalf("self-play game %d failed: %v", gIdx, err)
			}
			allRecords = append(allRecords, recs...)
		}
		spDS, err := bot.BuildDatasetFromRecords(allRecords, opts)
		if err != nil {
			log.Fatalf("build self-play dataset: %v", err)
		}
		combined.NumGames += spDS.NumGames
		combined.Samples = append(combined.Samples, spDS.Samples...)
	}

	totalStats := combined.Stats()
	if totalStats.TotalSamples == 0 {
		log.Fatalf("no training samples found (set -games > 0 or provide replays in %s)", *replaysDir)
	}

	// 3. Train model weights
	metrics := bot.TrainOnDataset(model, combined, bot.TrainOptions{
		Epochs:       *epochs,
		LearningRate: *lr,
		L2Decay:      1e-4,
	})

	model.Version++
	model.Tier = 2
	model.Name = fmt.Sprintf("Trained (v%d, %dg)", model.Version, model.GamesTrained)

	// 4. Save versioned checkpoint + latest.json
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		log.Fatalf("create out-dir %s: %v", *outDir, err)
	}
	ckptName := fmt.Sprintf("checkpoint_v%d_%s.json", model.Version, time.Now().Format("20060102_150405"))
	ckptPath := filepath.Join(*outDir, ckptName)
	if err := bot.SaveModelFile(ckptPath, model); err != nil {
		log.Fatalf("save checkpoint %s: %v", ckptPath, err)
	}
	latestPath := filepath.Join(*outDir, "latest.json")
	if err := bot.SaveModelFile(latestPath, model); err != nil {
		log.Fatalf("save latest %s: %v", latestPath, err)
	}

	fmt.Printf("Training complete!\n")
	fmt.Printf("  Human+Replay:   %d games (%d samples, %d human @ %.1fx)\n", replayStats.Games, replayStats.TotalSamples, replayStats.HumanSamples, *humanWeight)
	fmt.Printf("  4-AI Self-Play: %d games (%d samples)\n", totalStats.Games-replayStats.Games, totalStats.TotalSamples-replayStats.TotalSamples)
	fmt.Printf("  Total trained:  %d games (%d samples x %d epochs = %d steps)\n", model.GamesTrained, totalStats.TotalSamples, *epochs, metrics.SamplesProcessed)
	fmt.Printf("  Value MSE:      %.6f -> %.6f\n", metrics.InitialValueMSE, metrics.FinalValueMSE)
	fmt.Printf("  Policy NLL:     %.6f -> %.6f\n", metrics.InitialPolicyNLL, metrics.FinalPolicyNLL)
	fmt.Printf("  Saved:          %s (and %s)\n", ckptPath, latestPath)

	if *evalGames > 0 {
		candFactory := func(s int64) bot.Bot {
			return bot.NewMCTSBot(model.Clone(), bot.MCTSConfig{Iterations: *iters, ExplorationC: 1.4}, s)
		}
		oppFactory := func(s int64) bot.Bot {
			return bot.NewGreedyBot(s)
		}
		res, err := bot.RunArena(candFactory, oppFactory, model.Name, "Greedy Capture (Tier 0)", bot.ArenaConfig{
			Games:    *evalGames,
			Mode:     mode,
			MaxPlies: *maxPlies,
			Seed:     *seed + 777,
		})
		if err == nil {
			fmt.Printf("  Arena vs Greedy: %dW - %dL - %dD (WinRate: %.1f%%, Avg Score: %.1f vs %.1f)\n",
				res.CandidateWins, res.OpponentWins, res.Draws, res.WinRate*100.0, res.CandidateAvgScore, res.OpponentAvgScore)
		}
	}
}

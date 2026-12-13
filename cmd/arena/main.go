package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
)

func resolveBot(spec string, mctsIters int) (bot.Factory, string, error) {
	if _, err := os.Stat(spec); err == nil {
		m, err := bot.LoadModelFile(spec)
		if err != nil {
			return nil, "", err
		}
		cfg := bot.MCTSConfig{Iterations: mctsIters, ExplorationC: 1.4}
		return func(seed int64) bot.Bot {
			return bot.NewMCTSBot(m.Clone(), cfg, seed)
		}, m.Name, nil
	}

	// Verify ID exists in registry
	b, err := bot.Create(spec, 1)
	if err != nil {
		return nil, "", err
	}
	return func(seed int64) bot.Bot {
		inst, _ := bot.Create(spec, seed)
		return inst
	}, b.Name(), nil
}

func main() {
	candidate := flag.String("candidate", "mcts-tier1", "Candidate bot ID or checkpoint JSON path")
	opponent := flag.String("opponent", "random", "Opponent bot ID or checkpoint JSON path")
	games := flag.Int("games", 8, "Number of evaluation games")
	modeStr := flag.String("mode", "ffa", "Game mode: ffa or teams")
	iters := flag.Int("iters", 40, "MCTS iterations per move for checkpoint files")
	maxPlies := flag.Int("max-plies", 160, "Maximum plies per game")
	seed := flag.Int64("seed", time.Now().UnixNano(), "PRNG seed")
	flag.Parse()

	mode := game.ModeFFA
	if strings.EqualFold(*modeStr, "teams") {
		mode = game.ModeTeams
	}

	candFactory, candName, err := resolveBot(*candidate, *iters)
	if err != nil {
		log.Fatalf("candidate %q: %v", *candidate, err)
	}
	oppFactory, oppName, err := resolveBot(*opponent, *iters)
	if err != nil {
		log.Fatalf("opponent %q: %v", *opponent, err)
	}

	res, err := bot.RunArena(candFactory, oppFactory, candName, oppName, bot.ArenaConfig{
		Games:    *games,
		Mode:     mode,
		MaxPlies: *maxPlies,
		Seed:     *seed,
	})
	if err != nil {
		log.Fatalf("arena failed: %v", err)
	}

	fmt.Printf("Evaluation Arena (%s, %d games)\n", mode, res.GamesPlayed)
	fmt.Printf("  Candidate: %s\n", res.CandidateName)
	fmt.Printf("  Opponent:  %s\n", res.OpponentName)
	fmt.Printf("  Record:    %dW - %dL - %dD (WinRate: %.1f%%)\n",
		res.CandidateWins, res.OpponentWins, res.Draws, res.WinRate*100.0)
	fmt.Printf("  Avg Score: Candidate %.2f vs Opponent %.2f\n",
		res.CandidateAvgScore, res.OpponentAvgScore)
}

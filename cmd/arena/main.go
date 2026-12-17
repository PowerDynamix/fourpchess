package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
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
		if mctsIters == 0 {
			mctsIters = 40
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
		if mcts, ok := inst.(*bot.MCTSBot); ok && mctsIters > 0 {
			mcts.Config.Iterations = mctsIters
		}
		return inst
	}, b.Name(), nil
}

func main() {
	candidate := flag.String("candidate", "mcts-tier1", "Candidate bot ID or checkpoint JSON path")
	opponent := flag.String("opponent", "random", "Opponent bot ID or checkpoint JSON path")
	games := flag.Int("games", 8, "Number of evaluation games")
	modeStr := flag.String("mode", "ffa", "Game mode: ffa or teams")
	iters := flag.Int("iters", 0, "MCTS iterations per move for both bots (0 uses each bot's default)")
	maxPlies := flag.Int("max-plies", 160, "Maximum plies per game")
	minWinRate := flag.Float64("min-win-rate", 0.0, "Optional gating threshold (0..1); exits non-zero if WinRate < threshold")
	promoteTo := flag.String("promote-to", "", "Optional target checkpoint path to promote -candidate to when gating passes")
	roundRobin := flag.Bool("round-robin", false, "Run a round-robin tournament across -bots instead of a single match")
	botsList := flag.String("bots", "random,greedy,mcts-tier1,models/latest.json", "Comma-separated bot IDs or checkpoint paths for -round-robin")
	workers := flag.Int("workers", max(1, runtime.NumCPU()/2), "Max CPU worker goroutines for arena games")
	seed := flag.Int64("seed", time.Now().UnixNano(), "PRNG seed")
	flag.Parse()

	mode := game.ModeFFA
	if strings.EqualFold(*modeStr, "teams") {
		mode = game.ModeTeams
	}

	if *roundRobin {
		var entrants []bot.RoundRobinParticipant
		for _, raw := range strings.Split(*botsList, ",") {
			spec := strings.TrimSpace(raw)
			if spec == "" {
				continue
			}
			f, name, err := resolveBot(spec, *iters)
			if err != nil {
				log.Printf("skipping %q: %v", spec, err)
				continue
			}
			entrants = append(entrants, bot.RoundRobinParticipant{
				ID:      spec,
				Name:    name,
				Factory: f,
			})
		}
		standings, err := bot.RunRoundRobin(entrants, bot.RoundRobinConfig{
			GamesPerPair: *games,
			Mode:         mode,
			MaxPlies:     *maxPlies,
			Seed:         *seed,
			Workers:      *workers,
		})
		if err != nil {
			log.Fatalf("round-robin failed: %v", err)
		}
		fmt.Printf("Round-Robin Benchmark (%s, %d games/pair, %d workers)\n", mode, *games, *workers)
		fmt.Printf("  %-4s %-28s %-6s %-12s %-8s %-8s\n", "Rank", "Bot", "ELO", "W-L-D", "WinRate", "AvgScore")
		for i, st := range standings {
			rec := fmt.Sprintf("%d-%d-%d", st.Wins, st.Losses, st.Draws)
			fmt.Printf("  #%-3d %-28s %-6d %-12s %6.1f%%  %7.1f\n",
				i+1, st.Name, st.Elo, rec, st.WinRate*100.0, st.AvgScore)
		}
		return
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
		Workers:  *workers,
	})
	if err != nil {
		log.Fatalf("arena failed: %v", err)
	}

	fmt.Printf("Evaluation Arena (%s, %d games)\n", mode, res.GamesPlayed)
	fmt.Printf("  Candidate: %s\n", res.CandidateName)
	fmt.Printf("  Opponent:  %s\n", res.OpponentName)
	fmt.Printf("  Record:    %dW - %dL - %dD (WinRate: %.1f%%)\n",
		res.CandidateWins, res.OpponentWins, res.Draws, res.WinRate*100.0)
	fmt.Printf("  Ply limit: %d/%d games reached %d plies (seed %d)\n", res.ReachedPlyLimit, res.GamesPlayed, *maxPlies, *seed)
	fmt.Printf("  Avg Score: Candidate %.2f vs Opponent %.2f\n",
		res.CandidateAvgScore, res.OpponentAvgScore)

	if *minWinRate > 0 && res.WinRate < *minWinRate {
		fmt.Printf("  Gating:    REJECTED (WinRate %.1f%% < %.1f%%)\n", res.WinRate*100.0, *minWinRate*100.0)
		os.Exit(2)
	}

	if *promoteTo != "" {
		m, err := bot.LoadModelFile(*candidate)
		if err != nil {
			log.Fatalf("promote-to requires a checkpoint file candidate (%s): %v", *candidate, err)
		}
		if err := os.MkdirAll(filepath.Dir(*promoteTo), 0o755); err != nil {
			log.Fatalf("create promote dir: %v", err)
		}
		if err := bot.SaveModelFile(*promoteTo, m); err != nil {
			log.Fatalf("save promoted checkpoint %s: %v", *promoteTo, err)
		}
		fmt.Printf("  Gating:    PROMOTED -> %s\n", *promoteTo)
	} else if *minWinRate > 0 {
		fmt.Printf("  Gating:    PASSED (WinRate %.1f%% >= %.1f%%)\n", res.WinRate*100.0, *minWinRate*100.0)
	}
}

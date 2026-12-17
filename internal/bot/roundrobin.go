package bot

import (
	"fmt"
	"math"
	"sort"

	"fourpchess/internal/game"
)

// RoundRobinParticipant defines one entrant in a round-robin bot benchmark.
type RoundRobinParticipant struct {
	ID      string
	Name    string
	Factory Factory
}

// RoundRobinConfig configures a round-robin tournament across multiple bots.
type RoundRobinConfig struct {
	GamesPerPair int
	Mode         game.Mode
	MaxPlies     int
	Seed         int64
	Workers      int
}

// RoundRobinStanding summarizes one entrant's aggregate benchmark results.
type RoundRobinStanding struct {
	ID       string
	Name     string
	Games    int
	Wins     int
	Losses   int
	Draws    int
	WinRate  float64
	AvgScore float64
	Elo      int
}

// RunRoundRobin pits every pair of participants against each other via RunArena
// and returns standings sorted by ELO descending.
func RunRoundRobin(participants []RoundRobinParticipant, cfg RoundRobinConfig) ([]RoundRobinStanding, error) {
	if len(participants) < 2 {
		return nil, fmt.Errorf("round-robin requires at least 2 participants")
	}
	if cfg.GamesPerPair <= 0 {
		cfg.GamesPerPair = 4
	}
	if cfg.MaxPlies <= 0 {
		cfg.MaxPlies = 160
	}

	n := len(participants)
	standings := make([]RoundRobinStanding, n)
	scoreSums := make([]float64, n)
	elos := make([]float64, n)
	for i, p := range participants {
		standings[i] = RoundRobinStanding{
			ID:   p.ID,
			Name: p.Name,
		}
		elos[i] = 1500.0
	}

	pairIdx := 0
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			pairIdx++
			res, err := RunArena(
				participants[i].Factory,
				participants[j].Factory,
				participants[i].Name,
				participants[j].Name,
				ArenaConfig{
					Games:    cfg.GamesPerPair,
					Mode:     cfg.Mode,
					MaxPlies: cfg.MaxPlies,
					Seed:     cfg.Seed + int64(pairIdx*10000),
					Workers:  cfg.Workers,
				},
			)
			if err != nil {
				return nil, fmt.Errorf("pair %s vs %s: %w", participants[i].ID, participants[j].ID, err)
			}

			standings[i].Games += res.GamesPlayed
			standings[i].Wins += res.CandidateWins
			standings[i].Losses += res.OpponentWins
			standings[i].Draws += res.Draws
			scoreSums[i] += res.CandidateAvgScore * float64(res.GamesPlayed)

			standings[j].Games += res.GamesPlayed
			standings[j].Wins += res.OpponentWins
			standings[j].Losses += res.CandidateWins
			standings[j].Draws += res.Draws
			scoreSums[j] += res.OpponentAvgScore * float64(res.GamesPlayed)

			// Update pairwise ELO ratings based on head-to-head match outcome.
			actualI := (float64(res.CandidateWins) + 0.5*float64(res.Draws)) / float64(res.GamesPlayed)
			expectedI := 1.0 / (1.0 + math.Pow(10.0, (elos[j]-elos[i])/400.0))
			if cfg.Mode == game.ModeFFA {
				expectedI = 1.0 / (1.0 + 3.0*math.Pow(10.0, (elos[j]-elos[i])/400.0))
			}
			k := 32.0 * math.Min(2.0, float64(res.GamesPlayed)/4.0)
			delta := k * (actualI - expectedI)
			elos[i] += delta
			elos[j] -= delta
		}
	}

	for i := range standings {
		if standings[i].Games > 0 {
			standings[i].WinRate = float64(standings[i].Wins) / float64(standings[i].Games)
			standings[i].AvgScore = scoreSums[i] / float64(standings[i].Games)
		}
		standings[i].Elo = int(math.Round(elos[i]))
	}

	sort.Slice(standings, func(a, b int) bool {
		if standings[a].Elo != standings[b].Elo {
			return standings[a].Elo > standings[b].Elo
		}
		if standings[a].WinRate != standings[b].WinRate {
			return standings[a].WinRate > standings[b].WinRate
		}
		return standings[a].AvgScore > standings[b].AvgScore
	})
	return standings, nil
}

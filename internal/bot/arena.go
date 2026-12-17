package bot

import (
	"fmt"

	"fourpchess/internal/game"
)

// ArenaConfig configures an automated headless evaluation match.
type ArenaConfig struct {
	Games    int
	Mode     game.Mode
	MaxPlies int
	Seed     int64
	Workers  int
}

// ArenaResult summarizes the head-to-head benchmark between candidate and opponent bots.
type ArenaResult struct {
	CandidateName     string
	OpponentName      string
	GamesPlayed       int
	CandidateWins     int
	OpponentWins      int
	Draws             int
	ReachedPlyLimit   int
	CandidateAvgScore float64
	OpponentAvgScore  float64
	WinRate           float64
}

// RunArena pits candidate against opponent across cfg.Games with seat rotation.
// In FFA, 1 candidate faces 3 opponents (rotating seats).
// In Teams, 2 candidates (allied) face 2 opponents (rotating sides).
func RunArena(candidateFactory, opponentFactory Factory, candidateName, opponentName string, cfg ArenaConfig) (ArenaResult, error) {
	if cfg.Games <= 0 {
		return ArenaResult{}, fmt.Errorf("arena: Games must be > 0")
	}
	if cfg.MaxPlies <= 0 {
		cfg.MaxPlies = 160
	}

	res := ArenaResult{
		CandidateName: candidateName,
		OpponentName:  opponentName,
		GamesPlayed:   cfg.Games,
	}

	var candScoreSum, oppScoreSum float64
	var candSeatsTotal, oppSeatsTotal int

	type gameOutcome struct {
		candScoreSum    float64
		oppScoreSum     float64
		candSeats       int
		oppSeats        int
		reachedPlyLimit bool
		isDraw          bool
		candWon         bool
		err             error
	}

	outcomes := make([]gameOutcome, cfg.Games)
	runOne := func(gIdx int) gameOutcome {
		var bots [game.PlayerCount]Bot
		var isCandidate [game.PlayerCount]bool

		for p := game.Player(0); p < game.PlayerCount; p++ {
			seed := cfg.Seed + int64(gIdx*100+int(p))
			if cfg.Mode == game.ModeTeams {
				candTeam := gIdx % 2 // 0 = Red+Yellow, 1 = Blue+Green
				pTeam := 0
				if p == game.Blue || p == game.Green {
					pTeam = 1
				}
				if pTeam == candTeam {
					bots[p] = candidateFactory(seed)
					isCandidate[p] = true
				} else {
					bots[p] = opponentFactory(seed)
				}
			} else {
				candSeat := game.Player(gIdx % game.PlayerCount)
				if p == candSeat {
					bots[p] = candidateFactory(seed)
					isCandidate[p] = true
				} else {
					bots[p] = opponentFactory(seed)
				}
			}
		}

		g := game.NewGame(cfg.Mode)
		if err := playBotGame(g, bots, cfg.MaxPlies, cfg.Seed+int64(gIdx)*1000, g.MakeMove); err != nil {
			return gameOutcome{err: fmt.Errorf("arena game %d: %w", gIdx+1, err)}
		}
		var out gameOutcome
		if !g.GameOver {
			out.reachedPlyLimit = true
			g.Adjudicate()
		}

		for p := game.Player(0); p < game.PlayerCount; p++ {
			if isCandidate[p] {
				out.candScoreSum += float64(g.Scores[p])
				out.candSeats++
			} else {
				out.oppScoreSum += float64(g.Scores[p])
				out.oppSeats++
			}
		}

		if g.IsDraw || !g.HasWinner {
			out.isDraw = true
			return out
		}

		if cfg.Mode == game.ModeTeams {
			candTeam := gIdx % 2
			out.candWon = g.WinnerTeam == candTeam
		} else {
			out.candWon = isCandidate[g.Winner]
		}
		return out
	}

	workers := cfg.Workers
	if workers <= 1 || cfg.Games <= 1 {
		for gIdx := 0; gIdx < cfg.Games; gIdx++ {
			outcomes[gIdx] = runOne(gIdx)
		}
	} else {
		if workers > cfg.Games {
			workers = cfg.Games
		}
		jobs := make(chan int, cfg.Games)
		for gIdx := 0; gIdx < cfg.Games; gIdx++ {
			jobs <- gIdx
		}
		close(jobs)
		done := make(chan struct{}, workers)
		for w := 0; w < workers; w++ {
			go func() {
				for gIdx := range jobs {
					outcomes[gIdx] = runOne(gIdx)
				}
				done <- struct{}{}
			}()
		}
		for w := 0; w < workers; w++ {
			<-done
		}
	}

	for _, out := range outcomes {
		if out.err != nil {
			return ArenaResult{}, out.err
		}
		candScoreSum += out.candScoreSum
		oppScoreSum += out.oppScoreSum
		candSeatsTotal += out.candSeats
		oppSeatsTotal += out.oppSeats
		if out.reachedPlyLimit {
			res.ReachedPlyLimit++
		}
		if out.isDraw {
			res.Draws++
		} else if out.candWon {
			res.CandidateWins++
		} else {
			res.OpponentWins++
		}
	}

	if candSeatsTotal > 0 {
		res.CandidateAvgScore = candScoreSum / float64(candSeatsTotal)
	}
	if oppSeatsTotal > 0 {
		res.OpponentAvgScore = oppScoreSum / float64(oppSeatsTotal)
	}
	res.WinRate = float64(res.CandidateWins) / float64(res.GamesPlayed)
	return res, nil
}

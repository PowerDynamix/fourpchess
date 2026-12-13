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
}

// ArenaResult summarizes the head-to-head benchmark between candidate and opponent bots.
type ArenaResult struct {
	CandidateName     string
	OpponentName      string
	GamesPlayed       int
	CandidateWins     int
	OpponentWins      int
	Draws             int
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

	for gIdx := 0; gIdx < cfg.Games; gIdx++ {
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

		records, err := RunSelfPlay(bots, SelfPlayConfig{
			NumGames: 1,
			Mode:     cfg.Mode,
			MaxPlies: cfg.MaxPlies,
			Seed:     cfg.Seed + int64(gIdx*1000),
		})
		if err != nil {
			return ArenaResult{}, err
		}
		rec := records[0]

		for p := game.Player(0); p < game.PlayerCount; p++ {
			if isCandidate[p] {
				candScoreSum += float64(rec.Scores[p])
				candSeatsTotal++
			} else {
				oppScoreSum += float64(rec.Scores[p])
				oppSeatsTotal++
			}
		}

		if rec.Outcome.IsDraw || !rec.Outcome.HasWinner {
			res.Draws++
			continue
		}

		if cfg.Mode == game.ModeTeams {
			candTeam := gIdx % 2
			if rec.Outcome.WinnerTeam == candTeam {
				res.CandidateWins++
			} else {
				res.OpponentWins++
			}
		} else {
			if isCandidate[rec.Outcome.Winner] {
				res.CandidateWins++
			} else {
				res.OpponentWins++
			}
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

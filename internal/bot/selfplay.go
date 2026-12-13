package bot

import (
	"fmt"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

// SelfPlayConfig configures headless self-play game generation.
type SelfPlayConfig struct {
	NumGames int
	Mode     game.Mode
	MaxPlies int
	Seed     int64
}

// RunSelfPlay executes cfg.NumGames headless games using bots and returns GameRecords.
func RunSelfPlay(bots [game.PlayerCount]Bot, cfg SelfPlayConfig) ([]storage.GameRecord, error) {
	if cfg.NumGames <= 0 {
		return nil, nil
	}
	if cfg.MaxPlies <= 0 {
		cfg.MaxPlies = 200
	}

	var seats [game.PlayerCount]string
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if bots[p] != nil {
			seats[p] = "bot:" + bots[p].Name()
		} else {
			seats[p] = "bot:random"
		}
	}

	records := make([]storage.GameRecord, 0, cfg.NumGames)
	for gIdx := 0; gIdx < cfg.NumGames; gIdx++ {
		s := game.NewSession(cfg.Mode, game.TimeUntimed())

		for ply := 0; ply < cfg.MaxPlies && !s.Game.GameOver; ply++ {
			turn := s.Game.Turn
			b := bots[turn]
			if b == nil {
				b = NewRandomBot(cfg.Seed + int64(gIdx*1000+ply))
			}
			mv, err := b.ChooseMove(s.Game)
			if err != nil {
				break
			}
			if err := s.PlayMove(mv); err != nil {
				return nil, fmt.Errorf("selfplay game %d ply %d: %w", gIdx, ply, err)
			}
		}

		// If MaxPlies reached without natural GameOver, adjudicate by score/draw.
		if !s.Game.GameOver {
			s.Game.GameOver = true
			if cfg.Mode == game.ModeFFA {
				bestP := game.Red
				bestScore := -1
				for p := game.Player(0); p < game.PlayerCount; p++ {
					if s.Game.Scores[p] > bestScore {
						bestScore = s.Game.Scores[p]
						bestP = p
					}
				}
				s.Game.HasWinner = true
				s.Game.Winner = bestP
			} else {
				s.Game.IsDraw = true
			}
		}

		records = append(records, storage.RecordFromSession(s, seats))
	}

	return records, nil
}

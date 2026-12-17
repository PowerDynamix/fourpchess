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
		if err := playBotGame(s.Game, bots, cfg.MaxPlies, cfg.Seed+int64(gIdx)*1000, s.PlayMove); err != nil {
			return nil, fmt.Errorf("selfplay game %d: %w", gIdx, err)
		}
		s.Game.Adjudicate()
		records = append(records, storage.RecordFromSession(s, seats))
	}

	return records, nil
}

func playBotGame(g *game.Game, bots [game.PlayerCount]Bot, maxPlies int, seed int64, play func(game.Move) error) error {
	for ply := 0; ply < maxPlies && !g.GameOver; ply++ {
		b := bots[g.Turn]
		if b == nil {
			b = NewRandomBot(seed + int64(ply))
		}
		mv, err := b.ChooseMove(g)
		if err == nil {
			err = play(mv)
		}
		if err != nil {
			return fmt.Errorf("ply %d: %w", ply, err)
		}
	}
	return nil
}

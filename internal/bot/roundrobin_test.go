package bot

import (
	"testing"

	"fourpchess/internal/game"
)

func TestRunRoundRobinStandings(t *testing.T) {
	participants := []RoundRobinParticipant{
		{ID: "random", Name: "Random", Factory: func(s int64) Bot { return NewRandomBot(s) }},
		{ID: "greedy", Name: "Greedy", Factory: func(s int64) Bot { return NewGreedyBot(s) }},
		{ID: "mcts", Name: "MCTS", Factory: func(s int64) Bot {
			return NewMCTSBot(DefaultTier1Model(), MCTSConfig{Iterations: 4, ExplorationC: 1.4}, s)
		}},
	}

	standings, err := RunRoundRobin(participants, RoundRobinConfig{
		GamesPerPair: 2,
		Mode:         game.ModeFFA,
		MaxPlies:     24,
		Seed:         42,
		Workers:      2,
	})
	if err != nil {
		t.Fatalf("RunRoundRobin failed: %v", err)
	}
	if len(standings) != 3 {
		t.Fatalf("expected 3 standings, got %d", len(standings))
	}
	for i, st := range standings {
		if st.Games != 4 {
			t.Fatalf("standing %d (%s): expected 4 games, got %d", i, st.ID, st.Games)
		}
		if i > 0 && standings[i-1].Elo < st.Elo {
			t.Fatalf("expected standings sorted by ELO descending: %+v", standings)
		}
	}
}

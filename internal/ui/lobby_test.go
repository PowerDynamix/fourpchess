package ui

import (
	"testing"

	"fourpchess/internal/bot"
)

func TestApplySeatStrengthPresets(t *testing.T) {
	for idx, want := range botStrengthPresets {
		b, err := bot.Create("mcts-tier1", 123)
		if err != nil {
			t.Fatalf("create mcts-tier1: %v", err)
		}
		applySeatStrength(b, idx)
		mcts := b.(*bot.MCTSBot)
		if mcts.Config.Iterations != want.Iterations || mcts.Config.ExplorationC != want.ExplorationC {
			t.Fatalf("preset %d (%s): got iters=%d c=%v, want iters=%d c=%v",
				idx, want.Label, mcts.Config.Iterations, mcts.Config.ExplorationC, want.Iterations, want.ExplorationC)
		}
	}

	// Out-of-range index falls back to Standard (index 0), and non-MCTS bots are no-op.
	b, _ := bot.Create("mcts-tier1", 1)
	applySeatStrength(b, 99)
	if b.(*bot.MCTSBot).Config.Iterations != botStrengthPresets[0].Iterations {
		t.Fatalf("expected fallback to Standard iterations")
	}
	greedy, _ := bot.Create("greedy", 1)
	applySeatStrength(greedy, 2)

	// Verify applySeatConfig applies both strength and personality.
	base := bot.DefaultTier1Model()
	aggBot, _ := bot.Create("mcts-tier1", 1)
	applySeatConfig(aggBot, seatOption{Kind: bot.SeatBot, BotID: "mcts-tier1", Strength: 3, Personality: 1})
	mctsAgg := aggBot.(*bot.MCTSBot)
	if mctsAgg.Config.Iterations != botStrengthPresets[3].Iterations {
		t.Fatalf("expected Master iterations, got %d", mctsAgg.Config.Iterations)
	}
	if mctsAgg.Model.PolicyWeights[6] <= base.PolicyWeights[6] {
		t.Fatalf("expected Aggressive check prior boost")
	}
}

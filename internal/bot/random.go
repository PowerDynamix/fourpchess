package bot

import (
	"math/rand"

	"fourpchess/internal/game"
)

// RandomBot picks a uniformly random legal move.
type RandomBot struct {
	rng *rand.Rand
}

// NewRandomBot creates a RandomBot with its own PRNG source.
func NewRandomBot(seed int64) *RandomBot {
	return &RandomBot{rng: rand.New(rand.NewSource(seed))}
}

// Name returns the bot identifier.
func (b *RandomBot) Name() string {
	return "Random (Tier 0)"
}

// ChooseMove selects a random legal move from g.
func (b *RandomBot) ChooseMove(g *game.Game) (game.Move, error) {
	if g == nil || g.GameOver {
		return game.Move{}, ErrNoLegalMoves
	}
	moves := g.LegalMoves()
	if len(moves) == 0 {
		return game.Move{}, ErrNoLegalMoves
	}
	return moves[b.rng.Intn(len(moves))], nil
}

package bot

import (
	"math/rand"

	"fourpchess/internal/game"
)

// GreedyBot is a Tier 0 heuristic baseline that scores moves by immediate
// capture material, pawn promotion, and delivering check.
type GreedyBot struct {
	rng *rand.Rand
}

// NewGreedyBot creates a GreedyBot with its own PRNG source.
func NewGreedyBot(seed int64) *GreedyBot {
	return &GreedyBot{rng: rand.New(rand.NewSource(seed))}
}

// Name returns the bot identifier.
func (b *GreedyBot) Name() string {
	return "Greedy Capture (Tier 0)"
}

// ChooseMove selects the highest-scoring legal move according to simple immediate heuristics.
func (b *GreedyBot) ChooseMove(g *game.Game) (game.Move, error) {
	if g == nil || g.GameOver {
		return game.Move{}, ErrNoLegalMoves
	}
	moves := g.LegalMoves()
	if len(moves) == 0 {
		return game.Move{}, ErrNoLegalMoves
	}

	mover := g.Turn
	bestScore := -1e9
	bestMove := moves[0]

	for _, mv := range moves {
		score := b.scoreMove(g, mover, mv) + b.rng.Float64()*0.05
		if score > bestScore {
			bestScore = score
			bestMove = mv
		}
	}
	return bestMove, nil
}

func (b *GreedyBot) scoreMove(g *game.Game, mover game.Player, mv game.Move) float64 {
	score := 0.0
	target := g.Board[mv.To.Row][mv.To.Col]
	if !target.IsEmpty() {
		if g.IsGray(target.Owner) {
			score += 0.1
		} else {
			score += float64(target.PointValue())
		}
	}

	if mv.Promotion != game.Empty {
		promoPiece := game.Piece{Type: mv.Promotion, Owner: mover}
		score += float64(promoPiece.PointValue())
	}

	// Bonus for delivering check (or checkmate)
	sim := g.Clone()
	if err := sim.MakeMove(mv); err == nil {
		for opp := game.Player(0); opp < game.PlayerCount; opp++ {
			if opp == mover || g.AreAllies(mover, opp) {
				continue
			}
			if !g.Eliminated[opp] && sim.Eliminated[opp] {
				score += 20.0
			} else if sim.InCheck(opp) {
				score += 0.5
			}
		}
	}
	return score
}

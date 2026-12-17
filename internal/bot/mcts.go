package bot

import (
	"math"
	"math/rand"

	"fourpchess/internal/game"
)

// MCTSConfig configures the pure-Go 4-player PUCT MCTS search.
type MCTSConfig struct {
	Iterations      int
	ExplorationC    float64
	QuiescenceDepth int
}

// DefaultMCTSConfig returns interactive-speed MCTS settings.
func DefaultMCTSConfig() MCTSConfig {
	return MCTSConfig{
		Iterations:      140,
		ExplorationC:    1.4,
		QuiescenceDepth: 3,
	}
}

type mctsNode struct {
	state    *game.Game
	parent   *mctsNode
	move     game.Move
	prior    float64
	visits   int
	valueSum [game.PlayerCount]float64
	children []*mctsNode
	expanded bool
}

// MCTSBot uses PUCT Monte Carlo Tree Search guided by ModelWeights.
type MCTSBot struct {
	Model  *ModelWeights
	Config MCTSConfig
	rng    *rand.Rand
}

// NewMCTSBot creates a Tier 1+ MCTS bot backed by model (defaults to DefaultTier1Model if nil).
func NewMCTSBot(model *ModelWeights, cfg MCTSConfig, seed int64) *MCTSBot {
	if model == nil {
		model = DefaultTier1Model()
	}
	if cfg.Iterations <= 0 {
		cfg.Iterations = DefaultMCTSConfig().Iterations
	}
	if cfg.ExplorationC <= 0 {
		cfg.ExplorationC = DefaultMCTSConfig().ExplorationC
	}
	if cfg.QuiescenceDepth == 0 {
		cfg.QuiescenceDepth = DefaultMCTSConfig().QuiescenceDepth
	}
	return &MCTSBot{
		Model:  model,
		Config: cfg,
		rng:    rand.New(rand.NewSource(seed)),
	}
}

// Name returns the bot's display name.
func (b *MCTSBot) Name() string {
	if b.Model != nil && b.Model.Name != "" {
		return b.Model.Name
	}
	return "MCTS (Tier 1)"
}

// ChooseMove runs PUCT MCTS from g and returns the most-visited move.
func (b *MCTSBot) ChooseMove(g *game.Game) (game.Move, error) {
	if g == nil || g.GameOver {
		return game.Move{}, ErrNoLegalMoves
	}
	legal := g.LegalMoves()
	if len(legal) == 0 {
		return game.Move{}, ErrNoLegalMoves
	}
	if len(legal) == 1 {
		return legal[0], nil
	}

	root := &mctsNode{state: g.Clone()}
	b.expand(root)

	for iter := 0; iter < b.Config.Iterations; iter++ {
		node := root
		// Selection
		for node.expanded && len(node.children) > 0 && !node.state.GameOver {
			node = b.selectChild(node)
		}

		// Expansion & Evaluation
		if !node.state.GameOver && node.visits > 0 && !node.expanded {
			b.expand(node)
			if len(node.children) > 0 {
				node = node.children[0]
			}
		}

		vals := b.evaluateLeaf(node.state)

		// Backpropagation
		for cur := node; cur != nil; cur = cur.parent {
			cur.visits++
			for p := game.Player(0); p < game.PlayerCount; p++ {
				cur.valueSum[p] += vals[p]
			}
		}
	}

	bestVisits := -1
	var bestMoves []game.Move
	for _, ch := range root.children {
		if ch.visits > bestVisits {
			bestVisits = ch.visits
			bestMoves = []game.Move{ch.move}
		} else if ch.visits == bestVisits {
			bestMoves = append(bestMoves, ch.move)
		}
	}
	if len(bestMoves) == 0 {
		return legal[0], nil
	}
	return bestMoves[b.rng.Intn(len(bestMoves))], nil
}

func (b *MCTSBot) expand(node *mctsNode) {
	node.expanded = true
	moves := node.state.LegalMoves()
	if len(moves) == 0 {
		return
	}
	priors := b.Model.MovePriors(node.state, moves)
	mover := node.state.Turn
	ahead := b.Model.EvaluatePosition(node.state, mover) > 0.05
	node.children = make([]*mctsNode, 0, len(moves))
	for i, mv := range moves {
		childState := node.state.Clone()
		if err := childState.MakeMove(mv); err != nil {
			continue
		}
		prior := priors[i]
		if ahead && childState.PositionCounts[childState.StateHash()] >= 2 {
			prior *= 0.15 // Discourage repeating positions when ahead
		}
		node.children = append(node.children, &mctsNode{
			state:  childState,
			parent: node,
			move:   mv,
			prior:  prior,
		})
	}
}

func (b *MCTSBot) selectChild(node *mctsNode) *mctsNode {
	mover := node.state.Turn
	sqrtParent := math.Sqrt(float64(node.visits + 1))

	bestScore := -1e18
	bestChild := node.children[0]
	for _, ch := range node.children {
		q := 0.0
		if ch.visits > 0 {
			q = ch.valueSum[mover] / float64(ch.visits)
		}
		u := b.Config.ExplorationC * ch.prior * sqrtParent / float64(1+ch.visits)
		score := q + u
		if score > bestScore {
			bestScore = score
			bestChild = ch
		}
	}
	return bestChild
}

func (b *MCTSBot) evaluateLeaf(state *game.Game) [game.PlayerCount]float64 {
	return quiescenceEval(b.Model, state, b.Config.QuiescenceDepth)
}

func quiescenceEval(model *ModelWeights, state *game.Game, depth int) [game.PlayerCount]float64 {
	var standPat [game.PlayerCount]float64
	for p := game.Player(0); p < game.PlayerCount; p++ {
		standPat[p] = model.EvaluatePosition(state, p)
	}
	if depth <= 0 || state.GameOver {
		return standPat
	}
	turn := state.Turn
	if state.Eliminated[turn] || state.Resigned[turn] {
		return standPat
	}

	moves := state.LegalMovesFor(turn)
	bestScore := 0
	var bestMoves []game.Move
	for _, mv := range moves {
		target := state.Board[mv.To.Row][mv.To.Col]
		mover := state.Board[mv.From.Row][mv.From.Col]
		if target.IsEmpty() && mv.Promotion == game.Empty {
			continue
		}
		score := 0
		if !target.IsEmpty() && !state.Eliminated[target.Owner] && !state.Resigned[target.Owner] {
			val := pieceValue(target.Type)
			attVal := pieceValue(mover.Type)
			if !state.IsSquareAttacked(mv.To, turn) {
				score += val * 10
			} else if val >= attVal {
				score += (val - attVal + 1) * 6
			}
		}
		if mv.Promotion != game.Empty {
			score += pieceValue(mv.Promotion) * 5
		}
		if score > bestScore {
			bestScore = score
			bestMoves = []game.Move{mv}
		} else if score == bestScore && score > 0 && len(bestMoves) < 2 {
			bestMoves = append(bestMoves, mv)
		}
	}

	if len(bestMoves) == 0 {
		return standPat
	}

	bestVals := standPat
	for _, mv := range bestMoves {
		next := state.Clone()
		if err := next.MakeMove(mv); err != nil {
			continue
		}
		childVals := quiescenceEval(model, next, depth-1)
		if childVals[turn] > bestVals[turn] {
			bestVals = childVals
		}
	}
	return bestVals
}

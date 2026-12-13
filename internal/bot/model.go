package bot

import (
	"encoding/json"
	"math"
	"os"

	"fourpchess/internal/game"
)

// ModelWeights stores tunable linear/tanh value and policy weights for Tier 1+ bots.
type ModelWeights struct {
	Version       int                         `json:"version"`
	Name          string                      `json:"name"`
	Tier          int                         `json:"tier"`
	GamesTrained  int                         `json:"games_trained"`
	ValueWeights  [PositionFeatureDim]float64 `json:"value_weights"`
	PolicyWeights [MoveFeatureDim]float64     `json:"policy_weights"`
}

// DefaultTier1Model returns a baseline Tier 1 model with sensible initial heuristics
// that can be further improved via training data.
func DefaultTier1Model() *ModelWeights {
	m := &ModelWeights{
		Version: 1,
		Name:    "MCTS (Tier 1)",
		Tier:    1,
	}

	// Self material (rel seat 0): P, N, B, R, Q
	m.ValueWeights[0] = 0.40
	m.ValueWeights[1] = 0.60
	m.ValueWeights[2] = 0.70
	m.ValueWeights[3] = 0.85
	m.ValueWeights[4] = 1.40

	// Opponent material penalties (rel seats 1, 2, 3)
	for rel := 1; rel <= 3; rel++ {
		off := rel * 5
		m.ValueWeights[off+0] = -0.12
		m.ValueWeights[off+1] = -0.18
		m.ValueWeights[off+2] = -0.22
		m.ValueWeights[off+3] = -0.25
		m.ValueWeights[off+4] = -0.45
	}

	// Active status (self +, enemies -)
	m.ValueWeights[20] = 0.50
	m.ValueWeights[21] = -0.25
	m.ValueWeights[22] = -0.25
	m.ValueWeights[23] = -0.25

	// InCheck (self -, enemies +)
	m.ValueWeights[24] = -0.40
	m.ValueWeights[25] = 0.15
	m.ValueWeights[26] = 0.15
	m.ValueWeights[27] = 0.15

	// Scores
	m.ValueWeights[28] = 0.80
	m.ValueWeights[29] = -0.25
	m.ValueWeights[30] = -0.25
	m.ValueWeights[31] = -0.25

	// Center control & mobility
	m.ValueWeights[32] = 0.30
	m.ValueWeights[33] = -0.20
	m.ValueWeights[34] = 0.25
	m.ValueWeights[35] = 0.10
	m.ValueWeights[37] = -1.35 // Hanging/threatened piece penalty
	m.ValueWeights[38] = 0.45  // Pawn advancement toward promotion
	m.ValueWeights[40] = -0.85 // Opponent advanced-pawn promotion threat penalty

	// Policy priors: capture, promotion, center, attacked risk, check, checkmate, castling
	m.PolicyWeights[0] = 2.40  // capture value
	m.PolicyWeights[1] = 0.20  // dead piece capture
	m.PolicyWeights[2] = 2.60  // promotion
	m.PolicyWeights[3] = 0.50  // center proximity
	m.PolicyWeights[4] = -1.80 // net risk moving onto attacked square
	m.PolicyWeights[6] = 0.80  // delivers check
	m.PolicyWeights[7] = 4.00  // delivers checkmate
	m.PolicyWeights[8] = 0.70  // castling
	m.PolicyWeights[10] = 1.60 // captures advanced opponent pawn near promotion
	return m
}

// Clone returns a deep copy of ModelWeights.
func (m *ModelWeights) Clone() *ModelWeights {
	cp := *m
	return &cp
}

// EvaluatePosition returns an estimated value in [-1, 1] from perspective's POV.
func (m *ModelWeights) EvaluatePosition(g *game.Game, perspective game.Player) float64 {
	if g.GameOver {
		if g.IsDraw || !g.HasWinner {
			return 0.0
		}
		if g.Mode == game.ModeTeams {
			pTeam := 0
			if perspective == game.Blue || perspective == game.Green {
				pTeam = 1
			}
			if pTeam == g.WinnerTeam {
				return 1.0
			}
			return -1.0
		}
		if perspective == g.Winner {
			return 1.0
		}
		return -1.0
	}
	if g.Eliminated[perspective] {
		return -1.0
	}

	feats := ExtractPositionFeatures(g, perspective)
	sum := 0.0
	for i := 0; i < PositionFeatureDim; i++ {
		sum += m.ValueWeights[i] * feats[i]
	}
	return math.Tanh(sum)
}

// MovePriors computes softmax prior probabilities over moves.
func (m *ModelWeights) MovePriors(g *game.Game, moves []game.Move) []float64 {
	n := len(moves)
	priors := make([]float64, n)
	if n == 0 {
		return priors
	}

	maxLogit := -1e18
	for i, mv := range moves {
		feats := ExtractMoveFeatures(g, mv)
		logit := 0.0
		for j := 0; j < MoveFeatureDim; j++ {
			logit += m.PolicyWeights[j] * feats[j]
		}
		priors[i] = logit
		if logit > maxLogit {
			maxLogit = logit
		}
	}

	sumExp := 0.0
	for i := range priors {
		priors[i] = math.Exp(priors[i] - maxLogit)
		sumExp += priors[i]
	}
	if sumExp > 0 {
		for i := range priors {
			priors[i] /= sumExp
		}
	} else {
		uniform := 1.0 / float64(n)
		for i := range priors {
			priors[i] = uniform
		}
	}
	return priors
}

// SaveModelFile writes ModelWeights as JSON to path.
func SaveModelFile(path string, m *ModelWeights) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(m)
}

// LoadModelFile reads ModelWeights from path.
func LoadModelFile(path string) (*ModelWeights, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var m ModelWeights
	if err := json.NewDecoder(f).Decode(&m); err != nil {
		return nil, err
	}
	return &m, nil
}

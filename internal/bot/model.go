package bot

import (
	"encoding/json"
	"math"
	"math/rand"
	"os"

	"fourpchess/internal/game"
)

const (
	// ValueHiddenDim is the hidden layer width for the 2-layer value MLP.
	ValueHiddenDim = 24
	// PolicyHiddenDim is the hidden layer width for the 2-layer policy MLP.
	PolicyHiddenDim = 16
)

// ModelWeights stores tunable linear/skip weights plus a 2-layer residual MLP
// for value and policy estimation in Tier 1+ bots.
type ModelWeights struct {
	Version       int                         `json:"version"`
	Name          string                      `json:"name"`
	Tier          int                         `json:"tier"`
	GamesTrained  int                         `json:"games_trained"`
	ValueWeights  [PositionFeatureDim]float64 `json:"value_weights"`
	PolicyWeights [MoveFeatureDim]float64     `json:"policy_weights"`

	MLPReady bool                                        `json:"mlp_ready,omitempty"`
	ValueW1  [ValueHiddenDim][PositionFeatureDim]float64 `json:"value_w1,omitempty"`
	ValueB1  [ValueHiddenDim]float64                     `json:"value_b1,omitempty"`
	ValueW2  [ValueHiddenDim]float64                     `json:"value_w2,omitempty"`
	ValueB2  float64                                     `json:"value_b2,omitempty"`
	PolicyW1 [PolicyHiddenDim][MoveFeatureDim]float64    `json:"policy_w1,omitempty"`
	PolicyB1 [PolicyHiddenDim]float64                    `json:"policy_b1,omitempty"`
	PolicyW2 [PolicyHiddenDim]float64                    `json:"policy_w2,omitempty"`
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
	m.ValueWeights[41] = 0.25  // Friendly king shield
	m.ValueWeights[42] = -0.45 // Enemy king danger
	m.ValueWeights[43] = 0.40  // Score lead vs top opponent
	m.ValueWeights[44] = 0.35  // Material lead vs mean opponent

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
	m.PolicyWeights[11] = 1.10 // escapes attack on hanging piece
	m.PolicyWeights[12] = 0.35 // pawn advancement
	m.PolicyWeights[13] = 0.35 // minor piece development
	return m
}

// EnsureMLPInitialized initializes the 2-layer hidden weights if not yet set.
// Output layer weights (W2, B2) start at zero so initial predictions match the linear baseline.
func (m *ModelWeights) EnsureMLPInitialized(seed int64) {
	if m.MLPReady {
		return
	}
	rng := rand.New(rand.NewSource(seed))
	vScale := math.Sqrt(1.0 / float64(PositionFeatureDim))
	for k := 0; k < ValueHiddenDim; k++ {
		for i := 0; i < PositionFeatureDim; i++ {
			m.ValueW1[k][i] = rng.NormFloat64() * vScale
		}
		m.ValueB1[k] = 0
		m.ValueW2[k] = 0
	}
	m.ValueB2 = 0

	pScale := math.Sqrt(1.0 / float64(MoveFeatureDim))
	for k := 0; k < PolicyHiddenDim; k++ {
		for j := 0; j < MoveFeatureDim; j++ {
			m.PolicyW1[k][j] = rng.NormFloat64() * pScale
		}
		m.PolicyB1[k] = 0
		m.PolicyW2[k] = 0
	}
	m.MLPReady = true
}

func (m *ModelWeights) valueRawAndHidden(feats []float64) (float64, [ValueHiddenDim]float64) {
	var h [ValueHiddenDim]float64
	raw := 0.0
	for i := 0; i < PositionFeatureDim && i < len(feats); i++ {
		raw += m.ValueWeights[i] * feats[i]
	}
	if !m.MLPReady {
		return raw, h
	}
	raw += m.ValueB2
	for k := 0; k < ValueHiddenDim; k++ {
		act := m.ValueB1[k]
		for i := 0; i < PositionFeatureDim && i < len(feats); i++ {
			act += m.ValueW1[k][i] * feats[i]
		}
		hk := math.Tanh(act)
		h[k] = hk
		raw += m.ValueW2[k] * hk
	}
	return raw, h
}

func (m *ModelWeights) policyLogitAndHidden(feats []float64) (float64, [PolicyHiddenDim]float64) {
	var h [PolicyHiddenDim]float64
	logit := 0.0
	for j := 0; j < MoveFeatureDim && j < len(feats); j++ {
		logit += m.PolicyWeights[j] * feats[j]
	}
	if !m.MLPReady {
		return logit, h
	}
	for k := 0; k < PolicyHiddenDim; k++ {
		act := m.PolicyB1[k]
		for j := 0; j < MoveFeatureDim && j < len(feats); j++ {
			act += m.PolicyW1[k][j] * feats[j]
		}
		hk := math.Tanh(act)
		h[k] = hk
		logit += m.PolicyW2[k] * hk
	}
	return logit, h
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
	raw, _ := m.valueRawAndHidden(feats)
	return math.Tanh(raw)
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
		logit, _ := m.policyLogitAndHidden(feats)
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

// BotPersonality selects a tactical playstyle modifier for MCTSBot weights.
type BotPersonality uint8

const (
	PersonalityBalanced BotPersonality = iota
	PersonalityAggressive
	PersonalityDefensive
)

// String returns the human-readable name of the personality.
func (p BotPersonality) String() string {
	switch p {
	case PersonalityAggressive:
		return "Aggressive"
	case PersonalityDefensive:
		return "Defensive"
	default:
		return "Balanced"
	}
}

// ApplyPersonality tunes a ModelWeights instance in-place for the requested playstyle.
func ApplyPersonality(m *ModelWeights, p BotPersonality) {
	if m == nil || p == PersonalityBalanced {
		return
	}
	switch p {
	case PersonalityAggressive:
		m.PolicyWeights[0] *= 1.35  // capture value
		m.PolicyWeights[4] *= 0.75  // lower risk aversion
		m.PolicyWeights[6] *= 1.50  // delivers check
		m.PolicyWeights[7] *= 1.25  // delivers checkmate
		m.PolicyWeights[12] *= 1.30 // pawn advancement
		m.ValueWeights[25] *= 1.35
		m.ValueWeights[26] *= 1.35
		m.ValueWeights[27] *= 1.35
		m.ValueWeights[43] *= 1.25 // score lead drive
	case PersonalityDefensive:
		m.PolicyWeights[4] *= 1.25  // higher risk aversion
		m.PolicyWeights[8] *= 1.50  // castling
		m.PolicyWeights[11] *= 1.45 // escapes attack
		m.ValueWeights[35] *= 1.60  // king safety
		m.ValueWeights[37] *= 1.30  // hanging piece penalty
		m.ValueWeights[41] *= 1.60  // king shield
		m.ValueWeights[42] *= 1.45  // enemy king danger
	}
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

package bot

import (
	"math"
	"math/rand"
)

// TrainOptions configures supervised / reinforcement updates on ModelWeights.
type TrainOptions struct {
	Epochs       int
	LearningRate float64
	L2Decay      float64
}

// DefaultTrainOptions returns stable SGD hyperparameters for linear/tanh weights.
func DefaultTrainOptions() TrainOptions {
	return TrainOptions{
		Epochs:       5,
		LearningRate: 0.01,
		L2Decay:      1e-4,
	}
}

// TrainMetrics reports training progress on a Dataset.
type TrainMetrics struct {
	SamplesProcessed int
	InitialValueMSE  float64
	FinalValueMSE    float64
	InitialPolicyNLL float64
	FinalPolicyNLL   float64
}

// TrainOnDataset updates m.ValueWeights and m.PolicyWeights in-place using ds.
func TrainOnDataset(m *ModelWeights, ds *Dataset, opts TrainOptions) TrainMetrics {
	if m == nil || ds == nil || len(ds.Samples) == 0 {
		return TrainMetrics{}
	}
	if opts.Epochs <= 0 {
		opts.Epochs = 1
	}
	if opts.LearningRate <= 0 {
		opts.LearningRate = 0.01
	}

	m.EnsureMLPInitialized(42)

	metrics := TrainMetrics{
		SamplesProcessed: len(ds.Samples) * opts.Epochs,
		InitialValueMSE:  computeValueMSE(m, ds),
		InitialPolicyNLL: computePolicyNLL(m, ds),
	}
	prior := DefaultTier1Model()
	anchorPull := opts.L2Decay * 2.0
	rng := rand.New(rand.NewSource(42))
	order := make([]int, len(ds.Samples))
	for i := range order {
		order[i] = i
	}

	for epoch := 0; epoch < opts.Epochs; epoch++ {
		rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		for _, idx := range order {
			s := ds.Samples[idx]
			// 1. Value head update: L = 0.5 * weight * (tanh(raw) - target)^2
			raw, vh := m.valueRawAndHidden(s.PositionFeatures)
			pred := math.Tanh(raw)
			dRaw := clampGrad(s.Weight * (pred - s.OutcomeValue) * (1.0 - pred*pred))
			vLR := opts.LearningRate
			vMlpLR := opts.LearningRate / float64(ValueHiddenDim)

			for i := 0; i < PositionFeatureDim && i < len(s.PositionFeatures); i++ {
				w := m.ValueWeights[i]
				w -= anchorPull * (w - prior.ValueWeights[i])
				m.ValueWeights[i] = w - vLR*dRaw*s.PositionFeatures[i]
			}
			m.ValueB2 = m.ValueB2*(1.0-opts.L2Decay) - vMlpLR*dRaw
			for k := 0; k < ValueHiddenDim; k++ {
				w2 := m.ValueW2[k]
				dAct := dRaw * w2 * (1.0 - vh[k]*vh[k])
				m.ValueW2[k] = w2*(1.0-opts.L2Decay) - vMlpLR*dRaw*vh[k]
				m.ValueB1[k] = m.ValueB1[k]*(1.0-opts.L2Decay) - vMlpLR*dAct
				for i := 0; i < PositionFeatureDim && i < len(s.PositionFeatures); i++ {
					m.ValueW1[k][i] = m.ValueW1[k][i]*(1.0-opts.L2Decay) - vMlpLR*dAct*s.PositionFeatures[i]
				}
			}

			// 2. Policy head update: contrastive softmax cross-entropy over legal moves
			if len(s.CandidateFeatures) > 1 && s.PlayedIndex >= 0 && s.PlayedIndex < len(s.CandidateFeatures) {
				probs, hiddens := candidateProbsAndHiddens(m, s.CandidateFeatures)
				advantage := 0.5 + 0.5*s.OutcomeValue // in [0, 1]
				if s.IsHuman && advantage < 0.65 {
					advantage = 0.65
				}
				pLR := opts.LearningRate * s.Weight * advantage

				var gradSkip [MoveFeatureDim]float64
				var gradW2 [PolicyHiddenDim]float64
				var gradB1 [PolicyHiddenDim]float64
				var gradW1 [PolicyHiddenDim][MoveFeatureDim]float64

				for cIdx, cf := range s.CandidateFeatures {
					coeff := probs[cIdx]
					if cIdx == s.PlayedIndex {
						coeff -= 1.0
					}
					for j := 0; j < MoveFeatureDim && j < len(cf); j++ {
						gradSkip[j] += coeff * cf[j]
					}
					hk := hiddens[cIdx]
					for k := 0; k < PolicyHiddenDim; k++ {
						gradW2[k] += coeff * hk[k]
						dAct := coeff * m.PolicyW2[k] * (1.0 - hk[k]*hk[k])
						gradB1[k] += dAct
						for j := 0; j < MoveFeatureDim && j < len(cf); j++ {
							gradW1[k][j] += dAct * cf[j]
						}
					}
				}
				pMlpLR := pLR / float64(PolicyHiddenDim)
				for j := 0; j < MoveFeatureDim; j++ {
					m.PolicyWeights[j] = m.PolicyWeights[j]*(1.0-opts.L2Decay) - pLR*clampGrad(gradSkip[j])
				}
				for k := 0; k < PolicyHiddenDim; k++ {
					m.PolicyW2[k] = m.PolicyW2[k]*(1.0-opts.L2Decay) - pMlpLR*clampGrad(gradW2[k])
					m.PolicyB1[k] = m.PolicyB1[k]*(1.0-opts.L2Decay) - pMlpLR*clampGrad(gradB1[k])
					for j := 0; j < MoveFeatureDim; j++ {
						m.PolicyW1[k][j] = m.PolicyW1[k][j]*(1.0-opts.L2Decay) - pMlpLR*clampGrad(gradW1[k][j])
					}
				}
			}
		}
	}

	m.GamesTrained += ds.NumGames
	metrics.FinalValueMSE = computeValueMSE(m, ds)
	metrics.FinalPolicyNLL = computePolicyNLL(m, ds)
	return metrics
}

func clampGrad(g float64) float64 {
	if g > 1.0 {
		return 1.0
	}
	if g < -1.0 {
		return -1.0
	}
	return g
}

func candidateProbs(m *ModelWeights, cands [][]float64) []float64 {
	probs, _ := candidateProbsAndHiddens(m, cands)
	return probs
}

func candidateProbsAndHiddens(m *ModelWeights, cands [][]float64) ([]float64, [][PolicyHiddenDim]float64) {
	n := len(cands)
	probs := make([]float64, n)
	hiddens := make([][PolicyHiddenDim]float64, n)
	maxLogit := -1e18
	for i, cf := range cands {
		logit, h := m.policyLogitAndHidden(cf)
		probs[i] = logit
		hiddens[i] = h
		if logit > maxLogit {
			maxLogit = logit
		}
	}
	sumExp := 0.0
	for i := range probs {
		probs[i] = math.Exp(probs[i] - maxLogit)
		sumExp += probs[i]
	}
	if sumExp > 0 {
		for i := range probs {
			probs[i] /= sumExp
		}
	}
	return probs, hiddens
}

func computeValueMSE(m *ModelWeights, ds *Dataset) float64 {
	if len(ds.Samples) == 0 {
		return 0
	}
	totalErr := 0.0
	totalW := 0.0
	for _, s := range ds.Samples {
		raw, _ := m.valueRawAndHidden(s.PositionFeatures)
		pred := math.Tanh(raw)
		diff := pred - s.OutcomeValue
		totalErr += s.Weight * diff * diff
		totalW += s.Weight
	}
	if totalW == 0 {
		return 0
	}
	return totalErr / totalW
}

func computePolicyNLL(m *ModelWeights, ds *Dataset) float64 {
	totalNLL := 0.0
	totalW := 0.0
	for _, s := range ds.Samples {
		if len(s.CandidateFeatures) <= 1 || s.PlayedIndex < 0 || s.PlayedIndex >= len(s.CandidateFeatures) {
			continue
		}
		probs := candidateProbs(m, s.CandidateFeatures)
		p := probs[s.PlayedIndex]
		if p < 1e-12 {
			p = 1e-12
		}
		totalNLL += s.Weight * (-math.Log(p))
		totalW += s.Weight
	}
	if totalW == 0 {
		return 0
	}
	return totalNLL / totalW
}

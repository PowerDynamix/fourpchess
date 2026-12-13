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
			// 1. Value head update: L = 0.5 * weight * (tanh(w·x) - target)^2
			sum := 0.0
			for i := 0; i < PositionFeatureDim && i < len(s.PositionFeatures); i++ {
				sum += m.ValueWeights[i] * s.PositionFeatures[i]
			}
			pred := math.Tanh(sum)
			err := pred - s.OutcomeValue
			gradScale := opts.LearningRate * s.Weight * err * (1.0 - pred*pred)

			for i := 0; i < PositionFeatureDim && i < len(s.PositionFeatures); i++ {
				w := m.ValueWeights[i]
				w -= anchorPull * (w - prior.ValueWeights[i])
				m.ValueWeights[i] = w - gradScale*s.PositionFeatures[i]
			}

			// 2. Policy head update: contrastive softmax cross-entropy over legal moves
			if len(s.CandidateFeatures) > 1 && s.PlayedIndex >= 0 && s.PlayedIndex < len(s.CandidateFeatures) {
				probs := candidateProbs(m, s.CandidateFeatures)
				advantage := 0.5 + 0.5*s.OutcomeValue // in [0, 1]
				if s.IsHuman && advantage < 0.65 {
					advantage = 0.65
				}
				pLR := opts.LearningRate * s.Weight * advantage

				var grad [MoveFeatureDim]float64
				for idx, cf := range s.CandidateFeatures {
					coeff := probs[idx]
					if idx == s.PlayedIndex {
						coeff -= 1.0
					}
					for j := 0; j < MoveFeatureDim && j < len(cf); j++ {
						grad[j] += coeff * cf[j]
					}
				}
				for j := 0; j < MoveFeatureDim; j++ {
					m.PolicyWeights[j] = m.PolicyWeights[j]*(1.0-opts.L2Decay) - pLR*grad[j]
				}
			}
		}
	}

	m.GamesTrained += ds.NumGames
	metrics.FinalValueMSE = computeValueMSE(m, ds)
	metrics.FinalPolicyNLL = computePolicyNLL(m, ds)
	return metrics
}

func candidateProbs(m *ModelWeights, cands [][]float64) []float64 {
	n := len(cands)
	probs := make([]float64, n)
	maxLogit := -1e18
	for i, cf := range cands {
		logit := 0.0
		for j := 0; j < MoveFeatureDim && j < len(cf); j++ {
			logit += m.PolicyWeights[j] * cf[j]
		}
		probs[i] = logit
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
	return probs
}

func computeValueMSE(m *ModelWeights, ds *Dataset) float64 {
	if len(ds.Samples) == 0 {
		return 0
	}
	totalErr := 0.0
	totalW := 0.0
	for _, s := range ds.Samples {
		sum := 0.0
		for i := 0; i < PositionFeatureDim && i < len(s.PositionFeatures); i++ {
			sum += m.ValueWeights[i] * s.PositionFeatures[i]
		}
		pred := math.Tanh(sum)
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

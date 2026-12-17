package bot

import "testing"

func TestApplyPersonalityAdjustsWeights(t *testing.T) {
	base := DefaultTier1Model()

	bal := base.Clone()
	ApplyPersonality(bal, PersonalityBalanced)
	if bal.PolicyWeights[0] != base.PolicyWeights[0] || bal.ValueWeights[41] != base.ValueWeights[41] {
		t.Fatal("Balanced personality should leave weights unchanged")
	}

	agg := base.Clone()
	ApplyPersonality(agg, PersonalityAggressive)
	if agg.PolicyWeights[0] <= base.PolicyWeights[0] || agg.PolicyWeights[6] <= base.PolicyWeights[6] {
		t.Fatal("Aggressive personality should boost capture and check priors")
	}

	def := base.Clone()
	ApplyPersonality(def, PersonalityDefensive)
	if def.ValueWeights[41] <= base.ValueWeights[41] || def.PolicyWeights[8] <= base.PolicyWeights[8] {
		t.Fatal("Defensive personality should boost king shield and castling priors")
	}
}

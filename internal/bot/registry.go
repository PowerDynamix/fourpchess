package bot

import (
	"fmt"
	"sort"
	"sync"
)

// Factory constructs a Bot instance with the given PRNG seed.
type Factory func(seed int64) Bot

// BotSpec describes a registered bot implementation or trained checkpoint.
type BotSpec struct {
	ID          string
	Name        string
	Tier        int
	Description string
	New         Factory
}

var (
	regMu sync.RWMutex
	reg   = make(map[string]BotSpec)
)

// Register adds or replaces a bot specification in the global registry.
func Register(spec BotSpec) {
	regMu.Lock()
	defer regMu.Unlock()
	reg[spec.ID] = spec
}

// List returns all registered bot specs sorted by Tier, then ID.
func List() []BotSpec {
	regMu.RLock()
	defer regMu.RUnlock()
	out := make([]BotSpec, 0, len(reg))
	for _, spec := range reg {
		out = append(out, spec)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tier != out[j].Tier {
			return out[i].Tier < out[j].Tier
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Create instantiates a registered bot by ID.
func Create(id string, seed int64) (Bot, error) {
	regMu.RLock()
	spec, ok := reg[id]
	regMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("bot: unknown bot id %q", id)
	}
	return spec.New(seed), nil
}

func init() {
	Register(BotSpec{
		ID:          "random",
		Name:        "Random (Tier 0)",
		Tier:        0,
		Description: "Picks a uniformly random legal move.",
		New:         func(seed int64) Bot { return NewRandomBot(seed) },
	})
	Register(BotSpec{
		ID:          "greedy",
		Name:        "Greedy Capture (Tier 0)",
		Tier:        0,
		Description: "Prefers immediate material captures, promotions, and checks.",
		New:         func(seed int64) Bot { return NewGreedyBot(seed) },
	})
	Register(BotSpec{
		ID:          "mcts-tier1",
		Name:        "MCTS (Tier 1)",
		Tier:        1,
		Description: "Pure-Go PUCT MCTS guided by tunable value and policy weights.",
		New:         func(seed int64) Bot { return NewMCTSBot(DefaultTier1Model(), DefaultMCTSConfig(), seed) },
	})
}

// RegisterCheckpoint loads a saved ModelWeights file and registers it as a selectable bot.
func RegisterCheckpoint(id, modelPath string) error {
	m, err := LoadModelFile(modelPath)
	if err != nil {
		return err
	}
	Register(BotSpec{
		ID:          id,
		Name:        m.Name,
		Tier:        m.Tier,
		Description: fmt.Sprintf("Trained checkpoint (%d games)", m.GamesTrained),
		New:         func(seed int64) Bot { return NewMCTSBot(m.Clone(), DefaultMCTSConfig(), seed) },
	})
	return nil
}

package bot

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

// GatingConfig configures an automated self-play, retrain, and arena gating loop.
type GatingConfig struct {
	Cycles          int
	SelfPlayGames   int
	Mode            game.Mode
	MCTSIters       int
	MaxPlies        int
	ReplaysDir      string
	HumanWeight     float64
	DiverseSelfPlay bool
	Epochs          int
	LearningRate    float64
	L2Decay         float64

	GateEnabled bool
	ArenaGames  int
	ArenaIters  int
	MinWinRate  float64 // <= 0 uses mode default (0.28 FFA, 0.55 Teams)

	ModelIn    string
	OutDir     string
	LatestPath string
	Seed       int64
	Workers    int
}

// DefaultGatingConfig returns standard defaults for the self-play + arena gating loop.
func DefaultGatingConfig(mode game.Mode) GatingConfig {
	minWR := 0.28
	if mode == game.ModeTeams {
		minWR = 0.55
	}
	return GatingConfig{
		Cycles:        1,
		SelfPlayGames: 12,
		Mode:          mode,
		MCTSIters:     40,
		MaxPlies:      200,
		HumanWeight:   3.0,
		Epochs:        10,
		LearningRate:  0.01,
		L2Decay:       1e-4,
		GateEnabled:   true,
		ArenaGames:    8,
		ArenaIters:    40,
		MinWinRate:    minWR,
		OutDir:        "models",
		LatestPath:    filepath.Join("models", "latest.json"),
		Seed:          time.Now().UnixNano(),
		Workers:       max(1, runtime.NumCPU()/2),
	}
}

// GatingCycleResult captures the outcome of a single self-play + retrain + arena cycle.
type GatingCycleResult struct {
	Cycle           int
	ReplayGames     int
	ReplaySamples   int
	SelfPlayGames   int
	SelfPlaySamples int
	TrainMetrics    TrainMetrics
	CheckpointPath  string
	Arena           ArenaResult
	MinWinRate      float64
	Promoted        bool
}

// GatingSummary aggregates all cycles in a gating run.
type GatingSummary struct {
	Cycles        []GatingCycleResult
	PromotedCount int
	LatestPath    string
}

// DefaultMinWinRate returns the default promotion win-rate threshold for the given mode.
func DefaultMinWinRate(mode game.Mode) float64 {
	if mode == game.ModeTeams {
		return 0.55
	}
	return 0.28
}

// RunGatingLoop executes cfg.Cycles iterations of headless MCTS self-play, weight retraining,
// and Arena tournament evaluation before promoting winning checkpoints to cfg.LatestPath.
func RunGatingLoop(cfg GatingConfig) (GatingSummary, error) {
	if cfg.Cycles <= 0 {
		cfg.Cycles = 1
	}
	if cfg.MCTSIters <= 0 {
		cfg.MCTSIters = 40
	}
	if cfg.ArenaIters <= 0 {
		cfg.ArenaIters = cfg.MCTSIters
	}
	if cfg.MaxPlies <= 0 {
		cfg.MaxPlies = 200
	}
	if cfg.Epochs <= 0 {
		cfg.Epochs = 10
	}
	if cfg.LearningRate <= 0 {
		cfg.LearningRate = 0.01
	}
	if cfg.OutDir == "" {
		cfg.OutDir = "models"
	}
	if cfg.LatestPath == "" {
		cfg.LatestPath = filepath.Join(cfg.OutDir, "latest.json")
	}
	if cfg.MinWinRate <= 0 {
		cfg.MinWinRate = DefaultMinWinRate(cfg.Mode)
	}
	if cfg.GateEnabled && cfg.ArenaGames <= 0 {
		cfg.ArenaGames = 8
	}

	incumbent, err := loadInitialIncumbent(cfg.ModelIn, cfg.LatestPath)
	if err != nil {
		return GatingSummary{}, err
	}

	opts := DefaultDatasetOptions()
	if cfg.HumanWeight > 0 {
		opts.HumanWeight = cfg.HumanWeight
	}

	replayDS := &Dataset{}
	if cfg.ReplaysDir != "" {
		if _, statErr := os.Stat(cfg.ReplaysDir); statErr == nil {
			loadedDS, loadErr := LoadDatasetFromDir(cfg.ReplaysDir, opts)
			if loadErr != nil {
				return GatingSummary{}, fmt.Errorf("load replays from %s: %w", cfg.ReplaysDir, loadErr)
			}
			replayDS = loadedDS
		}
	}
	replayStats := replayDS.Stats()

	if err := os.MkdirAll(cfg.OutDir, 0o755); err != nil {
		return GatingSummary{}, fmt.Errorf("create out-dir %s: %w", cfg.OutDir, err)
	}
	if err := os.MkdirAll(filepath.Dir(cfg.LatestPath), 0o755); err != nil {
		return GatingSummary{}, fmt.Errorf("create latest-dir: %w", err)
	}

	summary := GatingSummary{
		Cycles:     make([]GatingCycleResult, 0, cfg.Cycles),
		LatestPath: cfg.LatestPath,
	}

	for cycle := 1; cycle <= cfg.Cycles; cycle++ {
		cycleSeed := cfg.Seed + int64(cycle)*100000
		candidate := incumbent.Clone()

		combined := &Dataset{
			NumGames: replayDS.NumGames,
			Samples:  append([]TrainingSample(nil), replayDS.Samples...),
		}

		spGames, spSamples := 0, 0
		if cfg.SelfPlayGames > 0 {
			records, spErr := generateSelfPlayRecords(incumbent, cfg, cycleSeed)
			if spErr != nil {
				return summary, fmt.Errorf("cycle %d self-play: %w", cycle, spErr)
			}
			spDS, dsErr := BuildDatasetFromRecords(records, opts)
			if dsErr != nil {
				return summary, fmt.Errorf("cycle %d dataset: %w", cycle, dsErr)
			}
			spGames = spDS.NumGames
			spSamples = len(spDS.Samples)
			combined.NumGames += spDS.NumGames
			combined.Samples = append(combined.Samples, spDS.Samples...)
		}

		if len(combined.Samples) == 0 {
			return summary, fmt.Errorf("cycle %d: no training samples found (set SelfPlayGames > 0 or provide replays)", cycle)
		}

		metrics := TrainOnDataset(candidate, combined, TrainOptions{
			Epochs:       cfg.Epochs,
			LearningRate: cfg.LearningRate,
			L2Decay:      cfg.L2Decay,
		})
		candidate.Version++
		candidate.Tier = 2
		candidate.Name = fmt.Sprintf("Trained (v%d, %dg)", candidate.Version, candidate.GamesTrained)

		ckptName := fmt.Sprintf("checkpoint_v%d_c%d_%s.json", candidate.Version, cycle, time.Now().Format("20060102_150405"))
		ckptPath := filepath.Join(cfg.OutDir, ckptName)
		if err := SaveModelFile(ckptPath, candidate); err != nil {
			return summary, fmt.Errorf("cycle %d save checkpoint: %w", cycle, err)
		}

		var arenaRes ArenaResult
		promoted := true
		if cfg.GateEnabled {
			candMCTS := MCTSConfig{Iterations: cfg.ArenaIters, ExplorationC: 1.4}
			oppMCTS := MCTSConfig{Iterations: cfg.ArenaIters, ExplorationC: 1.4}
			candFactory := func(s int64) Bot {
				return NewMCTSBot(candidate.Clone(), candMCTS, s)
			}
			oppFactory := func(s int64) Bot {
				return NewMCTSBot(incumbent.Clone(), oppMCTS, s)
			}
			arenaRes, err = RunArena(candFactory, oppFactory, candidate.Name, incumbent.Name, ArenaConfig{
				Games:    cfg.ArenaGames,
				Mode:     cfg.Mode,
				MaxPlies: cfg.MaxPlies,
				Seed:     cycleSeed + 777,
				Workers:  cfg.Workers,
			})
			if err != nil {
				return summary, fmt.Errorf("cycle %d arena: %w", cycle, err)
			}
			promoted = arenaRes.WinRate >= cfg.MinWinRate
		}

		if promoted {
			if err := SaveModelFile(cfg.LatestPath, candidate); err != nil {
				return summary, fmt.Errorf("cycle %d promote latest: %w", cycle, err)
			}
			incumbent = candidate
			summary.PromotedCount++
		}

		summary.Cycles = append(summary.Cycles, GatingCycleResult{
			Cycle:           cycle,
			ReplayGames:     replayStats.Games,
			ReplaySamples:   replayStats.TotalSamples,
			SelfPlayGames:   spGames,
			SelfPlaySamples: spSamples,
			TrainMetrics:    metrics,
			CheckpointPath:  ckptPath,
			Arena:           arenaRes,
			MinWinRate:      cfg.MinWinRate,
			Promoted:        promoted,
		})
	}

	return summary, nil
}

func loadInitialIncumbent(modelIn, latestPath string) (*ModelWeights, error) {
	if modelIn != "" {
		m, err := LoadModelFile(modelIn)
		if err != nil {
			return nil, fmt.Errorf("load model %s: %w", modelIn, err)
		}
		return m, nil
	}
	if latestPath != "" {
		if _, err := os.Stat(latestPath); err == nil {
			m, loadErr := LoadModelFile(latestPath)
			if loadErr == nil {
				return m, nil
			}
		}
	}
	return DefaultTier1Model(), nil
}

func generateSelfPlayRecords(model *ModelWeights, cfg GatingConfig, seedBase int64) ([]storage.GameRecord, error) {
	mctsCfg := MCTSConfig{
		Iterations:   cfg.MCTSIters,
		ExplorationC: 1.4,
	}
	perGame := make([][]storage.GameRecord, cfg.SelfPlayGames)
	errs := make([]error, cfg.SelfPlayGames)

	runOne := func(gIdx int) {
		var seats [game.PlayerCount]Bot
		for p := game.Player(0); p < game.PlayerCount; p++ {
			s := seedBase + int64(gIdx*1000+int(p)*97)
			if cfg.DiverseSelfPlay && gIdx%2 == 1 {
				switch (int(p) + gIdx) % game.PlayerCount {
				case 0, 1:
					seats[p] = NewMCTSBot(model.Clone(), mctsCfg, s)
				case 2:
					seats[p] = NewMCTSBot(DefaultTier1Model(), mctsCfg, s)
				default:
					seats[p] = NewGreedyBot(s)
				}
			} else {
				seats[p] = NewMCTSBot(model.Clone(), mctsCfg, s)
			}
		}
		recs, err := RunSelfPlay(seats, SelfPlayConfig{
			NumGames: 1,
			Mode:     cfg.Mode,
			MaxPlies: cfg.MaxPlies,
			Seed:     seedBase + int64(gIdx*100),
		})
		if err != nil {
			errs[gIdx] = fmt.Errorf("game %d: %w", gIdx, err)
			return
		}
		perGame[gIdx] = recs
	}

	workers := cfg.Workers
	if workers <= 1 || cfg.SelfPlayGames <= 1 {
		for gIdx := 0; gIdx < cfg.SelfPlayGames; gIdx++ {
			runOne(gIdx)
		}
	} else {
		if workers > cfg.SelfPlayGames {
			workers = cfg.SelfPlayGames
		}
		jobs := make(chan int, cfg.SelfPlayGames)
		for gIdx := 0; gIdx < cfg.SelfPlayGames; gIdx++ {
			jobs <- gIdx
		}
		close(jobs)
		done := make(chan struct{}, workers)
		for w := 0; w < workers; w++ {
			go func() {
				for gIdx := range jobs {
					runOne(gIdx)
				}
				done <- struct{}{}
			}()
		}
		for w := 0; w < workers; w++ {
			<-done
		}
	}

	allRecords := make([]storage.GameRecord, 0, cfg.SelfPlayGames)
	for gIdx := 0; gIdx < cfg.SelfPlayGames; gIdx++ {
		if errs[gIdx] != nil {
			return nil, errs[gIdx]
		}
		allRecords = append(allRecords, perGame[gIdx]...)
	}
	return allRecords, nil
}

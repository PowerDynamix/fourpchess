package bot

import (
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

// TrainingSample represents one supervised/RL training example extracted from a game log.
type TrainingSample struct {
	Ply               int         `json:"ply"`
	Player            game.Player `json:"player"`
	Mode              game.Mode   `json:"mode"`
	IsHuman           bool        `json:"is_human"`
	PositionFeatures  []float64   `json:"position_features"`
	Move              game.Move   `json:"move"`
	MoveFeatures      []float64   `json:"move_features"`
	CandidateFeatures [][]float64 `json:"candidate_features,omitempty"`
	PlayedIndex       int         `json:"played_index"`
	OutcomeValue      float64     `json:"outcome_value"`
	Weight            float64     `json:"weight"`
}

// DatasetOptions configures how game logs are converted into training samples.
type DatasetOptions struct {
	IncludeIncomplete bool
	SkipInvalid       bool    // Skip legacy/corrupted replay files instead of failing LoadDatasetFromDir
	HumanWeight       float64 // Weight multiplier for human-played moves (default 2.0)
	BotWeight         float64 // Weight multiplier for bot-played moves (default 1.0)
}

// DefaultDatasetOptions returns sensible defaults prioritizing human game logs.
func DefaultDatasetOptions() DatasetOptions {
	return DatasetOptions{
		IncludeIncomplete: false,
		SkipInvalid:       true,
		HumanWeight:       2.0,
		BotWeight:         1.0,
	}
}

// DatasetStats summarizes the contents of a Dataset.
type DatasetStats struct {
	Games        int
	TotalSamples int
	HumanSamples int
	BotSamples   int
}

// Dataset holds extracted training samples from one or more recorded games.
type Dataset struct {
	NumGames int
	Samples  []TrainingSample
}

// Stats computes summary counts over the dataset.
func (d *Dataset) Stats() DatasetStats {
	st := DatasetStats{
		Games:        d.NumGames,
		TotalSamples: len(d.Samples),
	}
	for _, s := range d.Samples {
		if s.IsHuman {
			st.HumanSamples++
		} else {
			st.BotSamples++
		}
	}
	return st
}

// BuildDatasetFromRecords replays each GameRecord and extracts TrainingSamples.
func BuildDatasetFromRecords(records []storage.GameRecord, opts DatasetOptions) (*Dataset, error) {
	if opts.HumanWeight <= 0 {
		opts.HumanWeight = 1.0
	}
	if opts.BotWeight <= 0 {
		opts.BotWeight = 1.0
	}

	ds := &Dataset{}
	for recIdx, rec := range records {
		if !rec.Outcome.GameOver && !opts.IncludeIncomplete {
			continue
		}
		if len(rec.Moves) == 0 {
			continue
		}

		cur := game.NewGame(rec.Mode)
		cur.DisableAutoDraw = true
		cur.AllowResignedSelfCapture = rec.AllowResignedSelfCapture
		ds.NumGames++

		advancePastEliminated := func(from game.Player) {
			if cur.GameOver {
				return
			}
			for step := 1; step <= game.PlayerCount; step++ {
				next := game.Player((int(from) + step) % game.PlayerCount)
				if !cur.Eliminated[next] {
					cur.Turn = next
					return
				}
			}
		}

		for plyIdx, mr := range rec.Moves {
			if cur.GameOver {
				break
			}
			if mr.IsResign {
				if mr.Notation == "stalemate" {
					cur.Eliminated[mr.Player] = true
					cur.EnPassant[mr.Player] = nil
				} else {
					cur.Resign(mr.Player)
				}
				if cur.Turn == mr.Player {
					advancePastEliminated(mr.Player)
				}
				continue
			}
			for step := 0; cur.Turn != mr.Player && !cur.GameOver && step < game.PlayerCount; step++ {
				skipped := cur.Turn
				cur.Resign(skipped)
				advancePastEliminated(skipped)
			}
			if cur.GameOver {
				break
			}
			if cur.Turn != mr.Player {
				return nil, fmt.Errorf("record %d ply %d (%s): expected turn %s, got %s", recIdx, plyIdx+1, mr.Move.Algebraic(), cur.Turn, mr.Player)
			}
			mover := cur.Turn
			isHuman := isHumanSeat(rec.Seats[mover])
			weight := opts.BotWeight
			if isHuman {
				weight = opts.HumanWeight
			}

			posFeats := ExtractPositionFeatures(cur, mover)
			mvFeats := ExtractMoveFeatures(cur, mr.Move)
			outcomeVal := computeOutcomeValue(rec, mover)

			legal := cur.LegalMovesFor(mover)
			candFeats := make([][]float64, 0, len(legal))
			playedIdx := -1
			for _, lm := range legal {
				if lm == mr.Move {
					playedIdx = len(candFeats)
					candFeats = append(candFeats, mvFeats)
				} else {
					candFeats = append(candFeats, ExtractMoveFeatures(cur, lm))
				}
			}

			if err := cur.MakeMove(mr.Move); err != nil {
				return nil, fmt.Errorf("record %d ply %d (%s): %w", recIdx, plyIdx+1, mr.Move.Algebraic(), err)
			}
			if mr.IsCheckmate && !cur.GameOver {
				for opp := game.Player(0); opp < game.PlayerCount; opp++ {
					if opp != mover && !cur.Eliminated[opp] && cur.InCheck(opp) && len(cur.LegalMovesFor(opp)) == 0 {
						cur.Eliminated[opp] = true
						cur.EnPassant[opp] = nil
						if cur.Turn == opp {
							advancePastEliminated(opp)
						}
					}
				}
			}
			if mr.ResignAfter && !cur.GameOver {
				cur.Resign(mover)
			}

			ds.Samples = append(ds.Samples, TrainingSample{
				Ply:               mr.Ply,
				Player:            mover,
				Mode:              rec.Mode,
				IsHuman:           isHuman,
				PositionFeatures:  posFeats,
				Move:              mr.Move,
				MoveFeatures:      mvFeats,
				CandidateFeatures: candFeats,
				PlayedIndex:       playedIdx,
				OutcomeValue:      outcomeVal,
				Weight:            weight,
			})
		}
	}
	return ds, nil
}

// LoadDatasetFromDir loads all *.json and *.pgn4 GameRecord files recursively from dir,
// deduplicates identical games, and builds a Dataset.
func LoadDatasetFromDir(dir string, opts DatasetOptions) (*Dataset, error) {
	var pgnPaths, jsonPaths []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		lower := strings.ToLower(d.Name())
		switch {
		case strings.HasSuffix(lower, ".pgn4"):
			pgnPaths = append(pgnPaths, path)
		case strings.HasSuffix(lower, ".json"):
			jsonPaths = append(jsonPaths, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(pgnPaths)
	sort.Strings(jsonPaths)

	seen := make(map[string]struct{})
	var records []storage.GameRecord
	addRecord := func(rec storage.GameRecord) {
		fp := recordFingerprint(rec)
		if _, dup := seen[fp]; dup {
			return
		}
		seen[fp] = struct{}{}
		records = append(records, rec)
	}

	// Load individual .pgn4 files first so matching archive .json bundles deduplicate cleanly.
	for _, fullPath := range pgnPaths {
		rec, err := storage.LoadPGN4File(fullPath)
		if err != nil {
			if opts.SkipInvalid {
				continue
			}
			return nil, fmt.Errorf("load %s: %w", filepath.Base(fullPath), err)
		}
		addRecord(rec)
	}
	for _, fullPath := range jsonPaths {
		if bundle, err := storage.LoadArchiveBundleJSON(fullPath); err == nil && len(bundle) > 0 {
			for _, rec := range bundle {
				addRecord(rec)
			}
			continue
		}
		rec, err := storage.LoadGameRecordFile(fullPath)
		if err != nil {
			if opts.SkipInvalid {
				continue
			}
			return nil, fmt.Errorf("load %s: %w", filepath.Base(fullPath), err)
		}
		addRecord(rec)
	}
	return BuildDatasetFromRecords(records, opts)
}

func recordFingerprint(rec storage.GameRecord) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%d|%v|%d|%v", rec.Mode, rec.Seats, len(rec.Moves), rec.Scores)
	n := len(rec.Moves)
	for i := 0; i < n && i < 4; i++ {
		fmt.Fprintf(&sb, "|%d:%s", rec.Moves[i].Player, rec.Moves[i].Notation)
	}
	if n > 4 {
		for i := n - 2; i < n; i++ {
			fmt.Fprintf(&sb, "|%d:%s", rec.Moves[i].Player, rec.Moves[i].Notation)
		}
	}
	return sb.String()
}

func isHumanSeat(seat string) bool {
	trimmed := strings.TrimSpace(seat)
	if trimmed == "" || strings.EqualFold(trimmed, "human") {
		return true
	}
	lower := strings.ToLower(trimmed)
	return lower != "bot" && !strings.HasPrefix(lower, "bot:")
}

func computeOutcomeValue(rec storage.GameRecord, p game.Player) float64 {
	if !rec.Outcome.GameOver || rec.Outcome.IsDraw || !rec.Outcome.HasWinner {
		return 0.0
	}
	if rec.Mode == game.ModeTeams {
		pTeam := 0
		if p == game.Blue || p == game.Green {
			pTeam = 1
		}
		if pTeam == rec.Outcome.WinnerTeam {
			return 1.0
		}
		return -1.0
	}

	// ModeFFA: combine win/loss signal with relative score advantage
	winSignal := -0.5
	if p == rec.Outcome.Winner {
		winSignal = 0.7
	}
	var otherTotal int
	for q := game.Player(0); q < game.PlayerCount; q++ {
		if q != p {
			otherTotal += rec.Scores[q]
		}
	}
	avgOther := float64(otherTotal) / 3.0
	scoreSignal := 0.3 * math.Tanh((float64(rec.Scores[p])-avgOther)/15.0)
	val := winSignal + scoreSignal
	if val > 1.0 {
		val = 1.0
	} else if val < -1.0 {
		val = -1.0
	}
	return val
}

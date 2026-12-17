package storage

import (
	"encoding/json"
	"math"
	"os"
	"time"
)

const (
	// DefaultStatsPath is the default file path for persistent player stats.
	DefaultStatsPath = "stats.json"
	maxStatsHistory  = 30
)

// MatchStatEntry records the outcome of a completed local or LAN match.
type MatchStatEntry struct {
	Timestamp   string `json:"timestamp"`
	Mode        string `json:"mode"`
	Result      string `json:"result"` // "Win", "Loss", or "Draw"
	PlayerScore int    `json:"player_score"`
	SeatLabel   string `json:"seat_label"`
	VsSummary   string `json:"vs_summary"`
	EloAfter    int    `json:"elo_after,omitempty"`
	EloDelta    int    `json:"elo_delta,omitempty"`
}

// ReviewStatEntry records accuracy metrics from a completed Game Review.
type ReviewStatEntry struct {
	Timestamp        string     `json:"timestamp"`
	Source           string     `json:"source"`
	Mode             string     `json:"mode"`
	AvgAccuracy      float64    `json:"avg_accuracy"`
	PlayerAccuracies [4]float64 `json:"player_accuracies"`
	MoveCount        int        `json:"move_count"`
	IsLLM            bool       `json:"is_llm,omitempty"`
}

// PuzzleStatEntry records a puzzle attempt and resulting streak.
type PuzzleStatEntry struct {
	Timestamp   string `json:"timestamp"`
	Title       string `json:"title"`
	Kind        string `json:"kind"`
	Solved      bool   `json:"solved"`
	StreakAfter int    `json:"streak_after"`
}

// PlayerStats stores persistent local match W/L records, Game Review accuracy history,
// and puzzle streak/history.
type PlayerStats struct {
	MatchesPlayed int `json:"matches_played"`
	Wins          int `json:"wins"`
	Losses        int `json:"losses"`
	Draws         int `json:"draws"`
	FFAMatches    int `json:"ffa_matches"`
	FFAWins       int `json:"ffa_wins"`
	TeamMatches   int `json:"team_matches"`
	TeamWins      int `json:"team_wins"`

	EloRating  int   `json:"elo_rating,omitempty"`
	PeakElo    int   `json:"peak_elo,omitempty"`
	EloHistory []int `json:"elo_history,omitempty"`

	ReviewsCount     int     `json:"reviews_count"`
	TotalAccuracySum float64 `json:"total_accuracy_sum"`
	BestAccuracy     float64 `json:"best_accuracy"`

	PuzzlesAttempted    int `json:"puzzles_attempted"`
	PuzzlesSolved       int `json:"puzzles_solved"`
	PuzzlesFailed       int `json:"puzzles_failed"`
	CurrentPuzzleStreak int `json:"current_puzzle_streak"`
	BestPuzzleStreak    int `json:"best_puzzle_streak"`
	BestPuzzleRush      int `json:"best_puzzle_rush,omitempty"`

	RecentMatches []MatchStatEntry  `json:"recent_matches,omitempty"`
	RecentReviews []ReviewStatEntry `json:"recent_reviews,omitempty"`
	RecentPuzzles []PuzzleStatEntry `json:"recent_puzzles,omitempty"`
}

// DefaultElo is the starting 4-player ELO rating.
const DefaultElo = 1500

// EffectiveElo returns the current ELO rating, defaulting to 1500 if uninitialized.
func (s PlayerStats) EffectiveElo() int {
	if s.EloRating <= 0 {
		return DefaultElo
	}
	return s.EloRating
}

// EffectivePeakElo returns the highest achieved ELO rating.
func (s PlayerStats) EffectivePeakElo() int {
	cur := s.EffectiveElo()
	if s.PeakElo < cur {
		return cur
	}
	return s.PeakElo
}

// UpdateEloForMatch updates EloRating, PeakElo, and EloHistory for a completed match.
func (s *PlayerStats) UpdateEloForMatch(result, mode string, avgOpponentElo int) (newElo, delta int) {
	if s.EloRating <= 0 {
		s.EloRating = DefaultElo
	}
	if s.PeakElo < s.EloRating {
		s.PeakElo = s.EloRating
	}
	if avgOpponentElo <= 0 {
		avgOpponentElo = DefaultElo
	}

	var expected, actual float64
	if mode == "Teams" {
		expected = 1.0 / (1.0 + math.Pow(10.0, float64(avgOpponentElo-s.EloRating)/400.0))
		switch result {
		case "Win":
			actual = 1.0
		case "Draw":
			actual = 0.5
		default:
			actual = 0.0
		}
	} else {
		// 4-player FFA: equal-rated baseline expected win share is 1/4 = 0.25.
		expected = 1.0 / (1.0 + 3.0*math.Pow(10.0, float64(avgOpponentElo-s.EloRating)/400.0))
		switch result {
		case "Win":
			actual = 1.0
		case "Draw":
			actual = 0.25
		default:
			actual = 0.0
		}
	}

	delta = int(math.Round(32.0 * (actual - expected)))
	s.EloRating += delta
	if s.EloRating < 100 {
		s.EloRating = 100
	}
	if s.EloRating > s.PeakElo {
		s.PeakElo = s.EloRating
	}
	s.EloHistory = append(s.EloHistory, s.EloRating)
	if len(s.EloHistory) > maxStatsHistory {
		s.EloHistory = s.EloHistory[len(s.EloHistory)-maxStatsHistory:]
	}
	return s.EloRating, delta
}

// WinRate returns the overall win percentage in [0, 100].
func (s PlayerStats) WinRate() float64 {
	if s.MatchesPlayed <= 0 {
		return 0
	}
	return float64(s.Wins) * 100 / float64(s.MatchesPlayed)
}

// AverageAccuracy returns the mean Game Review accuracy in [0, 100].
func (s PlayerStats) AverageAccuracy() float64 {
	if s.ReviewsCount <= 0 {
		return 0
	}
	return s.TotalAccuracySum / float64(s.ReviewsCount)
}

// PuzzleSolveRate returns the puzzle solve percentage in [0, 100].
func (s PlayerStats) PuzzleSolveRate() float64 {
	if s.PuzzlesAttempted <= 0 {
		return 0
	}
	return float64(s.PuzzlesSolved) * 100 / float64(s.PuzzlesAttempted)
}

// RecordMatch adds a completed match result to the player's stats.
func (s *PlayerStats) RecordMatch(entry MatchStatEntry) {
	if entry.Timestamp == "" {
		entry.Timestamp = time.Now().Format("2006-01-02 15:04")
	}
	s.MatchesPlayed++
	switch entry.Result {
	case "Win":
		s.Wins++
	case "Draw":
		s.Draws++
	default:
		entry.Result = "Loss"
		s.Losses++
	}
	if entry.Mode == "Teams" {
		s.TeamMatches++
		if entry.Result == "Win" {
			s.TeamWins++
		}
	} else {
		s.FFAMatches++
		if entry.Result == "Win" {
			s.FFAWins++
		}
	}
	s.RecentMatches = prependBounded(s.RecentMatches, entry, maxStatsHistory)
}

// RecordReview adds a completed Game Review accuracy summary to the player's stats.
func (s *PlayerStats) RecordReview(entry ReviewStatEntry) {
	if entry.Timestamp == "" {
		entry.Timestamp = time.Now().Format("2006-01-02 15:04")
	}
	s.ReviewsCount++
	s.TotalAccuracySum += entry.AvgAccuracy
	if entry.AvgAccuracy > s.BestAccuracy {
		s.BestAccuracy = entry.AvgAccuracy
	}
	s.RecentReviews = prependBounded(s.RecentReviews, entry, maxStatsHistory)
}

// RecordPuzzleRush updates BestPuzzleRush if score exceeds the previous high score.
func (s *PlayerStats) RecordPuzzleRush(score int) {
	if score > s.BestPuzzleRush {
		s.BestPuzzleRush = score
	}
}

// RecordPuzzle adds a puzzle attempt (solved or failed) and updates streak counters.
func (s *PlayerStats) RecordPuzzle(title, kind string, solved bool) {
	s.PuzzlesAttempted++
	if solved {
		s.PuzzlesSolved++
		s.CurrentPuzzleStreak++
		if s.CurrentPuzzleStreak > s.BestPuzzleStreak {
			s.BestPuzzleStreak = s.CurrentPuzzleStreak
		}
	} else {
		s.PuzzlesFailed++
		s.CurrentPuzzleStreak = 0
	}
	entry := PuzzleStatEntry{
		Timestamp:   time.Now().Format("2006-01-02 15:04"),
		Title:       title,
		Kind:        kind,
		Solved:      solved,
		StreakAfter: s.CurrentPuzzleStreak,
	}
	s.RecentPuzzles = prependBounded(s.RecentPuzzles, entry, maxStatsHistory)
}

func prependBounded[T any](items []T, entry T, limit int) []T {
	out := make([]T, 0, min(len(items)+1, limit))
	out = append(out, entry)
	for i := 0; i < len(items) && len(out) < limit; i++ {
		out = append(out, items[i])
	}
	return out
}

// LoadStatsFile loads persistent player stats from disk, returning empty stats if missing or invalid.
func LoadStatsFile(path string) PlayerStats {
	data, err := os.ReadFile(path)
	if err != nil {
		return PlayerStats{}
	}
	var st PlayerStats
	if err := json.Unmarshal(data, &st); err != nil {
		return PlayerStats{}
	}
	return st
}

// SaveStatsFile writes persistent player stats to disk as indented JSON.
func SaveStatsFile(path string, st PlayerStats) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

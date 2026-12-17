package storage

import (
	"path/filepath"
	"testing"
)

func TestPlayerStatsMatchReviewPuzzlePersistence(t *testing.T) {
	var st PlayerStats
	st.RecordMatch(MatchStatEntry{
		Mode:        "FFA",
		Result:      "Win",
		PlayerScore: 42,
		SeatLabel:   "Red",
		VsSummary:   "vs 3 Bots",
	})
	st.RecordMatch(MatchStatEntry{
		Mode:        "Teams",
		Result:      "Loss",
		PlayerScore: 18,
		SeatLabel:   "Red/Yellow",
		VsSummary:   "vs 2 Bots",
	})
	if st.MatchesPlayed != 2 || st.Wins != 1 || st.Losses != 1 || st.FFAWins != 1 || st.TeamMatches != 1 {
		t.Fatalf("unexpected match stats: %+v", st)
	}
	if st.WinRate() != 50 {
		t.Fatalf("expected 50%% win rate, got %.2f", st.WinRate())
	}

	st.RecordReview(ReviewStatEntry{
		Source:      "game1.pgn4",
		Mode:        "FFA",
		AvgAccuracy: 82.5,
		MoveCount:   40,
	})
	st.RecordReview(ReviewStatEntry{
		Source:      "game2.pgn4",
		Mode:        "Teams",
		AvgAccuracy: 91.5,
		MoveCount:   52,
		IsLLM:       true,
	})
	if st.ReviewsCount != 2 || st.AverageAccuracy() != 87.0 || st.BestAccuracy != 91.5 {
		t.Fatalf("unexpected review stats: %+v", st)
	}

	st.RecordPuzzle("Mate in 1", "Checkmate", true)
	st.RecordPuzzle("Fork tactic", "Best Move", true)
	st.RecordPuzzle("Pin tactic", "Best Move", false)
	if st.PuzzlesAttempted != 3 || st.PuzzlesSolved != 2 || st.PuzzlesFailed != 1 {
		t.Fatalf("unexpected puzzle totals: %+v", st)
	}
	if st.CurrentPuzzleStreak != 0 || st.BestPuzzleStreak != 2 {
		t.Fatalf("unexpected puzzle streaks: cur=%d best=%d", st.CurrentPuzzleStreak, st.BestPuzzleStreak)
	}

	path := filepath.Join(t.TempDir(), "stats.json")
	if err := SaveStatsFile(path, st); err != nil {
		t.Fatalf("save stats: %v", err)
	}
	loaded := LoadStatsFile(path)
	if loaded.MatchesPlayed != 2 || loaded.ReviewsCount != 2 || loaded.BestPuzzleStreak != 2 {
		t.Fatalf("loaded stats mismatch: %+v", loaded)
	}
	if len(loaded.RecentMatches) != 2 || loaded.RecentMatches[0].Mode != "Teams" {
		t.Fatalf("expected newest match first, got %+v", loaded.RecentMatches)
	}
}

func TestPlayerStatsHistoryCap(t *testing.T) {
	var st PlayerStats
	for i := 0; i < 40; i++ {
		st.RecordPuzzle("Puzzle", "Best Move", true)
	}
	if len(st.RecentPuzzles) != maxStatsHistory {
		t.Fatalf("expected %d recent puzzles, got %d", maxStatsHistory, len(st.RecentPuzzles))
	}
	if st.CurrentPuzzleStreak != 40 || st.BestPuzzleStreak != 40 {
		t.Fatalf("expected streak 40, got cur=%d best=%d", st.CurrentPuzzleStreak, st.BestPuzzleStreak)
	}
}

func TestPlayerStatsEloLadder(t *testing.T) {
	var st PlayerStats
	if st.EffectiveElo() != DefaultElo {
		t.Fatalf("expected default ELO %d, got %d", DefaultElo, st.EffectiveElo())
	}

	// Winning an equal-rated 4-player FFA game (expected 0.25) gives +24.
	elo, delta := st.UpdateEloForMatch("Win", "FFA", 1500)
	if delta != 24 || elo != 1524 || st.EffectivePeakElo() != 1524 {
		t.Fatalf("unexpected FFA win ELO: elo=%d delta=%d peak=%d", elo, delta, st.EffectivePeakElo())
	}

	// Losing a Teams game drops ELO, while PeakElo remains 1524.
	elo2, delta2 := st.UpdateEloForMatch("Loss", "Teams", 1500)
	if delta2 >= 0 || elo2 >= 1524 || st.EffectivePeakElo() != 1524 {
		t.Fatalf("unexpected Teams loss ELO: elo=%d delta=%d peak=%d", elo2, delta2, st.EffectivePeakElo())
	}
	if len(st.EloHistory) != 2 {
		t.Fatalf("expected 2 ELO history points, got %d", len(st.EloHistory))
	}
}

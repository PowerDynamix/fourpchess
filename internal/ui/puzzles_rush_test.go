package ui

import (
	"testing"

	"fourpchess/internal/bot"
	"fourpchess/internal/storage"
)

func TestPuzzleRushTimerAndBestScore(t *testing.T) {
	builtins := bot.BuiltinPuzzles()
	app := &App{
		puzzles: puzzlesState{
			puzzles: builtins,
			solved:  make([]bool, len(builtins)),
		},
	}

	app.startPuzzleRush()
	if !app.puzzles.rushActive || app.puzzles.rushOver || app.puzzles.rushTimeLeft != puzzleRushDuration {
		t.Fatalf("unexpected rush init: active=%v over=%v time=%v", app.puzzles.rushActive, app.puzzles.rushOver, app.puzzles.rushTimeLeft)
	}

	app.puzzles.rushScore = 7
	app.tickPuzzleRush(181.0)
	if !app.puzzles.rushOver || app.puzzles.rushTimeLeft != 0 {
		t.Fatalf("expected rush timeout, got over=%v time=%v", app.puzzles.rushOver, app.puzzles.rushTimeLeft)
	}
	if app.stats.BestPuzzleRush != 7 {
		t.Fatalf("expected BestPuzzleRush=7, got %d", app.stats.BestPuzzleRush)
	}

	// Lower score should not overwrite higher BestPuzzleRush.
	var st storage.PlayerStats
	st.RecordPuzzleRush(10)
	st.RecordPuzzleRush(4)
	if st.BestPuzzleRush != 10 {
		t.Fatalf("expected BestPuzzleRush=10, got %d", st.BestPuzzleRush)
	}
}

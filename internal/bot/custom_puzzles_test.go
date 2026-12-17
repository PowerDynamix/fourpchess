package bot

import (
	"path/filepath"
	"testing"

	"fourpchess/internal/game"
)

func TestCustomPuzzleSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "puzzles_custom.json")
	g := game.NewGame(game.ModeFFA)
	mv := g.LegalMovesFor(game.Red)[0]

	pz := Puzzle{
		ID:         "custom-test-1",
		Title:      "Saved Opening Tactic",
		Kind:       PuzzleBestMove,
		SourceFile: "sample.pgn4",
		Ply:        1,
		SideToMove: g.Turn,
		Position:   g,
		Solutions:  []game.Move{mv},
		BestNote:   mv.Algebraic(),
		Hint:       "Find the best move for Red.",
	}

	if err := AppendCustomPuzzle(path, pz); err != nil {
		t.Fatalf("AppendCustomPuzzle failed: %v", err)
	}

	loaded, err := LoadCustomPuzzles(path)
	if err != nil {
		t.Fatalf("LoadCustomPuzzles failed: %v", err)
	}
	if len(loaded) != 1 {
		t.Fatalf("expected 1 loaded puzzle, got %d", len(loaded))
	}
	got := loaded[0]
	if got.ID != pz.ID || got.Title != pz.Title || !got.IsSolution(mv) {
		t.Fatalf("loaded puzzle mismatch: %+v", got)
	}
}

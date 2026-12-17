package bot

import (
	"testing"
)

func TestBuiltinPuzzlesValidAndSolvable(t *testing.T) {
	puzzles := BuiltinPuzzles()
	if len(puzzles) < 3 {
		t.Fatalf("expected at least 3 builtin puzzles, got %d", len(puzzles))
	}
	for _, pz := range puzzles {
		if pz.Position == nil {
			t.Fatalf("puzzle %s has nil Position", pz.ID)
		}
		if len(pz.Solutions) == 0 {
			t.Fatalf("puzzle %s has no Solutions", pz.ID)
		}
		for _, sol := range pz.Solutions {
			cp := pz.Position.Clone()
			if err := cp.MakeMove(sol); err != nil {
				t.Fatalf("puzzle %s solution %v is illegal: %v", pz.ID, sol, err)
			}
		}
	}
}

func TestLoadPuzzlesFromTrainingReplays(t *testing.T) {
	puzzles, err := LoadPuzzlesFromDir("../storage/testdata/chesscom", DefaultTier1Model(), 6, nil)
	if err != nil {
		t.Fatalf("LoadPuzzlesFromDir failed: %v", err)
	}
	if len(puzzles) == 0 {
		t.Fatal("expected at least one puzzle extracted from the replay fixture")
	}
	for _, pz := range puzzles {
		cp := pz.Position.Clone()
		if err := cp.MakeMove(pz.Solutions[0]); err != nil {
			t.Fatalf("extracted puzzle %s solution %v is illegal: %v", pz.ID, pz.Solutions[0], err)
		}
	}
}

func TestBuiltinMultiMovePuzzlesExecuteAndMate(t *testing.T) {
	puzzles := BuiltinPuzzles()
	multiCount := 0
	for _, pz := range puzzles {
		if len(pz.Line) == 0 {
			continue
		}
		multiCount++
		if pz.TotalSteps() != len(pz.Line) {
			t.Fatalf("puzzle %s: TotalSteps=%d, want %d", pz.ID, pz.TotalSteps(), len(pz.Line))
		}
		cur := pz.Position.Clone()
		for step, mv := range pz.Line {
			if !pz.IsStepSolution(step, mv) {
				t.Fatalf("puzzle %s step %d: IsStepSolution rejected %v", pz.ID, step, mv)
			}
			// Verify opponent reply is forced when it's an odd step.
			if step%2 == 1 {
				legal := cur.LegalMovesFor(cur.Turn)
				if len(legal) != 1 || legal[0] != mv {
					t.Fatalf("puzzle %s step %d: expected forced single reply %v, got %v", pz.ID, step, mv, legal)
				}
			}
			if err := cur.MakeMove(mv); err != nil {
				t.Fatalf("puzzle %s step %d move %v illegal: %v", pz.ID, step, mv, err)
			}
		}
		if pz.Kind == PuzzleCheckmate && !cur.GameOver {
			t.Fatalf("puzzle %s: expected checkmate/GameOver at end of line", pz.ID)
		}
	}
	if multiCount < 2 {
		t.Fatalf("expected at least 2 multi-move built-in puzzles, got %d", multiCount)
	}
}

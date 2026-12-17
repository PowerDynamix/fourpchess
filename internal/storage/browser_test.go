package storage

import (
	"os"
	"path/filepath"
	"testing"

	"fourpchess/internal/game"
)

func TestListReplayEntriesReadsHeadersAndReviewFlag(t *testing.T) {
	dir := t.TempDir()
	pgnPath := filepath.Join(dir, "sample.pgn4")
	pgn := `[Variant "Teams"]
[Red "Alice"]
[Blue "Bob"]
[Yellow "Cara"]
[Green "Dan"]

1. R:e2-e4`
	if err := os.WriteFile(pgnPath, []byte(pgn), 0o644); err != nil {
		t.Fatalf("WriteFile pgn4 failed: %v", err)
	}
	if err := os.WriteFile(pgnPath+".review.json", []byte(`{"moves":[]}`), 0o644); err != nil {
		t.Fatalf("WriteFile review.json failed: %v", err)
	}
	// Archive bundle should be skipped
	if err := os.WriteFile(filepath.Join(dir, "chesscom_archive.json"), []byte(`[]`), 0o644); err != nil {
		t.Fatalf("WriteFile archive failed: %v", err)
	}

	entries := ListReplayEntries([]string{dir})
	if len(entries) != 1 {
		t.Fatalf("expected 1 replay entry, got %d", len(entries))
	}
	ent := entries[0]
	if ent.Mode != game.ModeTeams {
		t.Fatalf("expected ModeTeams, got %v", ent.Mode)
	}
	if ent.Seats != [4]string{"Alice", "Bob", "Cara", "Dan"} {
		t.Fatalf("unexpected seats: %v", ent.Seats)
	}
	if !ent.HasReview {
		t.Fatal("expected HasReview=true when .review.json exists")
	}
}

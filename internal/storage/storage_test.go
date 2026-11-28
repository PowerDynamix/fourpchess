package storage

import (
	"bytes"
	"testing"

	"fourpchess/internal/game"
)

func TestGameRecordRoundTrip(t *testing.T) {
	in := GameRecord{
		Version: 1,
		Mode:    game.ModeTeams,
		Moves: []MoveRecord{
			{
				Ply:    1,
				Player: game.Red,
				Move: game.Move{
					From: game.Coord{Row: 12, Col: 6},
					To:   game.Coord{Row: 10, Col: 6},
				},
			},
		},
		Scores: [4]int{1, 0, 0, 0},
	}

	var buf bytes.Buffer
	if err := WriteGameRecord(&buf, in); err != nil {
		t.Fatalf("WriteGameRecord failed: %v", err)
	}

	out, err := ReadGameRecord(&buf)
	if err != nil {
		t.Fatalf("ReadGameRecord failed: %v", err)
	}

	if out.Version != in.Version || out.Mode != in.Mode || len(out.Moves) != 1 {
		t.Fatalf("round-trip mismatch: got %+v, want %+v", out, in)
	}
	if out.Moves[0] != in.Moves[0] {
		t.Fatalf("move mismatch: got %+v, want %+v", out.Moves[0], in.Moves[0])
	}
}

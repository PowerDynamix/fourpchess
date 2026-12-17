package storage

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fourpchess/internal/game"
)

func TestGameRecordRoundTrip(t *testing.T) {
	in := GameRecord{
		Version:     1,
		Mode:        game.ModeTeams,
		TimeControl: "5+3",
		Seats:       [4]string{"human", "bot:random", "human", "bot:random"},
		Moves: []MoveRecord{
			{
				Ply:      1,
				Player:   game.Red,
				Notation: "g2-g4",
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

func TestRecordFromSessionExportAndReplay(t *testing.T) {
	s := game.NewSession(game.ModeFFA, game.Time5Plus3())
	moves := []game.Move{
		{From: game.Coord{Row: 12, Col: 6}, To: game.Coord{Row: 10, Col: 6}}, // Red
		{From: game.Coord{Row: 6, Col: 1}, To: game.Coord{Row: 6, Col: 3}},   // Blue
		{From: game.Coord{Row: 1, Col: 6}, To: game.Coord{Row: 3, Col: 6}},   // Yellow
		{From: game.Coord{Row: 6, Col: 12}, To: game.Coord{Row: 6, Col: 10}}, // Green
	}
	for _, mv := range moves {
		if err := s.PlayMove(mv); err != nil {
			t.Fatalf("PlayMove failed: %v", err)
		}
	}

	rec := RecordFromSession(s, [4]string{"human", "human", "human", "human"})
	if len(rec.Moves) != 4 {
		t.Fatalf("expected 4 moves in record, got %d", len(rec.Moves))
	}
	if rec.Moves[0].BoardSnap == "" {
		t.Fatal("expected BoardSnap to be populated")
	}

	exported := Export4PC(rec)
	if !strings.Contains(exported, "1. R:") || !strings.Contains(exported, "G:") || !strings.Contains(exported, `[Variant "4-Player Chess"]`) {
		t.Fatalf("unexpected 4PC export:\n%s", exported)
	}
	pgn4Path := t.TempDir() + "/test.pgn4"
	if err := SavePGN4File(pgn4Path, rec); err != nil {
		t.Fatalf("SavePGN4File failed: %v", err)
	}
	parsed, err := LoadPGN4File(pgn4Path)
	if err != nil {
		t.Fatalf("LoadPGN4File failed: %v", err)
	}
	if len(parsed.Moves) != len(rec.Moves) || parsed.Mode != rec.Mode {
		t.Fatalf("PGN4 round-trip mismatch: got %d moves, want %d", len(parsed.Moves), len(rec.Moves))
	}

	rep, err := NewReplay(rec)
	if err != nil {
		t.Fatalf("NewReplay failed: %v", err)
	}
	if rep.TotalPlies() != 4 || rep.Ply() != 0 {
		t.Fatalf("unexpected replay bounds: ply=%d total=%d", rep.Ply(), rep.TotalPlies())
	}
	if !rep.StepForward() || rep.Ply() != 1 || rep.Current().Turn != game.Blue {
		t.Fatal("StepForward failed")
	}
	if !rep.Seek(4) || rep.Current().Turn != game.Red {
		t.Fatal("Seek(4) failed")
	}
	if !rep.StepBackward() || rep.Ply() != 3 {
		t.Fatal("StepBackward failed")
	}
}

func TestParseChessComPGN4RealGame(t *testing.T) {
	rec, err := LoadPGN4File("testdata/chesscom/ffa.pgn4")
	if err != nil {
		t.Fatalf("LoadPGN4File(ffa.pgn4) failed: %v", err)
	}
	if len(rec.Moves) != 127 {
		t.Fatalf("expected 127 plies, got %d", len(rec.Moves))
	}
	t.Logf("Replayed scores=%v outcome=%+v", rec.Scores, rec.Outcome)
	if !rec.Outcome.GameOver || !rec.Outcome.HasWinner || rec.Outcome.Winner != game.Green {
		t.Fatalf("expected Green to win, got outcome=%+v", rec.Outcome)
	}
	if rec.Scores != [4]int{50, 50, 10, 54} {
		t.Fatalf("expected scores [50 50 10 54], got %v", rec.Scores)
	}
}

func TestParseLocalChessComPGN4Corpus(t *testing.T) {
	dir := "../../replays/chess.com"
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		t.Skip("local Chess.com replay corpus is absent")
	}
	if err != nil {
		t.Fatalf("ReadDir(%s) failed: %v", dir, err)
	}
	for _, ent := range entries {
		if ent.IsDir() || filepath.Ext(ent.Name()) != ".pgn4" {
			continue
		}
		full := filepath.Join(dir, ent.Name())
		if _, err := LoadPGN4File(full); err != nil {
			t.Errorf("LoadPGN4File(%s) failed: %v", full, err)
		}
	}
}

func TestParseChessComResignPrefixMove(t *testing.T) {
	pgn4 := `[Variant "Modern"]
1. e3 1. c7 1. g12 1. l6
2. R&Kh2 2. d7 2. h12 2. k6`
	rec, err := ParsePGN4(pgn4)
	if err != nil {
		t.Fatalf("ParsePGN4(R&Kh2) failed: %v", err)
	}
	if len(rec.Moves) != 9 {
		t.Fatalf("expected 9 move records (4 + resign + Kh2 + 3), got %d", len(rec.Moves))
	}
	if !rec.Moves[4].IsResign || rec.Moves[4].Player != game.Red {
		t.Fatalf("expected ply 5 to be Red resign, got %+v", rec.Moves[4])
	}
	if rec.Moves[5].Player != game.Red || rec.Moves[5].IsResign {
		t.Fatalf("expected ply 6 to be Red zombie king move, got %+v", rec.Moves[5])
	}
}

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
	pgn4 := `[GameNr "93904045"]
[TimeControl "1+7"]
[Variant "FFA"]
[RuleVariants "DeadKingWalking EnPassant PromoteTo=D"]
[StartFen4 "4PC"]
[Red "NlK035"]
[RedElo "1592"]
[Blue "Golias64"]
[BlueElo "1729"]
[Yellow "Asher1118"]
[YellowElo "1500"]
[Green "UsagiUsuario"]
[GreenElo "1646"]
[Result "NlK035: 50 - Golias64: 50 - Asher1118: 10 - UsagiUsuario: 54"]
[Termination "(Red +20)"]

1. h2-h4 { date=2025-12-23T02:14:34.843Z clock=63066 }  .. b10-c10 { date=2025-12-23T02:14:37.059Z clock=64784 }  .. h13-h11 { date=2025-12-23T02:14:37.148Z clock=66990 }  .. m5-l5 { date=2025-12-23T02:14:39.345Z clock=64853 } 
2. Nj1-i3 .. Ba9-b10 .. Ne14-f12 .. Bn6-m5
3. g2-g3 .. Na5-c6 .. Nj14-i12 .. m10-l10
4. f2-f4 .. b7-d7 .. g13-g11 .. Bn9-m10
5. j2-j3 .. Ba6-b7 .. Bf14-j10 .. Nn10-l9
6. d2-d4 .. O-O .. Bj10xd4 .. Bm5xBi1
7. e2-e3 .. d7-e7 .. Bd4-j10 .. Bi1-j2
8. Rk1-j1 .. b9-d9 .. Nf12-g10 .. Nl9xBj10
9. Rj1xBj2 .. b8-d8 .. Ni12xNj10 .. Bm10xRd1
10. k2-k4 .. e7-f7 .. O-O .. Bd1-j7
11. Ni3-j5 .. f7-g7 .. f13-f11 .. l5xk4
12. j3xk4 .. g7-h7=D .. Qh14-g14 .. m6-k6
13. Nj5-k7 .. Qh7-c7 .. d13-d11 .. Qn7xk4
14. Rj2xBj7 .. Qc7xRj7 .. d11xc10 .. k6xQj7
15. Nk7-j5 .. b11xc10 .. Bi14-g12 .. Qk4-k1+
16. Kh1-h2 .. Bb7-c8 .. Rk14-h14 .. Qk1-k5+
17. i2-i3 .. Bc8-b9 .. Ng10-e11 .. Qk5xNe11
18. h4-h5 .. d8-e8 .. Rf14-f12 .. Qe11-j6
19. g3-g4 .. c10-d10 .. Nj10-k8 .. Qj6xNe1
20. h5-h6 .. Bb9xQg14 .. Rh14xBg14 .. Nn5-l6
21. h6-h7 .. Qa8xRg14+ .. Ke14-d13 .. Nl6xNj5
22. h7-h8=D .. Qg14-d11+ .. Kd13-e14 .. Qe1-d2+
23. Kh2-i1 .. Bb10-c9 .. e13-e12 .. m4-k4
24. Qh8xNk8 .. Qd11-a8 .. Bg12-h13 .. O-O
25. Qk8xk13 .. d10-e10 .. Rf12-g12 .. Nj5xi3
26. Qg1xNi3 .. Bc9xQi3 .. Rg12-k12 .. k4-j4
27. Qk13xj13 .. Bi3-c9 .. Rk12-k13 .. Qd2-e1
28. Qj13xRk13 .. Nc6-d8 .. g11-g10 .. Qe1xBf1+
29. Ki1-j2 .. e8-f8 .. h11-h10 .. j4-i4
30. Qk13-j14+ .. Qa8xe12+# .. Rn4-j4+
31. Kj2-i3 .. Qe12-a8 .. Rn9-n5
32. Ki3xRj4 .. Nd8-c6 .. Qf1xb5+#
33. Qj14xj7 .. R`

	rec, err := ParsePGN4(pgn4)
	if err != nil {
		t.Fatalf("ParsePGN4(93904045) failed: %v", err)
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

func TestParseAllChessComPGN4Files(t *testing.T) {
	dir := "../../replays/chess.com"
	entries, err := os.ReadDir(dir)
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

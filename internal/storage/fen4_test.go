package storage

import (
	"testing"

	"fourpchess/internal/game"
)

func TestParseChessComVariantFENMatchesStartBoard(t *testing.T) {
	fen := "XXX:8:2yRNBKQBNRXXX/XXXPPPPPPPPXXX/XXX8XXX/:2:8bRP10:2:8gPR/NP10PN/BP10PB/QP10PK/KP10PQ/BP10PB/NP10PN/RP10PR/XXX8XXX/XXX:8:2rPPPPPPPPXXX/XXXRNBQKBNRXXX :r rKrQbKbQyKyQgKgQ - 0 1 - 1d:v1*|s1*|v1s1*/5b prm/p8d mpt/20 slm/w zmb/~r"
	g, err := ParseFEN4(fen, game.ModeFFA)
	if err != nil {
		t.Fatalf("ParseFEN4 failed: %v", err)
	}
	want := game.NewGame(game.ModeFFA)
	if g.Turn != want.Turn {
		t.Fatalf("expected turn %v, got %v", want.Turn, g.Turn)
	}
	for r := 0; r < game.BoardSize; r++ {
		for c := 0; c < game.BoardSize; c++ {
			if g.Board[r][c] != want.Board[r][c] {
				t.Fatalf("board mismatch at (%d,%d): got %+v, want %+v", r, c, g.Board[r][c], want.Board[r][c])
			}
		}
	}
}

func TestParsePGN4WithCustomFENMidGame(t *testing.T) {
	// Custom mid-game position with Blue to move (:b) and Blue Rook at d10 capturing Yellow pawn at d13.
	pgn4 := `[Variant "FFA"]
[FEN "XXXyK7XXX/XXXyP7XXX/XXX8XXX/14/3bR10/14/1bK11gK/14/14/14/14/XXX8XXX/XXX8XXX/XXX4rK3XXX :b - - 0 10"]

10. Rd10xd13 .. Kd14-e14`
	rec, err := ParsePGN4(pgn4)
	if err != nil {
		t.Fatalf("ParsePGN4 custom FEN failed: %v", err)
	}
	if rec.StartFEN == "" {
		t.Fatal("expected StartFEN to be populated")
	}
	if len(rec.Moves) != 2 {
		t.Fatalf("expected 2 moves from custom FEN, got %d", len(rec.Moves))
	}
	if rec.Moves[0].Player != game.Blue {
		t.Fatalf("expected first move by Blue, got %v", rec.Moves[0].Player)
	}
}

func TestParseCommaFEN4(t *testing.T) {
	fen := "x,x,x,2R,2N,2B,2K,2Q,2B,2N,2R,x,x,x/x,x,x,2P,2P,2P,2P,2P,2P,2P,2P,x,x,x/x,x,x,8,x,x,x/1R,1P,10,3P,3R/1N,1P,10,3P,3N/1B,1P,10,3P,3B/1Q,1P,10,3P,3K/1K,1P,10,3P,3Q/1B,1P,10,3P,3B/1N,1P,10,3P,3N/1R,1P,10,3P,3R/x,x,x,8,x,x,x/x,x,x,0P,0P,0P,0P,0P,0P,0P,0P,x,x,x/x,x,x,0R,0N,0B,0Q,0K,0B,0N,0R,x,x,x-1-[false,false,false,false]-[true,true,true,true]-[true,true,true,true]-[10,20,30,40]-0"
	g, err := ParseFEN4(fen, game.ModeFFA)
	if err != nil {
		t.Fatalf("ParseFEN4(comma) failed: %v", err)
	}
	if g.Turn != game.Blue {
		t.Fatalf("expected Blue turn, got %v", g.Turn)
	}
	if g.Scores != [4]int{10, 20, 30, 40} {
		t.Fatalf("unexpected scores: %v", g.Scores)
	}
}

func TestEncodeAndParseVariantFEN4RoundTrip(t *testing.T) {
	in := game.NewGame(game.ModeFFA)
	_ = in.MakeMove(game.Move{From: game.Coord{Row: 12, Col: 4}, To: game.Coord{Row: 10, Col: 4}})
	fen := EncodeVariantFEN4(in)
	out, err := ParseFEN4(fen, game.ModeFFA)
	if err != nil {
		t.Fatalf("ParseFEN4(EncodeVariantFEN4) failed: %v\nfen=%s", err, fen)
	}
	if out.Turn != in.Turn || out.Castling != in.Castling {
		t.Fatalf("turn/castling mismatch: got turn=%v castle=%v, want turn=%v castle=%v", out.Turn, out.Castling, in.Turn, in.Castling)
	}
	for r := 0; r < game.BoardSize; r++ {
		for c := 0; c < game.BoardSize; c++ {
			if out.Board[r][c] != in.Board[r][c] {
				t.Fatalf("board mismatch at (%d,%d): got %+v, want %+v", r, c, out.Board[r][c], in.Board[r][c])
			}
		}
	}
}

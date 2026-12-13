package bot

import (
	"testing"

	"fourpchess/internal/game"
)

type stubBot struct{}

func (stubBot) Name() string { return "stub" }

func (stubBot) ChooseMove(g *game.Game) (game.Move, error) {
	if g == nil {
		return game.Move{}, ErrNoLegalMoves
	}
	return game.Move{
		From: game.Coord{Row: 1, Col: 3},
		To:   game.Coord{Row: 2, Col: 3},
	}, nil
}

func TestBotInterfaceHeadless(t *testing.T) {
	var b Bot = stubBot{}
	if b.Name() != "stub" {
		t.Fatalf("unexpected bot name: %s", b.Name())
	}

	g := game.NewGame(game.ModeFFA)
	mv, err := b.ChooseMove(g)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mv.From.Row != 1 || mv.To.Row != 2 {
		t.Fatalf("unexpected move: %+v", mv)
	}
}

func TestRandomBotLegalMove(t *testing.T) {
	b := NewRandomBot(42)
	g := game.NewGame(game.ModeFFA)
	mv, err := b.ChooseMove(g)
	if err != nil {
		t.Fatalf("RandomBot failed: %v", err)
	}
	if err := g.MakeMove(mv); err != nil {
		t.Fatalf("RandomBot returned illegal move %+v: %v", mv, err)
	}
}

func TestRegistryListAndCreate(t *testing.T) {
	specs := List()
	if len(specs) < 2 {
		t.Fatalf("expected at least 2 registered bots, got %d", len(specs))
	}
	for _, id := range []string{"random", "greedy"} {
		b, err := Create(id, 123)
		if err != nil {
			t.Fatalf("Create(%q) failed: %v", id, err)
		}
		if b == nil || b.Name() == "" {
			t.Fatalf("invalid bot for %q", id)
		}
	}
	if _, err := Create("nonexistent", 1); err == nil {
		t.Fatal("expected error for unknown bot id")
	}
}

func TestGreedyBotPrefersCapture(t *testing.T) {
	g := &game.Game{Mode: game.ModeFFA, Turn: game.Red}
	g.Board[13][7] = game.Piece{Type: game.King, Owner: game.Red}
	g.Board[7][0] = game.Piece{Type: game.King, Owner: game.Blue}
	g.Board[0][6] = game.Piece{Type: game.King, Owner: game.Yellow}
	g.Board[6][13] = game.Piece{Type: game.King, Owner: game.Green}

	// Place a Red Rook at (8,7) that can capture an undefended Blue Queen at (8,10).
	g.Board[8][7] = game.Piece{Type: game.Rook, Owner: game.Red}
	g.Board[8][10] = game.Piece{Type: game.Queen, Owner: game.Blue}

	b := NewGreedyBot(7)
	mv, err := b.ChooseMove(g)
	if err != nil {
		t.Fatalf("GreedyBot failed: %v", err)
	}
	if mv.From != (game.Coord{Row: 8, Col: 7}) || mv.To != (game.Coord{Row: 8, Col: 10}) {
		t.Fatalf("expected GreedyBot to capture Queen at (8,10), got %+v", mv)
	}
}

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

package ui

import (
	"testing"

	"fourpchess/internal/game"
)

func TestTutorialFirstMoveCanBeRetried(t *testing.T) {
	s := game.NewSession(game.ModeFFA, game.TimeUntimed())
	moves := legalMovesFrom(s.Game, tutorialFirstPawn)
	if len(moves) != 2 {
		t.Fatalf("tutorial pawn has %d legal moves, want 2", len(moves))
	}
	start := s.Game.StateHash()
	for _, mv := range moves {
		if err := s.PlayMove(mv); err != nil {
			t.Fatal(err)
		}
		if s.Game.Turn != game.Blue {
			t.Fatalf("turn after first move is %s, want Blue", s.Game.Turn)
		}
		if !s.Undo() || s.Game.StateHash() != start || len(s.History) != 0 {
			t.Fatal("undo did not restore the starting position")
		}
	}
}

func TestTutorialCheckHasAnEscape(t *testing.T) {
	g := tutorialCheckPosition()
	attackers := g.KingAttackers(game.Red)
	if len(attackers) != 1 || attackers[0] != game.Blue {
		t.Fatalf("Red's attackers are %v, want Blue", attackers)
	}
	if len(legalMovesFrom(g, tutorialRedKing)) == 0 {
		t.Fatal("Red's king has no legal escape")
	}
}

func TestTutorialCapturePoints(t *testing.T) {
	for _, example := range []struct {
		to   game.Coord
		want int
	}{
		{tutorialGrayBishop, 0},
		{tutorialGreenBishop, 5},
	} {
		g := tutorialCapturePosition()
		if err := g.MakeMove(game.Move{From: tutorialRedRook, To: example.to}); err != nil {
			t.Fatal(err)
		}
		if got := g.Scores[game.Red]; got != example.want {
			t.Errorf("capturing on %s scored %d, want %d", example.to.Algebraic(), got, example.want)
		}
	}
}

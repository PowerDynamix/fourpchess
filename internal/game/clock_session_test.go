package game

import (
	"testing"
	"time"
)

func TestTimeControlParseAndClockTimeout(t *testing.T) {
	tc, err := ParseTimeControl("5+3")
	if err != nil {
		t.Fatalf("ParseTimeControl failed: %v", err)
	}
	if tc.Initial != 5*time.Minute || tc.Increment != 3*time.Second || tc.String() != "5+3" {
		t.Fatalf("unexpected time control: %+v", tc)
	}

	untimed, err := ParseTimeControl("untimed")
	if err != nil || !untimed.Untimed {
		t.Fatalf("expected untimed, got %+v err=%v", untimed, err)
	}

	g := NewGame(ModeFFA)
	clk := NewClock(TimeControl{Initial: 2 * time.Second, Increment: 1 * time.Second})

	// Tick 1 second for Red
	if _, flagged := clk.Tick(1.0, g); flagged {
		t.Fatal("Red should not flag after 1s")
	}
	// Red makes a move and gets +1s increment -> 2s remaining
	mv := Move{From: Coord{12, 6}, To: Coord{10, 6}}
	if err := g.MakeMove(mv); err != nil {
		t.Fatalf("MakeMove failed: %v", err)
	}
	clk.OnMoveCompleted(Red)
	if clk.Remaining[Red] != 2*time.Second {
		t.Fatalf("expected Red 2s after increment, got %v", clk.Remaining[Red])
	}

	// Now it's Blue's turn; tick 2.5s -> Blue flags and auto-resigns with a random-walking zombie king
	flaggedPlayer, flagged := clk.Tick(2.5, g)
	if !flagged || flaggedPlayer != Blue {
		t.Fatalf("expected Blue to flag, got flagged=%v player=%s", flagged, flaggedPlayer)
	}
	if !g.Resigned[Blue] || g.Eliminated[Blue] {
		t.Fatalf("expected Blue auto-resigned (not eliminated), got resigned=%v elim=%v", g.Resigned[Blue], g.Eliminated[Blue])
	}
}

func TestTime1Plus5Increment(t *testing.T) {
	tc, err := ParseTimeControl("1+5")
	if err != nil {
		t.Fatalf("ParseTimeControl(1+5) failed: %v", err)
	}
	if tc.Initial != time.Minute || tc.Increment != 5*time.Second || tc.String() != "1+5" {
		t.Fatalf("unexpected 1+5 time control: %+v", tc)
	}

	g := NewGame(ModeFFA)
	clk := NewClock(Time1Plus5())

	if _, flagged := clk.Tick(3.0, g); flagged {
		t.Fatal("should not flag after 3s")
	}
	if clk.Remaining[Red] != 57*time.Second {
		t.Fatalf("expected 57s remaining, got %v", clk.Remaining[Red])
	}

	clk.OnMoveCompleted(Red)
	if clk.Remaining[Red] != 62*time.Second {
		t.Fatalf("expected 62s after +5s increment, got %v", clk.Remaining[Red])
	}
}

func TestSessionPlayMoveAndUndo(t *testing.T) {
	s := NewSession(ModeFFA, Time5Plus3())
	mv1 := Move{From: Coord{12, 6}, To: Coord{10, 6}}
	mv2 := Move{From: Coord{6, 1}, To: Coord{6, 3}}

	if err := s.PlayMove(mv1); err != nil {
		t.Fatalf("PlayMove 1 failed: %v", err)
	}
	if err := s.PlayMove(mv2); err != nil {
		t.Fatalf("PlayMove 2 failed: %v", err)
	}
	if s.Game.Ply != 2 || s.Game.Turn != Yellow {
		t.Fatalf("expected ply 2 and Yellow turn, got ply=%d turn=%s", s.Game.Ply, s.Game.Turn)
	}

	if !s.Undo() {
		t.Fatal("Undo 1 should succeed")
	}
	if s.Game.Ply != 1 || s.Game.Turn != Blue || !s.Game.Board[6][3].IsEmpty() {
		t.Fatalf("unexpected state after Undo 1: ply=%d turn=%s", s.Game.Ply, s.Game.Turn)
	}

	if !s.Undo() {
		t.Fatal("Undo 2 should succeed")
	}
	if s.Game.Ply != 0 || s.Game.Turn != Red || s.Undo() {
		t.Fatal("expected initial state and no more undos")
	}
}

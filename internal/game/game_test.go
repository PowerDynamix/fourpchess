package game

import "testing"

func TestIsValidSquareCountAndCorners(t *testing.T) {
	validCount := 0
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			if IsValidSquare(r, c) {
				validCount++
			}
		}
	}
	if validCount != PlayableSquares {
		t.Fatalf("expected %d playable squares, got %d", PlayableSquares, validCount)
	}

	// Verify corner cutouts and out-of-bounds squares are invalid.
	invalid := []struct{ r, c int }{
		{-1, 5}, {14, 5}, {5, -1}, {5, 14},
		{0, 0}, {2, 2}, {0, 11}, {2, 13},
		{11, 0}, {13, 2}, {11, 11}, {13, 13},
	}
	for _, sq := range invalid {
		if IsValidSquare(sq.r, sq.c) {
			t.Errorf("expected (%d,%d) to be invalid", sq.r, sq.c)
		}
	}

	// Verify boundary playable squares are valid.
	valid := []struct{ r, c int }{
		{0, 3}, {0, 10}, {3, 0}, {3, 13},
		{10, 0}, {10, 13}, {13, 3}, {13, 10},
	}
	for _, sq := range valid {
		if !IsValidSquare(sq.r, sq.c) {
			t.Errorf("expected (%d,%d) to be valid", sq.r, sq.c)
		}
	}
}

func TestPlayerTurnOrderAndAlliances(t *testing.T) {
	if Red.Next() != Blue || Blue.Next() != Yellow || Yellow.Next() != Green || Green.Next() != Red {
		t.Fatal("unexpected clockwise turn order")
	}

	ffa := NewGame(ModeFFA)
	if ffa.AreAllies(Red, Yellow) {
		t.Error("Red and Yellow should not be allies in FFA")
	}
	if !ffa.AreAllies(Red, Red) {
		t.Error("player should always be allied with self")
	}

	teams := NewGame(ModeTeams)
	if !teams.AreAllies(Red, Yellow) || !teams.AreAllies(Blue, Green) {
		t.Error("opposite players should be allies in Teams mode")
	}
	if teams.AreAllies(Red, Blue) || teams.AreAllies(Yellow, Green) {
		t.Error("adjacent players should not be allies in Teams mode")
	}
}

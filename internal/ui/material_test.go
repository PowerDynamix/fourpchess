package ui

import (
	"testing"

	"fourpchess/internal/game"
)

func TestComputeMaterialSummaryTracksMissingAndDiff(t *testing.T) {
	g := game.NewGame(game.ModeFFA)
	// Remove Blue's Queen (0,3? No, Blue's Queen is at (6,0))
	var queenSq game.Coord
	for r := 0; r < game.BoardSize; r++ {
		for c := 0; c < game.BoardSize; c++ {
			pc := g.Board[r][c]
			if pc.Owner == game.Blue && pc.Type == game.Queen {
				queenSq = game.Coord{Row: int8(r), Col: int8(c)}
			}
		}
	}
	g.Board[queenSq.Row][queenSq.Col] = game.Piece{}

	sum := computeMaterialSummary(g)
	if len(sum[game.Blue].Missing) != 1 || sum[game.Blue].Missing[0] != game.Queen {
		t.Fatalf("expected Blue missing Queen, got %v", sum[game.Blue].Missing)
	}
	if sum[game.Blue].Diff != -9 {
		t.Fatalf("expected Blue material diff -9, got %d", sum[game.Blue].Diff)
	}
	if sum[game.Red].Diff <= 0 {
		t.Fatalf("expected Red positive material diff when Blue lost Queen, got %d", sum[game.Red].Diff)
	}
}

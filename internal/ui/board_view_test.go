package ui

import (
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/game"
)

func TestBoardViewPutsChosenSeatAtBottom(t *testing.T) {
	g := game.NewGame(game.ModeFFA)
	for seat := game.Red; seat < game.PlayerCount; seat++ {
		king, _ := g.FindKing(seat)
		want := game.Coord{Row: game.BoardSize - 1, Col: 7}
		if got := rotateSquare(king, seat); got != want {
			t.Errorf("%s perspective places its king at %v, want %v", seat, got, want)
		}
	}
}

func TestBoardViewHitTestingMatchesRendering(t *testing.T) {
	for view := game.Red; view < game.PlayerCount; view++ {
		bl := boardLayout{startX: 36, startY: 48, cell: 32, view: view}
		for row := 0; row < game.BoardSize; row++ {
			for col := 0; col < game.BoardSize; col++ {
				want := game.Coord{Row: int8(row), Col: int8(col)}
				rect := bl.rectFor(want)
				got, valid := bl.squareAt(rl.Vector2{X: rect.X + rect.Width/2, Y: rect.Y + rect.Height/2})
				if valid != game.IsValidSquare(row, col) || (valid && got != want) {
					t.Fatalf("%s perspective hit on %v returned %v (valid %t)", view, want, got, valid)
				}
			}
		}
	}
}

func TestBoardViewFollowsTurnsOnlyInLivePlay(t *testing.T) {
	a := App{
		width: defaultWidth, height: defaultHeight,
		screen: screenPlay, followTurn: true, boardView: game.Green,
		session: game.NewSession(game.ModeTeams, game.TimeUntimed()),
	}
	if got := a.boardLayout().view; got != game.Red {
		t.Fatalf("first perspective is %s, want Red", got)
	}
	if err := a.session.PlayMove(a.session.Game.LegalMoves()[0]); err != nil {
		t.Fatal(err)
	}
	if got := a.boardLayout().view; got != game.Blue {
		t.Fatalf("perspective after first move is %s, want Blue", got)
	}
	a.screen = screenAnalysis
	if got := a.boardLayout().view; got != game.Green {
		t.Fatalf("analysis perspective is %s, want manual Green", got)
	}
}

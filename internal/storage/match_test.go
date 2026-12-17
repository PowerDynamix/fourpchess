package storage

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"fourpchess/internal/game"
)

func TestMatchSaveRoundTripAndUndoTurn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "match.json")
	control := game.TimeControl{Initial: time.Minute, Delay: 2 * time.Second}
	s := game.NewSession(game.ModeFFA, control)
	s.Clock.Tick(0.25, s.Game)
	startClock := *s.Clock
	startHash := s.Game.StateHash()
	if s.UndoTurn(game.Red) {
		t.Fatal("undo succeeded before any moves")
	}
	doubleStep := game.Move{From: game.Coord{Row: 12, Col: 7}, To: game.Coord{Row: 10, Col: 7}}
	if err := s.PlayMove(doubleStep); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.PlayMove(s.Game.LegalMoves()[0]); err != nil {
			t.Fatal(err)
		}
	}
	if s.Game.EnPassant[game.Red] == nil {
		t.Fatal("save position should include Red's en passant target")
	}
	s.Clock.Tick(1.5, s.Game)
	save := MatchSave{
		Version: matchSaveVersion, Session: s, View: game.Green, FollowTurn: true, Theme: "Slate",
		Seats: [game.PlayerCount]string{"human", "bot:greedy", "bot:random", "bot:mcts-tier1"},
	}
	if err := SaveMatch(path, save); err != nil {
		t.Fatal(err)
	}
	invalid := save
	invalid.Seats[0] = "invalid"
	if err := SaveMatch(path, invalid); err == nil {
		t.Fatal("saving an invalid match succeeded")
	}

	resumed, err := LoadMatch(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(save, resumed) {
		t.Fatal("resumed match differs from the original save")
	}
	if !resumed.Session.Undo() || resumed.Session.Game.Turn != game.Yellow || len(resumed.Session.History) != 2 {
		t.Fatal("single-move undo after resume should rewind exactly one seat")
	}
	if !resumed.Session.UndoTurn(game.Red) || len(resumed.Session.History) != 0 ||
		resumed.Session.Game.StateHash() != startHash || *resumed.Session.Clock != startClock {
		t.Fatal("undo after resume did not restore the last human turn and its exact clock")
	}
}

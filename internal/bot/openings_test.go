package bot

import (
	"testing"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

func TestOpeningBookAggregatesStats(t *testing.T) {
	ob := BuildOpeningBookFromDirs([]string{"../storage/testdata/chesscom"}, 8)
	if ob.GamesIndexed != 1 {
		t.Fatalf("expected one indexed fixture, got %d", ob.GamesIndexed)
	}
	start := game.NewGame(game.ModeFFA)
	stats := ob.Lookup(start)
	if len(stats) == 0 {
		t.Fatal("expected opening move stats from initial position")
	}
	totalCount := 0
	for _, st := range stats {
		totalCount += st.Count
		if st.Pct <= 0 || st.WinRate < 0 || st.WinRate > 100 {
			t.Fatalf("invalid stat values: %+v", st)
		}
	}
	if totalCount != ob.GamesIndexed {
		t.Fatalf("expected sum of move counts %d == GamesIndexed %d", totalCount, ob.GamesIndexed)
	}
}

func TestOpeningBookCustomRecordWinRate(t *testing.T) {
	ob := BuildOpeningBookFromDirs(nil, 8)
	mv := game.Move{From: game.Coord{Row: 12, Col: 4}, To: game.Coord{Row: 10, Col: 4}}
	rec := storage.GameRecord{
		Mode:    game.ModeFFA,
		Scores:  [4]int{60, 20, 10, 5},
		Outcome: storage.Outcome{GameOver: true, HasWinner: true, Winner: game.Red},
		Moves: []storage.MoveRecord{
			{Ply: 1, Player: game.Red, Move: mv, Notation: "e2-e4"},
		},
	}
	ob.AddRecord(rec, 8)
	stats := ob.Lookup(game.NewGame(game.ModeFFA))
	if len(stats) != 1 || stats[0].Count != 1 || stats[0].WinRate != 100 || stats[0].AvgPts != 60 {
		t.Fatalf("unexpected custom opening stats: %+v", stats)
	}
}

package bot

import (
	"testing"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

func TestAllMoveRanksComplete(t *testing.T) {
	if len(AllMoveRanks) != 10 {
		t.Fatalf("expected 10 move ranks, got %d", len(AllMoveRanks))
	}
	seen := make(map[MoveRank]bool)
	for _, r := range AllMoveRanks {
		if seen[r] {
			t.Fatalf("duplicate rank %v", r)
		}
		seen[r] = true
		if r.String() == "" || r.String() == "Unknown" {
			t.Fatalf("invalid String() for rank %v", r)
		}
		if r.Badge() == "" {
			t.Fatalf("empty Badge() for rank %v", r)
		}
	}
}

func TestReviewGameProducesValidEvaluations(t *testing.T) {
	g := game.NewGame(game.ModeFFA)
	g.DisableAutoDraw = true

	var snaps []*game.Game
	var moves []storage.MoveRecord
	snaps = append(snaps, g.Clone())

	for ply := 0; ply < 8; ply++ {
		legal := g.LegalMoves()
		if len(legal) == 0 {
			break
		}
		p := g.Turn
		mv := legal[0]
		if err := g.MakeMove(mv); err != nil {
			t.Fatalf("MakeMove failed at ply %d: %v", ply, err)
		}
		moves = append(moves, storage.MoveRecord{
			Ply:      g.Ply,
			Player:   p,
			Move:     mv,
			Notation: mv.Algebraic(),
			Scores:   g.Scores,
		})
		snaps = append(snaps, g.Clone())
	}

	var lastProgress int
	rev := ReviewGame(snaps, moves, DefaultTier1Model(), 12, func(done, total int) {
		lastProgress = done
		if total != len(moves) {
			t.Fatalf("expected total %d, got %d", len(moves), total)
		}
	})

	if lastProgress != len(moves) {
		t.Fatalf("expected final progress %d, got %d", len(moves), lastProgress)
	}
	if len(rev.Moves) != len(moves) {
		t.Fatalf("expected %d reviewed moves, got %d", len(moves), len(rev.Moves))
	}
	for i, mr := range rev.Moves {
		if !mr.HasBest {
			t.Fatalf("move %d missing BestMove", i)
		}
		if mr.EvalLoss < 0 {
			t.Fatalf("move %d has negative EvalLoss %v", i, mr.EvalLoss)
		}
	}
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if rev.Players[p].TotalMoves == 0 {
			t.Fatalf("player %v has 0 reviewed moves", p)
		}
		if rev.Players[p].Accuracy < 0 || rev.Players[p].Accuracy > 100 {
			t.Fatalf("player %v accuracy out of range: %v", p, rev.Players[p].Accuracy)
		}
	}
}

func TestReviewCheckmateSacrificeNotMistake(t *testing.T) {
	g := &game.Game{Mode: game.ModeFFA, Turn: game.Blue}
	g.Board[13][7] = game.Piece{Type: game.King, Owner: game.Red}
	g.Board[7][0] = game.Piece{Type: game.King, Owner: game.Blue}
	g.Board[0][6] = game.Piece{Type: game.King, Owner: game.Yellow}
	g.Board[6][13] = game.Piece{Type: game.King, Owner: game.Green}
	g.Board[9][5] = game.Piece{Type: game.Bishop, Owner: game.Blue}
	g.Board[8][12] = game.Piece{Type: game.Queen, Owner: game.Green} // defends i2 without checking Blue's king

	mv := game.Move{From: game.Coord{Row: 9, Col: 5}, To: game.Coord{Row: 12, Col: 8}} // f5-i2
	before := g.Clone()
	if err := g.MakeMove(mv); err != nil {
		t.Fatalf("MakeMove failed: %v", err)
	}
	g.Eliminated[game.Red] = true
	g.Scores[game.Blue] += game.CheckmateBonus
	after := g.Clone()

	moves := []storage.MoveRecord{{
		Ply:         1,
		Player:      game.Blue,
		Move:        mv,
		IsCheckmate: true,
		Notation:    "Bxi2#",
		Scores:      g.Scores,
	}}
	rev := ReviewGame([]*game.Game{before, after}, moves, DefaultTier1Model(), 16, nil)
	if len(rev.Moves) != 1 {
		t.Fatalf("expected 1 reviewed move, got %d", len(rev.Moves))
	}
	if rev.Moves[0].Rank != RankBrilliant && rev.Moves[0].Rank != RankBest {
		t.Fatalf("expected checkmate sacrifice to be Brilliant or Best, got %s", rev.Moves[0].Rank)
	}
	if rev.Moves[0].EvalLoss != 0 {
		t.Fatalf("expected 0 EvalLoss for checkmate, got %v", rev.Moves[0].EvalLoss)
	}
}

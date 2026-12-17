package ui

import (
	"strings"
	"testing"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

func TestAnalysisExportRecordWithVariation(t *testing.T) {
	g0 := game.NewGame(game.ModeFFA)
	redMoves := g0.LegalMovesFor(game.Red)
	mainMove := redMoves[0]
	altMove := redMoves[1]

	g1 := g0.Clone()
	_ = g1.MakeMove(mainMove)

	gAlt := g0.Clone()
	_ = gAlt.MakeMove(altMove)

	app := &App{
		analysis: analysisState{
			loaded:      true,
			snapshots:   []*game.Game{g0, g1},
			inVariation: true,
			varBasePly:  0,
			varMoves:    []game.Move{altMove},
			varSnaps:    []*game.Game{g0, gAlt},
			varCurPly:   1,
			rec: storage.GameRecord{
				Version: 1,
				Mode:    game.ModeFFA,
				Moves: []storage.MoveRecord{
					{Ply: 1, Player: game.Red, Move: mainMove, Notation: mainMove.Algebraic()},
				},
			},
		},
	}

	exp := app.analysisExportRecord()
	if len(exp.Moves) != 1 || exp.Moves[0].Move != altMove {
		t.Fatalf("expected exported variation move %v, got %+v", altMove, exp.Moves)
	}
	pgn := storage.ExportPGN4(exp)
	if !strings.Contains(pgn, altMove.Algebraic()) {
		t.Fatalf("expected PGN4 to contain %s, got:\n%s", altMove.Algebraic(), pgn)
	}
	fen := storage.EncodeVariantFEN4(gAlt)
	if fen == "" {
		t.Fatal("expected non-empty Variant FEN4")
	}
}

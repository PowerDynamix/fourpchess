package ui

import (
	"testing"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

func TestAnalysisVariationBranchingAndExit(t *testing.T) {
	g0 := game.NewGame(game.ModeFFA)
	redMoves := g0.LegalMovesFor(game.Red)
	if len(redMoves) < 2 {
		t.Fatalf("expected at least 2 legal moves for Red")
	}
	mainMove := redMoves[0]
	altMove := redMoves[1]

	g1 := g0.Clone()
	if err := g1.MakeMove(mainMove); err != nil {
		t.Fatalf("mainMove failed: %v", err)
	}

	app := &App{
		analysis: analysisState{
			loaded:    true,
			snapshots: []*game.Game{g0, g1},
			rec: storage.GameRecord{
				Mode: game.ModeFFA,
				Moves: []storage.MoveRecord{
					{Ply: 1, Player: game.Red, Move: mainMove},
				},
			},
		},
	}

	// 1. Playing the main-line move at ply 0 advances curPly without entering variation.
	app.playAnalysisVariationMove(mainMove)
	if app.analysis.inVariation || app.analysis.curPly != 1 {
		t.Fatalf("expected main-line advance to ply 1, got inVar=%v curPly=%d", app.analysis.inVariation, app.analysis.curPly)
	}

	// 2. Step back to ply 0 and play an alternative move -> enters What-If variation.
	app.setAnalysisPly(0)
	app.playAnalysisVariationMove(altMove)
	if !app.analysis.inVariation || app.analysis.varBasePly != 0 || app.analysis.varCurPly != 1 || len(app.analysis.varMoves) != 1 {
		t.Fatalf("expected What-If variation at ply 1, got inVar=%v base=%d cur=%d len=%d",
			app.analysis.inVariation, app.analysis.varBasePly, app.analysis.varCurPly, len(app.analysis.varMoves))
	}

	// 3. Play a second move (Blue) inside the variation.
	cur, _, _ := app.currentAnalysisGame()
	blueMoves := cur.LegalMovesFor(game.Blue)
	if len(blueMoves) == 0 {
		t.Fatal("expected legal moves for Blue in variation")
	}
	app.playAnalysisVariationMove(blueMoves[0])
	if app.analysis.varCurPly != 2 || len(app.analysis.varMoves) != 2 {
		t.Fatalf("expected variation length 2, got cur=%d len=%d", app.analysis.varCurPly, len(app.analysis.varMoves))
	}

	// 4. Step backward to varCurPly=1, then step backward again -> exits variation cleanly.
	app.stepAnalysisBackward()
	if !app.analysis.inVariation || app.analysis.varCurPly != 1 {
		t.Fatalf("expected varCurPly=1, got inVar=%v cur=%d", app.analysis.inVariation, app.analysis.varCurPly)
	}
	app.stepAnalysisBackward()
	if app.analysis.inVariation || app.analysis.curPly != 0 {
		t.Fatalf("expected exit back to main line ply 0, got inVar=%v curPly=%d", app.analysis.inVariation, app.analysis.curPly)
	}
}

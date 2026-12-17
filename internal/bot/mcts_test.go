package bot

import (
	"path/filepath"
	"testing"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

func TestMCTSBotChoosesCaptureAndLegalMove(t *testing.T) {
	g := &game.Game{Mode: game.ModeFFA, Turn: game.Red}
	g.Board[13][7] = game.Piece{Type: game.King, Owner: game.Red}
	g.Board[7][0] = game.Piece{Type: game.King, Owner: game.Blue}
	g.Board[0][6] = game.Piece{Type: game.King, Owner: game.Yellow}
	g.Board[6][13] = game.Piece{Type: game.King, Owner: game.Green}

	// Red Rook at (8,7) can capture undefended Blue Queen at (8,10).
	g.Board[8][7] = game.Piece{Type: game.Rook, Owner: game.Red}
	g.Board[8][10] = game.Piece{Type: game.Queen, Owner: game.Blue}

	b := NewMCTSBot(DefaultTier1Model(), MCTSConfig{Iterations: 60, ExplorationC: 1.4}, 99)
	mv, err := b.ChooseMove(g)
	if err != nil {
		t.Fatalf("MCTSBot failed: %v", err)
	}
	if err := g.MakeMove(mv); err != nil {
		t.Fatalf("MCTSBot returned illegal move %+v: %v", mv, err)
	}
	if mv.From != (game.Coord{Row: 8, Col: 7}) || mv.To != (game.Coord{Row: 8, Col: 10}) {
		t.Fatalf("expected MCTSBot to capture Blue Queen at (8,10), got %+v", mv)
	}
}

func TestModelSaveLoadAndRegisterCheckpoint(t *testing.T) {
	m := DefaultTier1Model()
	m.Name = "Trained Checkpoint v2"
	m.Tier = 2
	m.GamesTrained = 25

	path := filepath.Join(t.TempDir(), "model_v2.json")
	if err := SaveModelFile(path, m); err != nil {
		t.Fatalf("SaveModelFile failed: %v", err)
	}

	loaded, err := LoadModelFile(path)
	if err != nil {
		t.Fatalf("LoadModelFile failed: %v", err)
	}
	if loaded.Name != m.Name || loaded.Tier != 2 || loaded.GamesTrained != 25 {
		t.Fatalf("loaded model mismatch: %+v", loaded)
	}

	if err := RegisterCheckpoint("test-ckpt-v2", path); err != nil {
		t.Fatalf("RegisterCheckpoint failed: %v", err)
	}
	b, err := Create("test-ckpt-v2", 1)
	if err != nil || b.Name() != "Trained Checkpoint v2" {
		t.Fatalf("Create registered checkpoint failed: b=%v err=%v", b, err)
	}
}

func TestTrainOnDatasetReducesValueMSE(t *testing.T) {
	s := game.NewSession(game.ModeTeams, game.TimeUntimed())
	moves := []game.Move{
		{From: game.Coord{Row: 12, Col: 6}, To: game.Coord{Row: 10, Col: 6}},
		{From: game.Coord{Row: 6, Col: 1}, To: game.Coord{Row: 6, Col: 3}},
		{From: game.Coord{Row: 1, Col: 6}, To: game.Coord{Row: 3, Col: 6}},
		{From: game.Coord{Row: 6, Col: 12}, To: game.Coord{Row: 6, Col: 10}},
	}
	for _, mv := range moves {
		if err := s.PlayMove(mv); err != nil {
			t.Fatalf("PlayMove failed: %v", err)
		}
	}

	rec := storage.RecordFromSession(s, [4]string{"human", "bot:random", "human", "bot:random"})
	rec.Outcome = storage.Outcome{GameOver: true, HasWinner: true, WinnerTeam: 0}

	ds, err := BuildDatasetFromRecords([]storage.GameRecord{rec}, DefaultDatasetOptions())
	if err != nil {
		t.Fatalf("BuildDatasetFromRecords failed: %v", err)
	}

	m := &ModelWeights{Version: 1, Name: "Fresh", Tier: 1}
	metrics := TrainOnDataset(m, ds, TrainOptions{Epochs: 15, LearningRate: 0.05, L2Decay: 1e-4})
	if metrics.SamplesProcessed != 15*len(ds.Samples) {
		t.Fatalf("unexpected SamplesProcessed: %d", metrics.SamplesProcessed)
	}
	if metrics.FinalValueMSE >= metrics.InitialValueMSE {
		t.Fatalf("expected ValueMSE to decrease: initial=%v final=%v", metrics.InitialValueMSE, metrics.FinalValueMSE)
	}
	if metrics.FinalPolicyNLL >= metrics.InitialPolicyNLL {
		t.Fatalf("expected PolicyNLL to decrease: initial=%v final=%v", metrics.InitialPolicyNLL, metrics.FinalPolicyNLL)
	}
	if m.GamesTrained != 1 {
		t.Fatalf("expected GamesTrained=1, got %d", m.GamesTrained)
	}
}

func TestMCTSBotAvoidsDefendedQueenBlunder(t *testing.T) {
	g := &game.Game{Mode: game.ModeFFA, Turn: game.Red}
	g.Board[13][7] = game.Piece{Type: game.King, Owner: game.Red}
	g.Board[7][0] = game.Piece{Type: game.King, Owner: game.Blue}
	g.Board[0][6] = game.Piece{Type: game.King, Owner: game.Yellow}
	g.Board[6][13] = game.Piece{Type: game.King, Owner: game.Green}

	// Red Queen at (13,6) can capture Blue's Pawn at (8,1), which is defended by Blue's Pawn at (7,0? no, 7,1? Blue moves +col so (9,0) defends (8,1)).
	g.Board[13][6] = game.Piece{Type: game.Queen, Owner: game.Red}
	g.Board[8][1] = game.Piece{Type: game.Pawn, Owner: game.Blue}
	g.Board[9][0] = game.Piece{Type: game.Pawn, Owner: game.Blue}

	b := NewMCTSBot(DefaultTier1Model(), MCTSConfig{Iterations: 80, ExplorationC: 1.4}, 7)
	mv, err := b.ChooseMove(g)
	if err != nil {
		t.Fatalf("MCTSBot failed: %v", err)
	}
	if mv.From == (game.Coord{Row: 13, Col: 6}) && mv.To == (game.Coord{Row: 8, Col: 1}) {
		t.Fatalf("MCTSBot blundered Queen onto defended pawn at (8,1)")
	}
}

func TestMCTSBotQuiescenceSpotsMultiPlayerHangingQueen(t *testing.T) {
	// Red's Queen at (7,6) is undefended and attacked by Yellow's Rook at (3,6) (2 turns later!).
	// Quiescence depth 3 sees Blue -> Yellow -> captures Red's Queen if Red doesn't move it or capture the Rook.
	g := &game.Game{Mode: game.ModeFFA, Turn: game.Red}
	g.Board[13][7] = game.Piece{Type: game.King, Owner: game.Red}
	g.Board[7][0] = game.Piece{Type: game.King, Owner: game.Blue}
	g.Board[0][6] = game.Piece{Type: game.King, Owner: game.Yellow}
	g.Board[6][13] = game.Piece{Type: game.King, Owner: game.Green}

	g.Board[7][6] = game.Piece{Type: game.Queen, Owner: game.Red}
	g.Board[3][6] = game.Piece{Type: game.Rook, Owner: game.Yellow}

	b := NewMCTSBot(DefaultTier1Model(), MCTSConfig{Iterations: 60, ExplorationC: 1.4, QuiescenceDepth: 3}, 11)
	mv, err := b.ChooseMove(g)
	if err != nil {
		t.Fatalf("MCTSBot failed: %v", err)
	}
	// Red should move the Queen (either capturing Yellow's Rook at (3,6) or retreating).
	if mv.From != (game.Coord{Row: 7, Col: 6}) {
		t.Fatalf("expected MCTSBot with quiescence to rescue/capture with hanging Queen at (7,6), got %v", mv)
	}
}

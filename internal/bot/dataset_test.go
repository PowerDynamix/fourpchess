package bot

import (
	"os"
	"path/filepath"
	"testing"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

func TestFeatureExtractionDimensions(t *testing.T) {
	g := game.NewGame(game.ModeFFA)
	pf := ExtractPositionFeatures(g, game.Red)
	if len(pf) != PositionFeatureDim {
		t.Fatalf("expected %d position features, got %d", PositionFeatureDim, len(pf))
	}
	// Bias term and active status should be 1.0
	if pf[39] != 1.0 || pf[20] != 1.0 {
		t.Fatalf("unexpected bias/active features: bias=%v active=%v", pf[39], pf[20])
	}

	mv := game.Move{From: game.Coord{Row: 12, Col: 6}, To: game.Coord{Row: 10, Col: 6}}
	mf := ExtractMoveFeatures(g, mv)
	if len(mf) != MoveFeatureDim {
		t.Fatalf("expected %d move features, got %d", MoveFeatureDim, len(mf))
	}
	if mf[9] != 1.0 {
		t.Fatalf("expected move bias feature 1.0, got %v", mf[9])
	}
}

func TestBuildDatasetAndLoadDir(t *testing.T) {
	s := game.NewSession(game.ModeTeams, game.TimeUntimed())
	moves := []game.Move{
		{From: game.Coord{Row: 12, Col: 6}, To: game.Coord{Row: 10, Col: 6}}, // Red (human)
		{From: game.Coord{Row: 6, Col: 1}, To: game.Coord{Row: 6, Col: 3}},   // Blue (bot)
		{From: game.Coord{Row: 1, Col: 6}, To: game.Coord{Row: 3, Col: 6}},   // Yellow (human)
		{From: game.Coord{Row: 6, Col: 12}, To: game.Coord{Row: 6, Col: 10}}, // Green (bot)
	}
	for _, mv := range moves {
		if err := s.PlayMove(mv); err != nil {
			t.Fatalf("PlayMove failed: %v", err)
		}
	}

	rec := storage.RecordFromSession(s, [4]string{"human", "bot:random", "human", "bot:greedy"})
	// Mark outcome as Team 0 (Red+Yellow) victory
	rec.Outcome = storage.Outcome{
		GameOver:   true,
		HasWinner:  true,
		WinnerTeam: 0,
		Reason:     "checkmate",
	}

	dir := t.TempDir()
	if err := storage.SaveGameRecordFile(filepath.Join(dir, "match1.json"), rec); err != nil {
		t.Fatalf("SaveGameRecordFile failed: %v", err)
	}

	ds, err := LoadDatasetFromDir(dir, DefaultDatasetOptions())
	if err != nil {
		t.Fatalf("LoadDatasetFromDir failed: %v", err)
	}
	st := ds.Stats()
	if st.Games != 1 || st.TotalSamples != 4 || st.HumanSamples != 2 || st.BotSamples != 2 {
		t.Fatalf("unexpected dataset stats: %+v", st)
	}

	// Red (sample 0) won -> +1.0 with HumanWeight 2.0; Blue (sample 1) lost -> -1.0 with BotWeight 1.0
	if ds.Samples[0].OutcomeValue != 1.0 || ds.Samples[0].Weight != 2.0 {
		t.Fatalf("unexpected sample 0: val=%v weight=%v", ds.Samples[0].OutcomeValue, ds.Samples[0].Weight)
	}
	if ds.Samples[1].OutcomeValue != -1.0 || ds.Samples[1].Weight != 1.0 {
		t.Fatalf("unexpected sample 1: val=%v weight=%v", ds.Samples[1].OutcomeValue, ds.Samples[1].Weight)
	}
}

func TestLoadDatasetFromDirRecursesAndDeduplicates(t *testing.T) {
	dir := t.TempDir()
	// Copy two real Chess.com PGN4 files and create a synthetic archive JSON duplicating one of them.
	pgn1, err := storage.LoadPGN4File("../../replays/chess.com/FFA93904045.pgn4")
	if err != nil {
		t.Fatalf("load fixture 1: %v", err)
	}
	pgn2, err := storage.LoadPGN4File("../../replays/chess.com/FFA92440099.pgn4")
	if err != nil {
		t.Fatalf("load fixture 2: %v", err)
	}
	// Verify Chess.com usernames are treated as human seats (while "bot:..." is not).
	if !isHumanSeat(pgn1.Seats[game.Green]) || isHumanSeat("bot:greedy") {
		t.Fatalf("unexpected isHumanSeat classification for %q", pgn1.Seats[game.Green])
	}

	ds, err := BuildDatasetFromRecords([]storage.GameRecord{pgn1, pgn2, pgn1}, DefaultDatasetOptions())
	if err != nil {
		t.Fatalf("BuildDatasetFromRecords failed: %v", err)
	}
	if ds.NumGames != 3 {
		t.Fatalf("expected 3 games from direct BuildDatasetFromRecords, got %d", ds.NumGames)
	}

	// Verify subdirectory walking & duplicate suppression in LoadDatasetFromDir.
	subDir := filepath.Join(dir, "nested")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	recCopy := pgn1
	if err := storage.SaveGameRecordFile(filepath.Join(dir, "dup.json"), recCopy); err != nil {
		t.Fatalf("SaveGameRecordFile failed: %v", err)
	}
	if err := storage.SaveGameRecordFile(filepath.Join(subDir, "nested.json"), recCopy); err != nil {
		t.Fatalf("SaveGameRecordFile nested failed: %v", err)
	}
	dirDS, err := LoadDatasetFromDir(dir, DefaultDatasetOptions())
	if err != nil {
		t.Fatalf("LoadDatasetFromDir failed: %v", err)
	}
	if dirDS.NumGames != 1 {
		t.Fatalf("expected deduplication across subdirs to yield 1 game, got %d", dirDS.NumGames)
	}
}

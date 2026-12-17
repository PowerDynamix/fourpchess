package bot

import (
	"encoding/json"
	"fmt"
	"os"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

// DefaultCustomPuzzlesPath is the default file path for user-saved puzzles from Analysis.
const DefaultCustomPuzzlesPath = "puzzles_custom.json"

// SavedPuzzle is the JSON-serializable representation of a user-saved puzzle.
type SavedPuzzle struct {
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	Kind       PuzzleKind  `json:"kind"`
	Mode       game.Mode   `json:"mode"`
	SourceFile string      `json:"source_file"`
	Ply        int         `json:"ply"`
	FEN        string      `json:"fen"`
	Solution   game.Move   `json:"solution"`
	Line       []game.Move `json:"line,omitempty"`
	BestNote   string      `json:"best_note,omitempty"`
	Hint       string      `json:"hint,omitempty"`
}

func toSavedPuzzle(pz Puzzle) SavedPuzzle {
	var sol game.Move
	if len(pz.Solutions) > 0 {
		sol = pz.Solutions[0]
	} else if len(pz.Line) > 0 {
		sol = pz.Line[0]
	}
	mode := game.ModeFFA
	fen := ""
	if pz.Position != nil {
		mode = pz.Position.Mode
		fen = storage.EncodeVariantFEN4(pz.Position)
	}
	return SavedPuzzle{
		ID:         pz.ID,
		Title:      pz.Title,
		Kind:       pz.Kind,
		Mode:       mode,
		SourceFile: pz.SourceFile,
		Ply:        pz.Ply,
		FEN:        fen,
		Solution:   sol,
		Line:       pz.Line,
		BestNote:   pz.BestNote,
		Hint:       pz.Hint,
	}
}

func fromSavedPuzzle(sp SavedPuzzle) (Puzzle, error) {
	pos, err := storage.ParseFEN4(sp.FEN, sp.Mode)
	if err != nil {
		return Puzzle{}, fmt.Errorf("parse puzzle %s FEN4: %w", sp.ID, err)
	}
	return Puzzle{
		ID:         sp.ID,
		Title:      sp.Title,
		Kind:       sp.Kind,
		SourceFile: sp.SourceFile,
		Ply:        sp.Ply,
		SideToMove: pos.Turn,
		Position:   pos,
		Solutions:  []game.Move{sp.Solution},
		Line:       sp.Line,
		BestNote:   sp.BestNote,
		Hint:       sp.Hint,
	}, nil
}

// LoadCustomPuzzles reads saved puzzles from path, returning nil without error if the file does not exist.
func LoadCustomPuzzles(path string) ([]Puzzle, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var saved []SavedPuzzle
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, err
	}
	out := make([]Puzzle, 0, len(saved))
	for _, sp := range saved {
		pz, err := fromSavedPuzzle(sp)
		if err != nil {
			continue
		}
		out = append(out, pz)
	}
	return out, nil
}

// AppendCustomPuzzle saves pz into path, preserving existing entries and avoiding duplicate IDs.
func AppendCustomPuzzle(path string, pz Puzzle) error {
	var saved []SavedPuzzle
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &saved)
	}
	sp := toSavedPuzzle(pz)
	for i, existing := range saved {
		if existing.ID == sp.ID {
			saved[i] = sp
			return writeSavedPuzzles(path, saved)
		}
	}
	saved = append([]SavedPuzzle{sp}, saved...)
	return writeSavedPuzzles(path, saved)
}

func writeSavedPuzzles(path string, saved []SavedPuzzle) error {
	data, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

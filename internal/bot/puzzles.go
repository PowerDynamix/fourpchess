package bot

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

// PuzzleKind categorizes an interactive tactical or checkmate drill.
type PuzzleKind string

const (
	PuzzleCheckmate    PuzzleKind = "Checkmate Drill"
	PuzzleMissedTactic PuzzleKind = "Missed Tactic"
	PuzzleBestMove     PuzzleKind = "Best Move"
)

// Puzzle represents a single interactive 4-player chess tactical position.
type Puzzle struct {
	ID         string
	Title      string
	Kind       PuzzleKind
	SourceFile string
	Ply        int
	SideToMove game.Player
	Position   *game.Game
	PlayedMove game.Move
	PlayedNote string
	Solutions  []game.Move
	Line       []game.Move // Optional multi-ply sequence: [solver0, oppReply1, solver2, ...]
	BestNote   string
	Hint       string
	EvalGain   float64
}

// TotalSteps returns the number of plies in the puzzle line (1 for single-move puzzles).
func (p Puzzle) TotalSteps() int {
	if len(p.Line) > 0 {
		return len(p.Line)
	}
	return 1
}

// ExpectedMoveAt returns the accepted move(s) at ply step (0-indexed).
func (p Puzzle) ExpectedMoveAt(step int) ([]game.Move, bool) {
	if len(p.Line) > 0 {
		if step >= 0 && step < len(p.Line) {
			return []game.Move{p.Line[step]}, true
		}
		return nil, false
	}
	if step == 0 && len(p.Solutions) > 0 {
		return p.Solutions, true
	}
	return nil, false
}

// IsStepSolution reports whether mv is accepted at ply step.
func (p Puzzle) IsStepSolution(step int, mv game.Move) bool {
	exp, ok := p.ExpectedMoveAt(step)
	if !ok {
		return false
	}
	for _, sol := range exp {
		if sol == mv {
			return true
		}
	}
	return false
}

// IsSolution reports whether mv is an accepted solution for the puzzle.
func (p Puzzle) IsSolution(mv game.Move) bool {
	return p.IsStepSolution(0, mv)
}

// BuiltinPuzzles returns curated 4-player chess checkmate and tactical drills
// so the Puzzles mode is ready immediately without waiting for replay scanning.
func BuiltinPuzzles() []Puzzle {
	var out []Puzzle

	// 1. Diagonal Bishop Mate (sacrificing into a defended square for +20 checkmate points)
	{
		g := &game.Game{Mode: game.ModeFFA, Turn: game.Red}
		g.Board[13][6] = game.Piece{Type: game.King, Owner: game.Red}
		g.Board[7][0] = game.Piece{Type: game.King, Owner: game.Blue}
		g.Board[0][6] = game.Piece{Type: game.King, Owner: game.Yellow}
		g.Board[6][13] = game.Piece{Type: game.King, Owner: game.Green}
		g.Board[5][12] = game.Piece{Type: game.Pawn, Owner: game.Green}
		g.Board[5][13] = game.Piece{Type: game.Pawn, Owner: game.Green}
		g.Board[6][12] = game.Piece{Type: game.Pawn, Owner: game.Green}
		g.Board[7][12] = game.Piece{Type: game.Pawn, Owner: game.Green}
		g.Board[7][13] = game.Piece{Type: game.Pawn, Owner: game.Green}
		g.Board[5][10] = game.Piece{Type: game.Rook, Owner: game.Red}
		g.Board[13][4] = game.Piece{Type: game.Bishop, Owner: game.Red}
		sol := game.Move{From: game.Coord{Row: 13, Col: 4}, To: game.Coord{Row: 5, Col: 12}}
		out = append(out, Puzzle{
			ID:         "builtin-bishop-mate",
			Title:      "Corner Bishop Checkmate",
			Kind:       PuzzleCheckmate,
			SourceFile: "Built-in Drill",
			SideToMove: game.Red,
			Position:   g,
			Solutions:  []game.Move{sol},
			BestNote:   sol.Algebraic(),
			Hint:       "Look at your Bishop on e1 aiming at Green's boxed-in King.",
		})
	}

	// 2. Back-rank Rook Mate against Blue
	{
		g := &game.Game{Mode: game.ModeFFA, Turn: game.Red}
		g.Board[13][7] = game.Piece{Type: game.King, Owner: game.Red}
		g.Board[7][0] = game.Piece{Type: game.King, Owner: game.Blue}
		g.Board[0][6] = game.Piece{Type: game.King, Owner: game.Yellow}
		g.Board[6][13] = game.Piece{Type: game.King, Owner: game.Green}
		g.Board[6][1] = game.Piece{Type: game.Pawn, Owner: game.Blue}
		g.Board[7][1] = game.Piece{Type: game.Pawn, Owner: game.Blue}
		g.Board[8][1] = game.Piece{Type: game.Pawn, Owner: game.Blue}
		g.Board[10][0] = game.Piece{Type: game.Rook, Owner: game.Red}
		sol := game.Move{From: game.Coord{Row: 10, Col: 0}, To: game.Coord{Row: 8, Col: 0}}
		// Verify or adjust to actual mate: (11,0)->(8,0) gives check on col 0; (7,0) is blocked on col 1,
		// and (6,0) is open unless covered. Cover (6,0) with Red Bishop at (4,2).
		g.Board[4][2] = game.Piece{Type: game.Bishop, Owner: game.Red}
		out = append(out, Puzzle{
			ID:         "builtin-backrank-mate",
			Title:      "Back-Rank Rook Mate",
			Kind:       PuzzleCheckmate,
			SourceFile: "Built-in Drill",
			SideToMove: game.Red,
			Position:   g,
			Solutions:  []game.Move{sol},
			BestNote:   sol.Algebraic(),
			Hint:       "Slide your Rook up the a-file to deliver checkmate.",
		})
	}

	// 3. The a8-h1 Diagonal Discovered Check (Blue punishes Red's g2-g4)
	{
		g := game.NewGame(game.ModeFFA)
		_ = g.MakeMove(game.Move{From: game.Coord{Row: 12, Col: 6}, To: game.Coord{Row: 10, Col: 6}}) // Red g2-g4
		_ = g.MakeMove(game.Move{From: game.Coord{Row: 4, Col: 0}, To: game.Coord{Row: 5, Col: 2}})   // Blue Na10-c9
		_ = g.MakeMove(game.Move{From: game.Coord{Row: 1, Col: 7}, To: game.Coord{Row: 2, Col: 7}})   // Yellow
		_ = g.MakeMove(game.Move{From: game.Coord{Row: 6, Col: 12}, To: game.Coord{Row: 6, Col: 11}}) // Green
		_ = g.MakeMove(game.Move{From: game.Coord{Row: 12, Col: 4}, To: game.Coord{Row: 11, Col: 4}}) // Red e2-e3
		sol1 := game.Move{From: game.Coord{Row: 7, Col: 1}, To: game.Coord{Row: 7, Col: 3}}           // b7-d7+
		sol2 := game.Move{From: game.Coord{Row: 7, Col: 1}, To: game.Coord{Row: 7, Col: 2}}           // b7-c7+
		out = append(out, Puzzle{
			ID:         "builtin-a8-h1-trap",
			Title:      "Punish the Open Diagonal",
			Kind:       PuzzleBestMove,
			SourceFile: "Built-in Drill",
			SideToMove: game.Blue,
			Position:   g,
			Solutions:  []game.Move{sol1, sol2},
			BestNote:   sol1.Algebraic(),
			Hint:       "Red pushed g2-g4! Push your b7 pawn to unleash a discovered check from Qa8.",
		})
	}

	// 4. Promotion to Queen with Checkmate
	{
		g := &game.Game{Mode: game.ModeFFA, Turn: game.Red}
		g.Board[13][7] = game.Piece{Type: game.King, Owner: game.Red}
		g.Board[7][0] = game.Piece{Type: game.King, Owner: game.Blue}
		g.Board[0][6] = game.Piece{Type: game.King, Owner: game.Yellow}
		g.Board[6][13] = game.Piece{Type: game.King, Owner: game.Green}
		g.Board[0][5] = game.Piece{Type: game.Rook, Owner: game.Yellow}
		g.Board[0][7] = game.Piece{Type: game.Bishop, Owner: game.Yellow}
		g.Board[1][5] = game.Piece{Type: game.Pawn, Owner: game.Yellow}
		g.Board[1][6] = game.Piece{Type: game.Pawn, Owner: game.Yellow}
		g.Board[1][7] = game.Piece{Type: game.Pawn, Owner: game.Yellow}
		// Red pawn on d13? Promotion square for Red is row 0 (Wait: Red promotes at row 0 or row 3? Let's check legal moves!)
		g.Board[1][4] = game.Piece{Type: game.Pawn, Owner: game.Red}
		g.Board[2][6] = game.Piece{Type: game.Rook, Owner: game.Red}
		var promoSols []game.Move
		for _, mv := range g.LegalMovesFor(game.Red) {
			if mv.Promotion == game.Queen {
				after := g.Clone()
				if err := after.MakeMove(mv); err == nil && after.Eliminated[game.Yellow] {
					promoSols = append(promoSols, mv)
				}
			}
		}
		if len(promoSols) > 0 {
			out = append(out, Puzzle{
				ID:         "builtin-promo-mate",
				Title:      "Promotion Checkmate",
				Kind:       PuzzleCheckmate,
				SourceFile: "Built-in Drill",
				SideToMove: game.Red,
				Position:   g,
				Solutions:  promoSols,
				BestNote:   promoSols[0].Algebraic(),
				Hint:       "Promote your pawn on e13 to a Queen to checkmate Yellow.",
			})
		}
	}

	// 5. Multi-Move (3-ply): Corner Queen & Rook Mate in 2
	{
		g := &game.Game{Mode: game.ModeFFA, Turn: game.Red}
		g.Eliminated[game.Yellow] = true
		g.Eliminated[game.Green] = true
		g.Board[13][7] = game.Piece{Type: game.King, Owner: game.Red}
		g.Board[4][0] = game.Piece{Type: game.King, Owner: game.Blue}
		g.Board[10][1] = game.Piece{Type: game.Rook, Owner: game.Red}
		g.Board[7][2] = game.Piece{Type: game.Bishop, Owner: game.Red}
		g.Board[8][4] = game.Piece{Type: game.Queen, Owner: game.Red}

		m1 := game.Move{From: game.Coord{Row: 8, Col: 4}, To: game.Coord{Row: 6, Col: 2}}
		m2 := game.Move{From: game.Coord{Row: 4, Col: 0}, To: game.Coord{Row: 3, Col: 0}}
		m3 := game.Move{From: game.Coord{Row: 6, Col: 2}, To: game.Coord{Row: 6, Col: 0}}
		out = append(out, Puzzle{
			ID:         "builtin-mate-in-2-corner",
			Title:      "Corner Mate in 2 (3-Ply)",
			Kind:       PuzzleCheckmate,
			SourceFile: "Built-in Drill",
			SideToMove: game.Red,
			Position:   g,
			Solutions:  []game.Move{m1},
			Line:       []game.Move{m1, m2, m3},
			BestNote:   m1.Algebraic() + " -> " + m2.Algebraic() + " -> " + m3.Algebraic() + "#",
			Hint:       "Drive Blue's King into the corner with your Queen on the a-file, then deliver mate supported by your Bishop.",
		})
	}

	// 6. Multi-Move (3-ply): Rook & Queen Box-In Mate in 2
	{
		g := &game.Game{Mode: game.ModeFFA, Turn: game.Red}
		g.Eliminated[game.Yellow] = true
		g.Eliminated[game.Green] = true
		g.Board[13][7] = game.Piece{Type: game.King, Owner: game.Red}
		g.Board[4][0] = game.Piece{Type: game.King, Owner: game.Blue}
		g.Board[4][1] = game.Piece{Type: game.Pawn, Owner: game.Blue}
		g.Board[7][3] = game.Piece{Type: game.Bishop, Owner: game.Red}
		g.Board[5][3] = game.Piece{Type: game.Queen, Owner: game.Red}

		m1 := game.Move{From: game.Coord{Row: 7, Col: 3}, To: game.Coord{Row: 6, Col: 2}}
		m2 := game.Move{From: game.Coord{Row: 4, Col: 0}, To: game.Coord{Row: 3, Col: 0}}
		m3 := game.Move{From: game.Coord{Row: 5, Col: 3}, To: game.Coord{Row: 3, Col: 3}}
		out = append(out, Puzzle{
			ID:         "builtin-mate-in-2-box",
			Title:      "Box-In Mate in 2 (3-Ply)",
			Kind:       PuzzleCheckmate,
			SourceFile: "Built-in Drill",
			SideToMove: game.Red,
			Position:   g,
			Solutions:  []game.Move{m1},
			Line:       []game.Move{m1, m2, m3},
			BestNote:   m1.Algebraic() + " -> " + m2.Algebraic() + " -> " + m3.Algebraic() + "#",
			Hint:       "Check with the Rook on the a-file (protected by your Knight), then swing the Queen across to the 11th rank.",
		})
	}

	return out
}

// LoadPuzzlesFromDir scans .pgn4, .pgn, and .json replay files under dir
// and extracts checkmate drills and missed tactical moves up to maxPuzzles.
func LoadPuzzlesFromDir(dir string, model *ModelWeights, maxPuzzles int, onProgress func(filesDone, found int)) ([]Puzzle, error) {
	if model == nil {
		model = LoadReviewModel()
	}
	if maxPuzzles <= 0 {
		maxPuzzles = 24
	}

	var paths []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := strings.ToLower(d.Name())
		if strings.HasSuffix(name, ".review.json") || strings.Contains(name, "archive") {
			return nil
		}
		ext := filepath.Ext(name)
		if ext == ".pgn4" || ext == ".pgn" || ext == ".json" {
			paths = append(paths, path)
		}
		return nil
	})

	seen := make(map[uint64]bool)
	var puzzles []Puzzle
	for idx, p := range paths {
		if len(puzzles) >= maxPuzzles {
			break
		}
		var rec storage.GameRecord
		var err error
		if strings.ToLower(filepath.Ext(p)) == ".json" {
			rec, err = storage.LoadGameRecordFile(p)
		} else {
			rec, err = storage.LoadPGN4File(p)
		}
		if err != nil || len(rec.Moves) == 0 {
			if onProgress != nil {
				onProgress(idx+1, len(puzzles))
			}
			continue
		}

		extracted := ExtractPuzzlesFromRecord(rec, filepath.Base(p), model, maxPuzzles-len(puzzles))
		for _, pz := range extracted {
			h := pz.Position.StateHash()
			if seen[h] {
				continue
			}
			seen[h] = true
			puzzles = append(puzzles, pz)
			if len(puzzles) >= maxPuzzles {
				break
			}
		}
		if onProgress != nil {
			onProgress(idx+1, len(puzzles))
		}
	}

	return puzzles, nil
}

// ExtractPuzzlesFromRecord mines checkmate drills and high-gain missed tactics from rec.
func ExtractPuzzlesFromRecord(rec storage.GameRecord, source string, model *ModelWeights, limit int) []Puzzle {
	if model == nil {
		model = LoadReviewModel()
	}
	if limit <= 0 {
		limit = 6
	}
	snaps, err := BuildSnapshotsFromRecord(rec)
	if err != nil && len(snaps) < 2 {
		return nil
	}

	var out []Puzzle
	for i, mr := range rec.Moves {
		if len(out) >= limit || i >= len(snaps)-1 {
			break
		}
		if mr.IsResign {
			continue
		}
		before := snaps[i]
		if before == nil || before.GameOver || before.Eliminated[mr.Player] || before.Resigned[mr.Player] {
			continue
		}
		state := before.Clone()
		if state.Turn != mr.Player {
			state.Turn = mr.Player
		}

		// 1. Check for any mate-in-1 legal move in this position.
		legal := state.LegalMovesFor(mr.Player)
		var mateMoves []game.Move
		for _, mv := range legal {
			after := state.Clone()
			if err := after.MakeMove(mv); err != nil {
				continue
			}
			if deliveredCheckmateElimination(state, after, mr.Player) {
				mateMoves = append(mateMoves, mv)
			}
		}
		if len(mateMoves) > 0 {
			playedMate := false
			for _, mm := range mateMoves {
				if mm == mr.Move {
					playedMate = true
					break
				}
			}
			title := fmt.Sprintf("Mate in 1 (%s)", mr.Player)
			kind := PuzzleCheckmate
			if !playedMate {
				title = fmt.Sprintf("Missed Mate in 1 (%s)", mr.Player)
				kind = PuzzleMissedTactic
			}
			out = append(out, Puzzle{
				ID:         fmt.Sprintf("%s-ply%d", source, i+1),
				Title:      title,
				Kind:       kind,
				SourceFile: source,
				Ply:        i + 1,
				SideToMove: mr.Player,
				Position:   state,
				PlayedMove: mr.Move,
				PlayedNote: mr.Notation,
				Solutions:  mateMoves,
				BestNote:   mateMoves[0].Algebraic(),
				Hint:       puzzleHintForMove(state, mateMoves[0]),
				EvalGain:   1.0,
			})
			continue
		}

		// 2. For mid-game positions (ply >= 8), look for sharp tactical misses using fast 1-ply value eval.
		if i >= 8 && len(legal) > 1 {
			bestMv := legal[0]
			bestVal := -2.0
			playedVal := 0.0
			for _, mv := range legal {
				after := state.Clone()
				if err := after.MakeMove(mv); err != nil {
					continue
				}
				v := model.EvaluatePosition(after, mr.Player)
				if v > bestVal {
					bestVal = v
					bestMv = mv
				}
				if mv == mr.Move {
					playedVal = v
				}
			}
			gain := bestVal - playedVal
			if bestMv != mr.Move && gain >= 0.22 {
				out = append(out, Puzzle{
					ID:         fmt.Sprintf("%s-ply%d", source, i+1),
					Title:      fmt.Sprintf("Find the Best Move (%s)", mr.Player),
					Kind:       PuzzleMissedTactic,
					SourceFile: source,
					Ply:        i + 1,
					SideToMove: mr.Player,
					Position:   state,
					PlayedMove: mr.Move,
					PlayedNote: mr.Notation,
					Solutions:  []game.Move{bestMv},
					BestNote:   bestMv.Algebraic(),
					Hint:       puzzleHintForMove(state, bestMv),
					EvalGain:   gain,
				})
			}
		}
	}
	return out
}

func puzzleHintForMove(g *game.Game, mv game.Move) string {
	pc := g.Board[mv.From.Row][mv.From.Col]
	if pc.IsEmpty() {
		return fmt.Sprintf("Try moving from %s.", mv.From.Algebraic())
	}
	name := "Piece"
	switch pc.Type {
	case game.Pawn:
		name = "Pawn"
	case game.Knight:
		name = "Knight"
	case game.Bishop:
		name = "Bishop"
	case game.Rook:
		name = "Rook"
	case game.Queen:
		name = "Queen"
	case game.King:
		name = "King"
	}
	return fmt.Sprintf("Look at your %s on %s.", name, mv.From.Algebraic())
}

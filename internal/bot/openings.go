package bot

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

// OpeningMoveStat summarizes how often a move was played from a position
// and the resulting win rate and average points for the mover.
type OpeningMoveStat struct {
	Move     game.Move
	Notation string
	Count    int
	Pct      float64
	WinRate  float64
	AvgPts   float64
}

type openingEntry struct {
	move     game.Move
	notation string
	count    int
	wins     int
	scoreSum int
}

type openingNode struct {
	totalGames int
	moves      map[game.Move]*openingEntry
}

// OpeningBook indexes opening positions across saved replays.
type OpeningBook struct {
	GamesIndexed int
	nodes        map[uint64]*openingNode
}

// BuildOpeningBookFromDirs walks dirs for .pgn4, .pgn, and .json replays
// and indexes up to maxPly opening moves per game.
func BuildOpeningBookFromDirs(dirs []string, maxPly int) *OpeningBook {
	if maxPly <= 0 {
		maxPly = 16
	}
	ob := &OpeningBook{
		nodes: make(map[uint64]*openingNode),
	}

	seenFiles := make(map[string]bool)
	for _, dir := range dirs {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			lower := strings.ToLower(d.Name())
			if strings.HasSuffix(lower, ".review.json") || strings.Contains(lower, "archive") {
				return nil
			}
			ext := filepath.Ext(lower)
			if ext != ".pgn4" && ext != ".pgn" && ext != ".json" {
				return nil
			}
			clean := filepath.Clean(path)
			if seenFiles[clean] {
				return nil
			}
			seenFiles[clean] = true

			var rec storage.GameRecord
			var loadErr error
			if ext == ".json" {
				rec, loadErr = storage.LoadGameRecordFile(path)
			} else {
				rec, loadErr = storage.LoadPGN4File(path)
			}
			if loadErr != nil || len(rec.Moves) == 0 {
				return nil
			}
			ob.AddRecord(rec, maxPly)
			return nil
		})
	}
	return ob
}

// AddRecord indexes up to maxPly moves from rec into the opening book.
func (ob *OpeningBook) AddRecord(rec storage.GameRecord, maxPly int) {
	if maxPly <= 0 {
		maxPly = 16
	}
	g, err := storage.NewGameFromRecord(rec)
	if err != nil {
		return
	}
	ob.GamesIndexed++

	for i, mr := range rec.Moves {
		if i >= maxPly || g.GameOver {
			break
		}
		if mr.IsResign {
			g.Resign(mr.Player)
			continue
		}
		h := g.StateHash()
		node := ob.nodes[h]
		if node == nil {
			node = &openingNode{moves: make(map[game.Move]*openingEntry)}
			ob.nodes[h] = node
		}
		node.totalGames++

		ent := node.moves[mr.Move]
		if ent == nil {
			note := mr.Notation
			if note == "" {
				note = mr.Move.Algebraic()
			}
			ent = &openingEntry{move: mr.Move, notation: note}
			node.moves[mr.Move] = ent
		}
		ent.count++
		ent.scoreSum += rec.Scores[mr.Player]
		if didPlayerWin(rec, mr.Player) {
			ent.wins++
		}

		if err := g.MakeMove(mr.Move); err != nil {
			break
		}
		if mr.IsCheckmate && !g.GameOver {
			for opp := game.Player(0); opp < game.PlayerCount; opp++ {
				if opp != mr.Player && !g.Eliminated[opp] && g.InCheck(opp) && len(g.LegalMovesFor(opp)) == 0 {
					g.Eliminated[opp] = true
				}
			}
		}
		if mr.ResignAfter && !g.GameOver {
			g.Resign(mr.Player)
		}
	}
}

// Lookup returns sorted opening statistics for the given position g.
func (ob *OpeningBook) Lookup(g *game.Game) []OpeningMoveStat {
	if ob == nil || g == nil {
		return nil
	}
	node := ob.nodes[g.StateHash()]
	if node == nil || node.totalGames == 0 {
		return nil
	}
	out := make([]OpeningMoveStat, 0, len(node.moves))
	for _, ent := range node.moves {
		out = append(out, OpeningMoveStat{
			Move:     ent.move,
			Notation: ent.notation,
			Count:    ent.count,
			Pct:      100.0 * float64(ent.count) / float64(node.totalGames),
			WinRate:  100.0 * float64(ent.wins) / float64(ent.count),
			AvgPts:   float64(ent.scoreSum) / float64(ent.count),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].WinRate > out[j].WinRate
	})
	return out
}

func didPlayerWin(rec storage.GameRecord, p game.Player) bool {
	if !rec.Outcome.GameOver || !rec.Outcome.HasWinner {
		return false
	}
	if rec.Mode == game.ModeTeams {
		team := 0
		if p == game.Blue || p == game.Green {
			team = 1
		}
		return rec.Outcome.WinnerTeam == team
	}
	return rec.Outcome.Winner == p
}

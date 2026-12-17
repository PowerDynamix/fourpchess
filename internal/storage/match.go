package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fourpchess/internal/game"
)

const matchSaveVersion = 1

// MatchSave stores everything needed to resume a local match, including undo history.
type MatchSave struct {
	Version    int                      `json:"version"`
	Session    *game.Session            `json:"session"`
	Seats      [game.PlayerCount]string `json:"seats"`
	View       game.Player              `json:"view"`
	FollowTurn bool                     `json:"follow_turn"`
	Theme      string                   `json:"theme"`
}

// SaveMatch replaces the saved match only after a complete write.
func SaveMatch(path string, match MatchSave) error {
	match.Version = matchSaveVersion
	if err := validateMatch(match); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".match-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := json.NewEncoder(file).Encode(match); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// LoadMatch loads a saved match and validates its board and history.
func LoadMatch(path string) (MatchSave, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return MatchSave{}, err
	}
	var match MatchSave
	if err := json.Unmarshal(data, &match); err != nil {
		return MatchSave{}, err
	}
	if err := validateMatch(match); err != nil {
		return MatchSave{}, err
	}
	return match, nil
}

func validateMatch(match MatchSave) error {
	if match.Version != matchSaveVersion {
		return fmt.Errorf("unsupported match save version %d", match.Version)
	}
	if match.Session == nil || match.Session.Clock == nil || match.View >= game.PlayerCount ||
		!validSavedGame(match.Session.Game) {
		return fmt.Errorf("invalid saved match")
	}
	for _, seat := range match.Seats {
		id, isBot := strings.CutPrefix(seat, "bot:")
		if seat != "human" && (!isBot || id == "") {
			return fmt.Errorf("invalid saved seat %q", seat)
		}
	}
	for i, entry := range match.Session.History {
		if entry.Player >= game.PlayerCount || !validSavedGame(entry.Snapshot) ||
			entry.Snapshot.Mode != match.Session.Game.Mode || entry.ClockBefore == nil {
			return fmt.Errorf("invalid saved history entry %d", i+1)
		}
		if !entry.IsResign && (!validSavedSquare(entry.Move.From) || !validSavedSquare(entry.Move.To)) {
			return fmt.Errorf("invalid saved move %d", i+1)
		}
	}
	return nil
}

func validSavedGame(g *game.Game) bool {
	if g == nil || g.Turn >= game.PlayerCount || g.Mode > game.ModeTeams || g.Winner >= game.PlayerCount {
		return false
	}
	for row, squares := range g.Board {
		for col, piece := range squares {
			if !piece.IsEmpty() && (piece.Owner >= game.PlayerCount || piece.Type > game.King || !game.IsValidSquare(row, col)) {
				return false
			}
		}
	}
	for _, ep := range g.EnPassant {
		if ep != nil && (!validSavedSquare(ep.Target) || !validSavedSquare(ep.PawnSq) || ep.Victim >= game.PlayerCount) {
			return false
		}
	}
	return true
}

func validSavedSquare(sq game.Coord) bool {
	return game.IsValidSquare(int(sq.Row), int(sq.Col))
}

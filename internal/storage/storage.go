package storage

import (
	"encoding/json"
	"io"

	"fourpchess/internal/game"
)

// MoveRecord captures a single ply for replay and bot training datasets.
type MoveRecord struct {
	Ply    int         `json:"ply"`
	Player game.Player `json:"player"`
	Move   game.Move   `json:"move"`
}

// GameRecord stores a completed or in-progress game in a training-friendly format.
type GameRecord struct {
	Version int          `json:"version"`
	Mode    game.Mode    `json:"mode"`
	Moves   []MoveRecord `json:"moves"`
	Scores  [4]int       `json:"scores"`
}

// WriteGameRecord encodes a GameRecord as JSON to w.
func WriteGameRecord(w io.Writer, rec GameRecord) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rec)
}

// ReadGameRecord decodes a GameRecord from r.
func ReadGameRecord(r io.Reader) (GameRecord, error) {
	var rec GameRecord
	err := json.NewDecoder(r).Decode(&rec)
	return rec, err
}

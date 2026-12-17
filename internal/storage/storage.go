package storage

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"fourpchess/internal/game"
)

// Outcome summarizes the final result of a recorded game.
type Outcome struct {
	GameOver   bool        `json:"game_over"`
	IsDraw     bool        `json:"is_draw"`
	HasWinner  bool        `json:"has_winner"`
	Winner     game.Player `json:"winner"`
	WinnerTeam int         `json:"winner_team"`
	Reason     string      `json:"reason,omitempty"`
}

// MoveRecord captures a single ply or resignation for replay and bot training datasets.
type MoveRecord struct {
	Ply         int         `json:"ply"`
	Player      game.Player `json:"player"`
	Move        game.Move   `json:"move"`
	IsResign    bool        `json:"is_resign,omitempty"`
	IsCheckmate bool        `json:"is_checkmate,omitempty"`
	ResignAfter bool        `json:"resign_after,omitempty"`
	Notation    string      `json:"notation,omitempty"`
	Scores      [4]int      `json:"scores,omitempty"`
	RemainingMs [4]int64    `json:"remaining_ms,omitempty"`
	BoardSnap   string      `json:"board_snap,omitempty"`
}

// GameRecord stores a completed or in-progress game in a training-friendly format.
type GameRecord struct {
	Version                  int          `json:"version"`
	Mode                     game.Mode    `json:"mode"`
	TimeControl              string       `json:"time_control,omitempty"`
	Seats                    [4]string    `json:"seats,omitempty"`
	StartFEN                 string       `json:"start_fen,omitempty"`
	Moves                    []MoveRecord `json:"moves"`
	Scores                   [4]int       `json:"scores"`
	Outcome                  Outcome      `json:"outcome"`
	AllowResignedSelfCapture bool         `json:"allow_resigned_self_capture,omitempty"`
}

// EncodeBoard serializes the 14x14 board into a compact slash-separated string.
func EncodeBoard(g *game.Game) string {
	var rows [game.BoardSize]string
	for r := 0; r < game.BoardSize; r++ {
		var sb strings.Builder
		for c := 0; c < game.BoardSize; c++ {
			if !game.IsValidSquare(r, c) {
				sb.WriteByte('#')
				continue
			}
			pc := g.Board[r][c]
			if pc.IsEmpty() {
				sb.WriteByte('.')
				continue
			}
			ownerCh := "rbyg"[pc.Owner]
			var typeCh byte
			switch pc.Type {
			case game.Pawn:
				typeCh = 'P'
			case game.Knight:
				typeCh = 'N'
			case game.Bishop:
				typeCh = 'B'
			case game.Rook:
				typeCh = 'R'
			case game.Queen:
				typeCh = 'Q'
			case game.King:
				typeCh = 'K'
			}
			sb.WriteByte(ownerCh)
			sb.WriteByte(typeCh)
		}
		rows[r] = sb.String()
	}
	return strings.Join(rows[:], "/")
}

// RecordFromSession builds a GameRecord from a game.Session.
func RecordFromSession(s *game.Session, seats [4]string) GameRecord {
	tcStr := "untimed"
	if s.Clock != nil {
		tcStr = s.Clock.Control.String()
	}

	moves := make([]MoveRecord, len(s.History))
	// Replay forward from initial state to capture post-move scores and board snapshots.
	sim := game.NewGame(s.Game.Mode)
	for i, h := range s.History {
		if h.IsResign {
			sim.Resign(h.Player)
		} else {
			_ = sim.MakeMove(h.Move)
		}
		moves[i] = MoveRecord{
			Ply:         h.Ply,
			Player:      h.Player,
			Move:        h.Move,
			IsResign:    h.IsResign,
			Notation:    h.Notation,
			Scores:      sim.Scores,
			RemainingMs: h.ClockRem,
			BoardSnap:   EncodeBoard(sim),
		}
	}

	reason := ""
	if s.Game.GameOver {
		if s.Game.IsDraw {
			reason = "draw"
		} else {
			reason = "win"
		}
	}

	return GameRecord{
		Version:     1,
		Mode:        s.Game.Mode,
		TimeControl: tcStr,
		Seats:       seats,
		Moves:       moves,
		Scores:      s.Game.Scores,
		Outcome: Outcome{
			GameOver:   s.Game.GameOver,
			IsDraw:     s.Game.IsDraw,
			HasWinner:  s.Game.HasWinner,
			Winner:     s.Game.Winner,
			WinnerTeam: s.Game.WinnerTeam,
			Reason:     reason,
		},
	}
}

// Export4PC formats a GameRecord as a human-readable 4-player chess PGN4 string.
func Export4PC(rec GameRecord) string {
	return ExportPGN4(rec)
}

// ExportPGN4 formats a GameRecord as a .pgn4 text document.
func ExportPGN4(rec GameRecord) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "[Variant \"4-Player Chess\"]\n")
	fmt.Fprintf(&sb, "[Mode %q]\n", rec.Mode)
	if rec.TimeControl != "" {
		fmt.Fprintf(&sb, "[TimeControl %q]\n", rec.TimeControl)
	}
	seatNames := [4]string{"Red", "Blue", "Yellow", "Green"}
	for i, name := range seatNames {
		seat := rec.Seats[i]
		if seat == "" {
			seat = "human"
		}
		fmt.Fprintf(&sb, "[%s %q]\n", name, seat)
	}
	fmt.Fprintf(&sb, "[Scores \"R:%d B:%d Y:%d G:%d\"]\n",
		rec.Scores[0], rec.Scores[1], rec.Scores[2], rec.Scores[3])

	result := "*"
	if rec.Outcome.GameOver {
		if rec.Outcome.IsDraw {
			result = "1/2-1/2-1/2-1/2"
		} else if rec.Outcome.HasWinner {
			if rec.Mode == game.ModeTeams {
				if rec.Outcome.WinnerTeam == 0 {
					result = "1-0-1-0"
				} else {
					result = "0-1-0-1"
				}
			} else {
				var r [4]string
				for i := 0; i < 4; i++ {
					if game.Player(i) == rec.Outcome.Winner {
						r[i] = "1"
					} else {
						r[i] = "0"
					}
				}
				result = strings.Join(r[:], "-")
			}
		}
	}
	fmt.Fprintf(&sb, "[Result %q]\n\n", result)

	for i, m := range rec.Moves {
		if i%4 == 0 {
			fmt.Fprintf(&sb, "%d. ", (i/4)+1)
		}
		note := m.Notation
		if note == "" {
			note = m.Move.Algebraic()
		}
		fmt.Fprintf(&sb, "%s:%s", m.Player.String()[:1], note)
		if i%4 == 3 || i == len(rec.Moves)-1 {
			sb.WriteByte('\n')
		} else {
			sb.WriteByte(' ')
		}
	}
	if rec.Outcome.GameOver {
		fmt.Fprintf(&sb, "%s\n", result)
	}
	return sb.String()
}

// SavePGN4File writes a GameRecord in .pgn4 format to path.
func SavePGN4File(path string, rec GameRecord) error {
	return os.WriteFile(path, []byte(ExportPGN4(rec)), 0o644)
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

// SaveGameRecordFile writes a GameRecord as JSON to path.
func SaveGameRecordFile(path string, rec GameRecord) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return WriteGameRecord(f, rec)
}

// LoadGameRecordFile reads a GameRecord from path.
func LoadGameRecordFile(path string) (GameRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		return GameRecord{}, err
	}
	defer f.Close()
	return ReadGameRecord(f)
}

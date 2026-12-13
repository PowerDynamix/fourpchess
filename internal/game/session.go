package game

import (
	"fmt"
	"time"
)

// Algebraic returns 4PC algebraic square notation (files a..n, ranks 14..1).
func (c Coord) Algebraic() string {
	file := byte('a' + c.Col)
	rank := BoardSize - int(c.Row)
	return fmt.Sprintf("%c%d", file, rank)
}

// Notation returns the single-letter piece symbol (empty string for pawns).
func (pt PieceType) Notation() string {
	switch pt {
	case Knight:
		return "N"
	case Bishop:
		return "B"
	case Rook:
		return "R"
	case Queen:
		return "Q"
	case King:
		return "K"
	default:
		return ""
	}
}

// Algebraic formats a move as 4PC coordinate notation (e.g. "h2-h4", "g7-g8=Q").
func (m Move) Algebraic() string {
	s := m.From.Algebraic() + "-" + m.To.Algebraic()
	if m.Promotion != Empty {
		s += "=" + m.Promotion.Notation()
	}
	return s
}

// HistoryEntry records a single ply or resignation along with the pre-move snapshot for undo.
type HistoryEntry struct {
	Ply      int
	Player   Player
	Move     Move
	IsResign bool
	Notation string
	Snapshot *Game
	ClockRem [PlayerCount]int64 // remaining ms before the move
}

// Session manages an active game, its clock, and move history with undo support.
type Session struct {
	Game    *Game
	Clock   *Clock
	History []HistoryEntry
}

// NewSession creates a new playable session for the given mode and time control.
func NewSession(mode Mode, tc TimeControl) *Session {
	return &Session{
		Game:  NewGame(mode),
		Clock: NewClock(tc),
	}
}

// PlayMove executes mv, updates the clock increment, and records a snapshot for undo.
func (s *Session) PlayMove(mv Move) error {
	mover := s.Game.Turn
	snap := s.Game.Clone()
	var remMs [PlayerCount]int64
	if s.Clock != nil {
		for p := Player(0); p < PlayerCount; p++ {
			remMs[p] = s.Clock.Remaining[p].Milliseconds()
		}
	}

	if err := s.Game.MakeMove(mv); err != nil {
		return err
	}
	if s.Clock != nil {
		s.Clock.OnMoveCompleted(mover)
		if s.Game.GameOver {
			s.Clock.Running = false
		}
	}

	s.History = append(s.History, HistoryEntry{
		Ply:      s.Game.Ply,
		Player:   mover,
		Move:     mv,
		Notation: mv.Algebraic(),
		Snapshot: snap,
		ClockRem: remMs,
	})
	return nil
}

// Resign marks player p as resigned and records it in history for undo and replay export.
func (s *Session) Resign(p Player) {
	if s.Game.GameOver || s.Game.Eliminated[p] || s.Game.Resigned[p] {
		return
	}
	snap := s.Game.Clone()
	var remMs [PlayerCount]int64
	if s.Clock != nil {
		for q := Player(0); q < PlayerCount; q++ {
			remMs[q] = s.Clock.Remaining[q].Milliseconds()
		}
	}
	s.Game.Resign(p)
	if s.Clock != nil && s.Game.GameOver {
		s.Clock.Running = false
	}
	s.History = append(s.History, HistoryEntry{
		Ply:      s.Game.Ply,
		Player:   p,
		IsResign: true,
		Notation: "resign",
		Snapshot: snap,
		ClockRem: remMs,
	})
}

// Undo reverts the last played move and restores the previous game and clock state.
func (s *Session) Undo() bool {
	if len(s.History) == 0 {
		return false
	}
	last := s.History[len(s.History)-1]
	s.History = s.History[:len(s.History)-1]
	s.Game = last.Snapshot.Clone()
	if s.Clock != nil && !s.Clock.Control.Untimed {
		for p := Player(0); p < PlayerCount; p++ {
			s.Clock.Remaining[p] = time.Duration(last.ClockRem[p]) * time.Millisecond
		}
		s.Clock.Running = !s.Game.GameOver
	}
	return true
}

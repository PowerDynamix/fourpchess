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
	Ply         int
	Player      Player
	Move        Move
	IsResign    bool
	Notation    string
	Snapshot    *Game
	ClockRem    [PlayerCount]int64 // remaining ms before the move
	ClockBefore *Clock             // exact clock state before the move or resignation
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
	entry := s.historyEntry(mover)

	if err := s.Game.MakeMove(mv); err != nil {
		return err
	}
	if s.Clock != nil {
		s.Clock.OnMoveCompleted(mover)
		if s.Game.GameOver {
			s.Clock.Running = false
		}
	}

	entry.Ply = s.Game.Ply
	entry.Move = mv
	entry.Notation = mv.Algebraic()
	s.History = append(s.History, entry)
	return nil
}

// Resign marks player p as resigned and records it in history for undo and replay export.
func (s *Session) Resign(p Player) {
	if s.Game.GameOver || s.Game.Eliminated[p] || s.Game.Resigned[p] {
		return
	}
	entry := s.historyEntry(p)
	s.Game.Resign(p)
	if s.Clock != nil && s.Game.GameOver {
		s.Clock.Running = false
	}
	entry.Ply = s.Game.Ply
	entry.IsResign = true
	entry.Notation = "resign"
	s.History = append(s.History, entry)
}

func (s *Session) historyEntry(p Player) HistoryEntry {
	entry := HistoryEntry{Player: p, Snapshot: s.Game.Clone()}
	if s.Clock != nil {
		clock := *s.Clock
		entry.ClockBefore = &clock
		for seat, remaining := range clock.Remaining {
			entry.ClockRem[seat] = remaining.Milliseconds()
		}
	}
	return entry
}

// Undo reverts the last played move and restores the previous game and clock state.
func (s *Session) Undo() bool {
	if len(s.History) == 0 {
		return false
	}
	s.undoFrom(len(s.History) - 1)
	return true
}

// UndoTurn restores the position before the player's most recent turn.
func (s *Session) UndoTurn(p Player) bool {
	for i := len(s.History) - 1; i >= 0; i-- {
		entry := s.History[i]
		if entry.Player == p && entry.Snapshot.Turn == p && !entry.Snapshot.Resigned[p] {
			s.undoFrom(i)
			return true
		}
	}
	return false
}

func (s *Session) undoFrom(index int) {
	last := s.History[index]
	clear(s.History[index:])
	s.History = s.History[:index]
	s.Game = last.Snapshot.Clone()
	if last.ClockBefore != nil {
		if s.Clock == nil {
			s.Clock = new(Clock)
		}
		*s.Clock = *last.ClockBefore
	} else if s.Clock != nil && !s.Clock.Control.Untimed {
		for p := Player(0); p < PlayerCount; p++ {
			s.Clock.Remaining[p] = time.Duration(last.ClockRem[p]) * time.Millisecond
		}
		s.Clock.Running = !s.Game.GameOver
	}
}

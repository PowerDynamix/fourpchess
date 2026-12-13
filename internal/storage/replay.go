package storage

import (
	"fmt"

	"fourpchess/internal/game"
)

// Replay steps forward and backward through a recorded game.
type Replay struct {
	Record GameRecord
	states []*game.Game
	cursor int
}

// NewReplay validates rec and builds the full sequence of board states for seeking.
func NewReplay(rec GameRecord) (*Replay, error) {
	states := make([]*game.Game, 0, len(rec.Moves)+1)
	cur := game.NewGame(rec.Mode)
	states = append(states, cur.Clone())

	for i, mr := range rec.Moves {
		if mr.IsResign {
			cur.Resign(mr.Player)
		} else if err := cur.MakeMove(mr.Move); err != nil {
			return nil, fmt.Errorf("replay: ply %d (%s): %w", i+1, mr.Move.Algebraic(), err)
		}
		states = append(states, cur.Clone())
	}

	return &Replay{
		Record: rec,
		states: states,
		cursor: 0,
	}, nil
}

// Current returns a copy of the Game at the current replay cursor.
func (r *Replay) Current() *game.Game {
	return r.states[r.cursor].Clone()
}

// Ply returns the current ply index (0 = starting position).
func (r *Replay) Ply() int {
	return r.cursor
}

// TotalPlies returns the total number of moves in the replay.
func (r *Replay) TotalPlies() int {
	return len(r.states) - 1
}

// StepForward advances one ply if possible.
func (r *Replay) StepForward() bool {
	if r.cursor+1 >= len(r.states) {
		return false
	}
	r.cursor++
	return true
}

// StepBackward rewinds one ply if possible.
func (r *Replay) StepBackward() bool {
	if r.cursor <= 0 {
		return false
	}
	r.cursor--
	return true
}

// Seek jumps directly to the given ply index.
func (r *Replay) Seek(ply int) bool {
	if ply < 0 || ply >= len(r.states) {
		return false
	}
	r.cursor = ply
	return true
}

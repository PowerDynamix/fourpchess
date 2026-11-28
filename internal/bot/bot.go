package bot

import (
	"errors"

	"fourpchess/internal/game"
)

// ErrNoLegalMoves is returned when a bot cannot find any legal move.
var ErrNoLegalMoves = errors.New("bot: no legal moves available")

// Bot selects a move given the current game state.
// Implementations must be pure and headless-safe (no rendering dependencies).
type Bot interface {
	Name() string
	ChooseMove(g *game.Game) (game.Move, error)
}

// SeatKind distinguishes human-controlled and bot-controlled seats.
type SeatKind uint8

const (
	SeatHuman SeatKind = iota
	SeatBot
)

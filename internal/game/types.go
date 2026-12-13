package game

import "fmt"

// Player identifies one of the four seats around the board in clockwise turn order.
type Player uint8

const (
	Red Player = iota
	Blue
	Yellow
	Green
	PlayerCount = 4
)

// String returns the human-readable name of the player seat.
func (p Player) String() string {
	switch p {
	case Red:
		return "Red"
	case Blue:
		return "Blue"
	case Yellow:
		return "Yellow"
	case Green:
		return "Green"
	default:
		return fmt.Sprintf("Player(%d)", p)
	}
}

// Next returns the next player in clockwise turn order.
func (p Player) Next() Player {
	return (p + 1) % PlayerCount
}

// TeamMate returns the allied seat in 2v2 Teams mode (Red+Yellow, Blue+Green).
func (p Player) TeamMate() Player {
	return (p + 2) % PlayerCount
}

// Mode selects the 4-player chess ruleset.
type Mode uint8

const (
	ModeFFA Mode = iota
	ModeTeams
)

// String returns the human-readable name of the game mode.
func (m Mode) String() string {
	switch m {
	case ModeFFA:
		return "Free-For-All"
	case ModeTeams:
		return "Teams (2v2)"
	default:
		return fmt.Sprintf("Mode(%d)", m)
	}
}

// PieceType identifies the chess piece kind.
type PieceType uint8

const (
	Empty PieceType = iota
	Pawn
	Knight
	Bishop
	Rook
	Queen
	King
)

// Piece represents a piece on the board owned by a player.
type Piece struct {
	Type     PieceType
	Owner    Player
	Promoted bool
}

// IsEmpty reports whether the square has no piece.
func (pc Piece) IsEmpty() bool {
	return pc.Type == Empty
}

// PointValue returns the FFA capture point value of the piece.
func (pc Piece) PointValue() int {
	if pc.Promoted {
		return 1
	}
	switch pc.Type {
	case Pawn:
		return 1
	case Knight:
		return 3
	case Bishop, Rook:
		return 5
	case Queen:
		return 9
	default:
		return 0
	}
}

// Coord represents a 0-indexed (Row, Col) square on the 14x14 grid.
type Coord struct {
	Row int8 `json:"row"`
	Col int8 `json:"col"`
}

// Move represents a single move from one square to another, with optional promotion.
type Move struct {
	From      Coord     `json:"from"`
	To        Coord     `json:"to"`
	Promotion PieceType `json:"promotion,omitempty"`
}

// EnPassantTarget records a square vulnerable to en passant capture.
type EnPassantTarget struct {
	Target SquareCoord
	PawnSq SquareCoord
	Victim Player
}

// SquareCoord is an alias-free alias for Coord used in internal state.
type SquareCoord = Coord

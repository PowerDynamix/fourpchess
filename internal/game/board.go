package game

import (
	"fmt"
	"strings"
)

const (
	// BoardSize is the full grid dimension (14x14) before masking the 3x3 corners.
	BoardSize = 14
	// CornerSize is the dimension of each removed 3x3 corner.
	CornerSize = 3
	// PlayableSquares is the number of valid squares on the 4-player cross board.
	PlayableSquares = 160

	// CheckmateBonus is awarded in FFA when a player checkmates an opponent.
	CheckmateBonus = 20
	// StalemateBonus is awarded in FFA when a player stalemates an opponent.
	StalemateBonus = 20
)

// IsValidSquare reports whether (row, col) lies within the 14x14 cross board
// (i.e., inside bounds and not in any of the four 3x3 corner cutouts).
func IsValidSquare(row, col int) bool {
	if row < 0 || row >= BoardSize || col < 0 || col >= BoardSize {
		return false
	}
	inTop := row < CornerSize
	inBottom := row >= BoardSize-CornerSize
	inLeft := col < CornerSize
	inRight := col >= BoardSize-CornerSize
	if (inTop || inBottom) && (inLeft || inRight) {
		return false
	}
	return true
}

// ScoreBreakdown tracks how a player earned their points.
type ScoreBreakdown struct {
	Captures  int `json:"captures,omitempty"`
	Checkmate int `json:"checkmate,omitempty"`
	Stalemate int `json:"stalemate,omitempty"`
}

// Game holds the pure simulation state decoupled from rendering.
type Game struct {
	Mode           Mode
	Turn           Player
	Ply            int
	Board          [BoardSize][BoardSize]Piece
	Scores         [PlayerCount]int
	ScoreBreakdown [PlayerCount]ScoreBreakdown
	Eliminated     [PlayerCount]bool
	Resigned       [PlayerCount]bool

	// Castling tracks [player][0=kingside, 1=queenside] availability.
	Castling [PlayerCount][2]bool
	// EnPassant tracks each player's active double-stepped pawn target until their next turn.
	EnPassant [PlayerCount]*EnPassantTarget

	// LastMover tracks the most recent player who moved (used for checkmate/stalemate attribution).
	LastMover [PlayerCount]Player

	// HalfMoveClock counts plies since the last pawn move or capture (200 plies = 50 4PC rounds).
	HalfMoveClock int
	// PositionCounts tracks state hash occurrences for threefold repetition draw detection.
	PositionCounts map[uint64]int
	// DisableAutoDraw disables repetition/50-move/insufficient-material auto-draws when replaying legacy logs.
	DisableAutoDraw bool
	// AllowResignedSelfCapture allows a resigned zombie king to capture its own dead gray pieces (Chess.com DeadKingWalking).
	AllowResignedSelfCapture bool

	GameOver   bool
	IsDraw     bool
	HasWinner  bool
	Winner     Player
	WinnerTeam int // 0 = Red+Yellow, 1 = Blue+Green (when Mode == ModeTeams)
}

// NewGame initializes a new Game in the given mode with the standard 4-player starting position.
func NewGame(mode Mode) *Game {
	g := &Game{
		Mode:           mode,
		Turn:           Red,
		WinnerTeam:     -1,
		PositionCounts: make(map[uint64]int),
	}
	for p := Player(0); p < PlayerCount; p++ {
		g.Castling[p] = [2]bool{true, true}
	}
	g.setupPieces()
	g.PositionCounts[g.StateHash()] = 1
	return g
}

// Clone returns a deep copy of the Game state for search/simulation.
func (g *Game) Clone() *Game {
	cp := *g
	for p := Player(0); p < PlayerCount; p++ {
		if g.EnPassant[p] != nil {
			ep := *g.EnPassant[p]
			cp.EnPassant[p] = &ep
		}
	}
	if g.PositionCounts != nil {
		cp.PositionCounts = make(map[uint64]int, len(g.PositionCounts))
		for k, v := range g.PositionCounts {
			cp.PositionCounts[k] = v
		}
	}
	return &cp
}

// cloneForLegality returns a fast shallow copy without PositionCounts for check validation.
func (g *Game) cloneForLegality() *Game {
	cp := *g
	cp.PositionCounts = nil
	for p := Player(0); p < PlayerCount; p++ {
		if g.EnPassant[p] != nil {
			ep := *g.EnPassant[p]
			cp.EnPassant[p] = &ep
		}
	}
	return &cp
}

// StateHash returns a fast FNV-1a 64-bit hash of board, turn, castling, EP, and elimination state.
func (g *Game) StateHash() uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	mix := func(b byte) {
		h ^= uint64(b)
		h *= prime64
	}
	mix(byte(g.Mode))
	mix(byte(g.Turn))
	for p := Player(0); p < PlayerCount; p++ {
		var flags byte
		if g.Eliminated[p] {
			flags |= 1
		}
		if g.Resigned[p] {
			flags |= 2
		}
		if g.Castling[p][0] {
			flags |= 4
		}
		if g.Castling[p][1] {
			flags |= 8
		}
		mix(flags)
		if g.EnPassant[p] != nil {
			mix(byte(g.EnPassant[p].Target.Row))
			mix(byte(g.EnPassant[p].Target.Col))
		} else {
			mix(255)
		}
	}
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			pc := g.Board[r][c]
			mix(byte(pc.Type))
			mix(byte(pc.Owner))
		}
	}
	return h
}

// AreAllies reports whether two players are on the same team.
func (g *Game) AreAllies(a, b Player) bool {
	if a == b {
		return true
	}
	if g.Mode == ModeTeams {
		return a.TeamMate() == b
	}
	return false
}

// FormatScoreBreakdown returns a compact summary of how player p earned points (e.g. "Cap:9 Mate:20").
func (g *Game) FormatScoreBreakdown(p Player) string {
	b := g.ScoreBreakdown[p]
	var parts []string
	if b.Captures > 0 {
		parts = append(parts, fmt.Sprintf("Cap:%d", b.Captures))
	}
	if b.Checkmate > 0 {
		parts = append(parts, fmt.Sprintf("Mate:%d", b.Checkmate))
	}
	if b.Stalemate > 0 {
		parts = append(parts, fmt.Sprintf("Stl:%d", b.Stalemate))
	}
	return strings.Join(parts, " ")
}

// IsGray reports whether a player's pieces should be rendered grayed out (eliminated or resigned).
func (g *Game) IsGray(p Player) bool {
	return g.Eliminated[p] || g.Resigned[p]
}

// setupPieces places all 64 pieces in standard 90-degree rotationally symmetric 4-player positions.
func (g *Game) setupPieces() {
	backRank := [8]PieceType{Rook, Knight, Bishop, Queen, King, Bishop, Knight, Rook}

	for i := 0; i < 8; i++ {
		c := 3 + i
		// Red (bottom, row 13 back rank, row 12 pawns)
		g.Board[13][c] = Piece{Type: backRank[i], Owner: Red}
		g.Board[12][c] = Piece{Type: Pawn, Owner: Red}

		// Blue (left, 90 deg clockwise: (r, c) -> (c, 13-r))
		g.Board[c][0] = Piece{Type: backRank[i], Owner: Blue}
		g.Board[c][1] = Piece{Type: Pawn, Owner: Blue}

		// Yellow (top, 180 deg: (r, c) -> (13-r, 13-c))
		g.Board[0][13-c] = Piece{Type: backRank[i], Owner: Yellow}
		g.Board[1][13-c] = Piece{Type: Pawn, Owner: Yellow}

		// Green (right, 270 deg clockwise: (r, c) -> (13-c, r))
		g.Board[13-c][13] = Piece{Type: backRank[i], Owner: Green}
		g.Board[13-c][12] = Piece{Type: Pawn, Owner: Green}
	}
}

// pawnDir returns the forward unit vector (dRow, dCol) for a player's pawns.
func pawnDir(p Player) (int, int) {
	switch p {
	case Red:
		return -1, 0
	case Blue:
		return 0, 1
	case Yellow:
		return 1, 0
	case Green:
		return 0, -1
	default:
		return 0, 0
	}
}

// isPawnStartRank reports whether (row, col) is on the player's starting pawn rank.
func isPawnStartRank(p Player, row, col int) bool {
	switch p {
	case Red:
		return row == 12
	case Blue:
		return col == 1
	case Yellow:
		return row == 1
	case Green:
		return col == 12
	default:
		return false
	}
}

// isPromotionSquare reports whether (row, col) is on the player's 8th-rank promotion line.
func isPromotionSquare(p Player, row, col int) bool {
	switch p {
	case Red:
		return row <= 6
	case Blue:
		return col >= 7
	case Yellow:
		return row >= 7
	case Green:
		return col <= 6
	default:
		return false
	}
}

// castlingSpec describes the king and rook coordinates for a player's castling side.
type castlingSpec struct {
	kingFrom Coord
	kingTo   Coord
	kingPass Coord
	rookFrom Coord
	rookTo   Coord
	emptySqs []Coord
}

func getCastlingSpec(p Player, queenside bool) castlingSpec {
	switch p {
	case Red:
		if !queenside {
			return castlingSpec{
				kingFrom: Coord{13, 7}, kingTo: Coord{13, 9}, kingPass: Coord{13, 8},
				rookFrom: Coord{13, 10}, rookTo: Coord{13, 8},
				emptySqs: []Coord{{13, 8}, {13, 9}},
			}
		}
		return castlingSpec{
			kingFrom: Coord{13, 7}, kingTo: Coord{13, 5}, kingPass: Coord{13, 6},
			rookFrom: Coord{13, 3}, rookTo: Coord{13, 6},
			emptySqs: []Coord{{13, 4}, {13, 5}, {13, 6}},
		}
	case Blue:
		if !queenside {
			return castlingSpec{
				kingFrom: Coord{7, 0}, kingTo: Coord{9, 0}, kingPass: Coord{8, 0},
				rookFrom: Coord{10, 0}, rookTo: Coord{8, 0},
				emptySqs: []Coord{{8, 0}, {9, 0}},
			}
		}
		return castlingSpec{
			kingFrom: Coord{7, 0}, kingTo: Coord{5, 0}, kingPass: Coord{6, 0},
			rookFrom: Coord{3, 0}, rookTo: Coord{6, 0},
			emptySqs: []Coord{{4, 0}, {5, 0}, {6, 0}},
		}
	case Yellow:
		if !queenside {
			return castlingSpec{
				kingFrom: Coord{0, 6}, kingTo: Coord{0, 4}, kingPass: Coord{0, 5},
				rookFrom: Coord{0, 3}, rookTo: Coord{0, 5},
				emptySqs: []Coord{{0, 4}, {0, 5}},
			}
		}
		return castlingSpec{
			kingFrom: Coord{0, 6}, kingTo: Coord{0, 8}, kingPass: Coord{0, 7},
			rookFrom: Coord{0, 10}, rookTo: Coord{0, 7},
			emptySqs: []Coord{{0, 7}, {0, 8}, {0, 9}},
		}
	case Green:
		if !queenside {
			return castlingSpec{
				kingFrom: Coord{6, 13}, kingTo: Coord{4, 13}, kingPass: Coord{5, 13},
				rookFrom: Coord{3, 13}, rookTo: Coord{5, 13},
				emptySqs: []Coord{{4, 13}, {5, 13}},
			}
		}
		return castlingSpec{
			kingFrom: Coord{6, 13}, kingTo: Coord{8, 13}, kingPass: Coord{7, 13},
			rookFrom: Coord{10, 13}, rookTo: Coord{7, 13},
			emptySqs: []Coord{{7, 13}, {8, 13}, {9, 13}},
		}
	default:
		return castlingSpec{}
	}
}

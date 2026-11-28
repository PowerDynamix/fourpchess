package game

const (
	// BoardSize is the full grid dimension (14x14) before masking the 3x3 corners.
	BoardSize = 14
	// CornerSize is the dimension of each removed 3x3 corner.
	CornerSize = 3
	// PlayableSquares is the number of valid squares on the 4-player cross board.
	PlayableSquares = 160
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

// Game holds the pure simulation state decoupled from rendering.
type Game struct {
	Mode       Mode
	Turn       Player
	Ply        int
	Board      [BoardSize][BoardSize]Piece
	Scores     [PlayerCount]int
	Eliminated [PlayerCount]bool
}

// NewGame initializes a new Game in the given mode.
func NewGame(mode Mode) *Game {
	return &Game{
		Mode: mode,
		Turn: Red,
	}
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

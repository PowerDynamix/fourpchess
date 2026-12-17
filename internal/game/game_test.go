package game

import (
	"testing"
	"time"
)

func TestIsValidSquareCountAndCorners(t *testing.T) {
	validCount := 0
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			if IsValidSquare(r, c) {
				validCount++
			}
		}
	}
	if validCount != PlayableSquares {
		t.Fatalf("expected %d playable squares, got %d", PlayableSquares, validCount)
	}

	invalid := []struct{ r, c int }{
		{-1, 5}, {14, 5}, {5, -1}, {5, 14},
		{0, 0}, {2, 2}, {0, 11}, {2, 13},
		{11, 0}, {13, 2}, {11, 11}, {13, 13},
	}
	for _, sq := range invalid {
		if IsValidSquare(sq.r, sq.c) {
			t.Errorf("expected (%d,%d) to be invalid", sq.r, sq.c)
		}
	}

	valid := []struct{ r, c int }{
		{0, 3}, {0, 10}, {3, 0}, {3, 13},
		{10, 0}, {10, 13}, {13, 3}, {13, 10},
	}
	for _, sq := range valid {
		if !IsValidSquare(sq.r, sq.c) {
			t.Errorf("expected (%d,%d) to be valid", sq.r, sq.c)
		}
	}
}

func TestPlayerTurnOrderAndAlliances(t *testing.T) {
	if Red.Next() != Blue || Blue.Next() != Yellow || Yellow.Next() != Green || Green.Next() != Red {
		t.Fatal("unexpected clockwise turn order")
	}

	ffa := NewGame(ModeFFA)
	if ffa.AreAllies(Red, Yellow) {
		t.Error("Red and Yellow should not be allies in FFA")
	}
	if !ffa.AreAllies(Red, Red) {
		t.Error("player should always be allied with self")
	}

	teams := NewGame(ModeTeams)
	if !teams.AreAllies(Red, Yellow) || !teams.AreAllies(Blue, Green) {
		t.Error("opposite players should be allies in Teams mode")
	}
	if teams.AreAllies(Red, Blue) || teams.AreAllies(Yellow, Green) {
		t.Error("adjacent players should not be allies in Teams mode")
	}
}

func TestInitialSetupAndOpeningMoves(t *testing.T) {
	g := NewGame(ModeFFA)
	counts := [PlayerCount]int{}
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			pc := g.Board[r][c]
			if !pc.IsEmpty() {
				if !IsValidSquare(r, c) {
					t.Fatalf("piece placed on invalid square (%d,%d)", r, c)
				}
				counts[pc.Owner]++
			}
		}
	}
	for p := Player(0); p < PlayerCount; p++ {
		if counts[p] != 16 {
			t.Fatalf("player %s has %d pieces, expected 16", p, counts[p])
		}
	}

	// Opening legal moves for Red: 8 pawns * 2 + 2 knights * 2 = 20 moves.
	if got := len(g.LegalMoves()); got != 20 {
		t.Fatalf("expected 20 opening legal moves for Red, got %d", got)
	}
}

func TestPawnPromotionAllDirections(t *testing.T) {
	cases := []struct {
		player Player
		from   Coord
		to     Coord
	}{
		{Red, Coord{7, 6}, Coord{6, 6}},
		{Blue, Coord{6, 6}, Coord{6, 7}},
		{Yellow, Coord{6, 7}, Coord{7, 7}},
		{Green, Coord{7, 7}, Coord{7, 6}},
	}

	for _, tc := range cases {
		g := &Game{Mode: ModeFFA, Turn: tc.player}
		g.Board[tc.from.Row][tc.from.Col] = Piece{Type: Pawn, Owner: tc.player}
		// Place kings safely away so check detection doesn't interfere.
		g.Board[13][7] = Piece{Type: King, Owner: Red}
		g.Board[7][0] = Piece{Type: King, Owner: Blue}
		g.Board[0][6] = Piece{Type: King, Owner: Yellow}
		g.Board[6][13] = Piece{Type: King, Owner: Green}

		mv := Move{From: tc.from, To: tc.to, Promotion: Queen}
		if err := g.MakeMove(mv); err != nil {
			t.Fatalf("%s promotion failed: %v", tc.player, err)
		}
		promoted := g.Board[tc.to.Row][tc.to.Col]
		if promoted.Type != Queen || !promoted.Promoted || promoted.Owner != tc.player {
			t.Fatalf("%s expected promoted queen, got %+v", tc.player, promoted)
		}
	}
}

func TestMultiPlayerEnPassant(t *testing.T) {
	g := NewGame(ModeFFA)
	// Clear center-left area and place a Blue pawn ready to capture Red's double-stepped pawn.
	// Red double-steps pawn from (12, 3) to (10, 3); skipped square is (11, 3).
	// Blue pawn at (10, 2) (Wait: Blue moves +col, so from (10, 2) captures at (11, 3)!)
	g.Board[10][2] = Piece{Type: Pawn, Owner: Blue}

	redDouble := Move{From: Coord{12, 3}, To: Coord{10, 3}}
	if err := g.MakeMove(redDouble); err != nil {
		t.Fatalf("Red double step failed: %v", err)
	}
	if g.Turn != Blue {
		t.Fatalf("expected Blue turn, got %s", g.Turn)
	}

	epMove := Move{From: Coord{10, 2}, To: Coord{11, 3}}
	if err := g.MakeMove(epMove); err != nil {
		t.Fatalf("Blue en passant capture failed: %v", err)
	}
	if !g.Board[10][3].IsEmpty() {
		t.Fatal("expected Red pawn at (10,3) to be captured by en passant")
	}
	if g.Scores[Blue] != 1 {
		t.Fatalf("expected Blue score 1 after en passant, got %d", g.Scores[Blue])
	}
}

func TestCastlingKingsideAndQueenside(t *testing.T) {
	g := NewGame(ModeFFA)
	// Clear Red's kingside (13,8), (13,9) and queenside (13,4), (13,5), (13,6)
	g.Board[13][8] = Piece{}
	g.Board[13][9] = Piece{}
	g.Board[13][4] = Piece{}
	g.Board[13][5] = Piece{}
	g.Board[13][6] = Piece{}

	// Verify both castling moves are legal for Red.
	legal := g.LegalMovesFor(Red)
	hasShort, hasLong := false, false
	for _, mv := range legal {
		if mv.From == (Coord{13, 7}) && mv.To == (Coord{13, 9}) {
			hasShort = true
		}
		if mv.From == (Coord{13, 7}) && mv.To == (Coord{13, 5}) {
			hasLong = true
		}
	}
	if !hasShort || !hasLong {
		t.Fatalf("expected both castling moves legal, got short=%v long=%v", hasShort, hasLong)
	}

	if err := g.MakeMove(Move{From: Coord{13, 7}, To: Coord{13, 9}}); err != nil {
		t.Fatalf("Red kingside castle failed: %v", err)
	}
	if g.Board[13][9].Type != King || g.Board[13][8].Type != Rook {
		t.Fatalf("unexpected pieces after kingside castle: king=%+v rook=%+v", g.Board[13][9], g.Board[13][8])
	}
}

func TestFFACheckmateEliminationAndDeadPieces(t *testing.T) {
	g := &Game{Mode: ModeFFA, Turn: Red}
	g.Board[13][7] = Piece{Type: King, Owner: Red}
	g.Board[7][0] = Piece{Type: King, Owner: Blue}
	g.Board[0][6] = Piece{Type: King, Owner: Yellow}
	g.Board[6][13] = Piece{Type: King, Owner: Green}

	// Set up Red to deliver back-rank checkmate to Blue at (7,0).
	// Blue king is at (7,0). Put Red rooks at (6,1) and (8,1), and Red queen at (3,2) -> moves to (7,2)?
	// Simpler: Blue king at (3,0), Red queen moves (5,1) -> (4,1) protected by Red rook at (4,5).
	g.Board[7][0] = Piece{}
	g.Board[3][0] = Piece{Type: King, Owner: Blue}
	g.Board[10][0] = Piece{Type: Pawn, Owner: Blue} // Blue pawn so Blue has a piece, wait: if Blue has a pawn, it could move!
	// Keep Blue with only King at (3,0), trapped in corner:
	// Red Rook at (4,5) and Red Queen at (5,1) -> Queen moves to (4,1) delivering mate!
	// Wait: (3,0) adjacent squares are (3,1), (4,0), (4,1).
	// Put Red Rook at (3,5) covering row 3? No, that would already be check!
	// Put Red Rook at (4,5) covering row 4, and Red Queen at (5,1) -> moves to (3,1)? No, (3,1) is captured by King unless protected by Rook at (4,1)?
	// Put Red Rook at (5,1) -> moves to (3,1) protected by Red Bishop at (5,3) AND Red Rook at (4,5) covers (4,0),(4,1)!
	g.Board[4][5] = Piece{Type: Rook, Owner: Red}
	g.Board[5][3] = Piece{Type: Bishop, Owner: Red}
	g.Board[5][1] = Piece{Type: Rook, Owner: Red}

	// Red plays (5,1) -> (3,1), checkmating Blue!
	if err := g.MakeMove(Move{From: Coord{5, 1}, To: Coord{3, 1}}); err != nil {
		t.Fatalf("Red checkmate move failed: %v", err)
	}
	if !g.Eliminated[Blue] {
		t.Fatal("expected Blue to be eliminated by checkmate")
	}
	if g.Scores[Red] != CheckmateBonus {
		t.Fatalf("expected Red score %d, got %d", CheckmateBonus, g.Scores[Red])
	}
	if g.Turn != Yellow {
		t.Fatalf("expected turn to skip eliminated Blue and go to Yellow, got %s", g.Turn)
	}
	if g.GameOver {
		t.Fatal("FFA game should continue with 3 active players")
	}

	// Dead Blue King at (3,0) should award 0 points if captured.
	g.Board[3][0] = Piece{Type: Pawn, Owner: Blue} // dead piece
	g.Turn = Red
	g.Board[3][1] = Piece{Type: Rook, Owner: Red}
	if err := g.MakeMove(Move{From: Coord{3, 1}, To: Coord{3, 0}}); err != nil {
		t.Fatalf("capturing dead piece failed: %v", err)
	}
	if g.Scores[Red] != CheckmateBonus {
		t.Fatalf("capturing dead piece should award 0 points, got %d", g.Scores[Red])
	}
}

func TestTeamsFriendlyFireAndVictory(t *testing.T) {
	g := &Game{Mode: ModeTeams, Turn: Red}
	g.Board[13][7] = Piece{Type: King, Owner: Red}
	g.Board[3][0] = Piece{Type: King, Owner: Blue}
	g.Board[0][6] = Piece{Type: King, Owner: Yellow}
	g.Board[6][13] = Piece{Type: King, Owner: Green}

	// Yellow (Red's ally) rook at (12,7) cannot be captured by Red.
	g.Board[12][7] = Piece{Type: Rook, Owner: Yellow}
	for _, mv := range g.LegalMovesFor(Red) {
		if mv.To == (Coord{12, 7}) {
			t.Fatal("Red should not be able to capture ally Yellow's piece in Teams mode")
		}
	}

	// Set up Red to checkmate Blue -> Red+Yellow (team 0) wins immediately!
	g.Board[4][5] = Piece{Type: Rook, Owner: Red}
	g.Board[5][3] = Piece{Type: Bishop, Owner: Red}
	g.Board[5][1] = Piece{Type: Rook, Owner: Red}

	if err := g.MakeMove(Move{From: Coord{5, 1}, To: Coord{3, 1}}); err != nil {
		t.Fatalf("Red checkmate move failed: %v", err)
	}
	if !g.GameOver || !g.HasWinner || g.WinnerTeam != 0 {
		t.Fatalf("expected Teams game over with team 0 winning, got over=%v hasWinner=%v team=%d", g.GameOver, g.HasWinner, g.WinnerTeam)
	}
}

func TestResignZombieKingAndCheckmate(t *testing.T) {
	g := &Game{Mode: ModeFFA, Turn: Red}
	g.Board[13][7] = Piece{Type: King, Owner: Red}
	g.Board[3][0] = Piece{Type: King, Owner: Blue}
	g.Board[10][0] = Piece{Type: Rook, Owner: Blue} // non-king piece that should freeze after resign
	g.Board[0][6] = Piece{Type: King, Owner: Yellow}
	g.Board[6][13] = Piece{Type: King, Owner: Green}
	g.Board[13][6] = Piece{Type: Queen, Owner: Red}

	g.Resign(Blue)
	if !g.Resigned[Blue] || !g.IsGray(Blue) || g.Eliminated[Blue] {
		t.Fatalf("expected Blue resigned & gray but not yet eliminated, got resigned=%v gray=%v elim=%v", g.Resigned[Blue], g.IsGray(Blue), g.Eliminated[Blue])
	}

	// Only Blue's King should have legal moves, not Blue's Rook, and it can capture its own gray pieces.
	g.Board[4][0] = Piece{Type: Pawn, Owner: Blue}
	blueMoves := g.LegalMovesFor(Blue)
	if len(blueMoves) == 0 {
		t.Fatal("expected Blue's zombie king to still have legal moves")
	}
	sawSelfGrayCapture := false
	for _, mv := range blueMoves {
		if g.Board[mv.From.Row][mv.From.Col].Type != King {
			t.Fatalf("resigned player should only move King, got move from %+v", mv.From)
		}
		if mv.To == (Coord{4, 0}) {
			sawSelfGrayCapture = true
		}
	}
	if !sawSelfGrayCapture {
		t.Fatal("expected resigned zombie king to be able to capture its own gray pawn at (4,0)")
	}

	// Red can still checkmate Blue's resigned king for CheckmateBonus.
	g.Board[4][5] = Piece{Type: Rook, Owner: Red}
	g.Board[5][3] = Piece{Type: Bishop, Owner: Red}
	g.Board[5][1] = Piece{Type: Rook, Owner: Red}
	if err := g.MakeMove(Move{From: Coord{5, 1}, To: Coord{3, 1}}); err != nil {
		t.Fatalf("Red checkmate of resigned Blue failed: %v", err)
	}
	if !g.Eliminated[Blue] || g.Scores[Red] != CheckmateBonus {
		t.Fatalf("expected Blue eliminated and Red +%d, got elim=%v score=%d", CheckmateBonus, g.Eliminated[Blue], g.Scores[Red])
	}
}

func TestResignOnStartBoardKingCanMove(t *testing.T) {
	g := NewGame(ModeFFA)
	g.Resign(Red)
	if !g.Resigned[Red] || g.GameOver {
		t.Fatalf("expected Red resigned and game continuing, got resigned=%v over=%v", g.Resigned[Red], g.GameOver)
	}
	moves := g.LegalMovesFor(Red)
	if len(moves) == 0 {
		t.Fatal("expected Red's zombie king to have legal moves by capturing adjacent gray pieces on start board")
	}
	if err := g.MakeMove(moves[0]); err != nil {
		t.Fatalf("expected zombie king move %v to succeed: %v", moves[0], err)
	}
}

func TestImmediateFFACheckmateEvenIfPieceCapturable(t *testing.T) {
	// Red's Bishop checkmates Green immediately, even though Blue moves next and could capture Red's Bishop.
	g := &Game{Mode: ModeFFA, Turn: Red}
	g.Board[13][6] = Piece{Type: King, Owner: Red}
	g.Board[7][0] = Piece{Type: King, Owner: Blue}
	g.Board[0][6] = Piece{Type: King, Owner: Yellow}
	g.Board[6][13] = Piece{Type: King, Owner: Green} // n8

	// Block all escape squares around Green King at (6,13): (5,13), (6,12), (7,12), (7,13)
	// and defend (5,12) with a Red Rook at (5,10) so Green King cannot capture the Bishop.
	g.Board[5][12] = Piece{Type: Pawn, Owner: Green}
	g.Board[5][13] = Piece{Type: Pawn, Owner: Green}
	g.Board[6][12] = Piece{Type: Pawn, Owner: Green}
	g.Board[7][12] = Piece{Type: Pawn, Owner: Green}
	g.Board[7][13] = Piece{Type: Pawn, Owner: Green}
	g.Board[5][10] = Piece{Type: Rook, Owner: Red}
	g.Board[13][4] = Piece{Type: Bishop, Owner: Red} // e1 -> (5,12)
	g.Board[5][1] = Piece{Type: Rook, Owner: Blue}   // Blue Rook can capture (5,12) on Blue's turn

	if err := g.MakeMove(Move{From: Coord{13, 4}, To: Coord{5, 12}}); err != nil {
		t.Fatalf("Red mating move failed: %v", err)
	}
	if !g.Eliminated[Green] {
		t.Fatal("expected Green to be eliminated immediately by checkmate")
	}
	if g.Scores[Red] < CheckmateBonus {
		t.Fatalf("expected Red to receive CheckmateBonus (%d), got %d", CheckmateBonus, g.Scores[Red])
	}
	if g.Turn != Blue {
		t.Fatalf("expected turn to advance to Blue, got %v", g.Turn)
	}
}

func TestTimeoutAutoResignsWithZombieKing(t *testing.T) {
	g := NewGame(ModeFFA)
	tc := TimeControl{Initial: 1 * time.Second}
	clk := NewClock(tc)
	if _, flagged := clk.Tick(2.0, g); !flagged {
		t.Fatal("expected Red to flag on timeout")
	}
	if !g.Resigned[Red] || g.Eliminated[Red] || g.GameOver {
		t.Fatalf("expected Red auto-resigned with zombie king (not eliminated), got resigned=%v elim=%v over=%v", g.Resigned[Red], g.Eliminated[Red], g.GameOver)
	}
	// Further clock ticks while Red's zombie king is waiting should not flag or eliminate Red.
	if _, flagged := clk.Tick(1.0, g); flagged {
		t.Fatal("expected no repeated flag for already-resigned zombie king")
	}
	moves := g.LegalMovesFor(Red)
	if len(moves) == 0 {
		t.Fatal("expected timed-out Red zombie king to have legal moves")
	}
	if err := g.MakeMove(moves[0]); err != nil {
		t.Fatalf("expected timed-out zombie king move to succeed: %v", err)
	}
}

func TestPromotedPieceWorthOnePointOnCapture(t *testing.T) {
	g := &Game{Mode: ModeFFA, Turn: Red}
	g.Board[13][7] = Piece{Type: King, Owner: Red}
	g.Board[7][0] = Piece{Type: King, Owner: Blue}
	g.Board[0][6] = Piece{Type: King, Owner: Yellow}
	g.Board[6][13] = Piece{Type: King, Owner: Green}

	// Red promotes pawn at (7,6) -> (6,6)=Q
	g.Board[7][6] = Piece{Type: Pawn, Owner: Red}
	g.Board[6][10] = Piece{Type: Rook, Owner: Blue}

	if err := g.MakeMove(Move{From: Coord{7, 6}, To: Coord{6, 6}, Promotion: Queen}); err != nil {
		t.Fatalf("promotion failed: %v", err)
	}
	if !g.Board[6][6].Promoted || g.Board[6][6].PointValue() != 1 {
		t.Fatalf("expected promoted queen with PointValue 1, got %+v", g.Board[6][6])
	}

	// Blue captures the promoted Queen with Rook at (6,10) -> (6,6)
	if err := g.MakeMove(Move{From: Coord{6, 10}, To: Coord{6, 6}}); err != nil {
		t.Fatalf("capture of promoted queen failed: %v", err)
	}
	if g.Scores[Blue] != 1 {
		t.Fatalf("expected Blue to gain 1 point for capturing promoted Queen, got %d", g.Scores[Blue])
	}
}

func TestInsufficientMaterialEndsGame(t *testing.T) {
	// Only 4 Kings + 1 Knight left -> insufficient material
	g := &Game{Mode: ModeFFA, Turn: Red}
	g.Board[13][7] = Piece{Type: King, Owner: Red}
	g.Board[7][0] = Piece{Type: King, Owner: Blue}
	g.Board[0][6] = Piece{Type: King, Owner: Yellow}
	g.Board[6][13] = Piece{Type: King, Owner: Green}
	g.Board[8][7] = Piece{Type: Knight, Owner: Red}
	g.Board[8][8] = Piece{Type: Bishop, Owner: Blue}

	// Capture Blue's Bishop with Red's King/Knight? Put Red's King at (9,8) capturing (8,8)
	g.Board[13][7] = Piece{}
	g.Board[9][8] = Piece{Type: King, Owner: Red}

	if g.HasInsufficientMaterial() {
		t.Fatal("should not be insufficient with both Knight and Bishop active")
	}

	if err := g.MakeMove(Move{From: Coord{9, 8}, To: Coord{8, 8}}); err != nil {
		t.Fatalf("capture failed: %v", err)
	}
	if !g.GameOver || !g.HasWinner || g.Winner != Red {
		t.Fatalf("expected GameOver with Red winning on points (5-0), got over=%v hasWinner=%v winner=%s", g.GameOver, g.HasWinner, g.Winner)
	}
}

func TestKingCaptureTreatedAsCheckmate(t *testing.T) {
	g := &Game{Mode: ModeFFA, Turn: Red}
	g.Board[13][7] = Piece{Type: King, Owner: Red}
	g.Board[7][0] = Piece{Type: King, Owner: Blue}
	g.Board[0][6] = Piece{Type: King, Owner: Yellow}
	g.Board[6][13] = Piece{Type: King, Owner: Green}
	g.Board[2][6] = Piece{Type: Queen, Owner: Yellow}
	g.Board[7][4] = Piece{Type: Rook, Owner: Red}

	// Red captures Blue's King directly with Rook (7,4) -> (7,0)
	if err := g.MakeMove(Move{From: Coord{7, 4}, To: Coord{7, 0}}); err != nil {
		t.Fatalf("capturing king failed: %v", err)
	}
	if !g.Eliminated[Blue] {
		t.Fatal("expected Blue to be eliminated after king capture")
	}
	if g.Scores[Red] != CheckmateBonus {
		t.Fatalf("expected Red to receive +%d checkmate bonus, got %d", CheckmateBonus, g.Scores[Red])
	}
	if len(g.LegalMovesFor(Blue)) != 0 {
		t.Fatal("eliminated Blue should have 0 legal moves")
	}
}

func TestThreefoldRepetitionDraw(t *testing.T) {
	g := NewGame(ModeFFA)
	// Move Knights back and forth for all 4 players 2 full cycles -> 3rd occurrence triggers draw.
	cycle := []Move{
		{From: Coord{13, 4}, To: Coord{11, 5}}, // Red N
		{From: Coord{4, 0}, To: Coord{5, 2}},   // Blue N
		{From: Coord{0, 9}, To: Coord{2, 8}},   // Yellow N
		{From: Coord{9, 13}, To: Coord{8, 11}}, // Green N
	}
	back := []Move{
		{From: Coord{11, 5}, To: Coord{13, 4}},
		{From: Coord{5, 2}, To: Coord{4, 0}},
		{From: Coord{2, 8}, To: Coord{0, 9}},
		{From: Coord{8, 11}, To: Coord{9, 13}},
	}

	for rep := 0; rep < 2; rep++ {
		for _, mv := range cycle {
			if err := g.MakeMove(mv); err != nil {
				t.Fatalf("cycle move failed: %v", err)
			}
		}
		for _, mv := range back {
			if err := g.MakeMove(mv); err != nil {
				t.Fatalf("back move failed: %v", err)
			}
		}
	}

	if !g.GameOver || !g.IsDraw {
		t.Fatalf("expected threefold repetition draw after returning to start position 3 times, got over=%v draw=%v", g.GameOver, g.IsDraw)
	}
}

func TestCheckmateBonusAttributedToCheckingPlayer(t *testing.T) {
	// Red checkmates Green, but Blue moves in between before Green's turn.
	// Red must receive the +20 CheckmateBonus, not Blue.
	g := &Game{Mode: ModeFFA, Turn: Red}
	g.Board[13][7] = Piece{Type: King, Owner: Red}
	g.Board[7][0] = Piece{Type: King, Owner: Blue}
	g.Board[0][6] = Piece{Type: King, Owner: Yellow}
	g.Board[3][13] = Piece{Type: King, Owner: Green}
	g.Eliminated[Yellow] = true // Turn order: Red -> Blue -> Green

	// Trap Green King at corner (3,13): (4,9) covers row 4, (5,10) protects (3,12),
	// and Red Rook moves (5,12) -> (3,12) delivering checkmate.
	g.Board[4][9] = Piece{Type: Rook, Owner: Red}
	g.Board[5][10] = Piece{Type: Bishop, Owner: Red}
	g.Board[5][12] = Piece{Type: Rook, Owner: Red}

	if err := g.MakeMove(Move{From: Coord{5, 12}, To: Coord{3, 12}}); err != nil {
		t.Fatalf("Red mating move failed: %v", err)
	}
	if err := g.MakeMove(Move{From: Coord{7, 0}, To: Coord{8, 0}}); err != nil {
		t.Fatalf("Blue unrelated move failed: %v", err)
	}
	if !g.Eliminated[Green] {
		t.Fatal("expected Green to be eliminated by checkmate")
	}
	if g.Scores[Red] != CheckmateBonus || g.Scores[Blue] != 0 {
		t.Fatalf("expected Red=+%d and Blue=0, got Red=%d Blue=%d", CheckmateBonus, g.Scores[Red], g.Scores[Blue])
	}
}

func TestTwoPlayersRemainResignToClaimWinByPoints(t *testing.T) {
	// Only Red and Blue remain; Red has 75 points, Blue has 40 points.
	// Red is >20 points ahead, so Red can resign to end the game and claim the win!
	g := NewGame(ModeFFA)
	g.Eliminated[Yellow] = true
	g.Eliminated[Green] = true
	g.Scores[Red] = 75
	g.Scores[Blue] = 40

	if !g.CanResignToWin(Red) {
		t.Fatal("expected Red to be eligible to resign to claim win")
	}
	if g.CanResignToWin(Blue) {
		t.Fatal("Blue is behind and should not be eligible to claim win by resigning")
	}

	g.Resign(Red)
	if !g.GameOver || !g.HasWinner || g.Winner != Red {
		t.Fatalf("expected Red to win on points after early resign, got over=%v hasWinner=%v winner=%s scores=%v",
			g.GameOver, g.HasWinner, g.Winner, g.Scores)
	}
	if g.Scores[Blue] != 40+CheckmateBonus {
		t.Fatalf("expected Blue to get +%d resignation bonus (60), got %d", CheckmateBonus, g.Scores[Blue])
	}
}

func TestTwoPlayersRemainResignCloseScoreOpponentWins(t *testing.T) {
	// Only Red and Blue remain; Red leads 50 to 40 (not >20 ahead).
	// If Red resigns, Blue gets +20 (60 > 50) and wins.
	g := NewGame(ModeFFA)
	g.Eliminated[Yellow] = true
	g.Eliminated[Green] = true
	g.Scores[Red] = 50
	g.Scores[Blue] = 40

	if g.CanResignToWin(Red) {
		t.Fatal("Red should not be able to claim win with only a 10-point lead")
	}

	g.Resign(Red)
	if !g.GameOver || !g.HasWinner || g.Winner != Blue {
		t.Fatalf("expected Blue to win (60 vs 50), got over=%v winner=%s scores=%v", g.GameOver, g.Winner, g.Scores)
	}
}

func clearBoardForTest(g *Game) {
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			g.Board[r][c] = Piece{}
		}
	}
}

func TestStalemateInFFA(t *testing.T) {
	// Blue's king sits at valid corner (0,3). Adjacent valid squares are (0,4), (1,3), (1,4).
	// Red moves Queen from (2,5) to (2,4): attacks (0,4), (1,4), and (1,3) without checking (0,3).
	g := NewGame(ModeFFA)
	clearBoardForTest(g)
	g.Board[13][7] = Piece{Type: King, Owner: Red}
	g.Board[0][3] = Piece{Type: King, Owner: Blue}
	g.Board[0][10] = Piece{Type: King, Owner: Yellow}
	g.Board[7][13] = Piece{Type: King, Owner: Green}
	g.Board[2][5] = Piece{Type: Queen, Owner: Red}
	g.Turn = Red

	if err := g.MakeMove(Move{From: Coord{2, 5}, To: Coord{2, 4}}); err != nil {
		t.Fatalf("unexpected move error: %v", err)
	}

	if g.InCheck(Blue) {
		t.Fatal("expected Blue not to be in check on stalemate")
	}
	if got := len(g.LegalMovesFor(Blue)); got != 0 {
		t.Fatalf("expected Blue to have 0 legal moves, got %d", got)
	}
	if !g.Eliminated[Blue] {
		t.Fatal("expected Blue to be eliminated by stalemate")
	}
	if g.Scores[Red] != StalemateBonus {
		t.Fatalf("expected Red to earn StalemateBonus (%d), got %d", StalemateBonus, g.Scores[Red])
	}
	if g.GameOver {
		t.Fatal("expected FFA game to continue with 3 active players remaining")
	}
	if g.Turn != Yellow {
		t.Fatalf("expected turn to skip stalemated Blue and advance to Yellow, got %s", g.Turn)
	}
}

func TestStalemateInFFALastOpponentEndsGame(t *testing.T) {
	g := NewGame(ModeFFA)
	clearBoardForTest(g)
	g.Eliminated[Yellow] = true
	g.Eliminated[Green] = true
	g.Board[13][7] = Piece{Type: King, Owner: Red}
	g.Board[0][3] = Piece{Type: King, Owner: Blue}
	g.Board[2][5] = Piece{Type: Queen, Owner: Red}
	g.Turn = Red

	if err := g.MakeMove(Move{From: Coord{2, 5}, To: Coord{2, 4}}); err != nil {
		t.Fatalf("unexpected move error: %v", err)
	}

	if g.InCheck(Blue) {
		t.Fatal("expected Blue not to be in check")
	}
	if !g.Eliminated[Blue] {
		t.Fatal("expected Blue to be eliminated by stalemate")
	}
	if g.Scores[Red] != StalemateBonus {
		t.Fatalf("expected Red score %d, got %d", StalemateBonus, g.Scores[Red])
	}
	if !g.GameOver || !g.HasWinner || g.Winner != Red {
		t.Fatalf("expected Red to win after stalemating last opponent, got over=%v hasWinner=%v winner=%s",
			g.GameOver, g.HasWinner, g.Winner)
	}
}

func TestStalemateInTeamsEndsInDraw(t *testing.T) {
	g := NewGame(ModeTeams)
	clearBoardForTest(g)
	g.Board[13][7] = Piece{Type: King, Owner: Red}
	g.Board[0][3] = Piece{Type: King, Owner: Blue}
	g.Board[0][10] = Piece{Type: King, Owner: Yellow}
	g.Board[7][13] = Piece{Type: King, Owner: Green}
	g.Board[2][5] = Piece{Type: Queen, Owner: Red}
	g.Turn = Red

	if err := g.MakeMove(Move{From: Coord{2, 5}, To: Coord{2, 4}}); err != nil {
		t.Fatalf("unexpected move error: %v", err)
	}

	if g.InCheck(Blue) {
		t.Fatal("expected Blue not to be in check")
	}
	if !g.GameOver || !g.IsDraw || g.HasWinner {
		t.Fatalf("expected Teams game to end in draw on stalemate, got over=%v draw=%v hasWinner=%v",
			g.GameOver, g.IsDraw, g.HasWinner)
	}
}

func TestScoreBreakdownTracksCapturesMateAndStalemate(t *testing.T) {
	g := NewGame(ModeFFA)
	clearBoardForTest(g)
	g.Board[13][7] = Piece{Type: King, Owner: Red}
	g.Board[0][3] = Piece{Type: King, Owner: Blue}
	g.Board[0][10] = Piece{Type: King, Owner: Yellow}
	g.Board[7][13] = Piece{Type: King, Owner: Green}
	g.Board[2][5] = Piece{Type: Queen, Owner: Red}
	g.Board[2][4] = Piece{Type: Rook, Owner: Blue}
	g.Turn = Red

	// Red captures Blue Rook (5 pts) on (2,4), which also stalemates Blue (+20 StalemateBonus).
	if err := g.MakeMove(Move{From: Coord{2, 5}, To: Coord{2, 4}}); err != nil {
		t.Fatalf("unexpected move error: %v", err)
	}
	if g.Scores[Red] != 25 || g.ScoreBreakdown[Red].Captures != 5 || g.ScoreBreakdown[Red].Stalemate != 20 {
		t.Fatalf("unexpected breakdown: score=%d bd=%+v", g.Scores[Red], g.ScoreBreakdown[Red])
	}
	if got := g.FormatScoreBreakdown(Red); got != "Cap:5 Stl:20" {
		t.Fatalf("unexpected FormatScoreBreakdown: %q", got)
	}
}

package game

import "errors"

var (
	ErrGameOver    = errors.New("game: game is already over")
	ErrIllegalMove = errors.New("game: illegal move")
)

var (
	knightOffsets = [8][2]int{{-2, -1}, {-2, 1}, {-1, -2}, {-1, 2}, {1, -2}, {1, 2}, {2, -1}, {2, 1}}
	orthoDirs     = [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}
	diagDirs      = [4][2]int{{-1, -1}, {-1, 1}, {1, -1}, {1, 1}}
	kingOffsets   = [8][2]int{{-1, -1}, {-1, 0}, {-1, 1}, {0, -1}, {0, 1}, {1, -1}, {1, 0}, {1, 1}}
	promoPieces   = [4]PieceType{Queen, Rook, Bishop, Knight}
)

// ActivePlayerCount returns the number of players not yet eliminated.
func (g *Game) ActivePlayerCount() int {
	count := 0
	for p := Player(0); p < PlayerCount; p++ {
		if !g.Eliminated[p] {
			count++
		}
	}
	return count
}

// NonResignedActiveCount returns the number of players who are neither eliminated nor resigned.
func (g *Game) NonResignedActiveCount() int {
	count := 0
	for p := Player(0); p < PlayerCount; p++ {
		if !g.Eliminated[p] && !g.Resigned[p] {
			count++
		}
	}
	return count
}

// CanResignToWin reports whether player p can resign in FFA to immediately win on points
// (true when only 2 non-resigned players remain and p leads by more than CheckmateBonus).
func (g *Game) CanResignToWin(p Player) bool {
	if g.GameOver || g.Mode != ModeFFA || g.Eliminated[p] || g.Resigned[p] {
		return false
	}
	if g.NonResignedActiveCount() != 2 {
		return false
	}
	for q := Player(0); q < PlayerCount; q++ {
		if q != p && !g.Eliminated[q] && !g.Resigned[q] {
			return g.Scores[p] > g.Scores[q]+CheckmateBonus
		}
	}
	return false
}

// FindKing locates the King of player p on the board.
func (g *Game) FindKing(p Player) (Coord, bool) {
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			pc := g.Board[r][c]
			if pc.Type == King && pc.Owner == p {
				return Coord{Row: int8(r), Col: int8(c)}, true
			}
		}
	}
	return Coord{}, false
}

// IsSquareAttacked reports whether sq is attacked by any active (non-eliminated) opponent of defender.
func (g *Game) IsSquareAttacked(sq Coord, defender Player) bool {
	return len(g.squareAttackers(sq, defender)) > 0
}

// KingAttackers returns the distinct active opponents currently attacking player p's king.
func (g *Game) KingAttackers(p Player) []Player {
	if g.Eliminated[p] {
		return nil
	}
	kingSq, ok := g.FindKing(p)
	if !ok {
		return nil
	}
	return g.squareAttackers(kingSq, p)
}

func (g *Game) squareAttackers(sq Coord, defender Player) []Player {
	r0, c0 := int(sq.Row), int(sq.Col)
	var seen [PlayerCount]bool
	var attackers []Player
	addAttacker := func(p Player) {
		if !seen[p] {
			seen[p] = true
			attackers = append(attackers, p)
		}
	}

	isHostile := func(pc Piece) bool {
		if pc.IsEmpty() || g.Eliminated[pc.Owner] || g.AreAllies(defender, pc.Owner) {
			return false
		}
		if g.Resigned[pc.Owner] && pc.Type != King {
			return false
		}
		return true
	}

	// Knight attacks
	for _, d := range knightOffsets {
		r, c := r0+d[0], c0+d[1]
		if IsValidSquare(r, c) {
			pc := g.Board[r][c]
			if isHostile(pc) && pc.Type == Knight {
				addAttacker(pc.Owner)
			}
		}
	}

	// King attacks
	for _, d := range kingOffsets {
		r, c := r0+d[0], c0+d[1]
		if IsValidSquare(r, c) {
			pc := g.Board[r][c]
			if isHostile(pc) && pc.Type == King {
				addAttacker(pc.Owner)
			}
		}
	}

	// Orthogonal rays (Rook / Queen)
	for _, d := range orthoDirs {
		for step := 1; step < BoardSize; step++ {
			r, c := r0+d[0]*step, c0+d[1]*step
			if !IsValidSquare(r, c) {
				break
			}
			pc := g.Board[r][c]
			if !pc.IsEmpty() {
				if isHostile(pc) && (pc.Type == Rook || pc.Type == Queen) {
					addAttacker(pc.Owner)
				}
				break
			}
		}
	}

	// Diagonal rays (Bishop / Queen)
	for _, d := range diagDirs {
		for step := 1; step < BoardSize; step++ {
			r, c := r0+d[0]*step, c0+d[1]*step
			if !IsValidSquare(r, c) {
				break
			}
			pc := g.Board[r][c]
			if !pc.IsEmpty() {
				if isHostile(pc) && (pc.Type == Bishop || pc.Type == Queen) {
					addAttacker(pc.Owner)
				}
				break
			}
		}
	}

	// Pawn attacks from each active hostile player
	for att := Player(0); att < PlayerCount; att++ {
		if g.Eliminated[att] || g.Resigned[att] || g.AreAllies(defender, att) {
			continue
		}
		dr, dc := pawnDir(att)
		// A pawn of `att` at (r0 - dr + perp) attacks (r0, c0)
		var perps [2][2]int
		if dr != 0 {
			perps = [2][2]int{{0, -1}, {0, 1}}
		} else {
			perps = [2][2]int{{-1, 0}, {1, 0}}
		}
		for _, perp := range perps {
			pr, pcCoord := r0-dr+perp[0], c0-dc+perp[1]
			if IsValidSquare(pr, pcCoord) {
				pc := g.Board[pr][pcCoord]
				if pc.Type == Pawn && pc.Owner == att {
					addAttacker(att)
				}
			}
		}
	}

	return attackers
}

// InCheck reports whether player p's king is currently under attack.
func (g *Game) InCheck(p Player) bool {
	if g.Eliminated[p] {
		return false
	}
	kingSq, ok := g.FindKing(p)
	if !ok {
		return false
	}
	return g.IsSquareAttacked(kingSq, p)
}

// LegalMoves returns all legal moves for the current turn player.
func (g *Game) LegalMoves() []Move {
	if g.GameOver {
		return nil
	}
	return g.LegalMovesFor(g.Turn)
}

// LegalMovesFor returns all legal moves for player p.
func (g *Game) LegalMovesFor(p Player) []Move {
	if g.Eliminated[p] {
		return nil
	}
	if _, hasKing := g.FindKing(p); !hasKing {
		return nil
	}
	pseudo := g.pseudoLegalMovesFor(p)
	legal := make([]Move, 0, len(pseudo))
	for _, mv := range pseudo {
		sim := g.cloneForLegality()
		sim.applyMoveUnchecked(p, mv)
		if !sim.InCheck(p) {
			legal = append(legal, mv)
		}
	}
	return legal
}

func (g *Game) pseudoLegalMovesFor(p Player) []Move {
	var moves []Move
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			if !IsValidSquare(r, c) {
				continue
			}
			pc := g.Board[r][c]
			if pc.IsEmpty() || pc.Owner != p {
				continue
			}
			from := Coord{Row: int8(r), Col: int8(c)}
			if g.Resigned[p] {
				if pc.Type == King {
					g.appendStepMoves(p, from, kingOffsets[:], &moves)
				}
				continue
			}
			switch pc.Type {
			case Pawn:
				g.appendPawnMoves(p, from, &moves)
			case Knight:
				g.appendStepMoves(p, from, knightOffsets[:], &moves)
			case Bishop:
				g.appendRayMoves(p, from, diagDirs[:], &moves)
			case Rook:
				g.appendRayMoves(p, from, orthoDirs[:], &moves)
			case Queen:
				g.appendRayMoves(p, from, diagDirs[:], &moves)
				g.appendRayMoves(p, from, orthoDirs[:], &moves)
			case King:
				g.appendStepMoves(p, from, kingOffsets[:], &moves)
				g.appendCastlingMoves(p, from, &moves)
			}
		}
	}
	return moves
}

func (g *Game) canCapture(mover Player, target Piece) bool {
	if target.IsEmpty() {
		return false
	}
	// Gray (dead/eliminated or resigned non-king) pieces can be captured by any piece,
	// including their own resigned zombie king.
	if g.Eliminated[target.Owner] || (g.Resigned[target.Owner] && target.Type != King) {
		return true
	}
	if target.Owner == mover {
		return false
	}
	return !g.AreAllies(mover, target.Owner)
}

func (g *Game) appendPawnMoves(p Player, from Coord, moves *[]Move) {
	dr, dc := pawnDir(p)
	r0, c0 := int(from.Row), int(from.Col)

	addPawnMove := func(toRow, toCol int) {
		to := Coord{Row: int8(toRow), Col: int8(toCol)}
		if isPromotionSquare(p, toRow, toCol) {
			for _, promo := range promoPieces {
				*moves = append(*moves, Move{From: from, To: to, Promotion: promo})
			}
		} else {
			*moves = append(*moves, Move{From: from, To: to})
		}
	}

	// Single step forward
	r1, c1 := r0+dr, c0+dc
	if IsValidSquare(r1, c1) && g.Board[r1][c1].IsEmpty() {
		addPawnMove(r1, c1)
		// Double step from starting rank
		if isPawnStartRank(p, r0, c0) {
			r2, c2 := r0+2*dr, c0+2*dc
			if IsValidSquare(r2, c2) && g.Board[r2][c2].IsEmpty() {
				*moves = append(*moves, Move{From: from, To: Coord{Row: int8(r2), Col: int8(c2)}})
			}
		}
	}

	// Diagonal captures (and en passant)
	var perps [2][2]int
	if dr != 0 {
		perps = [2][2]int{{0, -1}, {0, 1}}
	} else {
		perps = [2][2]int{{-1, 0}, {1, 0}}
	}
	for _, perp := range perps {
		cr, cc := r0+dr+perp[0], c0+dc+perp[1]
		if !IsValidSquare(cr, cc) {
			continue
		}
		target := g.Board[cr][cc]
		if g.canCapture(p, target) {
			addPawnMove(cr, cc)
			continue
		}
		// Check active en passant targets from non-allied players
		if target.IsEmpty() {
			for victim := Player(0); victim < PlayerCount; victim++ {
				ep := g.EnPassant[victim]
				if ep != nil && !g.AreAllies(p, victim) && int(ep.Target.Row) == cr && int(ep.Target.Col) == cc {
					addPawnMove(cr, cc)
					break
				}
			}
		}
	}
}

func (g *Game) appendStepMoves(p Player, from Coord, offsets [][2]int, moves *[]Move) {
	r0, c0 := int(from.Row), int(from.Col)
	for _, d := range offsets {
		r, c := r0+d[0], c0+d[1]
		if !IsValidSquare(r, c) {
			continue
		}
		target := g.Board[r][c]
		if target.IsEmpty() || g.canCapture(p, target) {
			*moves = append(*moves, Move{From: from, To: Coord{Row: int8(r), Col: int8(c)}})
		}
	}
}

func (g *Game) appendRayMoves(p Player, from Coord, dirs [][2]int, moves *[]Move) {
	r0, c0 := int(from.Row), int(from.Col)
	for _, d := range dirs {
		for step := 1; step < BoardSize; step++ {
			r, c := r0+d[0]*step, c0+d[1]*step
			if !IsValidSquare(r, c) {
				break
			}
			target := g.Board[r][c]
			if target.IsEmpty() {
				*moves = append(*moves, Move{From: from, To: Coord{Row: int8(r), Col: int8(c)}})
				continue
			}
			if g.canCapture(p, target) {
				*moves = append(*moves, Move{From: from, To: Coord{Row: int8(r), Col: int8(c)}})
			}
			break
		}
	}
}

func (g *Game) appendCastlingMoves(p Player, from Coord, moves *[]Move) {
	if g.InCheck(p) {
		return
	}
	for side := 0; side < 2; side++ {
		if !g.Castling[p][side] {
			continue
		}
		spec := getCastlingSpec(p, side == 1)
		if from != spec.kingFrom {
			continue
		}
		rook := g.Board[spec.rookFrom.Row][spec.rookFrom.Col]
		if rook.Type != Rook || rook.Owner != p {
			continue
		}
		blocked := false
		for _, sq := range spec.emptySqs {
			if !g.Board[sq.Row][sq.Col].IsEmpty() {
				blocked = true
				break
			}
		}
		if blocked {
			continue
		}
		if g.IsSquareAttacked(spec.kingPass, p) || g.IsSquareAttacked(spec.kingTo, p) {
			continue
		}
		*moves = append(*moves, Move{From: from, To: spec.kingTo})
	}
}

// MakeMove validates and executes mv for the current turn player, then advances the game state.
func (g *Game) MakeMove(mv Move) error {
	if g.GameOver {
		return ErrGameOver
	}
	legal := g.LegalMovesFor(g.Turn)
	found := false
	for _, lm := range legal {
		if lm == mv {
			found = true
			break
		}
	}
	if !found {
		return ErrIllegalMove
	}

	mover := g.Turn
	movedPiece := g.Board[mv.From.Row][mv.From.Col]
	targetBefore := g.Board[mv.To.Row][mv.To.Col]
	capturedKing := targetBefore.Type == King && !g.Eliminated[targetBefore.Owner]
	kingOwner := targetBefore.Owner
	isCapture := !targetBefore.IsEmpty() || (movedPiece.Type == Pawn && mv.From.Row != mv.To.Row && mv.From.Col != mv.To.Col)

	capturedPoints := g.applyMoveUnchecked(mover, mv)
	if g.Mode == ModeFFA && capturedPoints > 0 {
		g.Scores[mover] += capturedPoints
		g.ScoreBreakdown[mover].Captures += capturedPoints
	}
	g.Ply++
	if movedPiece.Type == Pawn || isCapture {
		g.HalfMoveClock = 0
	} else {
		g.HalfMoveClock++
	}

	if capturedKing {
		g.Eliminated[kingOwner] = true
		g.EnPassant[kingOwner] = nil
		g.Castling[kingOwner] = [2]bool{false, false}
		if g.Mode == ModeTeams {
			g.GameOver = true
			g.HasWinner = true
			if kingOwner == Red || kingOwner == Yellow {
				g.WinnerTeam = 1
			} else {
				g.WinnerTeam = 0
			}
			return nil
		}
		g.Scores[mover] += CheckmateBonus
		g.ScoreBreakdown[mover].Checkmate += CheckmateBonus
		if g.ActivePlayerCount() <= 1 {
			g.finishFFAGame()
			return nil
		}
	}

	// In FFA, checkmate is evaluated immediately on the move that delivers it,
	// regardless of whether an intervening player could capture the checking piece.
	if g.Mode == ModeFFA && !g.GameOver {
		for opp := Player(0); opp < PlayerCount; opp++ {
			if opp == mover || g.Eliminated[opp] {
				continue
			}
			if g.InCheck(opp) && len(g.LegalMovesFor(opp)) == 0 {
				attackers := g.KingAttackers(opp)
				g.Eliminated[opp] = true
				g.EnPassant[opp] = nil
				if len(attackers) > 0 {
					share := CheckmateBonus / len(attackers)
					for _, att := range attackers {
						g.Scores[att] += share
						g.ScoreBreakdown[att].Checkmate += share
					}
				} else {
					g.Scores[mover] += CheckmateBonus
					g.ScoreBreakdown[mover].Checkmate += CheckmateBonus
				}
				if g.ActivePlayerCount() <= 1 {
					g.finishFFAGame()
					return nil
				}
			}
		}
	}

	g.advanceTurnAndCheckEnd(mover)
	if !g.GameOver && !g.DisableAutoDraw {
		if g.PositionCounts == nil {
			g.PositionCounts = make(map[uint64]int)
		}
		h := g.StateHash()
		g.PositionCounts[h]++
		if g.PositionCounts[h] >= 3 || g.HalfMoveClock >= 200 {
			g.endByDrawOrPoints()
		}
	}
	return nil
}

// applyMoveUnchecked mutates the board for mv and returns FFA capture points (0 if none or dead piece).
func (g *Game) applyMoveUnchecked(p Player, mv Move) int {
	pc := g.Board[mv.From.Row][mv.From.Col]
	target := g.Board[mv.To.Row][mv.To.Col]
	points := 0

	if !target.IsEmpty() && !g.Eliminated[target.Owner] && !g.Resigned[target.Owner] {
		points = target.PointValue()
	}

	// Revoke castling rights if a rook on its home square is captured.
	if target.Type == Rook {
		for side := 0; side < 2; side++ {
			spec := getCastlingSpec(target.Owner, side == 1)
			if mv.To == spec.rookFrom {
				g.Castling[target.Owner][side] = false
			}
		}
	}

	// Handle en passant capture if landing on an empty square diagonally as a pawn.
	if pc.Type == Pawn && target.IsEmpty() {
		for victim := Player(0); victim < PlayerCount; victim++ {
			ep := g.EnPassant[victim]
			if ep != nil && !g.AreAllies(p, victim) && mv.To == ep.Target {
				victimPc := g.Board[ep.PawnSq.Row][ep.PawnSq.Col]
				if !victimPc.IsEmpty() && !g.Eliminated[victimPc.Owner] {
					points = victimPc.PointValue()
				}
				g.Board[ep.PawnSq.Row][ep.PawnSq.Col] = Piece{}
				g.EnPassant[victim] = nil
				break
			}
		}
	}

	// Handle castling rook movement.
	if pc.Type == King {
		for side := 0; side < 2; side++ {
			spec := getCastlingSpec(p, side == 1)
			if mv.From == spec.kingFrom && mv.To == spec.kingTo {
				rook := g.Board[spec.rookFrom.Row][spec.rookFrom.Col]
				g.Board[spec.rookFrom.Row][spec.rookFrom.Col] = Piece{}
				g.Board[spec.rookTo.Row][spec.rookTo.Col] = rook
				break
			}
		}
		g.Castling[p] = [2]bool{false, false}
	}

	// Revoke castling right if a rook moves from its home square.
	if pc.Type == Rook {
		for side := 0; side < 2; side++ {
			spec := getCastlingSpec(p, side == 1)
			if mv.From == spec.rookFrom {
				g.Castling[p][side] = false
			}
		}
	}

	// Clear mover's previous en passant target; set new one if double-stepped.
	g.EnPassant[p] = nil
	if pc.Type == Pawn {
		dr, dc := pawnDir(p)
		dRow := int(mv.To.Row) - int(mv.From.Row)
		dCol := int(mv.To.Col) - int(mv.From.Col)
		if dRow == 2*dr && dCol == 2*dc {
			g.EnPassant[p] = &EnPassantTarget{
				Target: Coord{Row: int8(int(mv.From.Row) + dr), Col: int8(int(mv.From.Col) + dc)},
				PawnSq: mv.To,
				Victim: p,
			}
		}
	}

	// Move piece (and apply promotion if specified).
	g.Board[mv.From.Row][mv.From.Col] = Piece{}
	if pc.Type == Pawn && mv.Promotion != Empty {
		pc.Type = mv.Promotion
		pc.Promoted = true
	}
	g.Board[mv.To.Row][mv.To.Col] = pc

	return points
}

func (g *Game) advanceTurnAndCheckEnd(lastMover Player) {
	for step := 1; step <= PlayerCount; step++ {
		next := Player((int(lastMover) + step) % PlayerCount)
		if g.Eliminated[next] {
			continue
		}

		// Once turn returns to `next`, their previous double-step EP vulnerability expires.
		g.EnPassant[next] = nil

		if len(g.LegalMovesFor(next)) > 0 {
			if !g.DisableAutoDraw && g.HasInsufficientMaterial() {
				g.endByDrawOrPoints()
				return
			}
			g.Turn = next
			return
		}

		// `next` has no legal moves -> checkmate or stalemate.
		inCheck := g.InCheck(next)
		if g.Mode == ModeTeams {
			g.GameOver = true
			if inCheck {
				g.HasWinner = true
				if next == Red || next == Yellow {
					g.WinnerTeam = 1 // Blue+Green win
				} else {
					g.WinnerTeam = 0 // Red+Yellow win
				}
			} else {
				g.IsDraw = true
			}
			return
		}

		// ModeFFA: eliminate `next`, award bonus points to actual checking attacker(s), and continue.
		attackers := g.KingAttackers(next)
		g.Eliminated[next] = true
		g.EnPassant[next] = nil
		if inCheck {
			if len(attackers) > 0 {
				share := CheckmateBonus / len(attackers)
				for _, att := range attackers {
					g.Scores[att] += share
					g.ScoreBreakdown[att].Checkmate += share
				}
			} else {
				g.Scores[lastMover] += CheckmateBonus
				g.ScoreBreakdown[lastMover].Checkmate += CheckmateBonus
			}
		} else {
			g.Scores[lastMover] += StalemateBonus
			g.ScoreBreakdown[lastMover].Stalemate += StalemateBonus
		}

		if g.ActivePlayerCount() <= 1 {
			g.finishFFAGame()
			return
		}
	}

	if !g.GameOver {
		g.endByDrawOrPoints()
	}
}

// HasInsufficientMaterial reports whether no active player has enough material
// to force or deliver checkmate (i.e. no pawns, rooks, or queens, and <= 1 minor piece total).
func (g *Game) HasInsufficientMaterial() bool {
	totalMinors := 0
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			pc := g.Board[r][c]
			if pc.IsEmpty() || g.IsGray(pc.Owner) {
				continue
			}
			switch pc.Type {
			case Pawn, Rook, Queen:
				return false
			case Bishop, Knight:
				totalMinors++
				if totalMinors >= 2 {
					return false
				}
			}
		}
	}
	return true
}

func (g *Game) endByDrawOrPoints() {
	if g.Mode == ModeFFA {
		g.finishFFAGame()
		return
	}
	g.GameOver = true
	g.IsDraw = true
}

// Adjudicate ends an unfinished game using the mode's scoring rules.
func (g *Game) Adjudicate() {
	if !g.GameOver {
		g.endByDrawOrPoints()
	}
}

func (g *Game) finishFFAGame() {
	g.GameOver = true
	bestScore := -1
	bestPlayer := Red
	tie := false
	for p := Player(0); p < PlayerCount; p++ {
		if g.Scores[p] > bestScore {
			bestScore = g.Scores[p]
			bestPlayer = p
			tie = false
		} else if g.Scores[p] == bestScore {
			if g.Eliminated[bestPlayer] && !g.Eliminated[p] {
				bestPlayer = p
				tie = false
			} else if g.Eliminated[bestPlayer] == g.Eliminated[p] {
				tie = true
			}
		}
	}
	if tie {
		g.IsDraw = true
		g.HasWinner = false
		return
	}
	g.HasWinner = true
	g.Winner = bestPlayer
}

// Resign marks player p as resigned/quit.
// In FFA, if more than 1 non-resigned active player remains, their non-king pieces turn gray while
// their king moves randomly; if only 1 non-resigned player remains, they receive CheckmateBonus and
// the game ends immediately with the highest-scoring player winning (allowing early win claims).
// In Teams, resigning concedes the match to the opposing team.
func (g *Game) Resign(p Player) {
	if g.GameOver || g.Eliminated[p] || g.Resigned[p] {
		return
	}
	g.Resigned[p] = true
	g.EnPassant[p] = nil
	g.Castling[p] = [2]bool{false, false}

	if g.Mode == ModeTeams {
		g.GameOver = true
		g.HasWinner = true
		if p == Red || p == Yellow {
			g.WinnerTeam = 1
		} else {
			g.WinnerTeam = 0
		}
		return
	}

	if g.NonResignedActiveCount() <= 1 {
		for q := Player(0); q < PlayerCount; q++ {
			if !g.Eliminated[q] && !g.Resigned[q] {
				g.Scores[q] += CheckmateBonus
				g.ScoreBreakdown[q].Checkmate += CheckmateBonus
				break
			}
		}
		g.finishFFAGame()
		return
	}

	if g.HasInsufficientMaterial() {
		g.endByDrawOrPoints()
		return
	}

	if g.Turn == p && len(g.LegalMovesFor(p)) == 0 {
		g.Eliminated[p] = true
		if g.ActivePlayerCount() <= 1 {
			g.finishFFAGame()
			return
		}
		g.advanceTurnOnly(p)
	}
}

// HandleTimeout auto-resigns player p on flag/timeout (keeping their random-walking zombie king in FFA),
// or eliminates p if they are already resigned and stuck.
func (g *Game) HandleTimeout(p Player) {
	if g.GameOver || g.Eliminated[p] {
		return
	}
	if !g.Resigned[p] {
		g.Resign(p)
		return
	}
	g.Eliminated[p] = true
	g.EnPassant[p] = nil

	if g.Mode == ModeTeams {
		g.GameOver = true
		g.HasWinner = true
		if p == Red || p == Yellow {
			g.WinnerTeam = 1
		} else {
			g.WinnerTeam = 0
		}
		return
	}

	if g.ActivePlayerCount() <= 1 || g.NonResignedActiveCount() <= 1 {
		if g.NonResignedActiveCount() == 1 {
			for q := Player(0); q < PlayerCount; q++ {
				if !g.Eliminated[q] && !g.Resigned[q] {
					g.Scores[q] += CheckmateBonus
					g.ScoreBreakdown[q].Checkmate += CheckmateBonus
					break
				}
			}
		}
		g.finishFFAGame()
		return
	}
	if g.HasInsufficientMaterial() {
		g.endByDrawOrPoints()
		return
	}
	if g.Turn == p {
		g.advanceTurnOnly(p)
	}
}

func (g *Game) advanceTurnOnly(from Player) {
	for step := 1; step <= PlayerCount; step++ {
		next := Player((int(from) + step) % PlayerCount)
		if !g.Eliminated[next] {
			g.EnPassant[next] = nil
			g.Turn = next
			return
		}
	}
}

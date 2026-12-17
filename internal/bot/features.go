package bot

import (
	"math"

	"fourpchess/internal/game"
)

const (
	// PositionFeatureDim is the fixed length of ExtractPositionFeatures output.
	PositionFeatureDim = 49
	// MoveFeatureDim is the fixed length of ExtractMoveFeatures output.
	MoveFeatureDim = 15
)

// ExtractPositionFeatures converts g into a fixed-length, player-relative feature vector
// from perspective's point of view (suitable for value estimation in pure Go).
func ExtractPositionFeatures(g *game.Game, perspective game.Player) []float64 {
	feats := make([]float64, PositionFeatureDim)
	if g == nil {
		return feats
	}

	// Relative seat order: 0=self, 1=left(next), 2=across(teammate), 3=right(prev)
	var relSeats [game.PlayerCount]game.Player
	relSeats[0] = perspective
	relSeats[1] = perspective.Next()
	relSeats[2] = relSeats[1].Next()
	relSeats[3] = relSeats[2].Next()

	seatIdx := [game.PlayerCount]int{}
	for idx, p := range relSeats {
		seatIdx[p] = idx
	}

	// Material counts per relative seat: Pawn, Knight, Bishop, Rook, Queen (5 * 4 = 20 features)
	var centerSelf, centerEnemy float64
	var seatMaterial [game.PlayerCount]float64
	var totalBoardMaterial float64
	for r := 0; r < game.BoardSize; r++ {
		for c := 0; c < game.BoardSize; c++ {
			pc := g.Board[r][c]
			if pc.IsEmpty() || g.IsGray(pc.Owner) {
				continue
			}
			rel := seatIdx[pc.Owner]
			if pc.Type != game.King {
				pv := float64(pc.PointValue())
				seatMaterial[rel] += pv
				totalBoardMaterial += pv
			}
			var ptOff int
			switch pc.Type {
			case game.Pawn:
				ptOff = 0
			case game.Knight:
				ptOff = 1
			case game.Bishop:
				ptOff = 2
			case game.Rook:
				ptOff = 3
			case game.Queen:
				ptOff = 4
			default:
				ptOff = -1
			}
			if ptOff >= 0 {
				norm := 1.0
				if pc.Type == game.Pawn {
					norm = 8.0
				} else if pc.Type != game.Queen {
					norm = 2.0
				}
				feats[rel*5+ptOff] += 1.0 / norm
			}

			// Center 4x4 control (rows 5..8, cols 5..8)
			if r >= 5 && r <= 8 && c >= 5 && c <= 8 {
				if pc.Owner == perspective || g.AreAllies(perspective, pc.Owner) {
					centerSelf += 1.0 / 8.0
				} else {
					centerEnemy += 1.0 / 8.0
				}
			}
		}
	}

	// Features 20..23: Active (non-eliminated, non-resigned) status
	// Features 24..27: InCheck status
	// Features 28..31: Normalized FFA scores
	for rel, p := range relSeats {
		if !g.IsGray(p) {
			feats[20+rel] = 1.0
		}
		if g.InCheck(p) {
			feats[24+rel] = 1.0
		}
		feats[28+rel] = math.Tanh(float64(g.Scores[p]) / 25.0)
	}

	// Features 32..33: Center control
	feats[32] = centerSelf
	feats[33] = centerEnemy

	// Feature 34: Perspective mobility (normalized)
	if !g.Eliminated[perspective] {
		feats[34] = math.Min(1.0, float64(len(g.LegalMovesFor(perspective)))/40.0)
	}

	// Feature 35: King safety (distance of own king from center, normalized)
	kSq, hasKing := g.FindKing(perspective)
	if hasKing {
		dr := math.Abs(float64(kSq.Row) - 6.5)
		dc := math.Abs(float64(kSq.Col) - 6.5)
		feats[35] = (dr + dc) / 13.0
	}

	// Feature 36: Is Teams mode
	if g.Mode == game.ModeTeams {
		feats[36] = 1.0
	}

	// Feature 37: Hanging / threatened material of perspective (normalized by 9)
	// Feature 38: Pawn advancement progress toward 8th-rank promotion line
	// Feature 40: Max opponent pawn promotion threat (advanced enemy pawn >= 4 steps forward)
	// Feature 41: Friendly king shield (allied non-king pieces within Chebyshev dist <= 2 of own king)
	// Feature 42: Enemy king danger (active enemy pieces within Chebyshev dist <= 3 of own king)
	// Feature 45: Unblocked/open-lane own pawns ratio
	// Feature 46: Open-file rook/queen activity
	var hangingVal, pawnProgress, maxEnemyPromo float64
	var kingShield, kingDanger, openPawns, activeHeavies float64
	var pawnCount, heavyCount int
	for r := 0; r < game.BoardSize; r++ {
		for c := 0; c < game.BoardSize; c++ {
			pc := g.Board[r][c]
			if pc.IsEmpty() || g.IsGray(pc.Owner) {
				continue
			}
			if hasKing && pc.Type != game.King {
				kdr := int(math.Abs(float64(r - int(kSq.Row))))
				kdc := int(math.Abs(float64(c - int(kSq.Col))))
				kdist := kdr
				if kdc > kdist {
					kdist = kdc
				}
				if pc.Owner == perspective || g.AreAllies(perspective, pc.Owner) {
					if kdist <= 2 {
						kingShield += 1.0
					}
				} else if kdist <= 3 {
					kingDanger += 1.0
				}
			}
			if pc.Owner == perspective {
				if !g.IsGray(perspective) && pc.Type != game.King && g.IsSquareAttacked(game.Coord{Row: int8(r), Col: int8(c)}, perspective) {
					val := float64(pc.PointValue()) / 9.0
					if g.Turn == perspective {
						val *= 0.35 // Own turn: can still save/trade it
					}
					hangingVal += val
				}
				if pc.Type == game.Pawn {
					pawnCount++
					pawnProgress += pawnAdvancementRatio(perspective, r, c)
					if isLaneClearAhead(g, perspective, r, c) {
						openPawns += 1.0
					}
				} else if pc.Type == game.Rook || pc.Type == game.Queen {
					heavyCount++
					if isLaneClearAhead(g, perspective, r, c) {
						activeHeavies += 1.0
					}
				}
			} else if !g.AreAllies(perspective, pc.Owner) && pc.Type == game.Pawn {
				adv := pawnAdvancementRatio(pc.Owner, r, c)
				if adv >= 0.65 && adv > maxEnemyPromo {
					maxEnemyPromo = adv
				}
			}
		}
	}
	feats[37] = math.Min(2.0, hangingVal)
	if pawnCount > 0 {
		feats[38] = pawnProgress / float64(pawnCount)
		feats[45] = openPawns / float64(pawnCount)
	}
	feats[40] = maxEnemyPromo
	feats[41] = math.Min(1.0, kingShield/6.0)
	feats[42] = math.Min(1.0, kingDanger/6.0)

	// Feature 43: Score lead vs highest-scoring active opponent
	// Feature 44: Own material advantage vs mean active opponent material
	maxOppScore := -999999
	var oppMatSum float64
	var oppCount int
	for rel := 1; rel < game.PlayerCount; rel++ {
		p := relSeats[rel]
		if g.IsGray(p) || g.AreAllies(perspective, p) {
			continue
		}
		if g.Scores[p] > maxOppScore {
			maxOppScore = g.Scores[p]
		}
		oppMatSum += seatMaterial[rel]
		oppCount++
	}
	if oppCount > 0 {
		feats[43] = math.Tanh(float64(g.Scores[perspective]-maxOppScore) / 25.0)
		meanOppMat := oppMatSum / float64(oppCount)
		feats[44] = math.Tanh((seatMaterial[0] - meanOppMat) / 12.0)
	}
	if heavyCount > 0 {
		feats[46] = activeHeavies / float64(heavyCount)
	}

	// Feature 47: Active allied/self vs enemy non-king material ratio (normalized)
	feats[47] = math.Tanh((seatMaterial[0] - oppMatSum/3.0) / 15.0)
	// Feature 48: Game phase (1.0 = full opening material, 0.0 = bare kings)
	feats[48] = math.Min(1.0, totalBoardMaterial/156.0)

	// Feature 39: Bias term
	feats[39] = 1.0
	return feats
}

func isLaneClearAhead(g *game.Game, p game.Player, row, col int) bool {
	dr, dc := 0, 0
	switch p {
	case game.Red:
		dr = -1
	case game.Blue:
		dc = 1
	case game.Yellow:
		dr = 1
	case game.Green:
		dc = -1
	}
	for step := 1; step <= 4; step++ {
		nr, nc := row+dr*step, col+dc*step
		if !game.IsValidSquare(nr, nc) {
			break
		}
		pc := g.Board[nr][nc]
		if !pc.IsEmpty() && pc.Owner == p && pc.Type == game.Pawn {
			return false
		}
	}
	return true
}

func pawnAdvancementRatio(p game.Player, row, col int) float64 {
	var dist int
	switch p {
	case game.Red:
		dist = 12 - row
	case game.Blue:
		dist = col - 1
	case game.Yellow:
		dist = row - 1
	case game.Green:
		dist = 12 - col
	}
	if dist < 0 {
		dist = 0
	}
	if dist > 6 {
		dist = 6
	}
	return float64(dist) / 6.0
}

// ExtractMoveFeatures extracts heuristic/policy features for a candidate move in g.
func ExtractMoveFeatures(g *game.Game, mv game.Move) []float64 {
	feats := make([]float64, MoveFeatureDim)
	if g == nil {
		return feats
	}
	mover := g.Turn
	pc := g.Board[mv.From.Row][mv.From.Col]
	target := g.Board[mv.To.Row][mv.To.Col]

	// 0: Capture value (normalized by 9)
	// 1: Is dead-piece capture
	if !target.IsEmpty() {
		if g.IsGray(target.Owner) {
			feats[1] = 1.0
		} else {
			feats[0] = float64(target.PointValue()) / 9.0
		}
	}

	// 2: Promotion value
	if mv.Promotion != game.Empty {
		feats[2] = float64(game.Piece{Type: mv.Promotion}.PointValue()) / 9.0
	}

	// 3: Center proximity improvement (moving closer to board center 6.5,6.5)
	distFrom := math.Abs(float64(mv.From.Row)-6.5) + math.Abs(float64(mv.From.Col)-6.5)
	distTo := math.Abs(float64(mv.To.Row)-6.5) + math.Abs(float64(mv.To.Col)-6.5)
	feats[3] = math.Tanh((distFrom - distTo) / 4.0)

	// 4: Net material risk if moving onto an attacked square (penalizes Queen/Rook blunders)
	if g.IsSquareAttacked(mv.To, mover) {
		pcVal := float64(pc.PointValue())
		targetVal := 0.0
		if !target.IsEmpty() && !g.IsGray(target.Owner) {
			targetVal = float64(target.PointValue())
		}
		netRisk := pcVal - targetVal
		if netRisk > 0 {
			feats[4] = netRisk / 9.0
		} else {
			feats[4] = 0.15
		}
	}

	// 5: Piece value moving (normalized)
	feats[5] = float64(pc.PointValue()) / 9.0

	// 6: Delivers check, 7: Delivers checkmate
	sim := g.Clone()
	if err := sim.MakeMove(mv); err == nil {
		for opp := game.Player(0); opp < game.PlayerCount; opp++ {
			if opp == mover || g.AreAllies(mover, opp) {
				continue
			}
			if !g.Eliminated[opp] && sim.Eliminated[opp] {
				feats[7] = 1.0
			} else if sim.InCheck(opp) {
				feats[6] = 1.0
			}
		}
	}

	// 8: Is castling
	if pc.Type == game.King {
		dr := int(mv.To.Row) - int(mv.From.Row)
		dc := int(mv.To.Col) - int(mv.From.Col)
		if dr == 2 || dr == -2 || dc == 2 || dc == -2 {
			feats[8] = 1.0
		}
	}

	// 9: Bias
	feats[9] = 1.0

	// 10: Captures an advanced enemy pawn (>= 4 steps toward promotion)
	if !target.IsEmpty() && target.Type == game.Pawn && !g.IsGray(target.Owner) {
		if pawnAdvancementRatio(target.Owner, int(mv.To.Row), int(mv.To.Col)) >= 0.65 {
			feats[10] = 1.0
		}
	}

	// 11: Escapes attack (piece was attacked on From and is safe on To)
	if pc.Type != game.King && g.IsSquareAttacked(mv.From, mover) && !sim.IsSquareAttacked(mv.To, mover) {
		feats[11] = float64(pc.PointValue()) / 9.0
	}

	// 12: Pawn advancement ratio after move
	if pc.Type == game.Pawn {
		feats[12] = pawnAdvancementRatio(mover, int(mv.To.Row), int(mv.To.Col))
	}

	// 13: Develops Knight/Bishop from starting edge toward interior
	if (pc.Type == game.Knight || pc.Type == game.Bishop) && distTo < distFrom {
		feats[13] = 1.0
	}

	// 14: Moves own piece closer to an enemy king or off back rank
	if mv.From.Row == 0 || mv.From.Row == 13 || mv.From.Col == 0 || mv.From.Col == 13 {
		if pc.Type != game.King && pc.Type != game.Rook {
			feats[14] = 1.0
		}
	}
	return feats
}

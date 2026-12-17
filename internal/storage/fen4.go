package storage

import (
	"fmt"
	"strconv"
	"strings"

	"fourpchess/internal/game"
)

// NewGameFromRecord creates the initial *game.Game for rec, honoring StartFEN if set
// (and falling back to standard NewGame(rec.Mode) if StartFEN is empty or "4PC").
func NewGameFromRecord(rec GameRecord) (*game.Game, error) {
	if strings.TrimSpace(rec.StartFEN) == "" || strings.EqualFold(strings.TrimSpace(rec.StartFEN), "4PC") {
		g := game.NewGame(rec.Mode)
		g.DisableAutoDraw = true
		g.AllowResignedSelfCapture = rec.AllowResignedSelfCapture
		return g, nil
	}
	g, err := ParseFEN4(rec.StartFEN, rec.Mode)
	if err != nil {
		return nil, err
	}
	g.DisableAutoDraw = true
	g.AllowResignedSelfCapture = rec.AllowResignedSelfCapture
	return g, nil
}

// ParseFEN4 parses either Chess.com's [FEN "..."] 4PC string or [StartFen4 "..."] comma-separated format.
func ParseFEN4(fen string, mode game.Mode) (*game.Game, error) {
	fen = strings.TrimSpace(fen)
	if fen == "" || strings.EqualFold(fen, "4PC") {
		return game.NewGame(mode), nil
	}
	if strings.Contains(fen, ",") {
		return parseCommaFEN4(fen, mode)
	}
	return parseChessComVariantFEN(fen, mode)
}

func parseChessComVariantFEN(fen string, mode game.Mode) (*game.Game, error) {
	fields := strings.Fields(fen)
	if len(fields) == 0 {
		return nil, fmt.Errorf("empty FEN")
	}
	rows := strings.Split(fields[0], "/")
	if len(rows) != game.BoardSize {
		return nil, fmt.Errorf("expected %d FEN rows, got %d", game.BoardSize, len(rows))
	}

	g := &game.Game{
		Mode:           mode,
		Turn:           game.Red,
		WinnerTeam:     -1,
		PositionCounts: make(map[uint64]int),
	}

	type ownerRegion struct {
		rStart, rEnd int
		cStart, cEnd int
		owner        game.Player
	}
	var regions []ownerRegion

	for r, rowStr := range rows {
		c := 0
		for i := 0; i < len(rowStr); {
			ch := rowStr[i]
			switch {
			case ch == 'X' || ch == 'x':
				c++
				i++
			case ch == ':':
				// Region tag :cols:rows<r|b|y|g> (e.g. :8:2y, :2:8b)
				rest := rowStr[i+1:]
				colon2 := strings.IndexByte(rest, ':')
				if colon2 < 0 {
					return nil, fmt.Errorf("malformed region tag in row %d", r)
				}
				colsSpan, err := strconv.Atoi(rest[:colon2])
				if err != nil {
					return nil, fmt.Errorf("bad region cols in row %d: %w", r, err)
				}
				after := rest[colon2+1:]
				j := 0
				for j < len(after) && after[j] >= '0' && after[j] <= '9' {
					j++
				}
				if j == 0 || j >= len(after) {
					return nil, fmt.Errorf("bad region rows in row %d", r)
				}
				rowsSpan, err := strconv.Atoi(after[:j])
				if err != nil {
					return nil, err
				}
				owner, ok := parseFENColorChar(after[j])
				if !ok {
					return nil, fmt.Errorf("unknown region owner %q in row %d", after[j], r)
				}
				regions = append(regions, ownerRegion{
					rStart: r,
					rEnd:   r + rowsSpan,
					cStart: c,
					cEnd:   c + colsSpan,
					owner:  owner,
				})
				i += 1 + colon2 + 1 + j + 1
			case ch >= '0' && ch <= '9':
				j := i
				for j < len(rowStr) && rowStr[j] >= '0' && rowStr[j] <= '9' {
					j++
				}
				emptyCount, _ := strconv.Atoi(rowStr[i:j])
				c += emptyCount
				i = j
			default:
				// Optional explicit owner prefix ('r','b','y','g') before piece letter
				owner := game.Red
				hasExplicit := false
				if (ch == 'r' || ch == 'b' || ch == 'y' || ch == 'g') && i+1 < len(rowStr) {
					if ow, ok := parseFENColorChar(ch); ok && isFENPieceLetter(rowStr[i+1]) {
						owner = ow
						hasExplicit = true
						i++
						ch = rowStr[i]
					}
				}
				pt, promoted, ok := parseFENPieceChar(ch)
				if !ok {
					return nil, fmt.Errorf("unknown FEN piece %q at (%d,%d)", ch, r, c)
				}
				if !hasExplicit {
					for k := len(regions) - 1; k >= 0; k-- {
						reg := regions[k]
						if r >= reg.rStart && r < reg.rEnd && c >= reg.cStart && c < reg.cEnd {
							owner = reg.owner
							break
						}
					}
				}
				if game.IsValidSquare(r, c) {
					g.Board[r][c] = game.Piece{Type: pt, Owner: owner, Promoted: promoted}
				}
				c++
				i++
			}
		}
	}

	// Parse turn (e.g. ":r" or "r")
	if len(fields) > 1 {
		turnStr := strings.TrimPrefix(fields[1], ":")
		if len(turnStr) > 0 {
			if p, ok := parseFENColorChar(turnStr[0]); ok {
				g.Turn = p
			}
		}
	}

	// Parse castling rights (e.g. "rKrQbKbQyKyQgKgQ")
	if len(fields) > 2 && fields[2] != "-" {
		cs := fields[2]
		for i := 0; i+1 < len(cs); i += 2 {
			p, ok := parseFENColorChar(cs[i])
			if !ok {
				continue
			}
			switch cs[i+1] {
			case 'K':
				g.Castling[p][0] = true
			case 'Q':
				g.Castling[p][1] = true
			}
		}
	}

	g.PositionCounts[g.StateHash()] = 1
	return g, nil
}

func parseCommaFEN4(fen string, mode game.Mode) (*game.Game, error) {
	parts := strings.Split(fen, "-")
	rows := strings.Split(parts[0], "/")
	if len(rows) != game.BoardSize {
		return nil, fmt.Errorf("expected %d StartFen4 rows, got %d", game.BoardSize, len(rows))
	}

	g := &game.Game{
		Mode:           mode,
		Turn:           game.Red,
		WinnerTeam:     -1,
		PositionCounts: make(map[uint64]int),
	}

	for r, rowStr := range rows {
		c := 0
		for _, tok := range strings.Split(rowStr, ",") {
			tok = strings.TrimSpace(tok)
			if tok == "" {
				continue
			}
			if tok == "x" || tok == "X" {
				c++
				continue
			}
			if n, err := strconv.Atoi(tok); err == nil {
				c += n
				continue
			}
			tok = strings.TrimPrefix(tok, "d")
			if len(tok) < 2 {
				return nil, fmt.Errorf("invalid StartFen4 piece %q", tok)
			}
			pIdx, err := strconv.Atoi(tok[:1])
			if err != nil || pIdx < 0 || pIdx >= int(game.PlayerCount) {
				return nil, fmt.Errorf("invalid StartFen4 player %q", tok)
			}
			pt, promoted, ok := parseFENPieceChar(tok[1])
			if !ok {
				return nil, fmt.Errorf("invalid StartFen4 piece type %q", tok)
			}
			if game.IsValidSquare(r, c) {
				g.Board[r][c] = game.Piece{Type: pt, Owner: game.Player(pIdx), Promoted: promoted}
			}
			c++
		}
	}

	if len(parts) > 1 {
		if t, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil && t >= 0 && t < int(game.PlayerCount) {
			g.Turn = game.Player(t)
		}
	}
	if len(parts) > 2 {
		parseBoolArray4(parts[2], &g.Eliminated)
	}
	if len(parts) > 3 {
		var ck [4]bool
		parseBoolArray4(parts[3], &ck)
		for p := 0; p < 4; p++ {
			g.Castling[p][0] = ck[p]
		}
	}
	if len(parts) > 4 {
		var cq [4]bool
		parseBoolArray4(parts[4], &cq)
		for p := 0; p < 4; p++ {
			g.Castling[p][1] = cq[p]
		}
	}
	if len(parts) > 5 {
		parseIntArray4(parts[5], &g.Scores)
	}

	g.PositionCounts[g.StateHash()] = 1
	return g, nil
}

func parseBoolArray4(s string, dst *[4]bool) {
	s = strings.Trim(strings.TrimSpace(s), "[]")
	for i, part := range strings.Split(s, ",") {
		if i >= 4 {
			break
		}
		dst[i] = strings.TrimSpace(part) == "true"
	}
}

func parseIntArray4(s string, dst *[4]int) {
	s = strings.Trim(strings.TrimSpace(s), "[]")
	for i, part := range strings.Split(s, ",") {
		if i >= 4 {
			break
		}
		if v, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
			dst[i] = v
		}
	}
}

func parseFENColorChar(ch byte) (game.Player, bool) {
	switch ch {
	case 'r', 'R':
		return game.Red, true
	case 'b', 'B':
		return game.Blue, true
	case 'y', 'Y':
		return game.Yellow, true
	case 'g', 'G':
		return game.Green, true
	default:
		return 0, false
	}
}

func isFENPieceLetter(ch byte) bool {
	_, _, ok := parseFENPieceChar(ch)
	return ok
}

func parseFENPieceChar(ch byte) (game.PieceType, bool, bool) {
	switch ch {
	case 'P':
		return game.Pawn, false, true
	case 'N':
		return game.Knight, false, true
	case 'B':
		return game.Bishop, false, true
	case 'R':
		return game.Rook, false, true
	case 'Q':
		return game.Queen, false, true
	case 'D':
		return game.Queen, true, true
	case 'K':
		return game.King, false, true
	default:
		return 0, false, false
	}
}

// EncodeVariantFEN4 serializes g into Chess.com's 4PC [FEN "..."] string format.
func EncodeVariantFEN4(g *game.Game) string {
	var rows [game.BoardSize]string
	for r := 0; r < game.BoardSize; r++ {
		var sb strings.Builder
		empty := 0
		flushEmpty := func() {
			if empty > 0 {
				sb.WriteString(strconv.Itoa(empty))
				empty = 0
			}
		}
		for c := 0; c < game.BoardSize; c++ {
			if !game.IsValidSquare(r, c) {
				flushEmpty()
				sb.WriteByte('X')
				continue
			}
			pc := g.Board[r][c]
			if pc.IsEmpty() {
				empty++
				continue
			}
			flushEmpty()
			sb.WriteByte(fenColorByte(pc.Owner))
			sb.WriteByte(fenPieceByte(pc.Type, pc.Promoted))
		}
		flushEmpty()
		rows[r] = sb.String()
	}

	var castle strings.Builder
	for p := game.Player(0); p < game.PlayerCount; p++ {
		cb := fenColorByte(p)
		if g.Castling[p][0] {
			castle.WriteByte(cb)
			castle.WriteByte('K')
		}
		if g.Castling[p][1] {
			castle.WriteByte(cb)
			castle.WriteByte('Q')
		}
	}
	castleStr := castle.String()
	if castleStr == "" {
		castleStr = "-"
	}
	return fmt.Sprintf("%s :%c %s - 0 1", strings.Join(rows[:], "/"), fenColorByte(g.Turn), castleStr)
}

func fenColorByte(p game.Player) byte {
	switch p {
	case game.Red:
		return 'r'
	case game.Blue:
		return 'b'
	case game.Yellow:
		return 'y'
	case game.Green:
		return 'g'
	default:
		return 'r'
	}
}

func fenPieceByte(pt game.PieceType, promoted bool) byte {
	switch pt {
	case game.Pawn:
		return 'P'
	case game.Knight:
		return 'N'
	case game.Bishop:
		return 'B'
	case game.Rook:
		return 'R'
	case game.Queen:
		if promoted {
			return 'D'
		}
		return 'Q'
	case game.King:
		return 'K'
	default:
		return 'P'
	}
}

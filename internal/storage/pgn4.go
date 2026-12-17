package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"fourpchess/internal/game"
)

// ParsePGN4 parses either our compact .pgn4 format or Chess.com's native .pgn4 format into a GameRecord.
func ParsePGN4(text string) (GameRecord, error) {
	rec := GameRecord{
		Version: 1,
		Mode:    game.ModeFFA,
		Outcome: Outcome{WinnerTeam: -1},
	}

	var moveLines []string
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			parsePGN4Header(line[1:len(line)-1], &rec)
			continue
		}
		moveLines = append(moveLines, line)
	}

	if isChessComPGN4(text, moveLines) {
		return parseChessComMovetext(rec, strings.Join(moveLines, " "))
	}

	cur, err := NewGameFromRecord(rec)
	if err != nil {
		return GameRecord{}, err
	}
	for _, line := range moveLines {
		for _, tok := range strings.Fields(line) {
			// Skip turn numbers like "1." and result tokens like "0-1-0-0", "*", "1/2-1/2-1/2-1/2"
			if strings.HasSuffix(tok, ".") || tok == "*" || tok == "1/2-1/2-1/2-1/2" || isResultToken(tok) {
				continue
			}
			player, mv, isResign, err := parsePGN4MoveToken(tok)
			if err != nil {
				return GameRecord{}, fmt.Errorf("parse pgn4 token %q: %w", tok, err)
			}
			if isResign {
				cur.Resign(player)
				rec.Moves = append(rec.Moves, MoveRecord{
					Ply:      cur.Ply,
					Player:   player,
					IsResign: true,
					Notation: "resign",
					Scores:   cur.Scores,
				})
				continue
			}
			// Sync skipped players as resigned (if a player resigned mid-game in PGN4)
			for cur.Turn != player {
				skipped := cur.Turn
				cur.Resign(skipped)
				cur.Turn = skipped.Next()
				for cur.Eliminated[cur.Turn] && cur.Turn != player {
					cur.Turn = cur.Turn.Next()
				}
			}
			if err := cur.MakeMove(mv); err != nil {
				return GameRecord{}, fmt.Errorf("replay pgn4 token %q at ply %d: %w", tok, len(rec.Moves)+1, err)
			}
			rec.Moves = append(rec.Moves, MoveRecord{
				Ply:      cur.Ply,
				Player:   player,
				Move:     mv,
				Notation: mv.Algebraic(),
				Scores:   cur.Scores,
			})
		}
	}

	return finalizeParsedRecord(rec, cur), nil
}

func parseChessComMovetext(rec GameRecord, movetext string) (GameRecord, error) {
	// Strip { ... } comments (dates, clocks)
	cleaned := stripBracedComments(movetext)
	rec.AllowResignedSelfCapture = true

	cur, err := NewGameFromRecord(rec)
	if err != nil {
		return GameRecord{}, err
	}

	advancePastEliminated := func(from game.Player) {
		if cur.GameOver {
			return
		}
		for step := 1; step <= game.PlayerCount; step++ {
			next := game.Player((int(from) + step) % game.PlayerCount)
			if !cur.Eliminated[next] {
				cur.Turn = next
				return
			}
		}
	}

	for _, tok := range strings.Fields(cleaned) {
		if tok == ".." || tok == "..." || strings.HasSuffix(tok, ".") || tok == "*" || tok == "1/2-1/2-1/2-1/2" || isResultToken(tok) || strings.HasPrefix(tok, "$") {
			continue
		}

		// Handle standalone Chess.com resign/timeout ("R" or "T") and stalemate ("S") tokens
		if tok == "R" || tok == "T" {
			player := cur.Turn
			cur.Resign(player)
			rec.Moves = append(rec.Moves, MoveRecord{
				Ply:      cur.Ply,
				Player:   player,
				IsResign: true,
				Notation: "resign",
				Scores:   cur.Scores,
			})
			advancePastEliminated(player)
			continue
		}
		if tok == "S" {
			// advanceTurnAndCheckEnd after the previous move usually already detected 0 legal moves
			// and eliminated the stalemated player, advancing cur.Turn to the next player.
			// Only eliminate cur.Turn if it actually has 0 legal moves (e.g. after standalone R/T).
			if !cur.GameOver && len(cur.LegalMovesFor(cur.Turn)) == 0 {
				player := cur.Turn
				cur.Eliminated[player] = true
				cur.EnPassant[player] = nil
				rec.Moves = append(rec.Moves, MoveRecord{
					Ply:      cur.Ply,
					Player:   player,
					IsResign: true,
					Notation: "stalemate",
					Scores:   cur.Scores,
				})
				advancePastEliminated(player)
			}
			continue
		}

		// Check if resign/timeout prefix ("R&" or "T&") is attached before a zombie king move (e.g. "R&Kh2", "T&Kg3")
		player := cur.Turn
		moveTok := tok
		if strings.HasPrefix(moveTok, "R&") || strings.HasPrefix(moveTok, "T&") {
			moveTok = moveTok[2:]
			cur.Resign(player)
			rec.Moves = append(rec.Moves, MoveRecord{
				Ply:      cur.Ply,
				Player:   player,
				IsResign: true,
				Notation: "resign",
				Scores:   cur.Scores,
			})
			if cur.GameOver || cur.Eliminated[player] {
				continue
			}
		}

		// Check if resign/timeout suffix ('R' or 'T') is attached to the end of the move token (e.g. "Kg13-h12R", "O-OR", "Kn8-n7T")
		var postAction byte
		if strings.HasSuffix(moveTok, "R") || strings.HasSuffix(moveTok, "T") {
			postAction = moveTok[len(moveTok)-1]
			moveTok = moveTok[:len(moveTok)-1]
		}

		mv, err := parseChessComMove(cur, player, moveTok)
		if err != nil {
			return GameRecord{}, fmt.Errorf("parse chess.com token %q at ply %d (%s): %w", tok, len(rec.Moves)+1, player, err)
		}
		if err := cur.MakeMove(mv); err != nil {
			return GameRecord{}, fmt.Errorf("replay chess.com token %q at ply %d (%s): %w", tok, len(rec.Moves)+1, player, err)
		}

		// Chess.com evaluates checkmate (#) immediately on the move
		isCheckmate := strings.Contains(moveTok, "#")
		if isCheckmate && !cur.GameOver {
			for opp := game.Player(0); opp < game.PlayerCount; opp++ {
				if opp != player && !cur.Eliminated[opp] && cur.InCheck(opp) && len(cur.LegalMovesFor(opp)) == 0 {
					cur.Eliminated[opp] = true
					cur.EnPassant[opp] = nil
					if cur.Turn == opp {
						advancePastEliminated(opp)
					}
				}
			}
		}

		resignAfter := postAction == 'R' || postAction == 'T'
		rec.Moves = append(rec.Moves, MoveRecord{
			Ply:         cur.Ply,
			Player:      player,
			Move:        mv,
			IsCheckmate: isCheckmate,
			ResignAfter: resignAfter,
			Notation:    mv.Algebraic(),
			Scores:      cur.Scores,
		})

		if resignAfter && !cur.GameOver {
			cur.Resign(player)
		}
	}

	return finalizeParsedRecord(rec, cur), nil
}

func isChessComPGN4(text string, moveLines []string) bool {
	if strings.Contains(text, "[GameNr ") ||
		strings.Contains(text, "[StartFen4 ") ||
		strings.Contains(text, "[FEN ") ||
		strings.Contains(text, "[RuleVariants ") ||
		strings.Contains(text, "[Site \"www.chess.com") ||
		strings.Contains(text, "[RedElo ") ||
		strings.Contains(text, "[Variant \"FFA\"") ||
		strings.Contains(text, "[Variant \"Teams\"") ||
		strings.Contains(text, "..") {
		return true
	}
	cleaned := stripBracedComments(strings.Join(moveLines, " "))
	for _, tok := range strings.Fields(cleaned) {
		if strings.HasSuffix(tok, ".") || tok == "*" || tok == "1/2-1/2-1/2-1/2" || isResultToken(tok) || strings.HasPrefix(tok, "$") {
			continue
		}
		// Compact native PGN4 always prefixes moves with R:, B:, Y:, or G:.
		if len(tok) >= 2 && tok[1] == ':' && (tok[0] == 'R' || tok[0] == 'B' || tok[0] == 'Y' || tok[0] == 'G') {
			return false
		}
		return true
	}
	return false
}

func stripBracedComments(s string) string {
	var sb strings.Builder
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				sb.WriteByte(s[i])
			}
		}
	}
	return sb.String()
}

func parseChessComMove(g *game.Game, p game.Player, tok string) (game.Move, error) {
	s := strings.TrimRight(tok, "+#?!")
	if s == "O-O" || s == "0-0" || s == "O-O-O" || s == "0-0-0" {
		queenside := s == "O-O-O" || s == "0-0-0"
		for _, mv := range g.LegalMovesFor(p) {
			pc := g.Board[mv.From.Row][mv.From.Col]
			if pc.Type != game.King {
				continue
			}
			dr := absDiff(mv.To.Row, mv.From.Row)
			dc := absDiff(mv.To.Col, mv.From.Col)
			if dr != 2 && dc != 2 {
				continue
			}
			// Match kingside vs queenside by checking rook distance
			if isCastlingQueenside(p, mv) == queenside {
				return mv, nil
			}
		}
		return game.Move{}, fmt.Errorf("castling %s not legal", s)
	}

	var promo game.PieceType
	if eq := strings.IndexByte(s, '='); eq >= 0 {
		pStr := s[eq+1:]
		s = s[:eq]
		switch pStr {
		case "Q", "D":
			promo = game.Queen
		case "R":
			promo = game.Rook
		case "B":
			promo = game.Bishop
		case "N":
			promo = game.Knight
		default:
			return game.Move{}, fmt.Errorf("unknown promotion %q", pStr)
		}
	}

	// Strip leading piece letter if uppercase (K, Q, D, R, B, N)
	pieceType := game.Pawn
	hasPieceLetter := false
	var origPieceChar byte
	if len(s) > 0 && s[0] >= 'A' && s[0] <= 'Z' {
		hasPieceLetter = true
		origPieceChar = s[0]
		switch s[0] {
		case 'K':
			pieceType = game.King
		case 'Q', 'D':
			pieceType = game.Queen
		case 'R':
			pieceType = game.Rook
		case 'B':
			pieceType = game.Bishop
		case 'N':
			pieceType = game.Knight
		default:
			return game.Move{}, fmt.Errorf("unknown piece %q in %q", s[0], tok)
		}
		s = s[1:]
	}

	// Try full-coordinate format first when '-' or 'x' separates two valid squares (e.g., "h2-h4", "j10xd4", "m5xBi1").
	if sepIdx := strings.IndexAny(s, "-x"); sepIdx >= 0 {
		fromStr := s[:sepIdx]
		toStr := s[sepIdx+1:]
		if len(toStr) > 0 && toStr[0] >= 'A' && toStr[0] <= 'Z' {
			toStr = toStr[1:] // Strip captured piece letter like "xBi1" -> "i1"
		}
		if from, err1 := parseCoordAlgebraic(fromStr); err1 == nil {
			if to, err2 := parseCoordAlgebraic(toStr); err2 == nil {
				return game.Move{From: from, To: to, Promotion: promo}, nil
			}
		}
	}

	return parseChessComSAN(g, p, s, pieceType, hasPieceLetter, origPieceChar, promo, tok)
}

func parseChessComSAN(g *game.Game, p game.Player, s string, pieceType game.PieceType, hasPieceLetter bool, origPieceChar byte, promo game.PieceType, origTok string) (game.Move, error) {
	isCapture := strings.ContainsRune(s, 'x')
	clean := strings.ReplaceAll(s, "x", "")
	if len(clean) < 2 {
		return game.Move{}, fmt.Errorf("invalid SAN %q", origTok)
	}

	// Parse trailing destination square: [a-n][1-14]
	digitStart := len(clean)
	for digitStart > 0 && clean[digitStart-1] >= '0' && clean[digitStart-1] <= '9' {
		digitStart--
	}
	if digitStart == 0 || digitStart == len(clean) {
		return game.Move{}, fmt.Errorf("missing destination square in %q", origTok)
	}
	fileIdx := digitStart - 1
	to, err := parseCoordAlgebraic(clean[fileIdx:])
	if err != nil {
		return game.Move{}, fmt.Errorf("destination in %q: %w", origTok, err)
	}
	disambig := clean[:fileIdx]

	var matches []game.Move
	for _, mv := range g.LegalMovesFor(p) {
		if mv.To != to {
			continue
		}
		pc := g.Board[mv.From.Row][mv.From.Col]
		if hasPieceLetter {
			if pc.Type != pieceType {
				continue
			}
		} else if pc.Type != game.Pawn {
			continue
		}
		if promo != 0 && mv.Promotion != promo {
			continue
		}
		if promo == 0 && mv.Promotion != 0 {
			continue
		}
		if disambig != "" && !matchesDisambig(mv.From, disambig) {
			continue
		}
		matches = append(matches, mv)
	}

	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 && (origPieceChar == 'Q' || origPieceChar == 'D') {
		wantPromoted := origPieceChar == 'D'
		var filtered []game.Move
		for _, mv := range matches {
			if g.Board[mv.From.Row][mv.From.Col].Promoted == wantPromoted {
				filtered = append(filtered, mv)
			}
		}
		if len(filtered) == 1 {
			return filtered[0], nil
		}
		if len(filtered) > 0 {
			matches = filtered
		}
	}
	if len(matches) > 1 && isCapture {
		for _, mv := range matches {
			if !g.Board[mv.To.Row][mv.To.Col].IsEmpty() {
				return mv, nil
			}
		}
	}
	if len(matches) > 0 {
		return matches[0], nil
	}
	return game.Move{}, fmt.Errorf("no legal move matching %q for %s", origTok, p)
}

func matchesDisambig(from game.Coord, disambig string) bool {
	if len(disambig) == 1 && disambig[0] >= 'a' && disambig[0] <= 'n' {
		return int(from.Col) == int(disambig[0]-'a')
	}
	if rank, err := strconv.Atoi(disambig); err == nil {
		return 14-int(from.Row) == rank
	}
	if sq, err := parseCoordAlgebraic(disambig); err == nil {
		return from == sq
	}
	return false
}

func absDiff(a, b int8) int8 {
	if a > b {
		return a - b
	}
	return b - a
}

func isCastlingQueenside(p game.Player, mv game.Move) bool {
	switch p {
	case game.Red:
		return mv.To.Col < mv.From.Col
	case game.Blue:
		return mv.To.Row < mv.From.Row
	case game.Yellow:
		return mv.To.Col > mv.From.Col
	case game.Green:
		return mv.To.Row > mv.From.Row
	default:
		return false
	}
}

func finalizeParsedRecord(rec GameRecord, cur *game.Game) GameRecord {
	hasHeaderScores := rec.Scores != [4]int{}
	if !hasHeaderScores {
		rec.Scores = cur.Scores
		if cur.GameOver {
			rec.Outcome = Outcome{
				GameOver:   cur.GameOver,
				IsDraw:     cur.IsDraw,
				HasWinner:  cur.HasWinner,
				Winner:     cur.Winner,
				WinnerTeam: cur.WinnerTeam,
			}
		}
	} else if !rec.Outcome.GameOver && cur.GameOver {
		rec.Outcome = Outcome{
			GameOver:   cur.GameOver,
			IsDraw:     cur.IsDraw,
			HasWinner:  cur.HasWinner,
			Winner:     cur.Winner,
			WinnerTeam: cur.WinnerTeam,
		}
	}
	if rec.Mode == game.ModeFFA && rec.Outcome.GameOver && rec.Outcome.IsDraw {
		// Adjudicate legacy FFA repetition/draw headers by highest score when a strict leader exists.
		bestScore := -1
		bestPlayer := game.Red
		tie := false
		for p := game.Player(0); p < game.PlayerCount; p++ {
			if rec.Scores[p] > bestScore {
				bestScore = rec.Scores[p]
				bestPlayer = p
				tie = false
			} else if rec.Scores[p] == bestScore {
				tie = true
			}
		}
		if !tie {
			rec.Outcome.IsDraw = false
			rec.Outcome.HasWinner = true
			rec.Outcome.Winner = bestPlayer
		}
	}
	return rec
}

// ChessComArchiveItem matches the JSON object inside Chess.com's `archive_game` WebSocket payload.
type ChessComArchiveItem struct {
	GameNr int    `json:"gameNr"`
	PGN4   string `json:"pgn4"`
}

// ParseArchiveOrRecordJSON parses either a native GameRecord JSON, a ChessComArchiveItem JSON,
// or a Chess.com WebSocket archive_game envelope JSON.
func ParseArchiveOrRecordJSON(text string) (GameRecord, error) {
	if rec, err := ReadGameRecord(strings.NewReader(text)); err == nil && len(rec.Moves) > 0 {
		return rec, nil
	}
	var item ChessComArchiveItem
	if err := json.Unmarshal([]byte(text), &item); err == nil && strings.TrimSpace(item.PGN4) != "" {
		return ParsePGN4(item.PGN4)
	}
	var envelope struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal([]byte(text), &envelope); err == nil && strings.TrimSpace(envelope.Data) != "" {
		if err := json.Unmarshal([]byte(envelope.Data), &item); err == nil && strings.TrimSpace(item.PGN4) != "" {
			return ParsePGN4(item.PGN4)
		}
	}
	return ReadGameRecord(strings.NewReader(text))
}

// LoadArchiveBundleJSON loads a JSON array of ChessComArchiveItem (or raw pgn4 strings) exported from the browser.
func LoadArchiveBundleJSON(path string) ([]GameRecord, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var items []ChessComArchiveItem
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, err
	}
	records := make([]GameRecord, 0, len(items))
	for _, it := range items {
		if strings.TrimSpace(it.PGN4) == "" {
			continue
		}
		rec, err := ParsePGN4(it.PGN4)
		if err != nil {
			continue
		}
		records = append(records, rec)
	}
	return records, nil
}

// LoadPGN4File reads and parses a .pgn4 file from path.
func LoadPGN4File(path string) (GameRecord, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return GameRecord{}, err
	}
	return ParsePGN4(string(data))
}

func parsePGN4Header(inner string, rec *GameRecord) {
	sp := strings.IndexByte(inner, ' ')
	if sp < 0 {
		return
	}
	key := inner[:sp]
	val := strings.TrimSpace(inner[sp+1:])
	val = strings.Trim(val, "\"")

	switch key {
	case "Mode", "Variant":
		if strings.Contains(strings.ToLower(val), "team") {
			rec.Mode = game.ModeTeams
		} else {
			rec.Mode = game.ModeFFA
		}
	case "TimeControl":
		rec.TimeControl = val
	case "FEN", "StartFen4":
		if val != "" && !strings.EqualFold(val, "4PC") {
			rec.StartFEN = val
		}
	case "Red":
		rec.Seats[game.Red] = val
	case "Blue":
		rec.Seats[game.Blue] = val
	case "Yellow":
		rec.Seats[game.Yellow] = val
	case "Green":
		rec.Seats[game.Green] = val
	case "Scores":
		// Format: "R:55 B:86 Y:15 G:31"
		for _, part := range strings.Fields(val) {
			if len(part) < 3 || part[1] != ':' {
				continue
			}
			sc, err := strconv.Atoi(part[2:])
			if err != nil {
				continue
			}
			switch part[0] {
			case 'R':
				rec.Scores[game.Red] = sc
			case 'B':
				rec.Scores[game.Blue] = sc
			case 'Y':
				rec.Scores[game.Yellow] = sc
			case 'G':
				rec.Scores[game.Green] = sc
			}
		}
	case "Result":
		switch val {
		case "*":
			// In progress / incomplete
		case "1/2-1/2-1/2-1/2":
			rec.Outcome.GameOver = true
			rec.Outcome.IsDraw = true
		case "1-0-1-0":
			rec.Outcome.GameOver = true
			rec.Outcome.HasWinner = true
			rec.Outcome.WinnerTeam = 0
		case "0-1-0-1":
			rec.Outcome.GameOver = true
			rec.Outcome.HasWinner = true
			rec.Outcome.WinnerTeam = 1
		default:
			parts := strings.Split(val, "-")
			if len(parts) == 4 && isResultToken(val) {
				for i, p := range parts {
					if p == "1" {
						rec.Outcome.GameOver = true
						rec.Outcome.HasWinner = true
						rec.Outcome.Winner = game.Player(i)
						break
					}
				}
				return
			}
			// Chess.com Result format: "NlK035: 50 - Golias64: 50 - Asher1118: 10 - UsagiUsuario: 54"
			scoreParts := strings.Split(val, " - ")
			if len(scoreParts) == 4 {
				bestScore := -1
				bestPlayer := game.Red
				tie := false
				for i, spPart := range scoreParts {
					colon := strings.LastIndexByte(spPart, ':')
					if colon < 0 {
						continue
					}
					sc, err := strconv.Atoi(strings.TrimSpace(spPart[colon+1:]))
					if err != nil {
						continue
					}
					rec.Scores[i] = sc
					if sc > bestScore {
						bestScore = sc
						bestPlayer = game.Player(i)
						tie = false
					} else if sc == bestScore {
						tie = true
					}
				}
				rec.Outcome.GameOver = true
				if tie {
					rec.Outcome.IsDraw = true
				} else {
					rec.Outcome.HasWinner = true
					rec.Outcome.Winner = bestPlayer
				}
			}
		}
	}
}

func isResultToken(tok string) bool {
	parts := strings.Split(tok, "-")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if p == "1/2" {
			continue
		}
		if _, err := strconv.Atoi(p); err != nil {
			return false
		}
	}
	return true
}

func parsePGN4MoveToken(tok string) (game.Player, game.Move, bool, error) {
	colon := strings.IndexByte(tok, ':')
	if colon != 1 {
		return 0, game.Move{}, false, fmt.Errorf("missing player prefix")
	}
	var p game.Player
	switch tok[0] {
	case 'R':
		p = game.Red
	case 'B':
		p = game.Blue
	case 'Y':
		p = game.Yellow
	case 'G':
		p = game.Green
	default:
		return 0, game.Move{}, false, fmt.Errorf("unknown player %q", tok[0])
	}

	mvStr := tok[2:]
	if strings.EqualFold(mvStr, "resign") {
		return p, game.Move{}, true, nil
	}
	var promo game.PieceType
	if eq := strings.IndexByte(mvStr, '='); eq >= 0 {
		promoStr := mvStr[eq+1:]
		mvStr = mvStr[:eq]
		switch promoStr {
		case "Q", "D":
			promo = game.Queen
		case "R":
			promo = game.Rook
		case "B":
			promo = game.Bishop
		case "N":
			promo = game.Knight
		default:
			return 0, game.Move{}, false, fmt.Errorf("unknown promotion %q", promoStr)
		}
	}

	dash := strings.IndexByte(mvStr, '-')
	if dash < 0 {
		return 0, game.Move{}, false, fmt.Errorf("missing '-' in move %q", mvStr)
	}
	from, err := parseCoordAlgebraic(mvStr[:dash])
	if err != nil {
		return 0, game.Move{}, false, err
	}
	to, err := parseCoordAlgebraic(mvStr[dash+1:])
	if err != nil {
		return 0, game.Move{}, false, err
	}
	return p, game.Move{From: from, To: to, Promotion: promo}, false, nil
}

func parseCoordAlgebraic(s string) (game.Coord, error) {
	if len(s) < 2 {
		return game.Coord{}, fmt.Errorf("invalid square %q", s)
	}
	col := int(s[0] - 'a')
	rank, err := strconv.Atoi(s[1:])
	if err != nil {
		return game.Coord{}, fmt.Errorf("invalid rank in %q", s)
	}
	row := game.BoardSize - rank
	if !game.IsValidSquare(row, col) {
		return game.Coord{}, fmt.Errorf("out-of-bounds square %q", s)
	}
	return game.Coord{Row: int8(row), Col: int8(col)}, nil
}

package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

type analysisTab uint8

const (
	tabReplays analysisTab = iota
	tabMoves
	tabReview
	tabOpenings
)

// analysisState holds the loaded game and viewer position.
type analysisState struct {
	rec                 storage.GameRecord
	snapshots           []*game.Game // snapshots[i] = board state after move i (snapshots[0] = initial)
	curPly              int
	filename            string
	statusMsg           string
	pathInput           string
	pathCursor          int
	moveListOffset      int // first visible move index in the move list panel
	replayList          []storage.ReplayEntry
	replayMatches       []storage.ReplayEntry
	replayListOffset    int
	replayQuery         string
	replaySearchFocused bool
	loaded              bool
	activeTab           analysisTab
	pasteModalOpen      bool
	pasteText           string
	pasteError          string
	anim                moveAnim

	reviewMu       sync.Mutex
	reviewRunning  bool
	reviewDone     bool
	reviewRecorded bool
	reviewProgress int
	reviewTotal    int
	review         bot.GameReview

	openingMu      sync.Mutex
	openingLoading bool
	openingBook    *bot.OpeningBook
	openingOffset  int

	inVariation     bool
	varBasePly      int
	varMoves        []game.Move
	varSnaps        []*game.Game
	varCurPly       int
	varHasSel       bool
	varSelSq        game.Coord
	varLegalFromSel []game.Move
	varDragging     bool

	varEvalMu      sync.Mutex
	varEvalRunning bool
	varEvalDone    bool
	varEvalSeq     int
	varEvalValue   float64
	varEvalBest    game.Move
	varEvalHasBest bool
	varEvalTurn    game.Player
}

func drawWrappedText(text string, x, y int32, maxChars, fontSize, maxLines int, col rl.Color) {
	words := strings.Fields(text)
	var lines []string
	cur := ""
	for _, w := range words {
		if cur == "" {
			cur = w
		} else if len(cur)+1+len(w) <= maxChars {
			cur += " " + w
		} else {
			lines = append(lines, cur)
			cur = w
		}
		if len(lines) >= maxLines {
			break
		}
	}
	if cur != "" && len(lines) < maxLines {
		lines = append(lines, cur)
	}
	for i, ln := range lines {
		if i == maxLines-1 && len(ln) > maxChars {
			ln = ln[:maxChars-3] + "..."
		}
		drawText(ln, x, y+int32(i*(fontSize+2)), int32(fontSize), col)
	}
}

func (a *App) analysisExportRecord() storage.GameRecord {
	if !a.analysis.inVariation || len(a.analysis.varMoves) == 0 {
		return a.analysis.rec
	}
	rec := a.analysis.rec
	basePly := a.analysis.varBasePly
	if basePly < 0 {
		basePly = 0
	}
	if basePly > len(rec.Moves) {
		basePly = len(rec.Moves)
	}
	moves := make([]storage.MoveRecord, 0, basePly+a.analysis.varCurPly)
	moves = append(moves, rec.Moves[:basePly]...)
	for i := 0; i < a.analysis.varCurPly && i < len(a.analysis.varMoves) && i+1 < len(a.analysis.varSnaps); i++ {
		prev := a.analysis.varSnaps[i]
		after := a.analysis.varSnaps[i+1]
		mv := a.analysis.varMoves[i]
		moves = append(moves, storage.MoveRecord{
			Ply:      basePly + i + 1,
			Player:   prev.Turn,
			Move:     mv,
			Notation: mv.Algebraic(),
			Scores:   after.Scores,
		})
	}
	rec.Moves = moves
	if cur, _, _ := a.currentAnalysisGame(); cur != nil {
		rec.Scores = cur.Scores
		rec.Outcome = storage.Outcome{
			GameOver:   cur.GameOver,
			IsDraw:     cur.IsDraw,
			HasWinner:  cur.HasWinner,
			Winner:     cur.Winner,
			WinnerTeam: cur.WinnerTeam,
		}
	}
	return rec
}

func (a *App) copyAnalysisFEN4() {
	g, _, _ := a.currentAnalysisGame()
	if g == nil {
		a.analysis.statusMsg = "No board position to export"
		return
	}
	fen := storage.EncodeVariantFEN4(g)
	rl.SetClipboardText(fmt.Sprintf("[FEN %q]", fen))
	a.analysis.statusMsg = "Copied FEN4 to clipboard!"
}

func (a *App) copyAnalysisPGN4() {
	if !a.analysis.loaded && !a.analysis.inVariation {
		a.analysis.statusMsg = "No game loaded to export"
		return
	}
	pgn := storage.ExportPGN4(a.analysisExportRecord())
	rl.SetClipboardText(pgn)
	a.analysis.statusMsg = "Copied PGN4 to clipboard!"
}

func (a *App) saveAnalysisPositionAsPuzzle() {
	g, _, _ := a.currentAnalysisGame()
	if g == nil || g.GameOver {
		a.analysis.statusMsg = "No active position to save as puzzle"
		return
	}

	var bestMove game.Move
	hasBest := false

	if a.analysis.inVariation {
		a.analysis.varEvalMu.Lock()
		if a.analysis.varEvalDone && a.analysis.varEvalHasBest {
			bestMove = a.analysis.varEvalBest
			hasBest = true
		}
		a.analysis.varEvalMu.Unlock()
	} else {
		a.analysis.reviewMu.Lock()
		if a.analysis.reviewDone && a.analysis.curPly < len(a.analysis.review.Moves) && a.analysis.review.Moves[a.analysis.curPly].HasBest {
			bestMove = a.analysis.review.Moves[a.analysis.curPly].BestMove
			hasBest = true
		}
		a.analysis.reviewMu.Unlock()
	}

	if !hasBest {
		model := bot.LoadReviewModel()
		b := bot.NewMCTSBot(model.Clone(), bot.MCTSConfig{Iterations: 64, ExplorationC: 1.4}, int64(a.analysis.curPly+1)*97+13)
		mv, err := b.ChooseMove(g)
		if err != nil {
			a.analysis.statusMsg = "No legal moves to save as puzzle"
			return
		}
		bestMove = mv
	}

	kind := bot.PuzzleBestMove
	after := g.Clone()
	if err := after.MakeMove(bestMove); err == nil {
		for p := game.Player(0); p < game.PlayerCount; p++ {
			if p != g.Turn && !g.Eliminated[p] && after.Eliminated[p] {
				kind = bot.PuzzleCheckmate
				break
			}
		}
	}

	src := a.analysis.filename
	if src == "" {
		src = "Analysis Board"
	}
	ply := a.analysis.curPly
	if a.analysis.inVariation {
		ply = a.analysis.varBasePly + a.analysis.varCurPly
	}
	pz := bot.Puzzle{
		ID:         fmt.Sprintf("custom-%d-%s", ply, bestMove.Algebraic()),
		Title:      fmt.Sprintf("Saved Drill (%s)", src),
		Kind:       kind,
		SourceFile: src,
		Ply:        ply,
		SideToMove: g.Turn,
		Position:   g.Clone(),
		Solutions:  []game.Move{bestMove},
		BestNote:   bestMove.Algebraic(),
		Hint:       fmt.Sprintf("Find the strongest move for %s.", g.Turn),
	}
	if err := bot.AppendCustomPuzzle(bot.DefaultCustomPuzzlesPath, pz); err != nil {
		a.analysis.statusMsg = "Save puzzle failed: " + err.Error()
		return
	}
	a.analysis.statusMsg = fmt.Sprintf("Saved puzzle (%s) to %s!", bestMove.Algebraic(), bot.DefaultCustomPuzzlesPath)
}

// loadAnalysisFile detects the file type (or raw JSON/PGN text), loads it, and builds board snapshots.
func (a *App) loadAnalysisFile(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	if strings.HasPrefix(path, "{") || strings.HasPrefix(path, "[") || strings.Contains(path, "\n") {
		a.loadAnalysisPGNText(path, "pasted.pgn4")
		return
	}
	if strings.HasSuffix(strings.ToLower(path), ".review.json") {
		a.loadLLMReviewFile(path)
		return
	}
	ext := strings.ToLower(filepath.Ext(path))
	var rec storage.GameRecord
	var err error
	switch ext {
	case ".pgn4", ".pgn":
		rec, err = storage.LoadPGN4File(path)
	case ".json":
		rec, err = storage.LoadGameRecordFile(path)
	default:
		a.analysis.statusMsg = "Unsupported file type (use .json, .pgn, .pgn4, or .review.json)"
		return
	}
	if err != nil {
		a.analysis.statusMsg = "Load error: " + err.Error()
		return
	}

	a.applyLoadedRecord(rec, filepath.Base(path))
	if rev, err := bot.LoadReviewFile(path + ".review.json"); err == nil && len(rev.Moves) == len(rec.Moves) {
		a.applyLoadedReview(rev, "Loaded LLM review from "+filepath.Base(path)+".review.json")
	}
}

func (a *App) loadLLMReviewFile(path string) {
	if !a.analysis.loaded {
		a.analysis.statusMsg = "Load a game replay first before loading a .review.json"
		return
	}
	rev, err := bot.LoadReviewFile(path)
	if err != nil {
		a.analysis.statusMsg = "Load error: " + err.Error()
		return
	}
	a.applyLoadedReview(rev, "Loaded LLM review: "+filepath.Base(path))
}

func (a *App) applyLoadedReview(rev bot.GameReview, msg string) {
	a.analysis.reviewMu.Lock()
	a.analysis.review = rev
	a.analysis.reviewRunning = false
	a.analysis.reviewDone = true
	a.analysis.reviewRecorded = false
	a.analysis.reviewProgress = len(rev.Moves)
	a.analysis.reviewTotal = len(rev.Moves)
	a.analysis.reviewMu.Unlock()
	a.analysis.activeTab = tabReview
	if msg != "" {
		a.analysis.statusMsg = msg
	}
}

// loadAnalysisPGNText parses raw PGN4 or JSON text (e.g. from clipboard or paste modal) and loads it.
func (a *App) loadAnalysisPGNText(text string, label string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		a.analysis.statusMsg = "No text to load"
		return false
	}
	var rec storage.GameRecord
	var err error
	if strings.HasPrefix(text, "{") {
		if a.analysis.loaded && strings.Contains(text, "\"rank_counts\"") {
			if rev, revErr := bot.ParseReviewJSON([]byte(text)); revErr == nil && len(rev.Moves) > 0 {
				a.applyLoadedReview(rev, "Loaded pasted LLM review")
				return true
			}
		}
		rec, err = storage.ParseArchiveOrRecordJSON(text)
		if label == "pasted.pgn4" || label == "clipboard.pgn4" {
			label = "pasted.json"
		}
	} else {
		rec, err = storage.ParsePGN4(text)
	}
	if err != nil {
		a.analysis.statusMsg = "Load error: " + err.Error()
		return false
	}
	a.applyLoadedRecord(rec, label)
	return true
}

func (a *App) applyLoadedRecord(rec storage.GameRecord, label string) {
	snaps, err := bot.BuildSnapshotsFromRecord(rec)
	if err != nil {
		a.analysis.statusMsg = "Partial replay: " + err.Error()
	} else {
		a.analysis.statusMsg = fmt.Sprintf("Loaded %d plies — use <- -> to navigate", len(rec.Moves))
	}

	a.exitAnalysisVariation()
	a.analysis.rec = rec
	a.analysis.snapshots = snaps
	a.analysis.curPly = 0
	a.analysis.moveListOffset = 0
	a.analysis.filename = label
	a.analysis.loaded = true
	a.analysis.replaySearchFocused = false
	if a.analysis.activeTab == tabReplays {
		a.analysis.activeTab = tabMoves
	}

	a.analysis.reviewMu.Lock()
	a.analysis.reviewRunning = false
	a.analysis.reviewDone = false
	a.analysis.reviewRecorded = false
	a.analysis.reviewProgress = 0
	a.analysis.reviewTotal = len(rec.Moves)
	a.analysis.review = bot.GameReview{}
	a.analysis.reviewMu.Unlock()
}

// startGameReview launches the AI move review in a background goroutine.
func (a *App) startGameReview() {
	if !a.analysis.loaded || len(a.analysis.rec.Moves) == 0 {
		return
	}
	a.analysis.reviewMu.Lock()
	if a.analysis.reviewRunning {
		a.analysis.reviewMu.Unlock()
		return
	}
	a.analysis.reviewRunning = true
	a.analysis.reviewDone = false
	a.analysis.reviewRecorded = false
	a.analysis.reviewProgress = 0
	a.analysis.reviewTotal = len(a.analysis.rec.Moves)
	a.analysis.reviewMu.Unlock()

	snaps := make([]*game.Game, len(a.analysis.snapshots))
	for i, s := range a.analysis.snapshots {
		if s != nil {
			snaps[i] = s.Clone()
		}
	}
	moves := append([]storage.MoveRecord(nil), a.analysis.rec.Moves...)

	go func() {
		model := bot.LoadReviewModel()
		rev := bot.ReviewGame(snaps, moves, model, 64, func(done, total int) {
			a.analysis.reviewMu.Lock()
			a.analysis.reviewProgress = done
			a.analysis.reviewTotal = total
			a.analysis.reviewMu.Unlock()
		})
		a.analysis.reviewMu.Lock()
		a.analysis.review = rev
		a.analysis.reviewRunning = false
		a.analysis.reviewDone = true
		a.analysis.reviewMu.Unlock()
	}()
}

// startAnalysis transitions to the analysis screen.
func (a *App) startAnalysis() {
	a.analysis = analysisState{
		activeTab: tabReplays,
	}
	a.refreshReplayList()
	a.startOpeningBookLoad()
	a.screen = screenAnalysis
}

func (a *App) startOpeningBookLoad() {
	a.analysis.openingMu.Lock()
	if a.analysis.openingLoading {
		a.analysis.openingMu.Unlock()
		return
	}
	a.analysis.openingLoading = true
	a.analysis.openingMu.Unlock()

	go func() {
		ob := bot.BuildOpeningBookFromDirs([]string{"replays/chess.com", "replays"}, 16)
		a.analysis.openingMu.Lock()
		a.analysis.openingBook = ob
		a.analysis.openingLoading = false
		a.analysis.openingMu.Unlock()
	}()
}

func (a *App) refreshReplayList() {
	a.analysis.replayList = storage.ListReplayEntries([]string{"replays/chess.com", "replays"})
	a.analysis.updateReplayMatches()
}

func (s *analysisState) updateReplayMatches() {
	s.replayListOffset = 0
	s.replayMatches = s.replayList
	query := strings.ToLower(strings.TrimSpace(s.replayQuery))
	if query == "" {
		return
	}

	s.replayMatches = nil
	for _, entry := range s.replayList {
		matches := strings.Contains(strings.ToLower(entry.Name), query)
		for _, seat := range entry.Seats {
			matches = matches || strings.Contains(strings.ToLower(seat), query)
		}
		if matches {
			s.replayMatches = append(s.replayMatches, entry)
		}
	}
}

// openSessionInAnalysis loads the active/finished live match into Analysis -> Game Review
// and starts the AI review automatically.
func (a *App) openSessionInAnalysis() {
	if a.session == nil {
		a.startAnalysis()
		return
	}
	rec := storage.RecordFromSession(a.session, a.replaySeats())
	a.analysis = analysisState{
		activeTab: tabReview,
	}
	a.refreshReplayList()
	a.applyLoadedRecord(rec, "last_match")
	a.analysis.activeTab = tabReview
	a.screen = screenAnalysis
	a.startGameReview()
}

func (a *App) exitAnalysisVariation() {
	a.analysis.inVariation = false
	a.analysis.varBasePly = 0
	a.analysis.varMoves = nil
	a.analysis.varSnaps = nil
	a.analysis.varCurPly = 0
	a.analysis.varHasSel = false
	a.analysis.varLegalFromSel = nil
	a.analysis.varDragging = false
	a.analysis.varEvalMu.Lock()
	a.analysis.varEvalSeq++
	a.analysis.varEvalRunning = false
	a.analysis.varEvalDone = false
	a.analysis.varEvalHasBest = false
	a.analysis.varEvalMu.Unlock()
}

func (a *App) currentAnalysisGame() (*game.Game, bool, game.Move) {
	if a.analysis.inVariation && len(a.analysis.varSnaps) > 0 {
		idx := a.analysis.varCurPly
		if idx < 0 {
			idx = 0
		} else if idx >= len(a.analysis.varSnaps) {
			idx = len(a.analysis.varSnaps) - 1
		}
		if idx > 0 && idx-1 < len(a.analysis.varMoves) {
			return a.analysis.varSnaps[idx], true, a.analysis.varMoves[idx-1]
		}
		return a.analysis.varSnaps[idx], false, game.Move{}
	}
	if a.analysis.loaded && len(a.analysis.snapshots) > 0 {
		idx := a.analysis.curPly
		if idx < 0 {
			idx = 0
		} else if idx >= len(a.analysis.snapshots) {
			idx = len(a.analysis.snapshots) - 1
		}
		if idx > 0 && idx-1 < len(a.analysis.rec.Moves) {
			mr := a.analysis.rec.Moves[idx-1]
			if !mr.IsResign {
				return a.analysis.snapshots[idx], true, mr.Move
			}
		}
		return a.analysis.snapshots[idx], false, game.Move{}
	}
	if a.analysis.activeTab == tabOpenings {
		return game.NewGame(game.ModeFFA), false, game.Move{}
	}
	return nil, false, game.Move{}
}

func (a *App) startVariationEval() {
	g, _, _ := a.currentAnalysisGame()
	if g == nil || g.GameOver {
		a.analysis.varEvalMu.Lock()
		a.analysis.varEvalSeq++
		a.analysis.varEvalRunning = false
		a.analysis.varEvalDone = false
		a.analysis.varEvalHasBest = false
		a.analysis.varEvalMu.Unlock()
		return
	}
	snap := g.Clone()
	a.analysis.varEvalMu.Lock()
	a.analysis.varEvalSeq++
	seq := a.analysis.varEvalSeq
	a.analysis.varEvalRunning = true
	a.analysis.varEvalDone = false
	a.analysis.varEvalHasBest = false
	a.analysis.varEvalTurn = snap.Turn
	a.analysis.varEvalMu.Unlock()

	go func(s *game.Game, mySeq int) {
		model := bot.LoadReviewModel()
		val := model.EvaluatePosition(s, s.Turn)
		var best game.Move
		hasBest := false
		if !s.GameOver {
			b := bot.NewMCTSBot(model.Clone(), bot.MCTSConfig{Iterations: 48, ExplorationC: 1.4}, int64(mySeq)*131+7)
			if mv, err := b.ChooseMove(s); err == nil {
				best = mv
				hasBest = true
			}
		}
		a.analysis.varEvalMu.Lock()
		if a.analysis.varEvalSeq == mySeq {
			a.analysis.varEvalRunning = false
			a.analysis.varEvalDone = true
			a.analysis.varEvalValue = val
			a.analysis.varEvalBest = best
			a.analysis.varEvalHasBest = hasBest
		}
		a.analysis.varEvalMu.Unlock()
	}(snap, seq)
}

func (a *App) playAnalysisVariationMove(mv game.Move) {
	base, _, _ := a.currentAnalysisGame()
	if base == nil || base.GameOver {
		return
	}
	// If on main line and move matches next main-line move, simply step forward.
	if !a.analysis.inVariation && a.analysis.loaded && a.analysis.curPly < len(a.analysis.rec.Moves) {
		next := a.analysis.rec.Moves[a.analysis.curPly]
		if !next.IsResign && next.Move == mv {
			a.analysis.varHasSel = false
			a.analysis.varLegalFromSel = nil
			a.analysis.varDragging = false
			a.setAnalysisPly(a.analysis.curPly + 1)
			return
		}
	}

	if !a.analysis.inVariation {
		a.analysis.inVariation = true
		a.analysis.varBasePly = a.analysis.curPly
		a.analysis.varMoves = nil
		a.analysis.varSnaps = []*game.Game{base.Clone()}
		a.analysis.varCurPly = 0
	}
	if a.analysis.varCurPly < len(a.analysis.varMoves) {
		a.analysis.varMoves = a.analysis.varMoves[:a.analysis.varCurPly]
		a.analysis.varSnaps = a.analysis.varSnaps[:a.analysis.varCurPly+1]
	}

	prev := a.analysis.varSnaps[a.analysis.varCurPly]
	next := prev.Clone()
	if err := next.MakeMove(mv); err != nil {
		return
	}
	a.analysis.varMoves = append(a.analysis.varMoves, mv)
	a.analysis.varSnaps = append(a.analysis.varSnaps, next)
	a.analysis.varCurPly++
	a.analysis.varHasSel = false
	a.analysis.varLegalFromSel = nil
	a.analysis.varDragging = false
	if !prev.Board[mv.To.Row][mv.To.Col].IsEmpty() {
		a.sounds.Play(sndCapture)
	} else {
		a.sounds.Play(sndMove)
	}
	a.startVariationEval()
}

func (a *App) stepAnalysisBackward() {
	if a.analysis.inVariation {
		if a.analysis.varCurPly > 1 {
			a.analysis.varCurPly--
			a.analysis.varHasSel = false
			a.analysis.varLegalFromSel = nil
			a.startVariationEval()
		} else {
			a.exitAnalysisVariation()
		}
		return
	}
	if a.analysis.curPly > 0 {
		a.setAnalysisPly(a.analysis.curPly - 1)
	}
}

func (a *App) stepAnalysisForward() {
	if a.analysis.inVariation {
		if a.analysis.varCurPly < len(a.analysis.varMoves) {
			a.analysis.varCurPly++
			a.analysis.varHasSel = false
			a.analysis.varLegalFromSel = nil
			a.startVariationEval()
		}
		return
	}
	total := len(a.analysis.snapshots) - 1
	if a.analysis.curPly < total {
		a.setAnalysisPly(a.analysis.curPly + 1)
	}
}

func (a *App) setAnalysisPly(newPly int) {
	if a.analysis.inVariation {
		a.exitAnalysisVariation()
	}
	total := len(a.analysis.snapshots) - 1
	if total < 0 {
		total = 0
	}
	if newPly < 0 {
		newPly = 0
	} else if newPly > total {
		newPly = total
	}
	if newPly == a.analysis.curPly {
		return
	}
	prevPly := a.analysis.curPly
	a.analysis.curPly = newPly
	a.analysis.anim = moveAnim{}
	a.clampMoveListScroll()

	if a.settings.MoveAnimDuration > 0 && newPly < len(a.analysis.snapshots) {
		if newPly == prevPly+1 && newPly-1 < len(a.analysis.rec.Moves) {
			stepMr := a.analysis.rec.Moves[newPly-1]
			if !stepMr.IsResign {
				afterSnap := a.analysis.snapshots[newPly]
				pc := afterSnap.Board[stepMr.Move.To.Row][stepMr.Move.To.Col]
				if !pc.IsEmpty() {
					a.analysis.anim = moveAnim{
						active:   true,
						piece:    pc,
						from:     stepMr.Move.From,
						to:       stepMr.Move.To,
						duration: a.settings.MoveAnimDuration,
					}
				}
			}
		} else if newPly == prevPly-1 && prevPly-1 >= 0 && prevPly-1 < len(a.analysis.rec.Moves) {
			stepMr := a.analysis.rec.Moves[prevPly-1]
			if !stepMr.IsResign {
				afterSnap := a.analysis.snapshots[newPly]
				pc := afterSnap.Board[stepMr.Move.From.Row][stepMr.Move.From.Col]
				if !pc.IsEmpty() {
					a.analysis.anim = moveAnim{
						active:   true,
						piece:    pc,
						from:     stepMr.Move.To,
						to:       stepMr.Move.From,
						duration: a.settings.MoveAnimDuration,
					}
				}
			}
		}
	}

	if newPly == 0 || newPly-1 >= len(a.analysis.rec.Moves) || newPly >= len(a.analysis.snapshots) {
		a.sounds.Play(sndMove)
		return
	}

	mr := a.analysis.rec.Moves[newPly-1]
	before := a.analysis.snapshots[newPly-1]
	after := a.analysis.snapshots[newPly]

	if mr.IsResign {
		if after.GameOver {
			a.sounds.Play(sndGameEnd)
		} else {
			a.sounds.Play(sndMove)
		}
		return
	}

	checkmatedAny := mr.IsCheckmate
	if !checkmatedAny {
		for p := game.Player(0); p < game.PlayerCount; p++ {
			if !before.Eliminated[p] && after.Eliminated[p] {
				checkmatedAny = true
				break
			}
		}
	}
	if checkmatedAny {
		a.sounds.Play(sndCheck)
		a.sounds.Play(sndCheckmated)
		if after.GameOver {
			a.sounds.Play(sndGameEnd)
		}
		return
	}
	if !before.GameOver && after.GameOver {
		if !after.IsDraw {
			a.sounds.Play(sndCheck)
			a.sounds.Play(sndCheckmated)
		}
		a.sounds.Play(sndGameEnd)
		return
	}
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if !after.Eliminated[p] && !before.InCheck(p) && after.InCheck(p) {
			a.sounds.Play(sndCheck)
			return
		}
	}

	moverPiece := before.Board[mr.Move.From.Row][mr.Move.From.Col]
	isCastle := moverPiece.Type == game.King && (absInt8(mr.Move.To.Row-mr.Move.From.Row) == 2 || absInt8(mr.Move.To.Col-mr.Move.From.Col) == 2)
	isCapture := !before.Board[mr.Move.To.Row][mr.Move.To.Col].IsEmpty()
	switch {
	case mr.Move.Promotion != game.Empty:
		a.sounds.Play(sndPromote)
	case isCastle:
		a.sounds.Play(sndCastle)
	case isCapture:
		a.sounds.Play(sndCapture)
	default:
		a.sounds.Play(sndMove)
	}
}

func (a *App) handleAnalysisBoardInput() {
	g, _, _ := a.currentAnalysisGame()
	if g == nil || g.GameOver {
		return
	}
	bl := a.boardLayout()
	mouse := rl.GetMousePosition()

	matchingMoves := func(from, to game.Coord) []game.Move {
		var out []game.Move
		for _, mv := range g.LegalMovesFor(g.Turn) {
			if mv.From == from && mv.To == to {
				out = append(out, mv)
			}
		}
		return out
	}

	pickMove := func(matches []game.Move) game.Move {
		for _, mv := range matches {
			if mv.Promotion == game.Queen {
				return mv
			}
		}
		return matches[0]
	}

	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) &&
		!rl.CheckCollisionPointRec(mouse, bl.viewButton()) {
		if sq, ok := bl.squareAt(mouse); ok {
			if a.analysis.varHasSel {
				if matches := matchingMoves(a.analysis.varSelSq, sq); len(matches) > 0 {
					a.playAnalysisVariationMove(pickMove(matches))
					return
				}
			}
			pc := g.Board[sq.Row][sq.Col]
			if !pc.IsEmpty() && pc.Owner == g.Turn && !g.IsGray(pc.Owner) {
				a.analysis.varHasSel = true
				a.analysis.varSelSq = sq
				var fromSq []game.Move
				for _, mv := range g.LegalMovesFor(g.Turn) {
					if mv.From == sq {
						fromSq = append(fromSq, mv)
					}
				}
				a.analysis.varLegalFromSel = fromSq
				a.analysis.varDragging = true
			} else {
				a.analysis.varHasSel = false
				a.analysis.varLegalFromSel = nil
				a.analysis.varDragging = false
			}
		}
	}

	if a.analysis.varDragging && rl.IsMouseButtonReleased(rl.MouseButtonLeft) {
		a.analysis.varDragging = false
		if sq, ok := bl.squareAt(mouse); ok && sq != a.analysis.varSelSq {
			if matches := matchingMoves(a.analysis.varSelSq, sq); len(matches) > 0 {
				a.playAnalysisVariationMove(pickMove(matches))
			}
		}
	}
}

// updateAndDrawAnalysis handles input and renders the analysis screen each frame.
func (a *App) updateAndDrawAnalysis() {
	a.analysis.reviewMu.Lock()
	revDone := a.analysis.reviewDone
	revRecorded := a.analysis.reviewRecorded
	revCopy := a.analysis.review
	if revDone && !revRecorded {
		a.analysis.reviewRecorded = true
	}
	a.analysis.reviewMu.Unlock()
	if revDone && !revRecorded {
		a.recordReviewStats(revCopy)
	}

	if a.analysis.anim.active {
		a.analysis.anim.elapsed += rl.GetFrameTime()
		if a.analysis.anim.elapsed >= a.analysis.anim.duration {
			a.analysis.anim.active = false
		}
	}
	// --- Input ---

	// Drag-and-drop file loading
	if rl.IsFileDropped() {
		files := rl.LoadDroppedFiles()
		if len(files) > 0 {
			a.loadAnalysisFile(files[0])
			a.analysis.pathInput = files[0]
			a.analysis.pathCursor = len(files[0])
		}
		rl.UnloadDroppedFiles()
	}

	if !a.analysis.pasteModalOpen && !a.settingsOpen && !a.analysis.replaySearchFocused {
		a.handleAnalysisBoardInput()
		total := len(a.analysis.snapshots) - 1 // = len(rec.Moves)
		if rl.IsKeyPressed(rl.KeyLeft) || rl.IsKeyPressed(rl.KeyComma) {
			a.stepAnalysisBackward()
		}
		if rl.IsKeyPressed(rl.KeyRight) || rl.IsKeyPressed(rl.KeyPeriod) {
			a.stepAnalysisForward()
		}
		if a.analysis.loaded && rl.IsKeyPressed(rl.KeyHome) {
			a.setAnalysisPly(0)
		}
		if a.analysis.loaded && rl.IsKeyPressed(rl.KeyEnd) {
			a.setAnalysisPly(total)
		}
	}

	// --- Draw ---
	rl.BeginDrawing()
	rl.ClearBackground(rl.Color{R: 24, G: 26, B: 32, A: 255})

	a.drawAnalysisBoard()
	a.drawAnalysisHUD()
	a.drawViewButton(a.boardLayout())
	if a.analysis.pasteModalOpen {
		a.drawAnalysisPasteModal()
	} else if a.settingsOpen {
		a.drawSettingsModal()
	}

	rl.EndDrawing()
}

// drawAnalysisBoard renders the chess board for the current analysis ply.
func (a *App) drawAnalysisBoard() {
	th := boardThemes[a.lobby.ThemeIdx]
	bl := a.boardLayout()

	g, hasLast, lastMove := a.currentAnalysisGame()

	// Draw squares
	for r := 0; r < game.BoardSize; r++ {
		for c := 0; c < game.BoardSize; c++ {
			if !game.IsValidSquare(r, c) {
				continue
			}
			sq := game.Coord{Row: int8(r), Col: int8(c)}
			rect := bl.rectFor(sq)

			col := th.LightSq
			if (r+c)%2 == 1 {
				col = th.DarkSq
			}
			rl.DrawRectangleRec(rect, col)

			if hasLast && (sq == lastMove.From || sq == lastMove.To) {
				rl.DrawRectangleRec(rect, th.LastMove)
			}

			if g != nil {
				pc := g.Board[r][c]
				if pc.Type == game.King && !g.Eliminated[pc.Owner] && g.InCheck(pc.Owner) {
					rl.DrawRectangleRec(rect, th.CheckGlow)
				}
			}

			rl.DrawRectangleLinesEx(rect, 1, th.BorderLine)
		}
	}
	drawBoardCoordinates(bl)

	// Draw pieces
	if g != nil {
		pad := bl.cell * 0.08
		for r := 0; r < game.BoardSize; r++ {
			for c := 0; c < game.BoardSize; c++ {
				if !game.IsValidSquare(r, c) {
					continue
				}
				sq := game.Coord{Row: int8(r), Col: int8(c)}
				if a.analysis.anim.active && sq == a.analysis.anim.to {
					continue
				}
				pc := g.Board[r][c]
				if pc.IsEmpty() {
					continue
				}
				rect := bl.rectFor(sq)
				dst := rl.Rectangle{
					X:      rect.X + pad,
					Y:      rect.Y + pad,
					Width:  rect.Width - pad*2,
					Height: rect.Height - pad*2,
				}
				isGray := g.Eliminated[pc.Owner] || (g.Resigned[pc.Owner] && pc.Type != game.King)
				a.sprites.Draw(pc, dst, isGray)
			}
		}

		if a.analysis.anim.active {
			t := a.analysis.anim.elapsed / a.analysis.anim.duration
			if t > 1 {
				t = 1
			}
			inv := 1 - t
			ease := 1 - inv*inv*inv
			rFrom := bl.rectFor(a.analysis.anim.from)
			rTo := bl.rectFor(a.analysis.anim.to)
			dst := rl.Rectangle{
				X:      rFrom.X + (rTo.X-rFrom.X)*ease + pad,
				Y:      rFrom.Y + (rTo.Y-rFrom.Y)*ease + pad,
				Width:  bl.cell - pad*2,
				Height: bl.cell - pad*2,
			}
			isGray := g.Eliminated[a.analysis.anim.piece.Owner] || (g.Resigned[a.analysis.anim.piece.Owner] && a.analysis.anim.piece.Type != game.King)
			a.sprites.Draw(a.analysis.anim.piece, dst, isGray)
		}
	}

	// Draw selection highlight & legal move dots for What-If exploration
	if g != nil && a.analysis.varHasSel {
		selRect := bl.rectFor(a.analysis.varSelSq)
		rl.DrawRectangleLinesEx(selRect, 3, rl.Color{R: 130, G: 215, B: 255, A: 230})
		for _, mv := range a.analysis.varLegalFromSel {
			destRect := bl.rectFor(mv.To)
			cx := int32(destRect.X + destRect.Width/2)
			cy := int32(destRect.Y + destRect.Height/2)
			if g.Board[mv.To.Row][mv.To.Col].IsEmpty() {
				rl.DrawCircle(cx, cy, bl.cell*0.16, rl.Color{R: 90, G: 190, B: 255, A: 140})
			} else {
				rl.DrawCircleLines(cx, cy, bl.cell*0.42, rl.Color{R: 90, G: 190, B: 255, A: 210})
			}
		}
	}

	// Draw AI best-move arrow (variation live eval OR main-line review)
	if a.analysis.inVariation {
		a.analysis.varEvalMu.Lock()
		vDone := a.analysis.varEvalDone
		vHasBest := a.analysis.varEvalHasBest
		vBest := a.analysis.varEvalBest
		a.analysis.varEvalMu.Unlock()
		if vDone && vHasBest {
			drawBoardArrow(bl, vBest.From, vBest.To, rl.Color{R: 90, G: 215, B: 130, A: 210})
		}
	} else if a.analysis.loaded && a.analysis.curPly > 0 {
		a.analysis.reviewMu.Lock()
		done := a.analysis.reviewDone
		var rev bot.MoveReview
		if done && a.analysis.curPly-1 < len(a.analysis.review.Moves) {
			rev = a.analysis.review.Moves[a.analysis.curPly-1]
		}
		a.analysis.reviewMu.Unlock()
		if done && !rev.IsResign {
			if rev.HasBest && rev.BestMove != rev.PlayedMove {
				drawBoardArrow(bl, rev.BestMove.From, rev.BestMove.To, rl.Color{R: 90, G: 215, B: 130, A: 210})
			}
			if hasLast {
				destRect := bl.rectFor(lastMove.To)
				iconSize := bl.cell * 0.42
				if iconSize < 16 {
					iconSize = 16
				}
				iconRect := rl.Rectangle{
					X:      destRect.X + destRect.Width - iconSize + 2,
					Y:      destRect.Y - 2,
					Width:  iconSize,
					Height: iconSize,
				}
				a.reviewIcons.Draw(rev.Rank, iconRect, 245)
			}
		}
	}

	// "Drop a file here" overlay when no game is loaded
	if !a.analysis.loaded && !a.analysis.inVariation && a.analysis.activeTab != tabOpenings {
		bl2 := a.boardLayout()
		boardW := bl2.cell * game.BoardSize
		boardH := bl2.cell * game.BoardSize
		cx := int32(bl2.startX + boardW/2)
		cy := int32(bl2.startY + boardH/2)

		msg1 := "Drop a .json or .pgn4 file onto"
		msg2 := "this window to load a game,"
		msg3 := "or type a path in the panel."
		w1 := measureText(msg1, 20)
		w2 := measureText(msg2, 20)
		w3 := measureText(msg3, 20)
		drawText(msg1, cx-w1/2, cy-36, 20, rl.Color{R: 140, G: 148, B: 164, A: 200})
		drawText(msg2, cx-w2/2, cy-10, 20, rl.Color{R: 140, G: 148, B: 164, A: 200})
		drawText(msg3, cx-w3/2, cy+16, 20, rl.Color{R: 140, G: 148, B: 164, A: 200})
	}
}

// drawAnalysisHUD renders the right-side panel with file input, player cards,
// move list, and navigation controls.
func (a *App) drawAnalysisHUD() {
	const hudWidth float32 = 340
	hudX := float32(a.width) - hudWidth
	hudW := float32(316)
	panelBg := rl.Color{R: 34, G: 38, B: 46, A: 255}
	btnBg := rl.Color{R: 54, G: 60, B: 74, A: 255}
	btnHv := rl.Color{R: 74, G: 84, B: 102, A: 255}
	textDim := rl.Color{R: 170, G: 178, B: 192, A: 255}

	// Panel background
	rl.DrawRectangleRounded(
		rl.Rectangle{X: hudX, Y: 24, Width: hudW, Height: float32(a.height) - 48},
		0.03, 6, panelBg,
	)

	y := int32(44)

	// Title
	title := "ANALYSIS"
	if a.analysis.loaded && a.analysis.filename != "" {
		title = "ANALYSIS — " + a.analysis.filename
		if len(title) > 32 {
			title = "ANALYSIS — " + a.analysis.filename[:28] + "…"
		}
	}
	drawText(title, int32(hudX)+14, y, 18, rl.RayWhite)
	y += 34

	// ── File path input + Load + Paste PGN ───────────────────────────────
	inputRect := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 28 - 114, Height: 32}
	loadRect := rl.Rectangle{X: inputRect.X + inputRect.Width + 4, Y: float32(y), Width: 52, Height: 32}
	pasteRect := rl.Rectangle{X: loadRect.X + loadRect.Width + 4, Y: float32(y), Width: 54, Height: 32}

	// Text box background — highlight when mouse is over it
	inputBg := rl.Color{R: 44, G: 49, B: 60, A: 255}
	mouse := rl.GetMousePosition()
	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		a.analysis.replaySearchFocused = false
	}
	pathActive := !a.analysis.pasteModalOpen && !a.settingsOpen && !a.analysis.replaySearchFocused && rl.CheckCollisionPointRec(mouse, inputRect)
	if pathActive {
		inputBg = rl.Color{R: 54, G: 60, B: 74, A: 255}
		if (rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)) && rl.IsKeyPressed(rl.KeyV) {
			clip := rl.GetClipboardText()
			if clip != "" {
				before := a.analysis.pathInput[:a.analysis.pathCursor]
				after := a.analysis.pathInput[a.analysis.pathCursor:]
				a.analysis.pathInput = before + clip + after
				a.analysis.pathCursor += len(clip)
			}
		}
		// Character input
		for {
			ch := rl.GetCharPressed()
			if ch == 0 {
				break
			}
			ins := string(rune(ch))
			before := a.analysis.pathInput[:a.analysis.pathCursor]
			after := a.analysis.pathInput[a.analysis.pathCursor:]
			a.analysis.pathInput = before + ins + after
			a.analysis.pathCursor++
		}
		// Backspace
		if rl.IsKeyPressed(rl.KeyBackspace) && a.analysis.pathCursor > 0 {
			before := []rune(a.analysis.pathInput)
			newStr := string(before[:a.analysis.pathCursor-1]) + string(before[a.analysis.pathCursor:])
			a.analysis.pathInput = newStr
			a.analysis.pathCursor--
		}
		if rl.IsKeyPressed(rl.KeyEnter) {
			a.loadAnalysisFile(a.analysis.pathInput)
		}
	}
	rl.DrawRectangleRec(inputRect, inputBg)
	rl.DrawRectangleLinesEx(inputRect, 1, rl.Color{R: 80, G: 90, B: 110, A: 255})

	// Truncate display text from left so it shows the end of the path
	displayPath := a.analysis.pathInput
	maxChars := int(inputRect.Width/8) - 1
	if maxChars < 1 {
		maxChars = 1
	}
	runes := []rune(displayPath)
	if len(runes) > maxChars {
		displayPath = "…" + string(runes[len(runes)-maxChars:])
	}
	pathColor := rl.RayWhite
	if a.analysis.pathInput == "" {
		displayPath = "path/to/file.pgn4"
		pathColor = rl.Color{R: 100, G: 108, B: 120, A: 200}
	}
	drawText(displayPath, int32(inputRect.X)+6, int32(inputRect.Y)+8, 15, pathColor)

	// Blinking cursor inside input when mouse is over
	if pathActive {
		if (int32(rl.GetTime()*2) % 2) == 0 {
			cursorX := int32(inputRect.X) + 6 + measureText(displayPath, 15)
			rl.DrawRectangle(cursorX, int32(inputRect.Y)+6, 2, 20, rl.RayWhite)
		}
	}

	// Load & Paste Text buttons
	if drawButton(loadRect, "Load", rl.Color{R: 50, G: 100, B: 160, A: 255}, rl.Color{R: 70, G: 125, B: 190, A: 255}, rl.RayWhite, 15) {
		a.loadAnalysisFile(a.analysis.pathInput)
	}
	if drawButton(pasteRect, "Paste", rl.Color{R: 62, G: 96, B: 120, A: 255}, rl.Color{R: 82, G: 122, B: 150, A: 255}, rl.RayWhite, 15) {
		a.analysis.pasteModalOpen = true
		a.analysis.pasteError = ""
		if a.analysis.pasteText == "" {
			a.analysis.pasteText = rl.GetClipboardText()
		}
	}
	y += 38

	// Drop hint
	drawText("drop .json/.pgn/.pgn4 or paste Chess.com PGN", int32(hudX)+14, y, 12, textDim)
	y += 20

	// Status message
	if a.analysis.statusMsg != "" {
		msgColor := rl.Color{R: 120, G: 220, B: 150, A: 255}
		if strings.HasPrefix(a.analysis.statusMsg, "Load error") ||
			strings.HasPrefix(a.analysis.statusMsg, "Unsupported") {
			msgColor = rl.Color{R: 230, G: 100, B: 100, A: 255}
		} else if strings.HasPrefix(a.analysis.statusMsg, "Partial") {
			msgColor = rl.Color{R: 230, G: 180, B: 60, A: 255}
		}
		drawText(a.analysis.statusMsg, int32(hudX)+14, y, 13, msgColor)
	}
	y += 20

	// ── Tabs & Body ──────────────────────────────────────────────────────
	tabW := (hudW - 40) / 4
	replaysBg, replaysHv := btnBg, btnHv
	movesBg, movesHv := btnBg, btnHv
	revBg, revHv := btnBg, btnHv
	openBg, openHv := btnBg, btnHv
	switch a.analysis.activeTab {
	case tabReplays:
		replaysBg = rl.Color{R: 58, G: 96, B: 148, A: 255}
		replaysHv = rl.Color{R: 72, G: 114, B: 172, A: 255}
	case tabMoves:
		movesBg = rl.Color{R: 58, G: 96, B: 148, A: 255}
		movesHv = rl.Color{R: 72, G: 114, B: 172, A: 255}
	case tabReview:
		revBg = rl.Color{R: 58, G: 96, B: 148, A: 255}
		revHv = rl.Color{R: 72, G: 114, B: 172, A: 255}
	case tabOpenings:
		openBg = rl.Color{R: 58, G: 96, B: 148, A: 255}
		openHv = rl.Color{R: 72, G: 114, B: 172, A: 255}
	}
	if drawButton(rl.Rectangle{X: hudX + 14, Y: float32(y), Width: tabW, Height: 28}, "Replays", replaysBg, replaysHv, rl.RayWhite, 13) && !a.settingsOpen {
		a.analysis.activeTab = tabReplays
	}
	if drawButton(rl.Rectangle{X: hudX + 18 + tabW, Y: float32(y), Width: tabW, Height: 28}, "Moves", movesBg, movesHv, rl.RayWhite, 13) && !a.settingsOpen {
		a.analysis.activeTab = tabMoves
	}
	if drawButton(rl.Rectangle{X: hudX + 22 + tabW*2, Y: float32(y), Width: tabW, Height: 28}, "Review", revBg, revHv, rl.RayWhite, 13) && !a.settingsOpen {
		a.analysis.activeTab = tabReview
	}
	if drawButton(rl.Rectangle{X: hudX + 26 + tabW*3, Y: float32(y), Width: tabW, Height: 28}, "Openings", openBg, openHv, rl.RayWhite, 13) && !a.settingsOpen {
		a.analysis.activeTab = tabOpenings
	}
	y += 36

	navY := float32(a.height) - 198
	contentBottom := navY - 8

	if a.analysis.activeTab == tabReplays {
		a.drawAnalysisReplaysTab(hudX, hudW, float32(y), float32(a.height)-142, mouse, btnBg, btnHv, textDim)
	} else if a.analysis.activeTab == tabOpenings {
		a.drawAnalysisOpeningsTab(hudX, hudW, float32(y), contentBottom, mouse, btnBg, btnHv, textDim)
		if a.analysis.loaded && len(a.analysis.snapshots) > 0 {
			a.drawAnalysisNavRow(hudX, hudW, navY, btnBg, btnHv, textDim)
		}
	} else if !a.analysis.loaded || len(a.analysis.snapshots) == 0 {
		drawText("Select a replay in the Replays tab,", int32(hudX)+16, y+10, 14, textDim)
		drawText("drop a file, or paste PGN4/JSON.", int32(hudX)+16, y+30, 14, textDim)
	} else {
		if a.analysis.activeTab == tabMoves {
			a.drawAnalysisMovesTab(hudX, hudW, float32(y), contentBottom, mouse, textDim)
		} else {
			a.drawAnalysisReviewTab(hudX, hudW, float32(y), contentBottom, btnBg, btnHv, textDim)
		}
		a.drawAnalysisNavRow(hudX, hudW, navY, btnBg, btnHv, textDim)
	}

	y = int32(float32(a.height) - 48 - 80)

	// Export FEN4 / PGN4 / Save Puzzle
	thirdW := (hudW - 36) / 3
	if drawButton(rl.Rectangle{X: hudX + 14, Y: float32(y), Width: thirdW, Height: 30}, "Copy FEN4", rl.Color{R: 50, G: 88, B: 138, A: 255}, rl.Color{R: 68, G: 112, B: 172, A: 255}, rl.RayWhite, 13) && !a.settingsOpen {
		a.copyAnalysisFEN4()
	}
	if drawButton(rl.Rectangle{X: hudX + 18 + thirdW, Y: float32(y), Width: thirdW, Height: 30}, "Copy PGN4", rl.Color{R: 50, G: 88, B: 138, A: 255}, rl.Color{R: 68, G: 112, B: 172, A: 255}, rl.RayWhite, 13) && !a.settingsOpen {
		a.copyAnalysisPGN4()
	}
	if drawButton(rl.Rectangle{X: hudX + 22 + thirdW*2, Y: float32(y), Width: thirdW, Height: 30}, "Save Puzzle", rl.Color{R: 130, G: 86, B: 42, A: 255}, rl.Color{R: 160, G: 108, B: 54, A: 255}, rl.RayWhite, 13) && !a.settingsOpen {
		a.saveAnalysisPositionAsPuzzle()
	}
	y += 36
	halfW := (hudW - 34) / 2

	// Theme toggle & Settings
	themeRect := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: halfW, Height: 34}
	if drawButton(themeRect, "Theme: "+boardThemes[a.lobby.ThemeIdx].Name, btnBg, btnHv, rl.RayWhite, 15) && !a.settingsOpen {
		a.lobby.ThemeIdx = (a.lobby.ThemeIdx + 1) % len(boardThemes)
		a.settings.ThemeIdx = a.lobby.ThemeIdx
		a.saveAndApplySettings()
	}
	settingsRect := rl.Rectangle{X: hudX + 20 + halfW, Y: float32(y), Width: halfW, Height: 34}
	if drawButton(settingsRect, "Settings", btnBg, btnHv, rl.RayWhite, 15) && !a.settingsOpen {
		a.settingsOpen = true
	}
	y += 42

	// Back to Lobby button (always at bottom)
	backRect := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 28, Height: 34}
	if drawButton(backRect, "<- Back to Lobby", rl.Color{R: 120, G: 58, B: 62, A: 255}, rl.Color{R: 150, G: 72, B: 76, A: 255}, rl.RayWhite, 16) && !a.settingsOpen {
		a.screen = screenLobby
	}
}

func (a *App) drawAnalysisReplaysTab(hudX, hudW, startY, bottomY float32, mouse rl.Vector2, btnBg, btnHv, textDim rl.Color) {
	searchRect := rl.Rectangle{X: hudX + 14, Y: startY, Width: hudW - 92, Height: 28}
	clearRect := rl.Rectangle{X: searchRect.X + searchRect.Width + 6, Y: startY, Width: 58, Height: 28}
	a.drawReplaySearch(searchRect, clearRect, mouse, btnBg, btnHv, textDim)

	hdrY := startY + 34
	interactive := !a.settingsOpen && !a.analysis.pasteModalOpen
	refreshRect := rl.Rectangle{X: hudX + hudW - 96, Y: hdrY, Width: 82, Height: 28}
	if drawButton(refreshRect, "Refresh", btnBg, btnHv, rl.RayWhite, 14) && interactive {
		a.refreshReplayList()
	}
	entries := a.analysis.replayMatches
	total := len(entries)
	searching := strings.TrimSpace(a.analysis.replayQuery) != ""
	countLabel := fmt.Sprintf("%d replays found", total)
	if searching {
		countLabel = fmt.Sprintf("%d of %d replays", total, len(a.analysis.replayList))
	}
	drawText(countLabel, int32(hudX)+14, int32(hdrY)+6, 14, textDim)

	listY := hdrY + 34
	listH := bottomY - listY
	if listH < 80 {
		listH = 80
	}
	listRect := rl.Rectangle{X: hudX + 14, Y: listY, Width: hudW - 28, Height: listH}
	rl.DrawRectangleRec(listRect, rl.Color{R: 28, G: 32, B: 40, A: 255})
	rl.DrawRectangleLinesEx(listRect, 1, rl.Color{R: 50, G: 56, B: 68, A: 255})

	if total == 0 {
		msg := "No replays in replays/ yet."
		if searching {
			msg = "No matching replays."
		}
		drawText(msg, int32(listRect.X)+10, int32(listRect.Y)+12, 14, textDim)
		return
	}

	const rowH = float32(52)
	visRows := int(listH / rowH)
	if visRows < 1 {
		visRows = 1
	}

	mouseInList := interactive && rl.CheckCollisionPointRec(mouse, listRect)
	if mouseInList {
		wheel := rl.GetMouseWheelMove()
		a.analysis.replayListOffset -= int(wheel * 2)
	}
	maxOff := total - visRows
	if maxOff < 0 {
		maxOff = 0
	}
	if a.analysis.replayListOffset < 0 {
		a.analysis.replayListOffset = 0
	} else if a.analysis.replayListOffset > maxOff {
		a.analysis.replayListOffset = maxOff
	}

	rl.BeginScissorMode(int32(listRect.X), int32(listRect.Y), int32(listRect.Width), int32(listRect.Height))
	for i := 0; i < visRows+1; i++ {
		idx := i + a.analysis.replayListOffset
		if idx >= total {
			break
		}
		ent := entries[idx]
		ry := listRect.Y + float32(i)*rowH
		rowRect := rl.Rectangle{X: listRect.X + 2, Y: ry + 2, Width: listRect.Width - 4, Height: rowH - 4}

		hovered := mouseInList && rl.CheckCollisionPointRec(mouse, rowRect)
		bg := rl.Color{R: 38, G: 43, B: 53, A: 255}
		if a.analysis.loaded && a.analysis.pathInput == ent.Path {
			bg = rl.Color{R: 52, G: 72, B: 102, A: 255}
		} else if hovered {
			bg = rl.Color{R: 48, G: 54, B: 68, A: 255}
		}
		rl.DrawRectangleRounded(rowRect, 0.12, 4, bg)

		// Title + Mode + LLM badge
		name := ent.Name
		if len(name) > 22 {
			name = name[:19] + "..."
		}
		drawText(name, int32(rowRect.X)+8, int32(rowRect.Y)+6, 14, rl.RayWhite)

		modeTag := "FFA"
		if ent.Mode == game.ModeTeams {
			modeTag = "2v2"
		}
		tagX := int32(rowRect.X+rowRect.Width) - 42
		if ent.HasReview {
			drawText("LLM", tagX-36, int32(rowRect.Y)+6, 12, rl.Color{R: 110, G: 225, B: 150, A: 255})
		}
		drawText(modeTag, tagX, int32(rowRect.Y)+6, 12, rl.Color{R: 235, G: 195, B: 95, A: 255})

		// Players line
		playersStr := formatSeatsLine(ent.Seats)
		if len(playersStr) > 38 {
			playersStr = playersStr[:35] + "..."
		}
		drawText(playersStr, int32(rowRect.X)+8, int32(rowRect.Y)+26, 12, textDim)

		if hovered && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			a.analysis.pathInput = ent.Path
			a.analysis.pathCursor = len(ent.Path)
			a.loadAnalysisFile(ent.Path)
		}
	}
	rl.EndScissorMode()
}

func (a *App) drawReplaySearch(rect, clearRect rl.Rectangle, mouse rl.Vector2, btnBg, btnHv, textDim rl.Color) {
	s := &a.analysis
	interactive := !a.settingsOpen && !s.pasteModalOpen
	if interactive && rl.IsMouseButtonPressed(rl.MouseButtonLeft) && rl.CheckCollisionPointRec(mouse, rect) {
		s.replaySearchFocused = true
	}

	query := s.replayQuery
	if interactive && s.replaySearchFocused {
		if (rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl) ||
			rl.IsKeyDown(rl.KeyLeftSuper) || rl.IsKeyDown(rl.KeyRightSuper)) && rl.IsKeyPressed(rl.KeyV) {
			query += strings.Map(func(ch rune) rune {
				if unicode.IsPrint(ch) {
					return ch
				}
				return -1
			}, rl.GetClipboardText())
		}
		for ch := rl.GetCharPressed(); ch != 0; ch = rl.GetCharPressed() {
			if unicode.IsPrint(rune(ch)) {
				query += string(rune(ch))
			}
		}
		if rl.IsKeyPressed(rl.KeyBackspace) || rl.IsKeyPressedRepeat(rl.KeyBackspace) {
			_, size := utf8.DecodeLastRuneInString(query)
			query = query[:len(query)-size]
		}
		if rl.IsKeyPressed(rl.KeyEnter) {
			s.replaySearchFocused = false
		}
	}
	if drawButton(clearRect, "Clear", btnBg, btnHv, rl.RayWhite, 14) && interactive {
		query = ""
		s.replaySearchFocused = true
	}
	if query != s.replayQuery {
		s.replayQuery = query
		s.updateReplayMatches()
	}

	border := rl.Color{R: 80, G: 90, B: 110, A: 255}
	if s.replaySearchFocused {
		border = rl.Color{R: 90, G: 150, B: 230, A: 255}
	}
	rl.DrawRectangleRec(rect, rl.Color{R: 44, G: 49, B: 60, A: 255})
	rl.DrawRectangleLinesEx(rect, 1, border)
	const fontSize = 14
	text := query
	color := rl.RayWhite
	if text == "" {
		text = "Search files or players"
		color = textDim
	}
	left, right := int32(rect.X)+8, int32(rect.X+rect.Width)-8
	x := min(left, right-measureText(text, fontSize))
	y := int32(rect.Y) + 6
	rl.BeginScissorMode(left, int32(rect.Y), right-left+2, int32(rect.Height))
	drawText(text, x, y, fontSize, color)
	if s.replaySearchFocused && int(rl.GetTime()*2)%2 == 0 {
		cursorX := left
		if query != "" {
			cursorX = x + measureText(text, fontSize)
		}
		rl.DrawRectangle(cursorX, y, 1, 16, rl.RayWhite)
	}
	rl.EndScissorMode()
}

func formatSeatsLine(seats [4]string) string {
	var parts []string
	for p := 0; p < 4; p++ {
		s := strings.TrimSpace(seats[p])
		if s == "" {
			s = game.Player(p).String()
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " | ")
}

func (a *App) drawAnalysisMovesTab(hudX, hudW, startY, bottomY float32, mouse rl.Vector2, textDim rl.Color) {
	y := int32(startY)
	idx := a.analysis.curPly
	if idx >= len(a.analysis.snapshots) {
		idx = len(a.analysis.snapshots) - 1
	}
	g, _, _ := a.currentAnalysisGame()
	if g == nil {
		g = a.analysis.snapshots[idx]
	}
	matSummary := computeMaterialSummary(g)

	for p := game.Player(0); p < game.PlayerCount; p++ {
		cardH := float32(54)
		cardRect := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 28, Height: cardH}

		cardBg := rl.Color{R: 44, G: 49, B: 60, A: 255}
		if !g.GameOver && g.Turn == p {
			cardBg = rl.Color{R: 56, G: 66, B: 84, A: 255}
		}
		if g.Eliminated[p] {
			cardBg = rl.Color{R: 36, G: 36, B: 40, A: 220}
		} else if g.Resigned[p] {
			cardBg = rl.Color{R: 40, G: 40, B: 46, A: 230}
		}
		rl.DrawRectangleRounded(cardRect, 0.12, 6, cardBg)
		if !g.GameOver && g.Turn == p {
			rl.DrawRectangleRoundedLinesEx(cardRect, 0.12, 6, 2, playerColor(p))
		}

		rl.DrawCircle(int32(cardRect.X)+14, int32(cardRect.Y)+16, 6, playerColor(p))
		name := a.analysis.rec.Seats[p]
		if name == "" {
			name = p.String()
		}
		status := ""
		if g.Eliminated[p] {
			status = " [OUT]"
		} else if g.Resigned[p] {
			status = " [RESIGNED]"
		} else if g.InCheck(p) {
			status = " [CHECK]"
		}
		drawText(name+status, int32(cardRect.X)+26, int32(cardRect.Y)+7, 15, rl.RayWhite)
		if !g.Eliminated[p] && matSummary[p].Diff != 0 {
			diffStr := fmt.Sprintf("%+d", matSummary[p].Diff)
			diffCol := rl.Color{R: 110, G: 220, B: 150, A: 255}
			if matSummary[p].Diff < 0 {
				diffCol = rl.Color{R: 225, G: 120, B: 120, A: 255}
			}
			dw := measureText(diffStr, 13)
			drawText(diffStr, int32(cardRect.X+cardRect.Width)-dw-10, int32(cardRect.Y)+8, 13, diffCol)
		}

		scoreStr := fmt.Sprintf("Points: %d", g.Scores[p])
		if bd := g.FormatScoreBreakdown(p); bd != "" {
			scoreStr = fmt.Sprintf("Pts: %d (%s)", g.Scores[p], bd)
		}
		if a.analysis.rec.Mode == game.ModeTeams {
			if p == game.Blue || p == game.Green {
				scoreStr = "Team B"
			} else {
				scoreStr = "Team A"
			}
		}
		drawText(scoreStr, int32(cardRect.X)+26, int32(cardRect.Y)+28, 13, textDim)
		if len(matSummary[p].Missing) > 0 {
			sw := measureText(scoreStr, 13)
			trayX := cardRect.X + 34 + float32(sw)
			trayW := cardRect.X + cardRect.Width - 8 - trayX
			if trayW >= 24 {
				a.drawLostPiecesTray(p, matSummary[p].Missing, trayX, cardRect.Y+28, trayW, 14)
			}
		}

		y += int32(cardH) + 4
	}

	y += 4
	moveListH := bottomY - float32(y)
	if moveListH < 60 {
		moveListH = 60
	}
	moveListRect := rl.Rectangle{X: hudX + 14, Y: float32(y), Width: hudW - 28, Height: moveListH}
	rl.DrawRectangleRec(moveListRect, rl.Color{R: 28, G: 32, B: 40, A: 255})
	rl.DrawRectangleLinesEx(moveListRect, 1, rl.Color{R: 50, G: 56, B: 68, A: 255})

	rowH := int32(20)
	visibleRows := int(moveListH) / int(rowH)
	moves := a.analysis.rec.Moves
	total := len(moves)

	if rl.CheckCollisionPointRec(mouse, moveListRect) {
		wheel := rl.GetMouseWheelMove()
		a.analysis.moveListOffset -= int(wheel * 3)
		a.clampMoveListScroll()
	}

	a.analysis.reviewMu.Lock()
	revDone := a.analysis.reviewDone
	revMoves := a.analysis.review.Moves
	a.analysis.reviewMu.Unlock()

	rl.BeginScissorMode(
		int32(moveListRect.X), int32(moveListRect.Y),
		int32(moveListRect.Width), int32(moveListRect.Height),
	)
	for i := 0; i < visibleRows; i++ {
		mi := i + a.analysis.moveListOffset
		if mi >= total {
			break
		}
		mr := moves[mi]
		notation := mr.Notation
		if notation == "" {
			if mr.IsResign {
				notation = mr.Player.String() + " resigned"
			} else {
				notation = fmt.Sprintf("Ply %d", mi+1)
			}
		}
		rowLabel := fmt.Sprintf("%d. %s", mi+1, notation)
		rowY := int32(moveListRect.Y) + int32(i)*rowH + 2

		if mi == a.analysis.curPly-1 {
			rl.DrawRectangle(int32(moveListRect.X), rowY-1, int32(moveListRect.Width), rowH, rl.Color{R: 60, G: 80, B: 110, A: 255})
		}
		rowColor := textDim
		if mi == a.analysis.curPly-1 {
			rowColor = rl.RayWhite
		}
		rowRect := rl.Rectangle{X: moveListRect.X, Y: float32(rowY) - 1, Width: moveListRect.Width, Height: float32(rowH)}
		if rl.CheckCollisionPointRec(mouse, rowRect) && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			a.setAnalysisPly(mi + 1)
		}
		drawText(rowLabel, int32(moveListRect.X)+6, rowY, 14, rowColor)

		if revDone && mi < len(revMoves) && !revMoves[mi].IsResign {
			iconRect := rl.Rectangle{
				X:      moveListRect.X + moveListRect.Width - 22,
				Y:      float32(rowY) + 1,
				Width:  16,
				Height: 16,
			}
			if !a.reviewIcons.Draw(revMoves[mi].Rank, iconRect, 255) {
				badge := revMoves[mi].Rank.Badge()
				bw := measureText(badge, 13)
				drawText(badge, int32(moveListRect.X+moveListRect.Width)-bw-8, rowY+1, 13, moveRankColor(revMoves[mi].Rank))
			}
		}
	}
	rl.EndScissorMode()
}

func (a *App) drawAnalysisReviewTab(hudX, hudW, startY, bottomY float32, btnBg, btnHv, textDim rl.Color) {
	a.analysis.reviewMu.Lock()
	running := a.analysis.reviewRunning
	done := a.analysis.reviewDone
	prog := a.analysis.reviewProgress
	total := a.analysis.reviewTotal
	rev := a.analysis.review
	a.analysis.reviewMu.Unlock()

	y := startY
	btnRect := rl.Rectangle{X: hudX + 14, Y: y, Width: hudW - 28, Height: 34}
	if running {
		rl.DrawRectangleRounded(btnRect, 0.15, 6, rl.Color{R: 44, G: 49, B: 60, A: 255})
		frac := float32(0)
		if total > 0 {
			frac = float32(prog) / float32(total)
		}
		fillRect := rl.Rectangle{X: btnRect.X, Y: btnRect.Y, Width: btnRect.Width * frac, Height: btnRect.Height}
		rl.DrawRectangleRounded(fillRect, 0.15, 6, rl.Color{R: 58, G: 118, B: 175, A: 255})
		label := fmt.Sprintf("Reviewing %d / %d...", prog, total)
		lw := measureText(label, 15)
		drawText(label, int32(btnRect.X+btnRect.Width/2)-lw/2, int32(btnRect.Y)+9, 15, rl.RayWhite)
	} else {
		btnLabel := "Run AI Game Review"
		if done {
			btnLabel = "Re-run AI Game Review"
		}
		if drawButton(btnRect, btnLabel, rl.Color{R: 46, G: 135, B: 84, A: 255}, rl.Color{R: 62, G: 162, B: 102, A: 255}, rl.RayWhite, 16) {
			a.startGameReview()
		}
	}
	y += 40

	// LLM MCP notice
	noticeCol := rl.Color{R: 235, G: 195, B: 95, A: 255}
	if done && rev.GeneratedBy != "" && rev.GeneratedBy != "local-mcts" {
		drawText("LLM Review: "+rev.GeneratedBy, int32(hudX)+16, int32(y), 13, rl.Color{R: 120, G: 220, B: 150, A: 255})
		y += 18
	} else {
		drawText("Note: Explanations require an external LLM", int32(hudX)+16, int32(y), 12, noticeCol)
		drawText("connected via MCP (go run ./cmd/mcp).", int32(hudX)+16, int32(y)+14, 12, noticeCol)
		y += 32
	}

	if !done && !running {
		drawText("Click 'Run AI Game Review' for local MCTS", int32(hudX)+16, int32(y), 13, textDim)
		drawText("ratings, or load/drop a .review.json file.", int32(hudX)+16, int32(y)+16, 13, textDim)
		return
	}

	// Current move card (with optional LLM explanation)
	if done && a.analysis.curPly == 0 && rev.Summary != "" {
		cardRect := rl.Rectangle{X: hudX + 14, Y: y, Width: hudW - 28, Height: 70}
		rl.DrawRectangleRounded(cardRect, 0.12, 6, rl.Color{R: 44, G: 49, B: 60, A: 255})
		drawText("Game Summary", int32(cardRect.X)+10, int32(cardRect.Y)+8, 14, rl.RayWhite)
		drawWrappedText(rev.Summary, int32(cardRect.X)+10, int32(cardRect.Y)+26, 40, 12, 3, textDim)
		y += 76
	} else if done && a.analysis.curPly > 0 && a.analysis.curPly-1 < len(rev.Moves) {
		mr := a.analysis.rec.Moves[a.analysis.curPly-1]
		rm := rev.Moves[a.analysis.curPly-1]
		cardH := float32(64)
		if rm.Explanation != "" {
			cardH = 104
		}
		cardRect := rl.Rectangle{X: hudX + 14, Y: y, Width: hudW - 28, Height: cardH}
		rl.DrawRectangleRounded(cardRect, 0.12, 6, rl.Color{R: 44, G: 49, B: 60, A: 255})
		rCol := moveRankColor(rm.Rank)
		rl.DrawRectangleRoundedLinesEx(cardRect, 0.12, 6, 1.5, rCol)

		moveStr := mr.Notation
		if moveStr == "" {
			moveStr = rm.PlayedMove.Algebraic()
		}
		head := fmt.Sprintf("Ply %d (%s): %s", rm.Ply, rm.Player, moveStr)
		drawText(head, int32(cardRect.X)+10, int32(cardRect.Y)+7, 14, rl.RayWhite)

		rankIconRect := rl.Rectangle{X: cardRect.X + cardRect.Width - 36, Y: cardRect.Y + 14, Width: 26, Height: 26}
		a.reviewIcons.Draw(rm.Rank, rankIconRect, 255)

		rankLine := fmt.Sprintf("%s (%s)", rm.Rank.String(), rm.Rank.Badge())
		drawText(rankLine, int32(cardRect.X)+10, int32(cardRect.Y)+26, 15, rCol)

		if !rm.IsResign {
			evalStr := fmt.Sprintf("Eval: %+.2f  Loss: %.2f", rm.PlayedEval, rm.EvalLoss)
			if rm.HasBest && rm.BestMove != rm.PlayedMove {
				evalStr = fmt.Sprintf("Best: %s (Loss: %.2f)", rm.BestMove.Algebraic(), rm.EvalLoss)
			}
			drawText(evalStr, int32(cardRect.X)+10, int32(cardRect.Y)+44, 13, textDim)
		}
		if rm.Explanation != "" {
			drawWrappedText(rm.Explanation, int32(cardRect.X)+10, int32(cardRect.Y)+62, 42, 12, 3, rl.Color{R: 215, G: 222, B: 235, A: 255})
		}
		y += cardH + 6
	}

	if !done {
		return
	}

	// 4-Player Eval Graph (clickable to jump to any ply)
	if len(rev.Moves) > 0 {
		graphRect := rl.Rectangle{X: hudX + 14, Y: y, Width: hudW - 28, Height: 68}
		a.drawAnalysisEvalGraph(graphRect, rev)
		y += 74
	}

	// Per-player accuracy & 10-rank breakdown
	availH := bottomY - y
	cardH := (availH - 12) / 4
	if cardH < 64 {
		cardH = 64
	}

	for p := game.Player(0); p < game.PlayerCount; p++ {
		if y+cardH > bottomY+2 {
			break
		}
		pSum := rev.Players[p]
		cardRect := rl.Rectangle{X: hudX + 14, Y: y, Width: hudW - 28, Height: cardH}
		rl.DrawRectangleRounded(cardRect, 0.10, 6, rl.Color{R: 40, G: 45, B: 56, A: 255})

		rl.DrawCircle(int32(cardRect.X)+12, int32(cardRect.Y)+13, 5, playerColor(p))
		name := a.analysis.rec.Seats[p]
		if name == "" {
			name = p.String()
		}
		if len(name) > 13 {
			name = name[:12] + "."
		}
		header := fmt.Sprintf("%s  %.1f%% (%d)", name, pSum.Accuracy, pSum.TotalMoves)
		drawText(header, int32(cardRect.X)+22, int32(cardRect.Y)+6, 14, rl.RayWhite)

		// 2 rows x 5 cols for all 10 ranks
		colW := (cardRect.Width - 16) / 5
		for idx, rk := range bot.AllMoveRanks {
			row := idx / 5
			col := idx % 5
			rx := int32(cardRect.X) + 8 + int32(float32(col)*colW)
			ry := int32(cardRect.Y) + 26 + int32(row)*22
			cnt := pSum.RankCounts[rk]
			rkCol := moveRankColor(rk)
			alpha := uint8(255)
			if cnt == 0 {
				rkCol.A = 95
				alpha = 95
			}
			iconRect := rl.Rectangle{X: float32(rx), Y: float32(ry) - 1, Width: 16, Height: 16}
			if a.reviewIcons.Draw(rk, iconRect, alpha) {
				drawText(fmt.Sprintf("%d", cnt), rx+19, ry+1, 13, rkCol)
			} else {
				drawText(fmt.Sprintf("%s:%d", rk.Badge(), cnt), rx, ry, 12, rkCol)
			}
		}

		y += cardH + 4
	}
}

func (a *App) drawAnalysisEvalGraph(rect rl.Rectangle, rev bot.GameReview) {
	rl.DrawRectangleRounded(rect, 0.08, 4, rl.Color{R: 24, G: 28, B: 36, A: 255})
	rl.DrawRectangleRoundedLinesEx(rect, 0.08, 4, 1, rl.Color{R: 55, G: 62, B: 76, A: 255})

	n := len(rev.Moves)
	if n == 0 {
		return
	}

	padX := float32(6)
	padY := float32(6)
	plotW := rect.Width - padX*2
	plotH := rect.Height - padY*2
	midY := rect.Y + padY + plotH/2

	// Zero-eval baseline
	rl.DrawLineEx(
		rl.Vector2{X: rect.X + padX, Y: midY},
		rl.Vector2{X: rect.X + padX + plotW, Y: midY},
		1, rl.Color{R: 60, G: 68, B: 82, A: 200},
	)

	xForPly := func(ply int) float32 {
		if n <= 1 {
			return rect.X + padX + plotW/2
		}
		return rect.X + padX + (float32(ply)/float32(n))*plotW
	}
	yForEval := func(ev float64) float32 {
		if ev > 1 {
			ev = 1
		} else if ev < -1 {
			ev = -1
		}
		return midY - float32(ev)*(plotH/2)
	}

	// Check if PlayerEvals is populated; if not (legacy .review.json), fall back to PlayedEval per mover.
	hasAllEvals := false
	for _, mr := range rev.Moves {
		if mr.PlayerEvals != [game.PlayerCount]float64{} {
			hasAllEvals = true
			break
		}
	}

	for p := game.Player(0); p < game.PlayerCount; p++ {
		col := playerColor(p)
		col.A = 215
		prevSet := false
		var prevPt rl.Vector2
		if hasAllEvals {
			prevSet = true
			prevPt = rl.Vector2{X: xForPly(0), Y: midY}
		}
		for i, mr := range rev.Moves {
			var ev float64
			if hasAllEvals {
				ev = mr.PlayerEvals[p]
			} else if mr.Player == p && !mr.IsResign {
				ev = mr.PlayedEval
			} else {
				continue
			}
			pt := rl.Vector2{X: xForPly(i + 1), Y: yForEval(ev)}
			if prevSet {
				rl.DrawLineEx(prevPt, pt, 1.5, col)
			}
			prevPt = pt
			prevSet = true
		}
	}

	// Highlight key turning points (Brilliancies & Blunders/Mistakes)
	for i, mr := range rev.Moves {
		if mr.IsResign {
			continue
		}
		if mr.Rank == bot.RankBrilliant || mr.Rank == bot.RankBlunder || mr.Rank == bot.RankMistake {
			ev := mr.PlayedEval
			if hasAllEvals {
				ev = mr.PlayerEvals[mr.Player]
			}
			pt := rl.Vector2{X: xForPly(i + 1), Y: yForEval(ev)}
			rl.DrawCircleV(pt, 2.8, moveRankColor(mr.Rank))
		}
	}

	// Current ply cursor
	cx := xForPly(a.analysis.curPly)
	rl.DrawLineEx(
		rl.Vector2{X: cx, Y: rect.Y + 3},
		rl.Vector2{X: cx, Y: rect.Y + rect.Height - 3},
		1.5, rl.Color{R: 240, G: 244, B: 255, A: 220},
	)

	// Click or drag on the graph to jump to that ply
	mouse := rl.GetMousePosition()
	if !a.settingsOpen && !a.analysis.pasteModalOpen &&
		rl.CheckCollisionPointRec(mouse, rect) && rl.IsMouseButtonDown(rl.MouseButtonLeft) {
		frac := (mouse.X - (rect.X + padX)) / plotW
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
		targetPly := int(frac*float32(n) + 0.5)
		a.setAnalysisPly(targetPly)
	}
}

func moveRankColor(r bot.MoveRank) rl.Color {
	switch r {
	case bot.RankBrilliant:
		return rl.Color{R: 38, G: 198, B: 218, A: 255}
	case bot.RankGreat:
		return rl.Color{R: 92, G: 156, B: 230, A: 255}
	case bot.RankBook:
		return rl.Color{R: 185, G: 150, B: 105, A: 255}
	case bot.RankBest:
		return rl.Color{R: 130, G: 205, B: 85, A: 255}
	case bot.RankExcellent:
		return rl.Color{R: 150, G: 210, B: 115, A: 255}
	case bot.RankGood:
		return rl.Color{R: 170, G: 195, B: 155, A: 255}
	case bot.RankInaccuracy:
		return rl.Color{R: 240, G: 200, B: 75, A: 255}
	case bot.RankMistake:
		return rl.Color{R: 235, G: 140, B: 60, A: 255}
	case bot.RankMiss:
		return rl.Color{R: 230, G: 110, B: 95, A: 255}
	case bot.RankBlunder:
		return rl.Color{R: 225, G: 68, B: 68, A: 255}
	default:
		return rl.Color{R: 170, G: 178, B: 192, A: 255}
	}
}

// clampMoveListScroll keeps moveListOffset in a valid range so the current
// ply is always visible.
func (a *App) clampMoveListScroll() {
	total := len(a.analysis.rec.Moves)
	if total == 0 {
		a.analysis.moveListOffset = 0
		return
	}

	const approxRowH = 20
	// Tabs start ~192, 4 player cards at 58px = 232 -> moveList starts ~430, bottom at height-172
	moveListH := int(a.height) - 430 - 172
	if moveListH < 60 {
		moveListH = 60
	}
	visibleRows := moveListH / approxRowH

	// Keep curPly-1 (the highlighted row) in view
	target := a.analysis.curPly - 1
	if target < 0 {
		target = 0
	}
	if a.analysis.moveListOffset > target {
		a.analysis.moveListOffset = target
	}
	if a.analysis.moveListOffset < target-visibleRows+1 {
		a.analysis.moveListOffset = target - visibleRows + 1
	}
	// Clamp to [0, total-1]
	if a.analysis.moveListOffset < 0 {
		a.analysis.moveListOffset = 0
	}
	maxOffset := total - visibleRows
	if maxOffset < 0 {
		maxOffset = 0
	}
	if a.analysis.moveListOffset > maxOffset {
		a.analysis.moveListOffset = maxOffset
	}
}

func (a *App) drawAnalysisPasteModal() {
	rl.DrawRectangle(0, 0, a.width, a.height, rl.Color{R: 0, G: 0, B: 0, A: 165})

	mw, mh := float32(720), float32(500)
	mx := float32(a.width)/2 - mw/2
	my := float32(a.height)/2 - mh/2

	rl.DrawRectangleRounded(
		rl.Rectangle{X: mx, Y: my, Width: mw, Height: mh},
		0.04, 8, rl.Color{R: 34, G: 38, B: 48, A: 255},
	)
	rl.DrawRectangleRoundedLinesEx(
		rl.Rectangle{X: mx, Y: my, Width: mw, Height: mh},
		0.04, 8, 1.5, rl.Color{R: 80, G: 92, B: 116, A: 255},
	)

	drawText("Paste Raw JSON or Chess.com PGN4", int32(mx)+20, int32(my)+18, 20, rl.RayWhite)
	drawText("Use Ctrl+V to paste, or click 'From Clipboard', then click 'Load Text'.", int32(mx)+20, int32(my)+46, 14, rl.Color{R: 170, G: 178, B: 192, A: 255})

	// Keyboard input inside modal
	if rl.IsKeyPressed(rl.KeyEscape) {
		a.analysis.pasteModalOpen = false
		return
	}
	if (rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)) && rl.IsKeyPressed(rl.KeyV) {
		if clip := rl.GetClipboardText(); clip != "" {
			a.analysis.pasteText += clip
			a.analysis.pasteError = ""
		}
	}
	for {
		ch := rl.GetCharPressed()
		if ch == 0 {
			break
		}
		a.analysis.pasteText += string(rune(ch))
		a.analysis.pasteError = ""
	}
	if rl.IsKeyPressed(rl.KeyEnter) {
		a.analysis.pasteText += "\n"
	}
	if rl.IsKeyPressed(rl.KeyBackspace) && len(a.analysis.pasteText) > 0 {
		runes := []rune(a.analysis.pasteText)
		a.analysis.pasteText = string(runes[:len(runes)-1])
	}

	boxRect := rl.Rectangle{X: mx + 20, Y: my + 74, Width: mw - 40, Height: mh - 160}
	rl.DrawRectangleRec(boxRect, rl.Color{R: 22, G: 25, B: 32, A: 255})
	rl.DrawRectangleLinesEx(boxRect, 1, rl.Color{R: 75, G: 85, B: 105, A: 255})

	rl.BeginScissorMode(int32(boxRect.X)+4, int32(boxRect.Y)+4, int32(boxRect.Width)-8, int32(boxRect.Height)-8)
	if a.analysis.pasteText == "" {
		drawText("Paste JSON or PGN4 text here...", int32(boxRect.X)+10, int32(boxRect.Y)+10, 14, rl.Color{R: 100, G: 108, B: 120, A: 200})
	} else {
		// Wrap long lines cleanly inside the box
		const maxLineChars = 84
		var lines []string
		for _, rawLine := range strings.Split(a.analysis.pasteText, "\n") {
			for len(rawLine) > maxLineChars {
				lines = append(lines, rawLine[:maxLineChars])
				rawLine = rawLine[maxLineChars:]
			}
			lines = append(lines, rawLine)
		}
		maxVis := int(boxRect.Height-16) / 18
		startIdx := 0
		if len(lines) > maxVis {
			startIdx = len(lines) - maxVis
		}
		for i, ln := range lines[startIdx:] {
			drawText(ln, int32(boxRect.X)+10, int32(boxRect.Y)+10+int32(i)*18, 14, rl.RayWhite)
		}
	}
	rl.EndScissorMode()

	if a.analysis.pasteError != "" {
		drawText(a.analysis.pasteError, int32(mx)+20, int32(my+mh)-78, 14, rl.Color{R: 230, G: 100, B: 100, A: 255})
	}

	btnY := my + mh - 54
	btnBg := rl.Color{R: 54, G: 60, B: 74, A: 255}
	btnHv := rl.Color{R: 74, G: 84, B: 102, A: 255}

	if drawButton(rl.Rectangle{X: mx + 20, Y: btnY, Width: 150, Height: 36}, "From Clipboard", btnBg, btnHv, rl.RayWhite, 15) {
		a.analysis.pasteText = rl.GetClipboardText()
		a.analysis.pasteError = ""
	}
	if drawButton(rl.Rectangle{X: mx + 180, Y: btnY, Width: 90, Height: 36}, "Clear", btnBg, btnHv, rl.RayWhite, 15) {
		a.analysis.pasteText = ""
		a.analysis.pasteError = ""
	}
	if drawButton(rl.Rectangle{X: mx + mw - 230, Y: btnY, Width: 100, Height: 36}, "Cancel", rl.Color{R: 120, G: 58, B: 62, A: 255}, rl.Color{R: 150, G: 72, B: 76, A: 255}, rl.RayWhite, 15) {
		a.analysis.pasteModalOpen = false
	}
	if drawButton(rl.Rectangle{X: mx + mw - 120, Y: btnY, Width: 100, Height: 36}, "Load Text", rl.Color{R: 46, G: 145, B: 86, A: 255}, rl.Color{R: 62, G: 172, B: 104, A: 255}, rl.RayWhite, 15) {
		if a.loadAnalysisPGNText(a.analysis.pasteText, "pasted.pgn4") {
			a.analysis.pasteModalOpen = false
		} else {
			a.analysis.pasteError = a.analysis.statusMsg
		}
	}
}

func (a *App) drawAnalysisNavRow(hudX, hudW, navY float32, btnBg, btnHv, textDim rl.Color) {
	total := len(a.analysis.rec.Moves)
	navW := (hudW - 28) / 4
	navButtons := []struct {
		label  string
		action func()
	}{
		{"|<", func() {
			if a.analysis.inVariation {
				a.exitAnalysisVariation()
			} else {
				a.setAnalysisPly(0)
			}
		}},
		{"<", func() { a.stepAnalysisBackward() }},
		{">", func() { a.stepAnalysisForward() }},
		{">|", func() {
			if a.analysis.inVariation {
				a.analysis.varCurPly = len(a.analysis.varMoves)
				a.startVariationEval()
			} else {
				a.setAnalysisPly(total)
			}
		}},
	}
	for i, nb := range navButtons {
		bx := hudX + 14 + float32(i)*navW
		br := rl.Rectangle{X: bx, Y: navY, Width: navW - 4, Height: 34}
		if drawButton(br, nb.label, btnBg, btnHv, rl.RayWhite, 18) && !a.settingsOpen {
			nb.action()
		}
	}
	if a.analysis.inVariation {
		a.analysis.varEvalMu.Lock()
		vRunning := a.analysis.varEvalRunning
		vDone := a.analysis.varEvalDone
		vVal := a.analysis.varEvalValue
		vBest := a.analysis.varEvalBest
		vHasBest := a.analysis.varEvalHasBest
		vTurn := a.analysis.varEvalTurn
		a.analysis.varEvalMu.Unlock()

		info := fmt.Sprintf("What-If +%d/%d (ply %d)", a.analysis.varCurPly, len(a.analysis.varMoves), a.analysis.varBasePly)
		if vRunning {
			info += " | Eval..."
		} else if vDone {
			if vHasBest {
				info += fmt.Sprintf(" | %s %+.2f | Best %s", vTurn.String()[:1], vVal, vBest.Algebraic())
			} else {
				info += fmt.Sprintf(" | %s %+.2f", vTurn.String()[:1], vVal)
			}
		}
		drawText(info, int32(hudX)+14, int32(navY)+38, 12, rl.Color{R: 130, G: 215, B: 255, A: 255})
		mainBtn := rl.Rectangle{X: hudX + hudW - 86, Y: navY + 36, Width: 72, Height: 20}
		if drawButton(mainBtn, "Main Line", rl.Color{R: 95, G: 65, B: 145, A: 255}, rl.Color{R: 120, G: 85, B: 175, A: 255}, rl.RayWhite, 11) && !a.settingsOpen {
			a.exitAnalysisVariation()
		}
		return
	}
	plyLabel := fmt.Sprintf("Ply %d / %d", a.analysis.curPly, total)
	pw := measureText(plyLabel, 14)
	drawText(plyLabel, int32(hudX+14+hudW/2)-pw/2, int32(navY)+38, 14, textDim)
}

func (a *App) drawAnalysisOpeningsTab(hudX, hudW, startY, bottomY float32, mouse rl.Vector2, btnBg, btnHv, textDim rl.Color) {
	a.analysis.openingMu.Lock()
	loading := a.analysis.openingLoading
	ob := a.analysis.openingBook
	a.analysis.openingMu.Unlock()

	y := startY
	hdrText := "Indexing replays..."
	if !loading && ob != nil {
		hdrText = fmt.Sprintf("Opening Book (%d games)", ob.GamesIndexed)
	}
	drawText(hdrText, int32(hudX)+14, int32(y)+6, 14, rl.RayWhite)
	if a.analysis.loaded {
		if drawButton(rl.Rectangle{X: hudX + hudW - 88, Y: y, Width: 74, Height: 26}, "Reset", btnBg, btnHv, rl.RayWhite, 13) && !a.settingsOpen {
			a.setAnalysisPly(0)
		}
	} else {
		if drawButton(rl.Rectangle{X: hudX + hudW - 88, Y: y, Width: 74, Height: 26}, "Refresh", btnBg, btnHv, rl.RayWhite, 13) && !a.settingsOpen {
			a.startOpeningBookLoad()
		}
	}
	y += 32

	curBoard := game.NewGame(game.ModeFFA)
	if a.analysis.loaded && a.analysis.curPly < len(a.analysis.snapshots) {
		curBoard = a.analysis.snapshots[a.analysis.curPly]
	}

	rl.DrawCircle(int32(hudX)+22, int32(y)+8, 5, playerColor(curBoard.Turn))
	drawText(fmt.Sprintf("%s to move (Ply %d)", curBoard.Turn, a.analysis.curPly), int32(hudX)+34, int32(y)+1, 14, textDim)
	y += 22

	listRect := rl.Rectangle{X: hudX + 14, Y: y, Width: hudW - 28, Height: bottomY - y}
	if listRect.Height < 80 {
		listRect.Height = 80
	}
	rl.DrawRectangleRec(listRect, rl.Color{R: 28, G: 32, B: 40, A: 255})
	rl.DrawRectangleLinesEx(listRect, 1, rl.Color{R: 50, G: 56, B: 68, A: 255})

	// Column headers
	drawText("Move", int32(listRect.X)+8, int32(listRect.Y)+6, 12, textDim)
	drawText("Games", int32(listRect.X)+112, int32(listRect.Y)+6, 12, textDim)
	drawText("Win%", int32(listRect.X)+186, int32(listRect.Y)+6, 12, textDim)
	drawText("Avg", int32(listRect.X)+240, int32(listRect.Y)+6, 12, textDim)

	if loading || ob == nil {
		drawText("Building opening statistics...", int32(listRect.X)+12, int32(listRect.Y)+34, 14, textDim)
		return
	}

	stats := ob.Lookup(curBoard)
	if len(stats) == 0 {
		drawText("No opening games from this position.", int32(listRect.X)+12, int32(listRect.Y)+34, 13, textDim)
		return
	}

	const rowH = float32(28)
	bodyY := listRect.Y + 24
	bodyH := listRect.Height - 26
	visRows := int(bodyH / rowH)
	if visRows < 1 {
		visRows = 1
	}

	if !a.settingsOpen && !a.analysis.pasteModalOpen && rl.CheckCollisionPointRec(mouse, listRect) {
		wheel := rl.GetMouseWheelMove()
		a.analysis.openingOffset -= int(wheel * 2)
	}
	maxOff := len(stats) - visRows
	if maxOff < 0 {
		maxOff = 0
	}
	if a.analysis.openingOffset < 0 {
		a.analysis.openingOffset = 0
	} else if a.analysis.openingOffset > maxOff {
		a.analysis.openingOffset = maxOff
	}

	rl.BeginScissorMode(int32(listRect.X), int32(bodyY), int32(listRect.Width), int32(bodyH))
	for i := 0; i < visRows+1; i++ {
		idx := i + a.analysis.openingOffset
		if idx >= len(stats) {
			break
		}
		st := stats[idx]
		ry := bodyY + float32(i)*rowH
		rowRect := rl.Rectangle{X: listRect.X + 2, Y: ry + 1, Width: listRect.Width - 4, Height: rowH - 2}
		hovered := !a.settingsOpen && !a.analysis.pasteModalOpen && rl.CheckCollisionPointRec(mouse, rowRect)
		bg := rl.Color{R: 36, G: 41, B: 50, A: 255}
		if hovered {
			bg = rl.Color{R: 52, G: 66, B: 90, A: 255}
		}
		rl.DrawRectangleRounded(rowRect, 0.12, 4, bg)

		note := st.Notation
		if len(note) > 11 {
			note = note[:11]
		}
		drawText(note, int32(rowRect.X)+6, int32(rowRect.Y)+6, 13, rl.RayWhite)
		drawText(fmt.Sprintf("%d (%.0f%%)", st.Count, st.Pct), int32(rowRect.X)+106, int32(rowRect.Y)+6, 12, textDim)
		drawText(fmt.Sprintf("%.0f%%", st.WinRate), int32(rowRect.X)+184, int32(rowRect.Y)+6, 12, rl.Color{R: 120, G: 220, B: 150, A: 255})
		drawText(fmt.Sprintf("%.1f", st.AvgPts), int32(rowRect.X)+238, int32(rowRect.Y)+6, 12, rl.Color{R: 235, G: 195, B: 95, A: 255})

		if hovered && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			a.playOpeningMove(st)
		}
	}
	rl.EndScissorMode()
}

func (a *App) playOpeningMove(st bot.OpeningMoveStat) {
	if !a.analysis.loaded {
		rec := storage.GameRecord{
			Version: 1,
			Mode:    game.ModeFFA,
			Outcome: storage.Outcome{WinnerTeam: -1},
			Moves: []storage.MoveRecord{
				{
					Ply:      1,
					Player:   game.Red,
					Move:     st.Move,
					Notation: st.Notation,
				},
			},
		}
		a.applyLoadedRecord(rec, "opening_explorer")
		a.analysis.activeTab = tabOpenings
		a.setAnalysisPly(1)
		return
	}

	cur := a.analysis.curPly
	if cur < len(a.analysis.rec.Moves) && a.analysis.rec.Moves[cur].Move == st.Move {
		a.setAnalysisPly(cur + 1)
		return
	}
	if cur >= len(a.analysis.snapshots) {
		return
	}

	mover := a.analysis.snapshots[cur].Turn
	trimmed := append([]storage.MoveRecord(nil), a.analysis.rec.Moves[:cur]...)
	trimmed = append(trimmed, storage.MoveRecord{
		Ply:      cur + 1,
		Player:   mover,
		Move:     st.Move,
		Notation: st.Notation,
	})
	a.analysis.rec.Moves = trimmed
	snaps, err := bot.BuildSnapshotsFromRecord(a.analysis.rec)
	if err == nil {
		a.analysis.snapshots = snaps
		a.analysis.reviewMu.Lock()
		a.analysis.reviewDone = false
		a.analysis.review = bot.GameReview{}
		a.analysis.reviewMu.Unlock()
		a.setAnalysisPly(cur + 1)
	}
}

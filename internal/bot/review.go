package bot

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"

	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

// MoveRank classifies the quality of a played move.
type MoveRank uint8

const (
	RankBrilliant MoveRank = iota
	RankGreat
	RankBook
	RankBest
	RankExcellent
	RankGood
	RankInaccuracy
	RankMistake
	RankMiss
	RankBlunder
	RankResign
)

// AllMoveRanks lists the 10 ranked move classifications in display order.
var AllMoveRanks = []MoveRank{
	RankBrilliant,
	RankGreat,
	RankBook,
	RankBest,
	RankExcellent,
	RankGood,
	RankInaccuracy,
	RankMistake,
	RankMiss,
	RankBlunder,
}

// String returns the human-readable label for a MoveRank.
func (r MoveRank) String() string {
	switch r {
	case RankBrilliant:
		return "Brilliant"
	case RankGreat:
		return "Great"
	case RankBook:
		return "Book"
	case RankBest:
		return "Best"
	case RankExcellent:
		return "Excellent"
	case RankGood:
		return "Good"
	case RankInaccuracy:
		return "Inaccuracy"
	case RankMistake:
		return "Mistake"
	case RankMiss:
		return "Miss"
	case RankBlunder:
		return "Blunder"
	case RankResign:
		return "Resign"
	default:
		return "Unknown"
	}
}

// Badge returns a short ASCII-safe badge for compact UI display.
func (r MoveRank) Badge() string {
	switch r {
	case RankBrilliant:
		return "!!"
	case RankGreat:
		return "!"
	case RankBook:
		return "BK"
	case RankBest:
		return "*"
	case RankExcellent:
		return "++"
	case RankGood:
		return "+"
	case RankInaccuracy:
		return "?!"
	case RankMistake:
		return "?"
	case RankMiss:
		return "X"
	case RankBlunder:
		return "??"
	case RankResign:
		return "R"
	default:
		return ""
	}
}

// ParseMoveRank parses a rank name (case-insensitive) into a MoveRank.
func ParseMoveRank(s string) (MoveRank, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "brilliant", "!!":
		return RankBrilliant, true
	case "great", "!":
		return RankGreat, true
	case "book", "bk":
		return RankBook, true
	case "best", "*":
		return RankBest, true
	case "excellent", "++":
		return RankExcellent, true
	case "good", "+":
		return RankGood, true
	case "inaccuracy", "?!":
		return RankInaccuracy, true
	case "mistake", "?":
		return RankMistake, true
	case "miss", "x":
		return RankMiss, true
	case "blunder", "??":
		return RankBlunder, true
	case "resign", "r":
		return RankResign, true
	default:
		return 0, false
	}
}

// MoveReview holds the AI/LLM evaluation, classification, and optional explanation for a single ply.
type MoveReview struct {
	Ply         int                       `json:"ply"`
	Player      game.Player               `json:"player"`
	PlayedMove  game.Move                 `json:"played_move"`
	BestMove    game.Move                 `json:"best_move,omitempty"`
	HasBest     bool                      `json:"has_best,omitempty"`
	Rank        MoveRank                  `json:"rank"`
	RankName    string                    `json:"rank_name,omitempty"`
	PlayedEval  float64                   `json:"played_eval"`
	BestEval    float64                   `json:"best_eval"`
	EvalLoss    float64                   `json:"eval_loss"`
	PlayerEvals [game.PlayerCount]float64 `json:"player_evals,omitempty"`
	IsResign    bool                      `json:"is_resign,omitempty"`
	Explanation string                    `json:"explanation,omitempty"`
}

// PlayerReviewSummary aggregates accuracy and rank counts for one seat.
type PlayerReviewSummary struct {
	Accuracy   float64 `json:"accuracy"`
	TotalMoves int     `json:"total_moves"`
	RankCounts [11]int `json:"rank_counts"`
}

// GameReview holds the complete AI/LLM review of a game.
type GameReview struct {
	Summary     string                                `json:"summary,omitempty"`
	GeneratedBy string                                `json:"generated_by,omitempty"`
	Moves       []MoveReview                          `json:"moves"`
	Players     [game.PlayerCount]PlayerReviewSummary `json:"players"`
}

// LoadReviewModel loads models/latest.json if available, otherwise returns DefaultTier1Model.
func LoadReviewModel() *ModelWeights {
	if m, err := LoadModelFile("models/latest.json"); err == nil && m != nil {
		return m
	}
	return DefaultTier1Model()
}

// ReviewGame evaluates every move in moves using MCTS backed by model.
// snapshots must have length >= len(moves)+1 where snapshots[i] is the state before moves[i].
func ReviewGame(snapshots []*game.Game, moves []storage.MoveRecord, model *ModelWeights, iterations int, onProgress func(done, total int)) GameReview {
	if model == nil {
		model = LoadReviewModel()
	}
	if iterations <= 0 {
		iterations = 64
	}

	mcts := NewMCTSBot(model, MCTSConfig{
		Iterations:   iterations,
		ExplorationC: 1.4,
	}, 42)

	res := GameReview{
		GeneratedBy: "local-mcts",
		Moves:       make([]MoveReview, len(moves)),
	}
	var accSum [game.PlayerCount]float64

	total := len(moves)
	for i, mr := range moves {
		var before, after *game.Game
		if i < len(snapshots) {
			before = snapshots[i]
		}
		if i+1 < len(snapshots) {
			after = snapshots[i+1]
		}

		rev := MoveReview{
			Ply:        i + 1,
			Player:     mr.Player,
			PlayedMove: mr.Move,
			IsResign:   mr.IsResign,
		}

		if mr.IsResign || before == nil || before.GameOver || before.Eliminated[mr.Player] {
			rev.Rank = RankResign
			rev.RankName = rev.Rank.String()
			if after != nil {
				for p := game.Player(0); p < game.PlayerCount; p++ {
					rev.PlayerEvals[p] = model.EvaluatePosition(after, p)
				}
			}
			res.Moves[i] = rev
			if onProgress != nil {
				onProgress(i+1, total)
			}
			continue
		}

		rev = evaluateSingleMove(mcts, before, after, i, mr)
		rev.RankName = rev.Rank.String()
		if after != nil {
			for p := game.Player(0); p < game.PlayerCount; p++ {
				rev.PlayerEvals[p] = model.EvaluatePosition(after, p)
			}
		}
		res.Moves[i] = rev

		p := mr.Player
		res.Players[p].TotalMoves++
		if int(rev.Rank) < len(res.Players[p].RankCounts) {
			res.Players[p].RankCounts[rev.Rank]++
		}
		moveAcc := 100.0 * math.Exp(-3.5*rev.EvalLoss)
		if moveAcc > 100 {
			moveAcc = 100
		} else if moveAcc < 0 {
			moveAcc = 0
		}
		accSum[p] += moveAcc

		if onProgress != nil {
			onProgress(i+1, total)
		}
	}

	for p := game.Player(0); p < game.PlayerCount; p++ {
		if res.Players[p].TotalMoves > 0 {
			res.Players[p].Accuracy = accSum[p] / float64(res.Players[p].TotalMoves)
		}
	}

	return res
}

func evaluateSingleMove(mcts *MCTSBot, before, after *game.Game, plyIdx int, mr storage.MoveRecord) MoveReview {
	player := mr.Player
	state := before.Clone()
	if state.Turn != player {
		state.Turn = player
	}

	rev := MoveReview{
		Ply:        plyIdx + 1,
		Player:     player,
		PlayedMove: mr.Move,
	}

	root := &mctsNode{state: state}
	mcts.expand(root)
	if len(root.children) == 0 {
		rev.Rank = RankGood
		return rev
	}

	for iter := 0; iter < mcts.Config.Iterations; iter++ {
		node := root
		for node.expanded && len(node.children) > 0 && !node.state.GameOver {
			node = mcts.selectChild(node)
		}
		if !node.state.GameOver && node.visits > 0 && !node.expanded {
			mcts.expand(node)
			if len(node.children) > 0 {
				node = node.children[0]
			}
		}
		vals := mcts.evaluateLeaf(node.state)
		for cur := node; cur != nil; cur = cur.parent {
			cur.visits++
			for p := game.Player(0); p < game.PlayerCount; p++ {
				cur.valueSum[p] += vals[p]
			}
		}
	}

	childEval := func(ch *mctsNode) float64 {
		if ch.visits > 0 {
			return ch.valueSum[player] / float64(ch.visits)
		}
		return mcts.Model.EvaluatePosition(ch.state, player)
	}

	bestChild := root.children[0]
	bestEval := childEval(bestChild)
	secondBestEval := -2.0
	var playedChild *mctsNode

	for idx, ch := range root.children {
		if ch.move == mr.Move {
			playedChild = ch
		}
		if idx == 0 {
			continue
		}
		q := childEval(ch)
		if q > bestEval || (q == bestEval && ch.visits > bestChild.visits) {
			secondBestEval = bestEval
			bestEval = q
			bestChild = ch
		} else if q > secondBestEval {
			secondBestEval = q
		}
	}

	playedEval := bestEval
	if playedChild != nil {
		playedEval = childEval(playedChild)
	} else if after != nil {
		playedEval = mcts.Model.EvaluatePosition(after, player)
	}

	beforeEval := mcts.Model.EvaluatePosition(state, player)

	// Delivering checkmate in 4PC earns CheckmateBonus (+20) and eliminates an opponent.
	// MCTS may not credit immediate Chess.com '#' eliminations or may penalize sacrificing a piece for mate.
	deliveredMate := mr.IsCheckmate || deliveredCheckmateElimination(state, after, player)
	if deliveredMate {
		if playedEval < bestEval {
			playedEval = bestEval
		}
		rev.BestMove = mr.Move
		rev.HasBest = true
		rev.BestEval = bestEval
		rev.PlayedEval = playedEval
		rev.EvalLoss = 0
		if isTacticalSacrifice(state, player, mr.Move) {
			rev.Rank = RankBrilliant
		} else {
			rev.Rank = RankBest
		}
		return rev
	}

	delta := bestEval - playedEval
	if delta < 0 {
		delta = 0
	}

	rev.BestMove = bestChild.move
	rev.HasBest = true
	rev.BestEval = bestEval
	rev.PlayedEval = playedEval
	rev.EvalLoss = delta
	rev.Rank = classifyMove(state, player, plyIdx, mr.Move, bestChild.move, beforeEval, bestEval, secondBestEval, playedEval, delta, len(root.children))
	return rev
}

func deliveredCheckmateElimination(before, after *game.Game, mover game.Player) bool {
	if before == nil || after == nil {
		return false
	}
	if after.Scores[mover]-before.Scores[mover] >= game.CheckmateBonus {
		return true
	}
	for opp := game.Player(0); opp < game.PlayerCount; opp++ {
		if opp != mover && !before.Eliminated[opp] && after.Eliminated[opp] && after.InCheck(opp) {
			return true
		}
	}
	return false
}

func classifyMove(
	before *game.Game,
	player game.Player,
	plyIdx int,
	played game.Move,
	best game.Move,
	beforeEval float64,
	bestEval float64,
	secondBestEval float64,
	playedEval float64,
	delta float64,
	numLegal int,
) MoveRank {
	isCapture := !before.Board[played.To.Row][played.To.Col].IsEmpty()

	// Book: opening moves (first 2 rounds = 8 plies) that stay near optimal without capturing.
	if plyIdx < 8 && delta <= 0.04 && !isCapture {
		return RankBook
	}

	// Brilliant: tactical sacrifice that maintains or improves evaluation.
	if isTacticalSacrifice(before, player, played) && delta <= 0.035 && playedEval >= -0.05 {
		return RankBrilliant
	}

	// Great: the only strong move in a critical position.
	if (played == best || delta <= 0.015) && numLegal > 1 && secondBestEval > -1.5 && (bestEval-secondBestEval) >= 0.08 {
		return RankGreat
	}

	// Miss: failed to capitalize on a significant tactical gain that was available.
	if (bestEval-beforeEval) >= 0.14 && delta >= 0.10 {
		return RankMiss
	}

	if played == best || delta <= 0.012 {
		return RankBest
	}
	if delta <= 0.035 {
		return RankExcellent
	}
	if delta <= 0.08 {
		return RankGood
	}
	if delta <= 0.16 {
		return RankInaccuracy
	}
	if delta <= 0.30 {
		return RankMistake
	}
	return RankBlunder
}

func isTacticalSacrifice(before *game.Game, player game.Player, mv game.Move) bool {
	mover := before.Board[mv.From.Row][mv.From.Col]
	if mover.IsEmpty() || mover.Type == game.Pawn || mover.Type == game.King {
		return false
	}
	captured := before.Board[mv.To.Row][mv.To.Col]
	moverVal := pieceValue(mover.Type)
	capVal := 0
	if !captured.IsEmpty() {
		capVal = pieceValue(captured.Type)
	}
	if capVal >= moverVal {
		return false
	}
	after := before.Clone()
	if err := after.MakeMove(mv); err != nil {
		return false
	}
	return after.IsSquareAttacked(mv.To, player)
}

func pieceValue(pt game.PieceType) int {
	switch pt {
	case game.Pawn:
		return 1
	case game.Knight, game.Bishop:
		return 3
	case game.Rook:
		return 5
	case game.Queen:
		return 9
	default:
		return 0
	}
}

// RecalculateSummary recomputes per-player rank counts, RankName strings, and accuracy
// after moves have been created or edited (for example, by an LLM via MCP).
func (r *GameReview) RecalculateSummary() {
	r.Players = [game.PlayerCount]PlayerReviewSummary{}
	var accSum [game.PlayerCount]float64
	for i := range r.Moves {
		mr := &r.Moves[i]
		mr.RankName = mr.Rank.String()
		if mr.IsResign || mr.Rank == RankResign {
			continue
		}
		p := mr.Player
		if p < 0 || p >= game.PlayerCount {
			continue
		}
		r.Players[p].TotalMoves++
		if int(mr.Rank) < len(r.Players[p].RankCounts) {
			r.Players[p].RankCounts[mr.Rank]++
		}
		moveAcc := 100.0 * math.Exp(-3.5*mr.EvalLoss)
		if moveAcc > 100 {
			moveAcc = 100
		} else if moveAcc < 0 {
			moveAcc = 0
		}
		accSum[p] += moveAcc
	}
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if r.Players[p].TotalMoves > 0 {
			r.Players[p].Accuracy = accSum[p] / float64(r.Players[p].TotalMoves)
		}
	}
}

// SaveReviewFile writes a GameReview as indented JSON to path.
func SaveReviewFile(path string, rev GameReview) error {
	rev.RecalculateSummary()
	data, err := json.MarshalIndent(rev, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// ParseReviewJSON unmarshals a GameReview JSON payload and recalculates summaries.
func ParseReviewJSON(data []byte) (GameReview, error) {
	var rev GameReview
	if err := json.Unmarshal(data, &rev); err != nil {
		return GameReview{}, err
	}
	for i := range rev.Moves {
		if rev.Moves[i].RankName != "" {
			if parsed, ok := ParseMoveRank(rev.Moves[i].RankName); ok {
				rev.Moves[i].Rank = parsed
			}
		}
	}
	rev.RecalculateSummary()
	return rev, nil
}

// LoadReviewFile reads and parses a .review.json file from path.
func LoadReviewFile(path string) (GameReview, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return GameReview{}, err
	}
	return ParseReviewJSON(data)
}

// BuildSnapshotsFromRecord replays every MoveRecord from rec and returns
// a snapshot of the game state after each ply (index 0 = initial board).
func BuildSnapshotsFromRecord(rec storage.GameRecord) ([]*game.Game, error) {
	g, err := storage.NewGameFromRecord(rec)
	if err != nil {
		g = game.NewGame(rec.Mode)
		g.DisableAutoDraw = true
		g.AllowResignedSelfCapture = rec.AllowResignedSelfCapture
	}

	snaps := make([]*game.Game, 0, len(rec.Moves)+1)
	snaps = append(snaps, g.Clone())

	advancePastElim := func(from game.Player) {
		if g.GameOver {
			return
		}
		for g.Eliminated[g.Turn] {
			next := (g.Turn + 1) % game.PlayerCount
			if next == from {
				break
			}
			g.Turn = next
		}
	}

	for _, mr := range rec.Moves {
		if g.GameOver {
			snaps = append(snaps, g.Clone())
			continue
		}
		if mr.IsResign {
			g.Resign(mr.Player)
			if g.Turn == mr.Player {
				advancePastElim(mr.Player)
			}
		} else {
			if err := g.MakeMove(mr.Move); err != nil {
				snaps = append(snaps, g.Clone())
				return snaps, fmt.Errorf("ply %d: %w", len(snaps), err)
			}
			if mr.IsCheckmate && !g.GameOver {
				for opp := game.Player(0); opp < game.PlayerCount; opp++ {
					if opp != mr.Player && !g.Eliminated[opp] &&
						g.InCheck(opp) && len(g.LegalMovesFor(opp)) == 0 {
						g.Eliminated[opp] = true
						g.Resigned[opp] = true
						advancePastElim(opp)
					}
				}
			}
			if mr.ResignAfter && !g.GameOver {
				g.Resign(mr.Player)
				if g.Turn == mr.Player {
					advancePastElim(mr.Player)
				}
			}
		}
		snaps = append(snaps, g.Clone())
	}
	return snaps, nil
}

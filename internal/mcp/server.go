package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

// Server implements a stdio Model Context Protocol (MCP) server for LLM-powered
// 4-player chess game reviews.
type Server struct {
	model *bot.ModelWeights
}

// NewServer creates a new MCP server backed by the trained review model (or default).
func NewServer() *Server {
	return &Server{
		model: bot.LoadReviewModel(),
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve reads newline-delimited JSON-RPC 2.0 requests from r and writes responses to w.
func (s *Server) Serve(r io.Reader, w io.Writer) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 1024*1024), 16*1024*1024)
	enc := json.NewEncoder(w)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
			})
			continue
		}
		resp, shouldReply := s.HandleRequest(req)
		if shouldReply {
			if err := enc.Encode(resp); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

// HandleRequest processes a single JSON-RPC 2.0 request and returns (response, shouldReply).
func (s *Server) HandleRequest(req rpcRequest) (rpcResponse, bool) {
	isNotification := len(req.ID) == 0 || string(req.ID) == "null"

	switch req.Method {
	case "initialize":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "fourpchess-review-mcp",
					"version": "1.0.0",
				},
			},
		}, true
	case "notifications/initialized":
		return rpcResponse{}, false
	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}, !isNotification
	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": toolDefinitions()},
		}, true
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid tools/call params: " + err.Error()},
			}, true
		}
		res, isErr := s.callTool(params.Name, params.Arguments)
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": res},
				},
				"isError": isErr,
			},
		}, true
	default:
		if isNotification {
			return rpcResponse{}, false
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}, true
	}
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "parse_and_analyze_game",
			"description": "Parses a 4-player chess replay (.pgn4, .pgn, .json file path or raw PGN4/JSON text) and runs MCTS baseline evaluation per ply so an LLM can write move-by-move explanations.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":       map[string]any{"type": "string", "description": "Path to a .pgn4, .pgn, or .json replay file."},
					"pgn4":       map[string]any{"type": "string", "description": "Raw PGN4 or JSON replay text (used if path is omitted)."},
					"iterations": map[string]any{"type": "integer", "description": "MCTS iterations per move (default 48)."},
				},
			},
		},
		{
			"name":        "get_position_context",
			"description": "Returns the board state, scores, checks, and top legal moves at a specific ply (0 = initial board).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{"type": "string", "description": "Path to replay file."},
					"pgn4": map[string]any{"type": "string", "description": "Raw PGN4 or JSON replay text."},
					"ply":  map[string]any{"type": "integer", "description": "0-based ply index to inspect."},
				},
				"required": []string{"ply"},
			},
		},
		{
			"name":        "save_llm_review",
			"description": "Creates and saves a .review.json file with LLM move rankings (brilliant, great, book, best, excellent, good, inaccuracy, mistake, miss, blunder) and explanations behind each rating.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"game_path":    map[string]any{"type": "string", "description": "Path to source replay file."},
					"pgn4":         map[string]any{"type": "string", "description": "Raw PGN4/JSON text if game_path is not used."},
					"output_path":  map[string]any{"type": "string", "description": "Output .review.json path (defaults to <game_path>.review.json)."},
					"summary":      map[string]any{"type": "string", "description": "Overall game review summary."},
					"generated_by": map[string]any{"type": "string", "description": "Model/LLM name (e.g. 'claude-sonnet' or 'gemini')."},
					"moves": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"ply":         map[string]any{"type": "integer"},
								"rank":        map[string]any{"type": "string", "description": "One of: brilliant, great, book, best, excellent, good, inaccuracy, mistake, miss, blunder"},
								"explanation": map[string]any{"type": "string", "description": "Reasoning behind the rating."},
							},
							"required": []string{"ply", "rank", "explanation"},
						},
					},
				},
				"required": []string{"moves"},
			},
		},
		{
			"name":        "get_review_schema",
			"description": "Returns the supported move rank names and .review.json schema.",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}

func (s *Server) callTool(name string, rawArgs json.RawMessage) (string, bool) {
	switch name {
	case "get_review_schema":
		ranks := make([]string, 0, len(bot.AllMoveRanks))
		for _, r := range bot.AllMoveRanks {
			ranks = append(ranks, strings.ToLower(r.String()))
		}
		out, _ := json.MarshalIndent(map[string]any{
			"ranks":        ranks,
			"note":         "An external LLM is required to generate explanations via save_llm_review. Load the resulting .review.json file in the Four Player Chess Analysis -> Game Review tab.",
			"output_ext":   ".review.json",
			"default_path": "<game_path>.review.json",
		}, "", "  ")
		return string(out), false

	case "parse_and_analyze_game":
		var args struct {
			Path       string `json:"path"`
			PGN4       string `json:"pgn4"`
			Iterations int    `json:"iterations"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return "invalid arguments: " + err.Error(), true
		}
		rec, snaps, err := loadGameAndSnapshots(args.Path, args.PGN4)
		if err != nil {
			return err.Error(), true
		}
		iters := args.Iterations
		if iters <= 0 {
			iters = 48
		}
		rev := bot.ReviewGame(snaps, rec.Moves, s.model, iters, nil)

		type plyInfo struct {
			Ply          int     `json:"ply"`
			Player       string  `json:"player"`
			Seat         string  `json:"seat"`
			Notation     string  `json:"notation"`
			IsResign     bool    `json:"is_resign,omitempty"`
			IsCheckmate  bool    `json:"is_checkmate,omitempty"`
			BaselineRank string  `json:"baseline_rank"`
			BestMove     string  `json:"best_move,omitempty"`
			PlayedEval   float64 `json:"played_eval"`
			BestEval     float64 `json:"best_eval"`
			EvalLoss     float64 `json:"eval_loss"`
			ScoresAfter  [4]int  `json:"scores_after"`
		}
		plies := make([]plyInfo, 0, len(rec.Moves))
		for i, mr := range rec.Moves {
			rm := rev.Moves[i]
			bestStr := ""
			if rm.HasBest {
				bestStr = rm.BestMove.Algebraic()
			}
			plies = append(plies, plyInfo{
				Ply:          i + 1,
				Player:       mr.Player.String(),
				Seat:         rec.Seats[mr.Player],
				Notation:     mr.Notation,
				IsResign:     mr.IsResign,
				IsCheckmate:  mr.IsCheckmate,
				BaselineRank: strings.ToLower(rm.Rank.String()),
				BestMove:     bestStr,
				PlayedEval:   rm.PlayedEval,
				BestEval:     rm.BestEval,
				EvalLoss:     rm.EvalLoss,
				ScoresAfter:  mr.Scores,
			})
		}
		out, _ := json.MarshalIndent(map[string]any{
			"mode":        rec.Mode.String(),
			"seats":       rec.Seats,
			"final_score": rec.Scores,
			"total_plies": len(rec.Moves),
			"players":     rev.Players,
			"plies":       plies,
		}, "", "  ")
		return string(out), false

	case "get_position_context":
		var args struct {
			Path string `json:"path"`
			PGN4 string `json:"pgn4"`
			Ply  int    `json:"ply"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return "invalid arguments: " + err.Error(), true
		}
		rec, snaps, err := loadGameAndSnapshots(args.Path, args.PGN4)
		if err != nil {
			return err.Error(), true
		}
		if args.Ply < 0 || args.Ply >= len(snaps) {
			return fmt.Sprintf("ply %d out of range [0, %d]", args.Ply, len(snaps)-1), true
		}
		g := snaps[args.Ply]
		legal := g.LegalMoves()
		legalStrs := make([]string, 0, len(legal))
		for _, mv := range legal {
			legalStrs = append(legalStrs, mv.Algebraic())
		}
		inCheck := [4]bool{}
		for p := game.Player(0); p < game.PlayerCount; p++ {
			if !g.Eliminated[p] {
				inCheck[p] = g.InCheck(p)
			}
		}
		out, _ := json.MarshalIndent(map[string]any{
			"ply":         args.Ply,
			"turn":        g.Turn.String(),
			"seat":        rec.Seats[g.Turn],
			"scores":      g.Scores,
			"eliminated":  g.Eliminated,
			"resigned":    g.Resigned,
			"in_check":    inCheck,
			"game_over":   g.GameOver,
			"board_fen":   storage.EncodeBoard(g),
			"legal_count": len(legalStrs),
			"legal_moves": legalStrs,
		}, "", "  ")
		return string(out), false

	case "save_llm_review":
		var args struct {
			GamePath    string `json:"game_path"`
			PGN4        string `json:"pgn4"`
			OutputPath  string `json:"output_path"`
			Summary     string `json:"summary"`
			GeneratedBy string `json:"generated_by"`
			Moves       []struct {
				Ply         int    `json:"ply"`
				Rank        string `json:"rank"`
				Explanation string `json:"explanation"`
			} `json:"moves"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return "invalid arguments: " + err.Error(), true
		}
		rec, snaps, err := loadGameAndSnapshots(args.GamePath, args.PGN4)
		if err != nil {
			return err.Error(), true
		}
		rev := bot.ReviewGame(snaps, rec.Moves, s.model, 32, nil)
		rev.Summary = strings.TrimSpace(args.Summary)
		if strings.TrimSpace(args.GeneratedBy) != "" {
			rev.GeneratedBy = strings.TrimSpace(args.GeneratedBy)
		} else {
			rev.GeneratedBy = "llm-mcp"
		}

		for _, am := range args.Moves {
			if am.Ply < 1 || am.Ply > len(rev.Moves) {
				return fmt.Sprintf("invalid ply %d (must be 1..%d)", am.Ply, len(rev.Moves)), true
			}
			rk, ok := bot.ParseMoveRank(am.Rank)
			if !ok {
				return fmt.Sprintf("invalid rank %q at ply %d", am.Rank, am.Ply), true
			}
			rev.Moves[am.Ply-1].Rank = rk
			rev.Moves[am.Ply-1].RankName = rk.String()
			rev.Moves[am.Ply-1].Explanation = strings.TrimSpace(am.Explanation)
		}
		rev.RecalculateSummary()

		outPath := strings.TrimSpace(args.OutputPath)
		if outPath == "" && strings.TrimSpace(args.GamePath) != "" {
			outPath = args.GamePath + ".review.json"
		}
		if outPath != "" {
			if err := bot.SaveReviewFile(outPath, rev); err != nil {
				return "save error: " + err.Error(), true
			}
		}

		payload, _ := json.MarshalIndent(map[string]any{
			"saved_path": outPath,
			"review":     rev,
		}, "", "  ")
		return string(payload), false

	default:
		return "unknown tool: " + name, true
	}
}

func loadGameAndSnapshots(path, rawText string) (storage.GameRecord, []*game.Game, error) {
	var rec storage.GameRecord
	var err error
	path = strings.TrimSpace(path)
	rawText = strings.TrimSpace(rawText)
	switch {
	case path != "":
		ext := strings.ToLower(filepath.Ext(path))
		if ext == ".json" {
			rec, err = storage.LoadGameRecordFile(path)
		} else {
			rec, err = storage.LoadPGN4File(path)
		}
	case rawText != "":
		if strings.HasPrefix(rawText, "{") {
			rec, err = storage.ParseArchiveOrRecordJSON(rawText)
		} else {
			rec, err = storage.ParsePGN4(rawText)
		}
	default:
		return storage.GameRecord{}, nil, fmt.Errorf("either path or pgn4 must be provided")
	}
	if err != nil {
		return storage.GameRecord{}, nil, err
	}
	snaps, err := bot.BuildSnapshotsFromRecord(rec)
	if err != nil && len(snaps) == 0 {
		return storage.GameRecord{}, nil, err
	}
	return rec, snaps, nil
}

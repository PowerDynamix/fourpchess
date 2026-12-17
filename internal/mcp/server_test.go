package mcp

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"fourpchess/internal/bot"
)

func TestMCPInitializeAndToolsList(t *testing.T) {
	srv := NewServer()

	resp, ok := srv.HandleRequest(rpcRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage("1"),
		Method:  "initialize",
	})
	if !ok || resp.Error != nil {
		t.Fatalf("initialize failed: ok=%v err=%v", ok, resp.Error)
	}

	resp, ok = srv.HandleRequest(rpcRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage("2"),
		Method:  "tools/list",
	})
	if !ok || resp.Error != nil {
		t.Fatalf("tools/list failed: ok=%v err=%v", ok, resp.Error)
	}
}

func TestMCPSaveLLMReviewRoundTrip(t *testing.T) {
	srv := NewServer()
	outPath := filepath.Join(t.TempDir(), "sample.review.json")
	args, _ := json.Marshal(map[string]any{
		"pgn4":         "1. h2-h4 .. b10-c10 .. h13-h11 .. m5-l5",
		"output_path":  outPath,
		"summary":      "Solid symmetrical opening by all four players.",
		"generated_by": "test-llm",
		"moves": []map[string]any{
			{"ply": 1, "rank": "book", "explanation": "Red claims center space."},
			{"ply": 2, "rank": "brilliant", "explanation": "Blue prepares rapid development."},
		},
	})

	resp, ok := srv.HandleRequest(rpcRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage("3"),
		Method:  "tools/call",
		Params: json.RawMessage(mustJSON(map[string]any{
			"name":      "save_llm_review",
			"arguments": json.RawMessage(args),
		})),
	})
	if !ok || resp.Error != nil {
		t.Fatalf("save_llm_review failed: ok=%v err=%v", ok, resp.Error)
	}

	loaded, err := bot.LoadReviewFile(outPath)
	if err != nil {
		t.Fatalf("LoadReviewFile failed: %v", err)
	}
	if loaded.GeneratedBy != "test-llm" {
		t.Fatalf("expected generated_by test-llm, got %q", loaded.GeneratedBy)
	}
	if loaded.Moves[0].Rank != bot.RankBook || loaded.Moves[0].Explanation != "Red claims center space." {
		t.Fatalf("unexpected ply 1 review: %+v", loaded.Moves[0])
	}
	if loaded.Moves[1].Rank != bot.RankBrilliant {
		t.Fatalf("expected ply 2 Brilliant, got %v", loaded.Moves[1].Rank)
	}
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

# Use the MCP review server

The review server runs on standard input and output. Configure an MCP client to launch `go run ./cmd/mcp` with the repository root as its working directory. From there, the server can find relative replay paths and load `models/latest.json` at startup. It uses the built-in Tier 1 model when a checkpoint is unavailable. The Go process runs the chess search, and an external client can supply written commentary and grades. [Server entry point](../cmd/mcp/main.go) · [Model selection](../internal/bot/review.go)

## Choose a tool

| Tool | Input and result |
| --- | --- |
| `parse_and_analyze_game` | Pass a replay `path` or raw text in `pgn4`. The result includes per-move evaluations, baseline ranks, suggested moves, and player summaries. The default search budget is 48 iterations per move. |
| `get_position_context` | Pass a replay and a `ply`. `0` means the initial board. The result includes the side to move, scores, status flags, compact board text, and legal moves. |
| `get_review_schema` | Lists accepted rank names and the review sidecar naming convention. |
| `save_llm_review` | Pass `game_path` or raw `pgn4`, plus `moves` with a one-based `ply`, `rank`, and `explanation`. It runs a baseline review, applies the supplied annotations, and can save the result. |

Use the per-ply results from `parse_and_analyze_game` as the baseline for annotations. Call `get_position_context` at ply `N-1` to inspect the position before annotating move `N`. In that tool, `board_fen` is the server's compact board snapshot with `#` for cutouts and `.` for empty squares. For position exchange with the game's Board Editor, use **Copy FEN4** in Analysis. [Tool schemas and responses](../internal/mcp/server.go) · [FEN4 and replay formats](replay-formats.md)

![MCP session output showing initialization, listed review tools, and position context](screenshots/mcp.png)

## Try a complete review locally

Run this from the repository root in a POSIX shell. It creates a short replay and a review sidecar in a temporary directory. The supplied explanation is an example of what an MCP client can send.

```sh
demo_dir=$(mktemp -d)
cat > "$demo_dir/game.pgn4" <<'PGN'
[Variant "4-Player Chess"]
[Mode "Free-For-All"]
[Result "*"]

1. R:g2-g4 B:b8-d8 Y:g13-g11 G:m8-k8
PGN

go run ./cmd/mcp <<EOF
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"review-demo","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"parse_and_analyze_game","arguments":{"path":"$demo_dir/game.pgn4","iterations":8}}}
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_position_context","arguments":{"path":"$demo_dir/game.pgn4","ply":0}}}
{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"save_llm_review","arguments":{"game_path":"$demo_dir/game.pgn4","generated_by":"Review demo","summary":"Four opening moves to compare.","moves":[{"ply":1,"rank":"good","explanation":"Red advances the g-pawn two squares to g4."}]}}}
EOF

printf 'Open this replay in Analysis: %s\n' "$demo_dir/game.pgn4"
```

The server returns one JSON response per request with an ID. For `tools/call`, check `result.isError`. Its `result.content[0].text` field carries the tool output as a string. For a successful save, decode that string and check `saved_path`. When you supply `game_path`, the default output is that path followed by `.review.json`. When you supply raw replay text, set `output_path` to write a file. [Output handling](../internal/mcp/server.go)

## Open the sidecar in the game

1. Launch the desktop game and open **Analyze**. Load the printed `game.pgn4` path. Analysis also loads the matching `game.pgn4.review.json` when its move count matches.
2. Select **Review**. At the initial position, the review can show a game summary. Advance to the annotated ply to see the supplied rank and explanation.
3. If you saved the review under a different name, load the replay first and then open the sidecar by path or drag and drop. Keep the sidecar with the exact move sequence it reviews. [Sidecar import behavior](../internal/ui/analysis.go)

![An imported external review showing a move grade and written explanation](screenshots/external-review.png)

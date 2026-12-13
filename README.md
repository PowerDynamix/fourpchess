# Four Player Chess (`fourpchess`)

A desktop 4-player chess game built in Go with `raylib-go`, supporting flexible local multiplayer (hotseat) and trainable pure-Go bots that start simple and improve over time from recorded human games and self-play.

## Features

- **Standard 4-Player Chess Rules:**
  - 14×14 cross-shaped board (four 3×3 corners removed, 160 playable squares) with Red, Blue, Yellow, and Green moving clockwise.
  - Full legal move validation: castling, multi-player en passant, 8th-rank pawn promotion (with promotion picker modal), check, checkmate, and stalemate.
  - **Free-For-All (FFA):** Capture points (`P=1`, `N=3`, `B=5`, `R=5`, `Q=9`, promoted pieces `=1`), `+20` checkmate/stalemate bonus, dead grayed-out pieces (`0` capture points), and zombie-king resignation (non-king pieces turn gray while the king wanders randomly until checkmated).
  - **Teams (2v2):** Red & Yellow vs. Blue & Green with friendly-fire prevention and immediate team victory on checkmating either opponent.
- **Flexible Local Multiplayer:** Configure any mix of 1–4 humans and 0–3 bots in the lobby.
- **Desktop UI & Controls:**
  - Click-to-move and drag-and-drop with ease-out move animations and sound effects (`assets/sounds/`).
  - Right-click to mark squares; right-drag to draw arrows (including L-shaped knight arrows); left-click to clear annotations.
  - 3 board themes (`Classic`, `Slate`, `Wood`), per-player clocks (default `1+5`, plus `Untimed`, `5+3`, `10+0`, `3+2`), lost-pieces summary, `Undo Move`, `Resign / Quit Seat`, and `Save Replay (JSON)`.
- **Trainable Pure-Go Bots & Evaluation:**
  - **Tier 0 Baselines:** `Random (Tier 0)` and `Greedy Capture (Tier 0)`.
  - **Tier 1+ Learning Bots:** `MCTS (Tier 1)` (4-player PUCT MCTS guided by tunable value and policy weights).
  - **Training & Arena CLIs:** Generate self-play games, ingest human/bot replays from `replays/`, train checkpoints into `models/latest.json` (auto-loaded by the lobby), and benchmark checkpoints head-to-head.

## Project Structure

```text
.
├── main.go                 # Desktop GUI entrypoint
├── cmd/
│   ├── train/main.go       # Headless self-play & training CLI
│   └── arena/main.go       # Headless bot evaluation arena CLI
├── internal/
│   ├── game/               # Pure-Go 4PC rules, board, clocks, and sessions
│   ├── bot/                # Bot interface, registry, MCTS, features, dataset, trainer, arena
│   ├── storage/            # JSON game records, 4PC export, and replay viewer
│   └── ui/                 # Raylib lobby, board rendering, animations, and audio
└── assets/
    ├── pieces/             # 4-color piece sprites
    └── sounds/             # Move, capture, castle, check, checkmate, and clock SFX
```

## Quick Start

```bash
# Download dependencies
go mod download

# Run the desktop game
go run .
```

## Training & Benchmarking Bots

1. Play games in the UI and click **Save Replay (JSON)** to save logs into `replays/` (human moves are weighted `2x` by default during training).
2. Train a new checkpoint from replays + self-play:

```bash
go run ./cmd/train -games 20 -mode ffa -iters 40 -replays replays -out-dir models
```

This writes a versioned checkpoint (e.g., `models/checkpoint_v2_<timestamp>.json`) and `models/latest.json`, which the desktop lobby automatically registers as a selectable bot.

3. Benchmark a checkpoint against a baseline or older checkpoint in the Evaluation Arena:

```bash
go run ./cmd/arena -candidate models/latest.json -opponent greedy -games 12 -mode ffa
```

## Development & Testing

```bash
# Run all headless unit tests with race detector
go test -race ./...

# Format & static analysis
gofmt -s -w .
go vet ./...

# Build all binaries
go build ./...
```

# Four Player Chess (`fourpchess`)

A desktop 4-player chess game built in Go with `raylib-go`, supporting flexible local multiplayer (hotseat) and trainable pure-Go bots that start simple and improve over time from recorded human games and self-play.

## Goals

- **Standard 4-Player Chess Rules:** Play on the classic 14×14 cross-shaped board (3×3 corners removed, 160 playable squares) with Red, Blue, Yellow, and Green moving clockwise.
- **Game Modes:**
  - **Free-For-All (FFA):** Every player for themselves with standard point scoring, dead-king/resignation handling, and last-standing/highest-score victory conditions.
  - **Teams (2v2):** Opposite players allied (Red & Yellow vs. Blue & Green), winning when either opponent is checkmated.
- **Flexible Local Multiplayer:** Configure any mix of 1–4 human players and 0–3 local bots on a single screen (hotseat pass-and-play).
- **Trainable Pure-Go Bots:**
  - Start with intentionally "dumb" baseline bots (random legal moves and basic material/capture heuristics).
  - Record completed games (human and bot moves) into structured training logs.
  - Train and improve bot strength purely in Go via self-play and supervised updates from human game logs (e.g., MCTS with learned value/policy weights), allowing bots to scale from beginner to strong opponents.
- **Clean Architecture:** Keep core board representation, move generation, rules, clocks, and bot/training logic decoupled from `raylib-go` rendering so simulation and self-play can run headlessly at high speed and be thoroughly unit tested.

## Core Features (Planned)

- Full legal move validation: piece movement, check/checkmate, stalemate, en passant, castling, and pawn promotion (including 4-player promotion ranks and directions).
- Configurable time controls (e.g., `5+3`, `10+0`, or untimed) with per-player clocks.
- Game logging & replay export (structured JSON / 4PC notation) to feed bot training and review past games.
- Polished desktop UI: board themes, legal move & last-move highlights, check indicators, captured pieces, and score/points HUD.

## Tech Stack

- **Language:** Go (`1.27+`)
- **Graphics / Windowing:** [`raylib-go`](https://github.com/gen2brain/raylib-go) (CGo required)
- **Platform:** Desktop (Linux / macOS / Windows)

## Development

```bash
# Download dependencies
go mod download

# Run the game
go run .

# Run tests (headless, no display required for core logic)
go test -race ./...

# Format & static analysis
gofmt -s -w .
go vet ./...
```

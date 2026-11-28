# TODO — Four Player Chess

## 1. Architecture & Project Layout
- [x] Define clean package structure (e.g., `internal/game`, `internal/bot`, `internal/ui`, `internal/storage`) keeping simulation decoupled from `raylib-go`.
- [x] Set up headless unit test suite for all board, rules, and bot logic.

## 2. Core Board & 4-Player Rules Engine
- [ ] Implement 14×14 cross-shaped board representation (masking out the four 3×3 corners).
- [ ] Implement 4-player turn order (Red → Blue → Yellow → Green) and distinct pawn movement/promotion directions per seat.
- [ ] Implement legal move generation for all piece types (including castling and multi-player en passant).
- [ ] Implement check, checkmate, stalemate, and player elimination (dead/grayed-out pieces vs. captured pieces).
- [ ] Support **Free-For-All (FFA)** rules: point system (captures, checkmates, promotions) and game-end conditions.
- [ ] Support **Teams (2v2)** rules: allied seats (Red+Yellow vs. Blue+Green), friendly-fire prevention, and team checkmate victory.

## 3. Clocks, Game State & Logging
- [ ] Implement per-player chess clocks with configurable time controls (e.g., `5+3`, `10+0`, untimed) and flag/timeout handling.
- [ ] Implement structured game recording (move history, board snapshots, outcomes, and 4PC notation/JSON export) for replays and bot training data.
- [ ] Add undo/replay viewer support for reviewing recorded games.

## 4. UI & Local Multiplayer (Raylib)
- [ ] Build setup/lobby screen: choose mode (FFA / Teams), time control, and assign each seat (Human or Bot + Bot difficulty/checkpoint).
- [ ] Render 14×14 cross board with selectable board themes and crisp piece rendering.
- [ ] Add interactive input (click-to-move and/or drag-and-drop) with legal move highlights, last-move highlights, and check indicators.
- [ ] Add HUD: per-player clocks, active turn indicator, captured pieces, FFA points/scores, and game-over summary.
- [ ] Add promotion picker modal when a pawn reaches its promotion rank.

## 5. Pure-Go Bots & Training Pipeline
- [ ] Define a common `Bot` interface (`ChooseMove(state)`) and difficulty/model registry.
- [ ] **Tier 0 ("Dumb" Baseline):** Random legal move bot and simple material-capture heuristic bot.
- [ ] **Training Data Pipeline:** Parser/loader to convert recorded human + bot game logs into training datasets (positions, policies, outcomes).
- [ ] **Tier 1+ (Learning Bots):** Implement pure-Go search + evaluation (e.g., MCTS / minimax with tunable or neural/linear value & policy weights).
- [ ] **Self-Play & Training CLI:** Add a headless CLI command/tool to run fast self-play games, ingest human game logs, update model weights, and save versioned checkpoints.
- [ ] **Evaluation Arena:** Automated headless benchmark to pit new bot checkpoints against older ones (and baseline bots) to verify measurable improvement.

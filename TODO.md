# TODO — Four Player Chess

## 1. Architecture & Project Layout
- [x] Define clean package structure (e.g., `internal/game`, `internal/bot`, `internal/ui`, `internal/storage`) keeping simulation decoupled from `raylib-go`.
- [x] Set up headless unit test suite for all board, rules, and bot logic.

## 2. Core Board & 4-Player Rules Engine
- [x] Implement 14×14 cross-shaped board representation (masking out the four 3×3 corners).
- [x] Implement 4-player turn order (Red → Blue → Yellow → Green) and distinct pawn movement/promotion directions per seat.
- [x] Implement legal move generation for all piece types (including castling and multi-player en passant).
- [x] Implement check, checkmate, stalemate, and player elimination (dead/grayed-out pieces vs. captured pieces).
- [x] Support **Free-For-All (FFA)** rules: point system (captures, checkmates, promotions) and game-end conditions.
- [x] Support **Teams (2v2)** rules: allied seats (Red+Yellow vs. Blue+Green), friendly-fire prevention, and team checkmate victory.

## 3. Clocks, Game State & Logging
- [x] Implement per-player chess clocks with configurable time controls (e.g., `5+3`, `10+0`, untimed) and flag/timeout handling.
- [x] Implement structured game recording (move history, board snapshots, outcomes, and 4PC notation/JSON export) for replays and bot training data.
- [x] Add undo/replay viewer support for reviewing recorded games.

## 4. UI & Local Multiplayer (Raylib)
- [x] Build setup/lobby screen: choose mode (FFA / Teams), time control, and assign each seat (Human or Bot + Bot difficulty/checkpoint).
- [x] Render 14×14 cross board with selectable board themes and crisp piece rendering.
- [x] Add interactive input (click-to-move and/or drag-and-drop) with legal move highlights, last-move highlights, and check indicators.
- [x] Add HUD: per-player clocks, active turn indicator, captured pieces, FFA points/scores, and game-over summary.
- [x] Add promotion picker modal when a pawn reaches its promotion rank.

## 5. Pure-Go Bots & Training Pipeline
- [x] Define a common `Bot` interface (`ChooseMove(state)`) and difficulty/model registry.
- [x] **Tier 0 ("Dumb" Baseline):** Random legal move bot and simple material-capture heuristic bot.
- [x] **Training Data Pipeline:** Parser/loader to convert recorded human + bot game logs into training datasets (positions, policies, outcomes).
- [x] **Tier 1+ (Learning Bots):** Implement pure-Go search + evaluation (e.g., MCTS / minimax with tunable or neural/linear value & policy weights).
- [x] **Self-Play & Training CLI:** Add a headless CLI command/tool to run fast self-play games, ingest human game logs, update model weights, and save versioned checkpoints.
- [x] **Evaluation Arena:** Automated headless benchmark to pit new bot checkpoints against older ones (and baseline bots) to verify measurable improvement.

## 6. Beginner Tutorial Panel

- [x] Add a **How to Play** panel accessible from the lobby and during a match. Keep lessons short and use labeled board examples.
- [x] **Find your seat.** Show the 14×14 cross-shaped board, the four cutout corners, and the clockwise turn order (Red → Blue → Yellow → Green). Point out the active seat, its clock, and how play skips eliminated seats.
- [x] **Make your first move.** Show how to select or drag a piece and read the legal-move highlights. Include an optional piece-movement reference for players new to chess.
- [x] **Follow your pawns.** Show each seat’s forward direction, diagonal captures, and where pawns promote when they cross the middle of the board. Walk through the promotion picker and put castling and en passant in an optional special-moves lesson.
- [x] **Protect your king.** Use a short position to show how to spot check and escape it. Explain checkmate and stalemate, and show how an opponent can capture an exposed king before its owner gets another turn.
- [x] **Play Free-for-All.** Explain how captures, checkmate, and stalemate affect the score. Show what happens to grayed-out pieces, why capturing them earns zero points, and how the final score determines the winner.
- [x] **Play Teams.** Show that opposite seats are partners (Red + Yellow vs. Blue + Green), teammates can defend each other’s pieces, and checkmating either opponent wins the match for both partners.
- [x] **Try a first match.** Walk through setting up one Human seat and three Bot seats, selecting Untimed, and using Undo Move to retry a move.

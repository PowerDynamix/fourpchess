# Four Player Chess C++ migration roadmap

This checklist covers the features in the current Go working tree. Use the Go implementation, its tests, and representative saved files as the reference for the C++ port. Each section links to the code that defines the behavior.

## Build and test the headless port

The initial C++20 build provides the rules engine, clocks, and sessions as a static library. The test executable runs without Raylib and compares six seeded games against the Go engine. From this directory on Linux, generate a GNU Make build using Premake 5 and run the tests.

```sh
premake5 gmake
make -C build
./build/bin/Debug/fourpchess_tests
```

If your checkout has a Linux x86-64 Premake binary in `vendor/premake/`, you can use it for the generation step from a temporary directory.

```sh
premake_dir=$(mktemp -d)
install -m 755 vendor/premake/premake5 "$premake_dir/premake5"
"$premake_dir/premake5" gmake
```

## 1. Build and runtime foundations

Source [Go desktop entry point](../main.go), [application loop](../internal/ui/app.go), and [project conventions](../AGENTS.md).

- [ ] Add a C++ build with a Raylib desktop executable and headless targets for the game engine, tests, and command-line tools. Keep simulation, storage, bots, training, and protocol logic independent of Raylib.
- [ ] Support desktop builds on Linux, macOS, and Windows. Use the existing Raylib bundle for Linux x86-64 where it fits and verify the Raylib link and runtime setup for each target platform.
- [ ] Port the main-thread window and audio lifecycle, screen transitions, frame timing, and input loop. Keep all drawing within a frame and release textures, fonts, icons, and sounds before closing the audio device or window.
- [ ] Load the existing piece sprites, move-review icons, Open Sans font archive, and sound effects from [the shared assets](../assets). Preserve the current fallback rendering when resources are unavailable and verify assets resolve from the C++ launch path.

## 2. Rules, clocks, and sessions

Source [game types and rules](../internal/game), [rules tests](../internal/game/game_test.go), and [clock and session tests](../internal/game/clock_session_test.go).

- [x] Port the 14×14 cross board with 160 playable squares, four rotationally symmetric starting armies, Red → Blue → Yellow → Green turn order, and skipped eliminated seats. Preserve square notation, seat and piece identifiers, and independently copyable game state.
- [x] Port legal moves for every piece, including four pawn directions, initial double steps, multi-seat en passant with per-seat expiry, and promotion to queen, rook, bishop, or knight at the seat's eighth rank. Preserve kingside and queenside castling on all four sides, including rights lost by moving or capturing a home rook and checks along the king's path.
- [x] Port attack detection, legal-move filtering for king safety, check, checkmate, stalemate, and direct king capture where turn order allows it. Keep attacker attribution when multiple seats give check.
- [x] Port **Free-for-All** scoring and elimination. Preserve live capture values (pawn 1, knight 3, bishop and rook 5, queen 9), the one-point value of promoted pieces, zero-point gray captures, 20-point mate and stalemate bonuses, split mate credit, and the end-of-game points and tie rules.
- [x] Port **Teams** with Red and Yellow against Blue and Green. Preserve allied capture and attack rules, team victory on an opposing mate, king capture or resignation, and stalemate draws.
- [x] Port resignation, score-based win claims when two players remain, and timeouts. Preserve FFA zombie-king moves and gray pieces in the engine.
- [x] Port threefold repetition, the 200-ply move limit, insufficient material, mode-specific adjudication, and the legacy replay setting that disables automatic draws. Match the Go position hash for repetition tracking.
- [x] Port per-seat clocks, elapsed time, increment, simple delay, untimed play, and flag handling. Preserve the existing time-control text grammar, including delay forms such as `1+5d`.
- [x] Port session history for moves and resignations, pre-action snapshots and clock state, single-action undo, and undo to the human's previous turn in solo play. Verify that undo restores the board, clocks, history, and outcome together.

## 3. Local desktop play and preferences

Source [lobby](../internal/ui/lobby.go), [live play](../internal/ui/play.go), [settings](../internal/ui/settings.go), [gauntlet](../internal/ui/gauntlet.go), and [tutorial](../internal/ui/tutorial.go).

- [ ] Port the lobby and hotseat setup for FFA and Teams, with per-seat human or bot selection, board theme, and saved lobby selections. Preserve bot/checkpoint choice, MCTS strength presets, per-seat personality, and time controls `1+5`, `5+3`, `10+0`, `3+2`, and Untimed.
- [ ] Port the Classic, Slate, and Wood boards, all four view orientations, rotated coordinates and hit testing, and Follow Turn during live play. Render colored and gray pieces, selection, legal destinations, last move, and check indicators.
- [ ] Port click-to-move, drag-and-drop, the promotion picker, and frame-time-based move animations. Preserve right-click square marks, right-drag arrows including knight arrows, clearing annotations, and team-specific annotation visibility.
- [ ] Port premove selection, display, cancellation, and turn-time legality checks for solo bot and network games. Preserve automatic queen promotion for queued pawn moves.
- [ ] Port the match HUD and result overlay with active seat, clocks, check and elimination status, FFA scores and score breakdowns, Teams indicators, material and lost pieces, and the scrollable move list. Preserve undo, resign or quit-seat, save match, save replay, Play Again, Review Game, and return to the lobby.
- [ ] Port the sound cues for move, capture, castle, promotion, check, elimination, premove, match start and end, and low time. Preserve persistent settings for sound and volume, theme, animation duration, bot think delay, legal highlights, Follow Turn, timers, autosave, fullscreen, and the `F11` shortcut.
- [ ] Port the four-game gauntlet with seat rotation, per-game results, progression, and series summary.
- [ ] Port **How to Play** from the lobby and match, including the `F1` shortcut where supported. Preserve the seat and turn-order guide, retryable first-move exercise, pawn and special-move lessons, check and scoring examples, Teams rules, and first-match setup guidance.

## 4. Save data, replay formats, and board editor

Source [storage and notation code](../internal/storage), [save and resume UI](../internal/ui/match.go), and [board editor](../internal/ui/sandbox.go).

- [ ] Port the versioned single-slot match save under the platform user configuration directory. Restore the session, exact clock state, undo history, seat assignments, theme, and view, and validate saved games before resuming.
- [ ] Port JSON game records with seat metadata, time control, moves and resignation entries, board snapshots, scores, outcomes, and custom starting positions. Preserve manual JSON and PGN4 export and automatic PGN4 save on match completion.
- [ ] Port native PGN4 export and import, Chess.com PGN4 and supported `.pgn` imports, replay files or pasted text, and Chess.com single-game and bulk archive JSON. Cover castling and promotion notation, comments, result tokens, disambiguation, and resignation markers using the existing parser tests and replay examples.
- [ ] Port both supported FEN4 inputs, the Chess.com variant form and comma-separated `StartFen4` form, plus variant FEN4 export. Preserve turn, ownership, promoted pieces, and the castling, score, and seat flags supported by each format.
- [ ] Port replay reconstruction from standard and custom positions, including resignation entries, Chess.com `DeadKingWalking` games, exact ply seek, and step forward and backward. Verify reconstructed state and position hashes at intermediate positions as well as at the result.
- [ ] Port the board editor's piece-color and piece-type palette, click and drag placement, erase, mode and side-to-move selectors, and starting, kings-only, and clear presets. Preserve clipboard FEN4 import and export and launch the edited position into Play, Analysis, or Puzzles.
- [ ] Verify representative Go saves, settings, statistics, puzzle files, and replay files load in C++. Verify files written by C++ can be read by Go wherever the existing shared format supports the same data.

## 5. Bots, training, and benchmarks

Source [bot implementation](../internal/bot), [training CLI](../cmd/train/main.go), and [arena CLI](../cmd/arena/main.go).

- [ ] Port the seeded bot interface and factory registry, Random and Greedy Capture baselines, default Tier 1 MCTS, and registration of `models/latest.json` as `trained-latest` when available. Share the same bot implementations across local play, the host, self-play, and the arena.
- [ ] Port four-player PUCT MCTS with per-seat values, terminal scoring, value and policy priors, tactical quiescence, search budgets, exploration settings, and Balanced, Aggro, and Defend personalities. Verify legal choices and the existing tactical regression positions.
- [ ] Port position and move features in checkpoint order, the linear weights and residual value and policy networks, and versioned model JSON. Compare feature vectors, evaluations, and move priors on fixed Go positions and verify older supported checkpoints still load.
- [ ] Port self-play with configurable seats and ply limits, record export, and FFA or Teams adjudication. Port recursive loading and deduplication of native and imported replays, archive ingestion, incomplete-game filtering, human-move weighting, and the generation of position, policy, and outcome targets.
- [ ] Port weighted training, epoch and learning-rate controls, metrics, checkpoint initialization and saving, and generation of new self-play data across training cycles. Preserve diverse opponent lineups, arena gating, and promotion to `latest.json` only on a passing result when gating is enabled.
- [ ] Port arena head-to-head and round-robin modes, bot IDs and checkpoint arguments, seat and team rotation, parallel workers, seeded runs, ply-limit reporting, standings, optional win-rate gate and promotion, and CLI exit status. Preserve the existing train and arena flag names, defaults, and workflow where applicable.

## 6. Analysis, puzzles, statistics, and MCP

Source [analysis UI](../internal/ui/analysis.go), [review engine](../internal/bot/review.go), [opening book](../internal/bot/openings.go), [puzzles](../internal/ui/puzzles.go), [statistics](../internal/storage/stats.go), and [MCP server](../internal/mcp/server.go).

- [ ] Port the Analysis replay browser with directory listings, newest-first sorting, search by replay metadata, seat and mode labels, and review sidecar detection. Preserve opening a current match, picking a replay, entering a file path, dropping a file, and pasting replay text.
- [ ] Port the Analysis board and move list with button and keyboard navigation by ply, move highlights, branch creation by playing legal alternatives, branch undo and navigation, and return to the original game. Preserve background evaluation of variations, copying the current FEN4 and original or branched PGN4, and saving the current position as a puzzle.
- [ ] Port game review with per-ply engine evaluations, best moves, move ranks and icons, explanations, progress, per-player accuracy and summaries, and evaluation graph. Preserve `.review.json` interchange and loading external or LLM-authored reviews.
- [ ] Port the replay-derived opening book and opening explorer. Preserve position lookup, move frequency, win rate, average points, and playing a listed opening move from the current position.
- [ ] Port built-in, replay-mined, and custom puzzles, including `puzzles_custom.json` persistence. Cover checkmate drills, missed tactics, and best moves, solutions with multiple accepted moves or multi-ply replies, promotion selection, hints, solutions, navigation, mining progress, and streaks.
- [ ] Port Puzzle Rush with its three-minute timer, three-strike limit, score, and persisted best score.
- [ ] Port local `stats.json` and the Stats screen. Preserve match history and win/loss/draw totals, FFA and Teams breakdowns, Elo changes and history, review accuracy, puzzle history and streaks, bounded recent lists, and reset confirmation.
- [ ] Port the `cmd/mcp` stdio JSON-RPC interface for replay review. Preserve initialization, tool discovery and calls, and the `parse_and_analyze_game`, `get_position_context`, `save_llm_review`, and `get_review_schema` contracts. Verify a review saved through MCP can be opened in the desktop Analysis screen.
- [ ] Verify archive JSON produced by the existing [browser replay collector](../chesscomfetchreplays.js) still feeds replay import and training. The collector runs in the browser and can continue to supply the same archive format.

## 7. LAN and direct-IP multiplayer

Source [TCP host and client](../internal/netplay/netplay.go), [netplay UI](../internal/ui/netplay.go), and [netplay tests](../internal/netplay/netplay_test.go).

- [ ] Port LAN / Online hosting and joining by address and player name, port selection and local address display, lobby configuration, seat claiming, host-assigned bots, spectators, and start and leave flows.
- [ ] Port the authoritative host session. The host validates seat ownership and move legality, advances clocks and bots, applies resignations, and sends game state, history, last move, seats, spectators, and remaining clock time to clients.
- [ ] Port client state handling, synchronization for late spectators, live play and premoves, chat and quick pings, disconnect handling, and rematch voting by seated humans.
- [ ] Preserve the newline-delimited JSON protocol, message names, fields, seat numbering, and nanosecond clock units so Go and C++ peers can play together during the migration. Exercise host, players, and spectator over loopback with both implementations.

## Suggested milestones

1. **Headless engine.** Build the C++ rules and sessions with parity checks for both modes, legal move sets, scores, outcomes, and undo. A seeded headless game should run without a display.
2. **Playable local build.** Ship the lobby and board with hotseat, Random and Greedy bots, clocks, undo, settings, and existing assets. Complete an FFA match and a Teams match through their normal UI flows.
3. **Data and tools.** Round-trip match saves, replays, FEN4, and checkpoints, then exercise Analysis, review, puzzles, the editor, stats, and the training, arena, and MCP workflows against Go fixtures.
4. **Network and release parity.** Exchange matches across C++ and Go hosts and clients, exercise spectating and rematches, then run desktop smoke tests on Linux, macOS, and Windows. Check the remaining feature items before switching the default desktop entry point.

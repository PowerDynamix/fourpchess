# Four Player Chess

Play four-player chess on Linux, macOS, or Windows. Share a keyboard and mouse in local hotseat, assign seats to trainable bots, or host a direct-IP match. The desktop game uses Go and Raylib. The headless C++ port currently covers the rules, clocks, and sessions.

![Free-for-All match showing the cross-shaped board, move highlights, annotations, clocks, scores, and game controls](docs/screenshots/free-for-all.png)

## Quick start

Install Go 1.27.4 or later, a C compiler, and the Raylib build prerequisites for your platform. Keep CGo enabled and run these commands from the project root so the game can find its assets.

```sh
export CGO_ENABLED=1
go mod download
go run .
```

Select a mode, choose a time control, assign the four seats, and click **Start Match**. Click **How to Play** or press **F1** in the lobby or during a match for illustrated lessons and a practice move.

## Guides

| Guide | What it covers |
| --- | --- |
| [Rules reference](docs/rules.md) | Pawn directions, special moves, FFA scoring and tiebreaks, zombie kings, and Teams results |
| [Player handbook](docs/player-guide.md) | Solo and hotseat play, controls, premoves, undo, saves, and Analysis |
| [LAN multiplayer](docs/lan-multiplayer.md) | Hosting, joining, seat assignment, spectators, rematches, and connection problems |
| [Analysis and puzzles](docs/analysis-and-puzzles.md) | Reviewing games, exploring openings, testing variations, and saving drills |
| [Replay and save formats](docs/replay-formats.md) | PGN4, JSON, FEN4, review sidecars, and a paste-ready replay |
| [MCP review server](docs/mcp-review.md) | Running the stdio tools and opening an annotated review in the game |
| [Build and contribute](docs/contributing.md) | Platform setup, tests, package boundaries, and C++ parity checks |
| [C++ engine guide](docs/cpp-engine.md) | Using the rules library, playing a timed move, and checking Go parity |
| [How the AI works](docs/ai-system.md) | Bot search, model training, checkpoint promotion, and game review |

## Play

- **Free-for-All.** The 14×14 cross board has 160 playable squares. Turns run Red → Blue → Yellow → Green. Captures score 1 for a pawn or promoted piece, 3 for a knight, 5 for a bishop or rook, and 9 for a queen. Checkmate and stalemate award 20 points. Eliminated pieces turn gray and are worth zero. In FFA, a resigned seat's king can continue to move. The score determines the winner.
- **Teams.** Red and Yellow face Blue and Green. Teammates can defend each other's pieces. A team wins by checkmating either opponent, and stalemate ends in a draw.
- **Moves and board controls.** Click or drag to move. See legal destinations, check indicators, and the last move. The game supports castling, multi-player en passant, and promotion on the eighth rank. Use **Change View** to rotate the board or **Follow Turn** to put the active seat at the bottom. Right-click to mark squares or drag to draw arrows. Solo games against bots and network matches support premoves.
- **Match controls.** Choose Untimed, `1+5`, `5+3`, `10+0`, or `3+2`. The sidebar tracks clocks, material, lost pieces, scores, and moves. Use **Undo My Turn** in solo play or **Undo Move** in hotseat. **Save Match** stores one resume slot with the current board, seats, clocks, and undo history. Pick **Resume** from the lobby to reopen it.
- **Gauntlet and preferences.** A gauntlet rotates the seats through four games and tracks the series record. Settings cover Classic, Slate, and Wood themes, sound and volume, move animation, bot think delay, legal highlights, Follow Turn, timers, replay autosave, and fullscreen (**F11**).

<details>
<summary>Lobby, Teams, promotion, premoves, resignation, gauntlet, settings, and tutorials</summary>

![Lobby with mode, clock, theme and seat selectors, plus the Play, Gauntlet, LAN, Analyze, and Resume controls](docs/screenshots/lobby.png)

![Live Teams match with team indicators, rotated board, slate theme and a knight arrow](docs/screenshots/teams.png)

![Pawn promotion picker with queen, rook, bishop, and knight choices](docs/screenshots/promotion.png)

![Queued premove on the board during an opponent's turn](docs/screenshots/premove.png)

![Free-for-All board with grayed-out pieces and the resigned seat marked in the sidebar](docs/screenshots/resignation.png)

![Gauntlet result overlay with series record and the next-game button](docs/screenshots/gauntlet.png)

![Settings panel with sound, board, timing, display and replay preferences](docs/screenshots/settings.png)

![Interactive first-move lesson with legal pawn destinations and the tutorial lesson list](docs/screenshots/tutorial.png)

![Tutorial reference explaining castling and multi-player en passant](docs/screenshots/special-moves.png)

</details>

## LAN and direct-IP multiplayer

Open **LAN / Online** to host on a port or join a host by address. Players can claim open seats, the host can fill seats with bots, and spectators can watch. The host keeps the clocks and validates moves. The match screen includes text chat and quick pings. Seated players can vote for a rematch.

<details>
<summary>Host and join screens, spectator lobby, and live chat</summary>

![LAN setup with display name, host port, match mode, and join address](docs/screenshots/lan-setup.png)

![Connected LAN lobby with two humans, two bots, and one spectator](docs/screenshots/lan-lobby.png)

![Live LAN match with a move list, chat messages, quick pings, and clocks](docs/screenshots/lan-match.png)

</details>

## Replays, analysis, and review

Save a match as PGN4 or JSON, or enable automatic PGN4 saving. **Analyze** opens the replay browser, accepts file paths and dropped files, and can paste compatible PGN4 or JSON. The parsers also handle Chess.com variant PGN4, FEN4 starting positions, and replay archive JSON. Training can ingest bulk archives.

Step through a game ply by ply, branch a position to try another line, and let the engine evaluate the variation. The opening explorer shows move frequency, win rate, and average points from indexed replays. Game Review evaluates each move, ranks it, suggests alternatives, and displays an evaluation graph and player accuracy. Analysis can read external `.review.json` sidecars, copy the current FEN4 or PGN4, and save a position as a puzzle.

![Game Review with a color-coded evaluation graph, move grades, and player accuracy](docs/screenshots/game-review.png)

<details>
<summary>Replay browser, clipboard import, move history, opening explorer, and variations</summary>

![Replay browser listing games by filename, mode, and seat labels](docs/screenshots/replay-browser.png)

![Clipboard replay import modal containing a sample PGN4 game](docs/screenshots/replay-import.png)

![Replay navigator showing the current board and a selected move in the move history](docs/screenshots/replay-moves.png)

![Opening explorer showing candidate moves with sample counts, frequency, win rate, and average points](docs/screenshots/opening-explorer.png)

![Analysis variation with alternative move, search evaluation and navigation controls](docs/screenshots/analysis-variation.png)

</details>

## Puzzles, board editor, and stats

- **Puzzles.** Work through built-in drills, puzzles mined from replays, or custom positions. The puzzle player supports hints, solutions, multi-move lines, and streaks. **Puzzle Rush** tracks how many you solve in three minutes, with a three-strike limit.
- **Board Editor.** Place and erase pieces, choose the mode and side to move, or start from the standard, kings-only, or empty board. Paste or copy FEN4, then play, analyze, or turn the position into a puzzle.
- **Stats.** Track match results and Elo, review accuracy, puzzle attempts and streaks, and your best Puzzle Rush score. These histories are stored locally.

<details>
<summary>Puzzles, Puzzle Rush, Board Editor, and all three Stats tabs</summary>

![Tactical puzzle showing a playable position, hint, navigation, and solution controls](docs/screenshots/puzzles.png)

![Puzzle Rush showing the time remaining, current score, and strikes](docs/screenshots/puzzle-rush.png)

![Board Editor with a piece palette, side-to-move choices, presets, FEN4 tools, and launch actions](docs/screenshots/board-editor.png)

![Match statistics with Elo history, wins, losses, draws, and recent results](docs/screenshots/stats-matches.png)

![Review statistics showing recent game accuracy and average accuracy](docs/screenshots/stats-accuracy.png)

![Puzzle statistics showing solved and missed drills, streaks, and Puzzle Rush best](docs/screenshots/stats-puzzles.png)

</details>

## AI bots and checkpoints

| Lobby choice | How it plays |
| --- | --- |
| **Random (Tier 0)** | Picks a legal move at random. |
| **Greedy Capture (Tier 0)** | Scores legal moves with a capture-focused heuristic. |
| **MCTS (Tier 1)** | Searches with four-player PUCT, policy priors, value evaluation, and tactical quiescence. |
| **Trained checkpoint** | Uses the MCTS search with learned value and policy weights. The lobby registers `models/latest.json` at startup when it can load the file. |

MCTS seats expose **Casual**, **Standard**, **Club**, and **Master** search presets and **Balanced**, **Aggro**, and **Defend** personalities. You can mix different bots and human seats in one match. Random and Greedy are baselines and require no checkpoint. Checkpoints store versioned weights for the value and policy models, including the residual network weights when available.

![Bot setup showing Tier 1 MCTS, Random, a trained checkpoint, and independent strength and personality choices](docs/screenshots/ai-models.png)

Greedy Capture is shown in the [default lobby](docs/screenshots/lobby.png). The trained option above uses a local checkpoint.

For the search algorithm, model features, training targets, and how Game Review grades moves, see [How the AI works](docs/ai-system.md).

### Train and evaluate models

Save finished games to `replays/`. Training combines recorded games with MCTS self-play and weights moves from human seats by **3×** by default. Each cycle writes a versioned candidate checkpoint. By default, an arena gate compares the candidate with the incumbent before updating `models/latest.json`.

```sh
go run ./cmd/train -games 20 -cycles 2 -mode ffa -iters 40 -replays replays
go run ./cmd/arena -candidate models/latest.json -opponent greedy -games 12 -mode ffa
go run ./cmd/arena -round-robin -bots random,greedy,mcts-tier1,models/latest.json -games 8
```

The arena accepts bot IDs or checkpoint paths and supports FFA and Teams. Both tools accept a seed, worker count, and ply limit. See the [training roadmap](ROADMAP.md) for the longer-running workflow and benchmark examples.

<details>
<summary>Training metrics, checkpoint gate, and arena benchmarks</summary>

![Training output showing replay and self-play samples, before and after loss metrics, and the checkpoint promotion gate](docs/screenshots/training.png)

![Round-robin arena output comparing Random, Greedy Capture, Tier 1 MCTS and a trained checkpoint](docs/screenshots/arena.png)

![Head-to-head Teams arena output with wins, draws, ply limits and average scores](docs/screenshots/arena-head-to-head.png)

</details>

### MCP review server

Use `go run ./cmd/mcp` as a stdio MCP command from the project root. The server exposes `parse_and_analyze_game`, `get_position_context`, `save_llm_review`, and `get_review_schema`. An MCP client can use the engine's position and move evaluations to write review explanations. Open the resulting `.review.json` alongside its replay in Analysis.

<details>
<summary>MCP session and review export</summary>

![MCP session showing server initialization, the four review tools, and context returned for a replay position](docs/screenshots/mcp.png)

![An external review saved by MCP and loaded into the desktop analysis screen](docs/screenshots/external-review.png)

</details>

The desktop screenshots use example games, loopback multiplayer, and local sample stats. The command-line images show output captured from the training, arena, and MCP commands.

## Project layout and development

| Path | Contents |
| --- | --- |
| `main.go`, `internal/ui/` | Go and Raylib desktop application |
| `internal/game/`, `internal/storage/` | Rules, clocks, sessions, saves, and replay formats |
| `internal/bot/` | Bot search, models, training, game review, puzzles, and opening analysis |
| `internal/netplay/` | Authoritative TCP host and client |
| `cmd/train/`, `cmd/arena/`, `cmd/mcp/` | Headless commands |
| `fourpchess-cpp/` | C++20 core, Premake build, and parity tests |

```sh
gofmt -s -w .
go vet ./...
go build ./...
go test -race ./...
```

See the [C++ migration roadmap](fourpchess-cpp/roadmap.md) to build the headless port and run its Go parity tests.

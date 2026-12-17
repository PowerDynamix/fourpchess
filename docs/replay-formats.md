# Replay, position, and save files

| Format | Use it for | Where it opens |
| --- | --- | --- |
| `.pgn4` | Sharing a human-readable four-player move list and result | **Analyze** |
| Replay `.json` | Sharing a structured recording with metadata, scores, and per-move data | **Analyze**, or the training CLI's replay directory |
| FEN4 | Sharing or setting up a single board position | **Board Editor → Paste FEN**, or a supported replay's starting-position field |
| `.review.json` | Attaching move grades and explanations to a particular replay | **Analyze**, with its matching game |
| `match.json` | Continuing a local game with its exact session, clocks, and undo history | **Resume** in the main lobby |

## Paste a PGN4 replay into Analysis

Open **Analyze → Paste**, copy the entire example below, and paste it into the dialog or select **From Clipboard**. Click **Load Text**, then use the right arrow to replay one turn cycle. The Red pawn starts on `g2` and ends on `g4`. After Green's move it is Red's turn again.

```pgn
[Variant "4-Player Chess"]
[Mode "Free-For-All"]
[TimeControl "untimed"]
[Red "human"]
[Blue "human"]
[Yellow "human"]
[Green "human"]
[Scores "R:0 B:0 Y:0 G:0"]
[Result "*"]

1. R:g2-g4 B:b8-d8 Y:g13-g11 G:m8-k8
```

Native PGN4 uses the seat prefixes `R:`, `B:`, `Y:`, and `G:` and files `a` through `n`, ranks `1` through `14`. A move can include a promotion suffix such as `=Q`. `*` means the recording is unfinished. A finished record can show `1-0-0-0` for a Red FFA win, `1-0-1-0` for a Red/Yellow Teams win, or `1/2-1/2-1/2-1/2` for a draw. Analysis also reads supported Chess.com PGN4 and four-player `.pgn` files. Export a replay from a local game with **Save .pgn4** or **Save .json**. [PGN4 writer](../internal/storage/storage.go) · [PGN4 parser](../internal/storage/pgn4.go)

![Replay paste dialog with sample PGN4 headers and the Load Text button](screenshots/replay-import.png)

![The pasted example at ply four in Analysis, with four moves in the sidebar and Red to play](screenshots/replay-example.png)

## Replay JSON

The game exports version 1 `GameRecord` JSON. The top level contains `mode`, `seats`, `moves`, `scores`, `outcome`, and optional fields such as `time_control` and `start_fen`. `mode` is `0` for FFA or `1` for Teams. Player IDs and the four-seat arrays use `0` Red, `1` Blue, `2` Yellow, and `3` Green.

Each `moves` entry stores the player, ply, `move.from`, `move.to`, and any promotion or event flags. Squares are zero-based rows from the top and columns from the left. For example, `g2-g4` is `from` `{"row":12,"col":6}` to `{"row":10,"col":6}`. Exported history can also include the score and board snapshot after the move and `remaining_ms` from before the move. When `outcome.has_winner` is true, read `winner` for FFA or `winner_team` for Teams. The team IDs are `0` Red/Yellow and `1` Blue/Green. [GameRecord fields](../internal/storage/storage.go) · [Player and piece IDs](../internal/game/types.go)

Use Analysis to open one native replay file by path or drag and drop. You can also paste a single native recording or supported single-game Chess.com archive object. The training loader can ingest supported Chess.com bulk archive JSON from the replay directory. [Analysis import](../internal/ui/analysis.go) · [Archive reader](../internal/storage/pgn4.go) · [Training loader](../internal/bot/dataset.go)

## FEN4 positions

In **Board Editor**, choose the mode and use **Paste FEN** with a raw FEN4 string or the copied `[FEN "…"]` tag. An imported position carries the fields supported by its FEN4 dialect. The Chess.com variant form uses 14 slash-delimited rows, `X` for cutouts, numbers for runs of empty squares, and tokens such as `rK` for a Red king. The suffix includes the side to move, such as `:r`, and castling rights, such as `rKrQ` for both Red rights. `D` represents a promoted queen. The editor also reads the comma-separated `StartFen4` dialect, which can carry scores, elimination flags, and castling rights.

The game copies a Chess.com-style `[FEN "…"]` tag from **Copy FEN4** or **Copy [FEN]**. Paste it into the editor to load the position. For a replay with a custom initial position, use `start_fen` in replay JSON or include a supported `FEN` or `StartFen4` header in the PGN4. Use the local **Save Match** slot for clocks, scores, full session state, and undo history. [FEN4 reader and writer](../internal/storage/fen4.go) · [Board Editor](../internal/ui/sandbox.go)

![Board Editor showing the side to move, piece palette, and Copy and Paste FEN controls](screenshots/board-editor.png)

## Review sidecars

Place the sidecar next to the replay with its entire file name followed by `.review.json`. For example, pair `game.pgn4` with `game.pgn4.review.json`. Analysis automatically loads a matching sidecar when its move count matches the replay. To open one manually, load the game first and then open its `.review.json` through the path field. Use the exact replay sequence that was reviewed so move ranks, evaluations, and explanations line up by ply. MCP can write this file from external review annotations. [Review file format](../internal/bot/review.go) · [MCP workflow](ai-system.md#how-analysis-and-mcp-use-the-engine)

![External review attached to a replay in the Analysis Review tab](screenshots/external-review.png)

## The local resume slot

**Save Match** replaces the one resume file for the current operating-system user. The file stores session state, exact clocks, undo snapshots, seat bot IDs, theme, and view. **Resume** uses the bot IDs to recreate the seats, so a match saved with `trained-latest` needs that checkpoint to be available when the game starts. The save's version and history are validated before the game opens it. [Match save fields](../internal/storage/match.go) · [Save and resume behavior](../internal/ui/match.go)

| Platform | Resume path |
| --- | --- |
| Linux | `$XDG_CONFIG_HOME/fourpchess/match.json`, or `~/.config/fourpchess/match.json` if `XDG_CONFIG_HOME` is unset |
| macOS | `~/Library/Application Support/fourpchess/match.json` |
| Windows | `%AppData%\fourpchess\match.json` |

Saved replays go under `replays/` relative to the working directory. `settings.json`, `stats.json`, and custom puzzles are also stored relative to the working directory. The resume file is rooted in the platform's user configuration directory. [Go user configuration paths](https://pkg.go.dev/os#UserConfigDir)

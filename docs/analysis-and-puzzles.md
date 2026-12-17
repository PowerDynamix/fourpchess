# Analyze a match and practice a position

## Find a game and inspect a move

Open **Analyze → Replays**. The browser lists supported replay files from `replays/` and `replays/chess.com/`, newest first. Search by filename or player, and use the mode badges to identify FFA or Teams. Use **Refresh** after adding a file. You can also enter a path, drop a file onto Analysis, or paste a replay. [Replay browser](../internal/storage/browser.go) · [Replay formats and paste example](replay-formats.md)

![Replay browser with filenames, player labels, and game modes](screenshots/replay-browser.png)

1. Open a replay and select **Moves**. Click a move or step with `←` and `→` (or `,` and `.`). Each step advances one recorded entry. `Home` opens the initial position and `End` opens the final one.
2. Select **Review → Run AI Game Review**. When it finishes, click a point on the evaluation graph or select a move to inspect the grade, the value loss and, when available, the engine's suggested alternative.
3. Use the seat summaries to find the biggest turning points for your color. Accuracy summarizes the engine's estimated move losses. An imported review can add a written explanation for a move. [Review model and grades](ai-system.md#how-analysis-and-mcp-use-the-engine) · [Import a review](mcp-review.md)

![Game Review with four evaluation traces and per-seat grades](screenshots/game-review.png)

## Try a different line

1. Go to the position immediately before the recorded move you want to change.
2. Play another legal move on the board. Analysis starts a variation and evaluates its position for the seat now to move. Keep playing moves to extend the line. Playing the original move advances the replay.
3. Step backward or forward to inspect the branch. If you step back and play a different move, the new continuation replaces the rest of that branch. Use **Main Line** to restore the recorded position. [Variation controls](../internal/ui/analysis.go)

![An Analysis variation showing a different move and its local evaluation](screenshots/analysis-variation.png)

Use **Copy PGN4** while on a branch to copy the original moves up to the branch point, followed by the variation up to its current step. Use **Copy FEN4** for the single displayed position. Copying either writes to the clipboard. [Export behavior](../internal/ui/analysis.go) · [FEN4 and PGN4](replay-formats.md)

## Read the Opening Explorer

Open **Openings** near the start of a replay. Analysis indexes up to the first 16 entries of each supported replay it can read from the local collection. It looks up the recorded position, including the side to move.

| Column | Meaning |
| --- | --- |
| **Move** | A continuation played from this position in an indexed game |
| **Games** | Number of times the move was played and its share of the indexed continuations |
| **Win%** | How often the mover or the mover's team won after choosing it |
| **Avg** | The mover's average final points in those games |

Clicking an alternative in **Openings** replaces the continuation of the replay loaded in memory. Open the source file again to restore its recorded moves. To try a temporary variation, play the move directly on the board from **Moves**. [Opening statistics](../internal/bot/openings.go) · [Opening Explorer interaction](../internal/ui/analysis.go)

![Opening Explorer showing sample size, win rate, and average points for each move](screenshots/opening-explorer.png)

## Save a drill and practice it again

1. Navigate to a position with a legal move, then click **Save Puzzle**. Analysis stores a snapshot and a solution in `puzzles_custom.json`. It uses an available best move from Review or the variation evaluation, or searches the position on demand.
2. For a custom setup, open **Board Editor**, place the pieces and set the side to move. Select **Analyze** and click **Save Puzzle** to keep it. Use **As Puzzle** in the editor for an immediate drill from the current setup.
3. Return to the lobby and open **Puzzles**. Saved puzzles appear before the built-in drills. Watch the source and side-to-move labels. **Hint** provides a clue, **Solution** reveals the answer, and **Retry** restores the puzzle's starting position. In a multi-move drill, the game plays the recorded reply after a correct move.
4. After adding more game recordings, use **Re-scan Training Replays** to look for mate-in-one positions and missed tactics in local replay files. [Save Puzzle](../internal/ui/analysis.go) · [Board Editor actions](../internal/ui/sandbox.go) · [Puzzle player](../internal/ui/puzzles.go)

![Puzzle player with a hint, progress, source, and practice controls](screenshots/puzzles.png)

Select **Start Puzzle Rush (3:00)** to solve as many puzzles as you can in three minutes. A wrong answer counts as a strike, and the third strike ends the run. The best score appears on the puzzle screen and in local **Stats**. [Puzzle Rush and statistics](../internal/ui/puzzles.go)

![Puzzle Rush showing its timer, score, strikes, and best score](screenshots/puzzle-rush.png)

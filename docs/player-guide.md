# Player handbook

## Start a solo or hotseat match

1. In the lobby, choose **Free-for-All** or **Teams (2v2)**. In Teams, Red and Yellow play together against Blue and Green. [Rules and scoring](rules.md)
2. Choose **Untimed** for a practice match, or select `1+5`, `5+3`, `10+0`, or `3+2`. In `1+5`, each seat starts with one minute and receives five seconds after each move.
3. Click each seat's button to cycle through **Human (Local)** and the available bots. For solo play, leave one human seat and assign bots to the other three. For hotseat, assign one human seat per participating player. Pass the mouse to the active seat after each turn.
4. Choose a theme and select **Start Match**. Select **How to Play**, or press **F1** in the lobby or during a match, to try the interactive first move.

![Lobby with the mode, clock, theme, seat assignments, and Start Match controls](screenshots/lobby.png)

The **Gauntlet (4G)** button starts a four-game series with seat rotation. MCTS bot seats can use different strengths or personalities. [AI guide](ai-system.md)

## Move, rotate, and annotate

| Control | What it does |
| --- | --- |
| Left-click a piece and a destination, or drag the piece | Plays a legal move for the active seat. Dots show empty destinations, and rings show ordinary captures. |
| Promotion picker | Choose a queen, rook, bishop, or knight when a pawn reaches its promotion line. |
| **Change View** | Rotates the board to another seat and turns off automatic following during live play. |
| **Follow Turn** | Automatically puts the active seat at the bottom in live play. |
| Right-click or right-drag on the board | Marks a square or draws an arrow, including L-shaped knight arrows. Left-click to clear annotations. Teams shows the current side's annotations. |
| **Settings** and `F11` | Change sound, animation, legal highlights, clocks, autosave, or theme. `F11` toggles fullscreen. |

The sidebar shows the active seat, clocks, check and elimination status, FFA points or team labels, lost pieces, and recent moves. [Live play controls](../internal/ui/play.go)

![Teams match with the active seat at the bottom, a knight arrow, and per-seat status in the sidebar](screenshots/teams.png)

### Queue a premove

During an opponent's turn in a solo or network match, click your piece and its intended destination, or drag it there. The board highlights the queued move. Right-click to clear it before your turn. The game tries the queued move once your turn arrives and clears it if it has become illegal. A pawn premove that reaches promotion chooses a queen.

![Queued premove highlighted while the next seat is still taking its turn](screenshots/premove.png)

### Correct a move or continue later

- In a solo match, **Undo My Turn** rewinds to before your most recent turn, including the intervening bot moves. In hotseat, **Undo Move** rewinds the most recent history entry. Both restore the earlier clocks.
- Select **Save Match** in a local game to store a single resume slot, including the board, seats, clocks, and undo history. Leave for the lobby or close the game, then select **Resume** when you want to continue. Each new match save replaces that slot.
- Use **Save .json** or **Save .pgn4** to export a separate replay. The game's default settings also save a PGN4 at the end of a match that has recorded moves. [Replay files and the resume slot](replay-formats.md)

![Free-for-All match showing move highlights, clocks, the move list, and a match-saved confirmation](screenshots/free-for-all.png)

## Review the game

1. Select **Review Game** at the result screen or **Analyze** in the lobby. To review an ongoing match, save a replay first, then open it from **Analyze**. You can pick a file from the replay browser, drop a file onto Analysis, enter its path and click **Load**, or use **Paste**.
2. Use **Moves** or the left and right arrows to step through the game. `Home` goes to the beginning and `End` goes to the end. Play a different legal move on the board to branch into a variation. Use **Main Line** to return to the recorded game.
3. Open **Review** and select **Run AI Game Review** for suggested moves, grades, an evaluation graph, and per-seat accuracy. The **Openings** tab shows frequencies and results for moves found in local replays.
4. Use **Copy FEN4** to share the current position, **Copy PGN4** to share the moves, or **Save Puzzle** to turn the position into a custom drill. Open **Puzzles** in the lobby to play drills or start **Puzzle Rush**.

![Analysis showing the review graph, a suggested move, and per-seat move grades](screenshots/game-review.png)

See [Analyze a match and practice a position](analysis-and-puzzles.md) for opening statistics, branches, and saved drills.

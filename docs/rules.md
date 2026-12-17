# Four-player chess rules

The game uses a 14×14 board with the four 3×3 corners cut out, leaving 160 playable squares. Each seat starts with a king, queen, two rooks, two bishops, two knights, and eight pawns. Turns go Red → Blue → Yellow → Green, skipping eliminated seats. The table uses the default view with Red at the bottom. Rotating the board changes the display, and each square keeps its original name in the move list and replays. [Board setup](../internal/game/board.go)

| Seat | Starting side | Pawn direction | Promotion line |
| --- | --- | --- | --- |
| Red | Bottom | Up, toward higher ranks | Rank 8 |
| Blue | Left | Right, toward later files | File `h` |
| Yellow | Top | Down, toward lower ranks | Rank 7 |
| Green | Right | Left, toward earlier files | File `g` |

## Pieces and special moves

- A **knight** jumps two squares in one direction and one sideways. A **bishop**, **rook**, or **queen** slides along diagonals, rows and columns, or both, respectively. Sliding pieces stop at an occupied square or the edge of the playable board. A **king** moves one square and must finish in safety.
- A **pawn** advances one square into an empty space or two from its starting line if both squares are empty. It captures one square diagonally forward relative to its own seat. On reaching its promotion line, choose a queen, rook, bishop, or knight.
- **Castling** moves the king two squares toward its original rook and places the rook on the square the king crossed. Both pieces must retain castling rights. Every square between them must be empty, and the king's starting, crossing, and destination squares must be safe. Moving the king or rook or losing the original rook affects the corresponding rights.
- **En passant** lets a pawn capture an opposing pawn that just moved two squares. If the square it skipped is diagonally forward from your pawn and remains available, move onto that square and remove the pawn from its landing square. The target expires when the double-step pawn's seat comes up again. An en passant capture consumes the target, and resignation or elimination clears that seat's target. Several seats can have live targets at once. In Teams, you can capture an opponent's pawn this way.

For example, Red plays `d2-d4` while Blue has a pawn on `c4`. The Blue pawn's forward direction is toward file `d`. It can land on `d3` en passant and take the Red pawn off `d4`.

![Blue's selected pawn on c4 with an arrow to d3 after Red's double step to d4](screenshots/en-passant.png)

Use **How to Play** for an interactive first move and the **Special moves** reference. [Player handbook](player-guide.md) · [Legal-move rules](../internal/game/moves.go)

## Check, mate, and stalemate

Your move must leave your king safe. Checkmate means your king is under attack and you have no legal move. Stalemate means you have no legal move and your king is safe. Multiple seats can act before your next turn, so an opponent can capture an exposed king during that interval. The engine treats the capture of an active king as a mate result.

In **Free-for-All (FFA)**, the engine checks for mate immediately after a move, even when the mated seat would have moved later in the round. Stalemate is handled when the turn reaches that seat. Both remove the seat from the turn order. In **Teams**, the engine checks for mate or stalemate when the turn reaches the affected seat. Red and Yellow are partners against Blue and Green. Their active pieces cannot capture or give check to one another. A checkmate, king capture, or resignation awards victory to the opposing team. Stalemate draws the match. [Game-end rules](../internal/game/moves.go)

## Free-for-All scoring

| Event | Points |
| --- | ---: |
| Capture a live pawn or promoted piece | 1 |
| Capture a live knight | 3 |
| Capture a live bishop or rook | 5 |
| Capture a live queen | 9 |
| Capture a gray piece | 0 |
| Mate or capture an active king | 20 |
| Leave the next seat stalemated | 20 |

The last mover receives the stalemate bonus. On checkmate, the 20-point award is divided equally among the distinct checking seats using whole points. Two checking seats each receive 10, and three each receive 6. For example, when Red moves the rook from `b10` to `b11`, it checks Blue's king on `a11` and uncovers Yellow's bishop on `d8`. Blue has no escape, so both Red and Yellow receive 10 points before play continues.

![An eliminated Blue king with two attack arrows and ten mate points each for Red and Yellow](screenshots/split-checkmate.png)

When play is reduced to one active seat, the game compares the scores of all four seats, including points earned before elimination. The highest score wins. If the top score is tied, a seat still in play breaks a tie against an eliminated seat. If the top seats have the same elimination status, the result is a draw. [Scoring and tie rules](../internal/game/moves.go)

## Resignation, timeouts, and automatic endings

In FFA, resigning or running out of time usually leaves a computer-controlled **zombie king**. The seat's other pieces turn gray and stay on the board. The king can still attack, make legal moves, and take gray pieces, including its own. Capturing gray pieces earns zero. When only one non-resigned seat remains, it receives the 20-point bonus and the game scores the result immediately. For example, if Red has 75 and Blue has 40 with all other seats out, Red can resign, give Blue 20 points, and still win 75–60. In Teams, a resignation or timeout concedes the match.

![Free-for-All position after Blue resigns, with gray pieces and an active blue king](screenshots/resignation.png)

Normal games can also end on threefold repetition, 200 consecutive plies without a pawn move or capture, or insufficient material. For insufficient material, the engine looks for no active pawns, rooks, or queens and at most one active bishop or knight across the board. These endings use points in FFA and draw in Teams. [Resignation and draw rules](../internal/game/moves.go) · [Per-seat clocks](../internal/game/clock.go)

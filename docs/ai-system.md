# How the Four Player Chess AI works

The Go rules engine supplies legal moves and resolves captures, checkmate, elimination, and game results. A bot receives the current game state and returns one move. The desktop app calls the bot for a local seat, the host calls it for a LAN seat, and the headless tools call it for self-play and arena games. All of these paths use the same Go engine. [Bot interface](../internal/bot/bot.go) · [Local play](../internal/ui/play.go) · [LAN host](../internal/netplay/netplay.go)

## Bot choices

| Bot | Move selection |
| --- | --- |
| `random` | Chooses uniformly from the legal moves using a seeded random number generator. |
| `greedy` | Scores immediate captures, promotions, checks, and opponent eliminations. It picks the highest score with a small random adjustment. |
| `mcts-tier1` | Runs Monte Carlo tree search (MCTS) using hand-tuned weights for position evaluation and move priors. |
| `trained-latest` | Runs the same search with trained weights. The lobby registers this bot at startup when `models/latest.json` loads successfully. |

The lobby creates an independent model for each MCTS seat. **Balanced** uses the model's existing weights. **Aggro** increases the influence of checks, captures, and pawn advancement. **Defend** increases the influence of king safety, castling, and saving threatened pieces. These adjustments apply to the seat's copy in memory. [Bot registry](../internal/bot/registry.go) · [Lobby settings](../internal/ui/lobby.go) · [Personality weights](../internal/bot/model.go)

| Desktop preset | Iterations per move | Exploration constant |
| --- | ---: | ---: |
| Casual | 45 | 1.70 |
| Standard | 140 | 1.40 |
| Club | 220 | 1.35 |
| Master | 400 | 1.25 |

Iterations count search passes. More passes can visit more continuations and take longer. The exploration constant controls how strongly the search favors promising moves with fewer visits. [Preset definitions](../internal/ui/lobby.go) · [Search configuration](../internal/bot/mcts.go)

## How MCTS chooses a move

1. **Expand the position.** The search clones the current game and generates one child state per legal move. The policy head assigns a prior to each move. When the moving seat's value is above `0.05`, expansion reduces the prior for a resulting position that has already occurred in the game.
2. **Select a continuation.** On each pass, the search follows the branch with the highest PUCT score. For the seat to move at that node, the score is its mean value from earlier visits plus `exploration × prior × sqrt(parent visits + 1) / (child visits + 1)`. A child with no visits starts with a mean value of zero.
3. **Evaluate and backpropagate.** A leaf yields one value for each of the four seats. The default tactical lookahead, called quiescence search, follows up to three additional plies of promising captures or promotions. At each step it tests up to two moves tied for the best tactical score. The search adds all four values and a visit to each node on the path back to the root. At a later node, Blue's turn uses Blue's component and Yellow's turn uses Yellow's component, including in Teams mode.
4. **Play the most-visited root move.** The bot breaks a visit tie with its seeded random number generator. If the rules engine supplies exactly one move, the bot plays it immediately.

Terminal values come directly from the result. A winner receives `+1`, a loser receives `-1`, and a draw gives every seat `0`. In Teams, both seats on the winning team receive `+1`. [Search and tactical lookahead](../internal/bot/mcts.go) · [Terminal evaluation](../internal/bot/model.go)

## What the model learns

| Head | Input | Output |
| --- | --- | --- |
| **Value** | 49 position features from one seat's perspective. They include material by relative seat, active seats, checks, scores, center occupancy, mobility, pawn progress, and threats around the king. | A signed estimate in `[-1, 1]`. The search evaluates the position from all four perspectives. |
| **Policy** | 15 features for each legal candidate. They include capture and promotion value, the risk of the destination, escaping an attack, check, opponent elimination, castling, and development. | A score for each candidate. A softmax across the legal candidates turns the scores into search priors. |

Both heads start with a linear combination of their features. A trained model can add a neural-network correction through one `tanh` hidden layer, with 24 units for value and 16 for policy. The correction's output weights start at zero, so enabling the layers preserves the initial linear predictions. The value head applies a final `tanh` to bound its estimate. A checkpoint stores the model version, tier, display name, cumulative training-game count, and weights in JSON. Checkpoints with the linear weights alone can still run search. [Feature extraction](../internal/bot/features.go) · [Model and checkpoint format](../internal/bot/model.go)

## From games to a promoted checkpoint

```mermaid
flowchart LR
    R[Finished replay files] --> D[Training examples]
    I[Incumbent model] --> S[Headless self-play]
    S --> D
    I --> T[Train a copy]
    D --> T
    T --> C[Save a versioned candidate]
    C --> A[Arena comparison]
    I --> A
    A -->|Passes gate| L[Write latest.json]
```

- **Build examples.** `cmd/train` recursively reads `.pgn4` and `.json` records, including supported Chess.com JSON archives. The loader deduplicates across files and excludes unfinished games by default. For each played move, it records the position features, the legal candidates' features, the move actually played, and the final outcome from the mover's perspective. Training currently reconstructs positions from the standard start. The CLI weights human moves `3×` and bot moves `1×` by default. [Replay loader and sample construction](../internal/bot/dataset.go) · [Training flags](../cmd/train/main.go)
- **Generate self-play.** The current checkpoint or Tier 1 baseline supplies the bots. With `-diverse`, every other self-play game mixes two incumbent bots with Tier 1 MCTS and Greedy Capture. A game reaching `-max-plies` is adjudicated using the FFA scoring rules or recorded as a draw in Teams. Each cycle uses fresh self-play games and the replay data loaded at startup. [Self-play loop](../internal/bot/selfplay.go) · [Training cycles](../internal/bot/gating.go)
- **Fit the two heads.** The trainer uses shuffled stochastic gradient descent. The value head minimizes weighted squared error against the game result. Teams uses `+1` for a win and `-1` for a loss. FFA starts at `+0.7` for the winner or `-0.5` for another seat, then adds a bounded adjustment based on its final points relative to the other seats. Draws have target `0`. The policy head uses softmax cross-entropy against the recorded move. Better outcomes increase the policy update, with a minimum update weight for human examples. The reported value MSE and policy NLL measure fit on the training batch. [Outcome targets](../internal/bot/dataset.go) · [Trainer and metrics](../internal/bot/trainer.go)
- **Save and evaluate.** The starting incumbent comes from `-model-in`, an existing latest checkpoint, or Tier 1. Each cycle saves a timestamped candidate before evaluation. With the default gate enabled, the candidate becomes the next incumbent and updates `models/latest.json` only if it reaches the required win rate, `28%` in FFA or `55%` in Teams by default. A candidate that misses the threshold remains available under its versioned filename. [Checkpoint and gate logic](../internal/bot/gating.go)

## How to read arena results

In FFA, one candidate faces three copies of its opponent and rotates through all four colors. In Teams, two candidate seats face two opponent seats and alternate which team they occupy. The win rate divides wins by all games, including draws. The arena also reports how many games reached the ply cap and the average points per seat. Round-robin mode runs this matchup for every pair and reports tournament ratings. For a comparison that is easy to repeat, record the mode, seeds, opponent, search iterations, number of games, and ply limit alongside the result. [Arena matchup rules](../internal/bot/arena.go) · [Round-robin scoring](../internal/bot/roundrobin.go)

This short run exercises self-play, training, checkpoint writing, and a separate arena match in a temporary directory. `-gate=false` writes the demo checkpoint directly so the arena command has a file to load.

```sh
demo_dir=$(mktemp -d)
go run ./cmd/train -games 2 -iters 8 -max-plies 40 -epochs 1 \
  -gate=false -seed 42 -replays '' -out-dir "$demo_dir"
go run ./cmd/arena -candidate "$demo_dir/latest.json" -opponent greedy \
  -games 4 -iters 8 -max-plies 40 -seed 42
```

## How Analysis and MCP use the engine

Game Review replays the recorded positions and uses the latest checkpoint when available, with Tier 1 as the fallback. For each move, it compares the recorded move's estimated value with the best estimated alternative for that seat. It converts the value loss into a move rank and a per-player accuracy score. Live play chooses by visits, while Review picks its recommendation by estimated value. In Review, **Book** is a grade for low-loss, non-capturing moves in the first eight plies. The separate Opening Explorer counts moves and results from local replay files. Puzzle mining looks for mate-in-one positions and positions with a large missed evaluation gain. [Game Review](../internal/bot/review.go) · [Opening Explorer](../internal/bot/openings.go) · [Puzzle mining](../internal/bot/puzzles.go)

`cmd/mcp` exposes the local engine over stdio. An external MCP client can request replay analysis and position context, supply move ranks and explanations, and save a `.review.json` sidecar that the desktop Analysis screen can open. [MCP review walkthrough](mcp-review.md) · [MCP tools](../internal/mcp/server.go)

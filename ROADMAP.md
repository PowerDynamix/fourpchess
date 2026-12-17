# AI Retraining Roadmap (`fourpchess`)

This roadmap defines progressive **data-collection and retraining milestones** for improving the pure-Go bots (`MCTSBot`) using a blend of **human-vs-3-AI** replay files in `replays/` and **4-AI self-play** games generated via `cmd/train`.

See [How the AI works](docs/ai-system.md) for the search, training targets, checkpoint gate, and arena scoring.

---

## Retraining Milestones

| Milestone | Bot Tier / Goal | You vs 3 AI Replays (`replays/`) | 4-AI Self-Play (`-games`) | Recommended Settings | Target Arena Benchmark |
| :--- | :--- | :---: | :---: | :--- | :--- |
| **M0: Baseline** | Tier 0 & Tier 1 Handcrafted (`random`, `greedy`, `mcts-tier1`) | `0` | `0` | Built-in defaults | `mcts-tier1` beats `random` & `greedy` |
| **M1: First Calibration** | **v2** — Avoids obvious Queen/piece blunders, follows basic capture/check priors | **5** finished games | **16** games | `-iters 35 -max-plies 180 -epochs 10` | `> 40%` FFA win rate vs `3x random`; competitive vs `3x greedy` |
| **M2: Tactical Club** | **v3** — Solid piece trades, pawn pushes, 1–2 ply checkmates | **12** cumulative games (`+7`) | **48** games | `-iters 45 -max-plies 220 -epochs 12` | `> 40%` FFA win rate vs `3x greedy` |
| **M3: Strong Amateur** | **v4** — Positional center control, endgame promotion & king safety | **25** cumulative games (`+13`) | **100** games | `-iters 60 -max-plies 240 -epochs 15` | `> 30%` FFA win rate vs `3x mcts-tier1` (above 25% 4-player parity) |
| **M4: Mature Checkpoint** | **v5+** — Iterative self-play & human-anchored refinement | **40+** cumulative games (`+15`) | **200+** games | `-iters 80 -max-plies 260 -epochs 15` | Consistently beats previous checkpoint (`> 30%` FFA / `> 55%` 2v2 Teams) |

> **Why this ratio?** A `~1 : 3–4` ratio of **You vs 3 AI** to **4-AI self-play** (with `-human-weight 3.0`) anchors tactics and openings to competent human play while giving the value and policy heads enough full-game endgame samples to avoid overfitting.

---

## Step-by-Step Milestone Commands

### Milestone 1 — First Calibration (`5` human + `16` 4-AI games)
1. Play **5** matches in the desktop UI (`go run .`) against `mcts-tier1` or `greedy` and click **Save .pgn4** (or **Save .json**) once each game finishes.
2. Train from the Tier 1 baseline:
   ```bash
   go run ./cmd/train -games 16 -iters 35 -max-plies 180 -replays replays -human-weight 3.0 -epochs 10 -gate-games 8
   ```
3. Verify against `random` and `greedy`:
   ```bash
   go run ./cmd/arena -candidate models/latest.json -opponent greedy -games 12 -mode ffa
   ```

### Milestone 2 — Tactical Club (`12` human + `48` 4-AI games)
1. Add **7** more finished **You vs 3 AI** replays (ideally against `trained-latest` or `mcts-tier1`).
2. Continue training from your latest checkpoint:
   ```bash
   go run ./cmd/train -model-in models/latest.json -games 48 -iters 45 -max-plies 220 -replays replays -human-weight 3.0 -epochs 12 -gate-games 8
   ```
3. Benchmark against `greedy` and `mcts-tier1`:
   ```bash
   go run ./cmd/arena -candidate models/latest.json -opponent mcts-tier1 -games 12 -mode ffa
   ```

### Milestone 3 — Strong Amateur (`25` human + `100` 4-AI games)
1. Add **13** more finished **You vs 3 AI** replays (mix of **FFA** and **Teams (2v2)** if training for both modes).
2. Train with deeper MCTS search during self-play:
   ```bash
   go run ./cmd/train -model-in models/latest.json -games 100 -iters 60 -max-plies 240 -replays replays -human-weight 3.0 -epochs 15 -gate-games 12
   ```

### Milestone 4 — Mature Checkpoint (`40+` human + `200+` 4-AI games)
1. Continue adding **15+** human games against `trained-latest` so the training data captures counter-strategies to the bot's own weaknesses.
2. Run a larger retraining pass and pit the new checkpoint against your previous saved `models/checkpoint_v*.json`:
   ```bash
   go run ./cmd/train -model-in models/latest.json -games 200 -iters 80 -max-plies 260 -replays replays -human-weight 3.0 -epochs 15
   go run ./cmd/arena -candidate models/latest.json -opponent models/checkpoint_v4_<timestamp>.json -games 16 -mode ffa
   ```

---

## Replay Hygiene Tips
- **Finish games before saving:** Games saved mid-game (`[Result "*"]`) are skipped by default (`IncludeIncomplete: false`) because they lack a true win/loss outcome signal.
- **Mix seats & modes:** Playing mostly as `Red` is fine (features are player-relative), and mixing `mcts-tier1` + `trained-latest` opponents produces cleaner tactical training samples than `random`.
- Keep older checkpoints. `cmd/train` saves `models/checkpoint_vN_cN_<timestamp>.json` files alongside `models/latest.json` so you can compare versions with `cmd/arena`.

## Difficulty Benchmark

Each row used 16 games, rotating the candidate through every seat in Free-for-All and both sides in Teams. The seed was `20261213`, the limit was 240 plies, and both MCTS bots used 40 iterations per move. At the limit, Free-for-All uses the game's point and tie rules, and Teams records a draw.

| Candidate vs. opponent | Free-for-All W–L–D | At limit | Teams W–L–D | At limit |
| --- | ---: | ---: | ---: | ---: |
| Greedy vs. Random | 16–0–0 | 14 | 8–0–8 | 6 |
| Tier 1 MCTS vs. Greedy | 14–2–0 | 6 | 14–1–1 | 1 |
| Trained v4 (309 games) vs. Tier 1 MCTS | 4–12–0 | 11 | 5–10–1 | 1 |

Greedy and Tier 1 MCTS each beat the previous option in both modes. The v4 checkpoint lost to Tier 1 in both modes at this search budget. The FFA checkpoint matchup reached the ply limit in 11 of 16 games.

```bash
go run ./cmd/arena -candidate models/latest.json -opponent mcts-tier1 -mode ffa -games 16 -max-plies 240 -iters 40 -seed 20261213
```

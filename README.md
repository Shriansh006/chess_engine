# izana — a chess engine from scratch (Go)

> **Version:** `0.0.1-alpha`
>
> A from-scratch chess engine written in Go, playing live on Lichess as [`BOT izunuk`](https://lichess.org/@/izunuk). Built for strength: perft-verified move generation, alpha-beta search with quiescence, iterative deepening — and a published UCI protocol so any GUI can drive it.

![status](https://img.shields.io/badge/status-alpha-important)
![language](https://img.shields.io/badge/language-Go-00ADD8)
![license](https://img.shields.io/badge/license-MIT-blue)

---

## Features

- **UCI protocol** — drop it into lichess-bot, cutechess-cli, BanksiaGUI, python-chess, or any UCI frontend.
- **Perft-verified move generation** — exact node counts on the classic bug-finder positions (Kiwipete, en-passant-discovered-check, promotion, castling suites).
- **Search**: negamax alpha-beta + quiescence search + iterative deepening + check extensions + clock-aware time management.
- **Evaluation**: material, piece-square tables, bishop pair, tempo.
- **Lichess bot glue**: one-command launcher (`lichess/bot.sh`) + a challenger that calibrates Elo against known bots.

## Current strength

- Speed: ~280 Knps search (mailbox representation), ~3M NPS perft, depth 5–7 per blitz move.
- Lichess blitz rating: ~2300 (provisional) after a handful of rated games vs a calibrated ladder (maia, Demolito, jangine, Goldfish-Engine, and Stockfish-class bots).
- Roadmap to ~3300+ (TT, null-move, LMR, tapered eval, bitboards, NNUE) lives in the Obsidian cluster, summarized in [ROADMAP](#roadmap).

---

## Repository layout

```
chess_engine/
├── .env.example         # template for your Lichess token (copy to .env)
├── lichess/             # Lichess bot glue
│   ├── bot.sh           # start / stop / restart / status (kills ALL children safely)
│   ├── run.sh           # legacy runner (build + bridge / --challenge)
│   ├── config.yml.template
│   ├── challenge_bots.py# challenges known bots, one at a time, 3+2 rated
│   └── bots.txt         # the calibration ladder (editable)
└── server/              # Go module "chessengine" — THE ENGINE
    ├── main.go          # UCI mode (-uci / piped stdin) or dev HTTP API
    └── engine/
        ├── board.go     # mailbox board, FEN, make/unmake
        ├── movegen.go   # fully legal movegen + capture-only fast path
        ├── eval.go      # material + PST + bishop pair + tempo
        ├── search.go    # alpha-beta + quiescence + iterative deepening
        ├── notation.go  # UCI / SAN
        ├── uci.go       # UCI protocol loop
        └── engine_test.go  # perft gate + UCI + search sanity
```

---

## Getting started

### Requirements

- Go 1.25+
- Python 3.10+ (only for the Lichess bridge)
- [lichess-bot](https://github.com/lichess-bot-devs/lichess-bot) (only for Lichess; cloned automatically by `bot.sh`)

### Build & test

```bash
cd server
go build -o izana .        # the UCI engine binary
go test ./...              # perft + UCI + search tests — must stay green
```

### Play it locally (any UCI GUI)

```bash
echo -e "uci\nisready\nposition startpos\ngo movetime 2000\nquit" | ./izana
```

Or in python-chess:

```python
import chess, chess.engine
engine = chess.engine.SimpleEngine.popen_uci("./izana")
board = chess.Board()
result = engine.play(board, chess.engine.Limit(time=2.0))
print(result.move)          # e.g. e2e4
engine.quit()
```

### Play it on Lichess

1. Create a **fresh** Lichess account (must have 0 games played).
2. Create a token with **only** the `bot:play` scope:
   `https://lichess.org/account/oauth/token/create?scopes[]=bot:play` (save it — shown once).
3. `cp .env.example .env` and set `LICHESS_BOT_TOKEN="your-token"`.
4. Upgrade the account to a BOT account once (irreversible):
   ```bash
   ./lichess/bot.sh --upgrade
   ```
5. Launch:
   ```bash
   ./lichess/bot.sh start     # bridge + challenger (detached)
   ./lichess/bot.sh status    # processes, connection state, live games
   ./lichess/bot.sh stop      # kill everything cleanly
   ```

> ⚠️ **Never** kill the bot with a bare `pkill -f lichess-bot.py` — lichess-bot spawns python multiprocessing children that `pkill` misses. Left-behind orphans hold multiple event streams, which rate-limits your token and makes the bot appear dead. Always use `./lichess/bot.sh stop`.

### Watch the Elo

`https://lichess.org/@/<your-bot>/perf/blitz` — becomes meaningful after ~20–30 rated games. The challenger (`lichess/challenge_bots.py`) drives rated 3+2 blitz games against the bots in `lichess/bots.txt`. Edit that file to change opponents.

---

## Measuring strength

- **Correctness**: `go test ./...` — perft is the move-generation gate; a single change that breaks it is a bug.
- **Elo**: Lichess blitz rating (public, real). For fast offline estimates, gauntlet vs Stockfish with `UCI_Elo` (no rate limits).
- **Discipline**: one search/eval change per self-play SPRT match (via cutechess-cli) before moving on.

## Roadmap

Phase A — search foundation: Zobrist hashing + repetition, transposition table, killer/history ordering, null-move, futility, aspiration windows.
Phase B — LMR, pin-aware movegen → magic bitboards, SEE, singular extensions.
Phase C — tapered evaluation, pawn structure, king safety, mobility, Texel tuning.
Phase D — opening book, Syzygy tablebases, draw/resign handling.
Phase E — NNUE evaluation for the final push.

## License

MIT — see [LICENSE](LICENSE).

---

*izana: from a bare `go` file to a rated Lichess bot. Built piece by piece, verified move by move.*
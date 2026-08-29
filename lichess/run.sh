#!/usr/bin/env bash
# Runs izana on Lichess via the official lichess-bot bridge.
#
#   ./lichess/run.sh             # build engine + start the bot
#   ./lichess/run.sh --upgrade   # one-time: convert account to a BOT account
#
# Prerequisites (do once):
#   1. Fresh lichess account (0 games played).
#   2. Token with only "bot:play" scope.
#   3. lichess-bot cloned at ~/lichess-bot  (see setup below).
#   4. export LICHESS_BOT_TOKEN="..."
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BOT_DIR="${LICHESS_BOT_DIR:-$HOME/lichess-bot}"
ENGINES_DIR="$BOT_DIR/engines"
CONFIG_SRC="$REPO/lichess/config.yml.template"
CONFIG_DST="$BOT_DIR/config.yml"

# --- one-time setup ---------------------------------------------------------
if [ ! -d "$BOT_DIR" ]; then
  echo ":: cloning lichess-bot into $BOT_DIR"
  git clone --depth 1 https://github.com/lichess-bot-devs/lichess-bot "$BOT_DIR"
fi
if ! python3 -c "import yaml" 2>/dev/null; then
  echo ":: installing python deps for lichess-bot"
  python3 -m pip install -r "$BOT_DIR/requirements.txt"
fi

# --- build the engine -------------------------------------------------------
echo ":: building izana UCI engine"
(cd "$REPO/server" && go build -o "$ENGINES_DIR/izana" .)

# --- config ----------------------------------------------------------------
if [ ! -f "$CONFIG_DST" ]; then
  echo ":: creating $CONFIG_DST from template"
  cp "$CONFIG_SRC" "$CONFIG_DST"
  echo "   -> edit the token (or export \$LICHESS_BOT_TOKEN) before running"
fi

# --- account upgrade (irreversible) -----------------------------------------
if [ "${1:-}" = "--upgrade" ]; then
  echo ":: upgrading account to a BOT account (IRREVERSIBLE)"
  cd "$BOT_DIR"
  exec python3 lichess-bot.py -u
fi

# --- challenger (known bots only, for Elo calibration) ------------------------
if [ "${1:-}" = "--challenge" ]; then
  echo ":: challenging known bots from $REPO/lichess/bots.txt (3+2 blitz, rated)"
  exec python3 "$REPO/lichess/challenge_bots.py"
fi

# --- run the bot ------------------------------------------------------------
if [ -z "${LICHESS_BOT_TOKEN:-}" ] && ! grep -q 'token: "..*"' "$CONFIG_DST"; then
  echo "ERROR: no token set. Either:" >&2
  echo "  export LICHESS_BOT_TOKEN=...   (preferred)" >&2
  echo "  or edit $CONFIG_DST" >&2
  exit 1
fi

echo ":: starting izana bot on Lichess (Ctrl-C to stop)"
cd "$BOT_DIR"
exec python3 lichess-bot.py
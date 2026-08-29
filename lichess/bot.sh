#!/usr/bin/env bash
# One-command control for the izana Lichess bot.
#
#   ./lichess/bot.sh start     # launch bridge + challenger (detached)
#   ./lichess/bot.sh stop      # kill EVERYTHING (bridge, challenger, all children)
#   ./lichess/bot.sh restart   # stop, then start
#   ./lichess/bot.sh status    # what's running + active games
#   ./lichess/bot.sh upgrade   # one-time: convert account to a BOT account (IRREVERSIBLE)
#
# Token comes from $LICHESS_BOT_TOKEN, the repo-root .env, or ~/lichess-bot/config.yml.
#
# The bridge spawns python multiprocessing children that `pkill -f lichess-bot.py`
# DOESN'T match — that's how orphaned streams piled up and rate-limited the token.
# This script kills the whole process tree by name AND by parent.

set -u

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BOT_DIR="${LICHESS_BOT_DIR:-$HOME/lichess-bot}"

# Token resolution order: 1) $LICHESS_BOT_TOKEN  2) repo .env  3) ~/lichess-bot/config.yml
ENV_FILE="$REPO/.env"
if [ -z "${LICHESS_BOT_TOKEN:-}" ] && [ -f "$ENV_FILE" ]; then
  set -a; . "$ENV_FILE"; set +a   # exports LICHESS_BOT_TOKEN (overrides config.yml in lichess-bot)
fi
TOKEN="${LICHESS_BOT_TOKEN:-}"
[ -z "$TOKEN" ] && TOKEN="$(grep -E '^token:' "$BOT_DIR/config.yml" 2>/dev/null | sed -E 's/^token: *"?([^" ]*)"?/\1/')"

BRIDGE_LOG="$BOT_DIR/../lichess-bot.log"
CHALLENGER_LOG="$REPO/lichess/challenger.log"
[ -w /tmp ] && BRIDGE_LOG="/tmp/opencode/lichess-bot.log" && CHALLENGER_LOG="/tmp/opencode/challenger.log"

# ---------------------------------------------------------------------------
# stop: kill the ENTIRE bot process tree, no orphans left behind
# ---------------------------------------------------------------------------
stop_bot() {
  local any=0

  # kill lichess-bot parents and their multiprocessing children
  for pat in "lichess-bot.py" "challenge_bots.py" "spawn_main" "resource_tracker" "engines/izana"; do
    local pids
    pids="$(pgrep -f "$pat" 2>/dev/null)"
    if [ -n "$pids" ]; then
      any=1
      kill -9 $pids 2>/dev/null
      echo "killed: $pat"
    fi
  done
  sleep 1
  # repeat once in case children were mid-spawn
  for pat in "lichess-bot.py" "challenge_bots.py" "spawn_main" "resource_tracker"; do
    local pids
    pids="$(pgrep -f "$pat" 2>/dev/null)"
    [ -n "$pids" ] && kill -9 $pids 2>/dev/null
  done

  if [ "$any" -eq 0 ]; then
    echo "nothing was running"
  else
    echo "bot fully stopped"
  fi
}

# ---------------------------------------------------------------------------
# start: build engine, launch bridge + challenger detached
# ---------------------------------------------------------------------------
start_bot() {
  if pgrep -f "lichess-bot.py" >/dev/null; then
    echo "bridge is ALREADY running — use 'restart' or 'stop' first"
    return 1
  fi

  echo ":: building engine"
  (cd "$REPO/server" && go build -o "$BOT_DIR/engines/izana" .) || return 1

  echo ":: starting bridge"
  (cd "$BOT_DIR" && setsid nohup python3 lichess-bot.py > "$BRIDGE_LOG" 2>&1 < /dev/null &) 

  echo ":: starting challenger (known bots, 3+2 rated)"
  (cd "$REPO" && setsid nohup python3 lichess/challenge_bots.py > "$CHALLENGER_LOG" 2>&1 < /dev/null &)

  sleep 8
  status_bot
}

# ---------------------------------------------------------------------------
# status: processes + connection state + active games
# ---------------------------------------------------------------------------
status_bot() {
  echo "--- processes"
  pgrep -af "lichess-bot.py" && pgrep -af "challenge_bots.py" || echo "  none running"
  echo "--- bridge log (last 3)"
  tail -n 3 "$BRIDGE_LOG" 2>/dev/null
  echo "--- active games"
  if [ -n "$TOKEN" ]; then
    curl -s "https://lichess.org/api/account/playing" -H "Authorization: Bearer $TOKEN" \
      | python3 -c "
import json,sys
d=json.load(sys.stdin)
games=d.get('nowPlaying', [])
print(' ', len(games), 'game(s)')
for g in games:
    print('  ', g['gameId'], '|', g['speed'], '| opp:', g['opponent']['username'], '| rated:', g.get('rated'))
" 2>/dev/null || echo "  (cannot reach lichess)"
  else
    echo "  (no token found in $BOT_DIR/config.yml)"
  fi
}

# ---------------------------------------------------------------------------
# upgrade: convert the account to a BOT account (one-time, IRREVERSIBLE)
# ---------------------------------------------------------------------------
upgrade_bot() {
  if [ -z "$TOKEN" ]; then
    echo "ERROR: no token. Set LICHESS_BOT_TOKEN in .env first." >&2
    return 1
  fi
  echo ":: upgrading account to a BOT account (IRREVERSIBLE)"
  (cd "$BOT_DIR" && LICHESS_BOT_TOKEN="$TOKEN" python3 lichess-bot.py -u)
}

case "${1:-status}" in
  start)   start_bot ;;
  stop)    stop_bot ;;
  restart) stop_bot; sleep 1; start_bot ;;
  status)  status_bot ;;
  upgrade) upgrade_bot ;;
  *) echo "usage: $0 {start|stop|restart|status|upgrade}"; exit 1 ;;
esac
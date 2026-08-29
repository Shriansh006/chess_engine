#!/usr/bin/env python3
"""Challenge izana's known-bot calibration list on Lichess.

The lichess-bot bridge plays the games; this script only CREATES the
challenges (one at a time, 3+2 rated) against the bots listed in bots.txt.
Keeps the Elo sample clean: only these opponents, rated, standard chess.

Usage:
  python3 lichess/challenge_bots.py                # loop forever
  python3 lichess/challenge_bots.py --once         # single challenge, then exit
  python3 lichess/challenge_bots.py --discover 15  # list online bots + blitz Elo

Token source (first that has a value):
  $LICHESS_BOT_TOKEN  or  the token field in ~/lichess-bot/config.yml
"""
import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
BOTS_FILE = os.path.join(HERE, "bots.txt")
API = "https://lichess.org/api"
BOT_DIR = os.path.expanduser("~/lichess-bot")

BASE = 180  # 3+2 blitz
INCREMENT = 2
BETWEEN_CHALLENGES_S = 60   # gentle pacing — Lichess rate-limits the stream hard


def load_token():
    if os.environ.get("LICHESS_BOT_TOKEN"):
        return os.environ["LICHESS_BOT_TOKEN"]
    # repo-root .env
    env_file = os.path.join(HERE, "..", ".env")
    if os.path.exists(env_file):
        for line in open(env_file):
            line = line.strip()
            if line.startswith("LICHESS_BOT_TOKEN="):
                tok = line.split("=", 1)[1].strip().strip('"').strip("'")
                if tok:
                    return tok
    cfg = os.path.join(BOT_DIR, "config.yml")
    if os.path.exists(cfg):
        for line in open(cfg):
            line = line.strip()
            if line.startswith("token:") and ":" in line:
                tok = line.split(":", 1)[1].strip().strip('"').strip("'")
                if tok:
                    return tok
    print("ERROR: no token. Export $LICHESS_BOT_TOKEN, add it to .env, or set it in config.yml", file=sys.stderr)
    sys.exit(1)


def api_request(token, path, body=None):
    req = urllib.request.Request(API + path)
    req.add_header("Authorization", "Bearer " + token)
    data = None
    if body is not None:
        req.add_header("Content-Type", "application/x-www-form-urlencoded")
        data = urllib.parse.urlencode(body).encode()
    try:
        with urllib.request.urlopen(req, data) as r:
            raw = r.read()
            try:
                return json.loads(raw) if raw else {}
            except json.JSONDecodeError:
                return {"_text": raw.decode(errors="replace")}
    except urllib.error.HTTPError as e:
        detail = e.read().decode(errors="replace")[:300]
        return {"_error": e.code, "_detail": detail}


def load_bots():
    bots = []
    for line in open(BOTS_FILE):
        line = line.split("#", 1)[0].strip()
        if line:
            bots.append(line)
    return bots


def has_active_calibration_game(token):
    """True when we're already in a rated blitz/rapid game (don't pile on).

    Unrated 'vs AI' correspondence games are IGNORED — they come from manual
    'play vs computer' sessions and shouldn't block calibration challenges.
    """
    acct = api_request(token, "/account/playing")
    for g in acct.get("nowPlaying") or []:
        speed = g.get("speed", "")
        if g.get("rated") and speed in ("blitz", "rapid", "classical"):
            return True
    return False


def challenge(token, username):
    r = api_request(token, f"/challenge/{username}", {
        "rated": "true",
        "clock.limit": str(BASE),
        "clock.increment": str(INCREMENT),
        "variant": "standard",
        "color": "random",
    })
    if r.get("_error") == 429:
        print(f"  rate-limited; waiting 60s"); time.sleep(60); return False
    if r.get("ok"):
        print(f"  -> challenge sent to {username}")
        return True
    detail = r.get("_detail", "")
    if "played 100 games against other bots" in detail:
        # bot's bot-game quota exhausted for today — skip it this session
        print(f"  {username}: bot-game quota exhausted (retry tomorrow)")
        return "quota"
    print(f"  {username}: declined/offline ({r.get('_error', '?')}) {detail[:80]}")
    return False


def discover(token, n):
    req = urllib.request.Request(API + "/bot/online")
    req.add_header("Authorization", "Bearer " + token)
    with urllib.request.urlopen(req) as r:
        bots = []
        for line in r:
            line = line.strip()
            if not line:
                continue
            try:
                b = json.loads(line)
            except json.JSONDecodeError:
                continue
            perf = (b.get("perfs") or {}).get("blitz", {})
            if perf.get("games", 0) >= 50:
                bots.append((perf.get("rating", 0), b.get("username")))
            if len(bots) >= n * 3:
                break
    bots.sort()
    for rating, name in bots[:n]:
        print(f"{rating:5d}  {name}")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--once", action="store_true")
    ap.add_argument("--discover", type=int, metavar="N")
    args = ap.parse_args()

    token = load_token()

    if args.discover:
        discover(token, args.discover)
        return

    bots = load_bots()
    if not bots:
        print("bots.txt is empty — add known bot usernames, one per line.", file=sys.stderr)
        sys.exit(1)
    print(f"izana calibration: {len(bots)} known bots, 3+2 blitz, rated")
    print(f"bot account: {api_request(token, '/account').get('username', '?')}")

    quota_skipped = set()       # bots at their 100-games/day cap — skip this session
    i = 0
    while True:
        name = bots[i % len(bots)]
        i += 1
        if name in quota_skipped:
            continue
        if has_active_calibration_game(token):
            time.sleep(BETWEEN_CHALLENGES_S)
            continue
        print(f"[{time.strftime('%H:%M:%S')}] {name}", flush=True)
        result = challenge(token, name)
        if result == "quota":
            quota_skipped.add(name)
        time.sleep(BETWEEN_CHALLENGES_S)
        if args.once:
            return


if __name__ == "__main__":
    main()
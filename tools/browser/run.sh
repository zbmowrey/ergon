#!/usr/bin/env bash
# TS-10, the Observer's path in a browser (03#5, E5.1, W5-11): build Ergon and its pages, start the
# web process, the worker and the socket server on a fresh database, then drive Chrome through
# tools/browser/ts10.mjs (sees a task move, opens its page, makes a break-glass edit, a stale edit is
# refused) with axe-core's WCAG 2.2 AA audit on every view it passes (E5.2). Before that,
# tools/browser/forms.mjs drives the forms against a fixture page.
#
# Needs DATABASE_URL naming a server whose user may create databases (CI's PostgreSQL service), and
# Chrome: ERGON_CHROME, else the first of google-chrome, chromium or macOS's Chrome. Exit 0 the path
# passed, 1 a step failed (named), 2 the run could not start.
set -euo pipefail

here="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$here"
: "${DATABASE_URL:?TS-10: DATABASE_URL is not set}"

chrome="${ERGON_CHROME:-}"
if [ -z "$chrome" ]; then
  for c in google-chrome google-chrome-stable chromium chromium-browser "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"; do
    if command -v "$c" >/dev/null 2>&1 || [ -x "$c" ]; then
      chrome="$(command -v "$c" || echo "$c")"
      break
    fi
  done
fi
[ -n "$chrome" ] || {
  echo "TS-10: no Chrome found (set ERGON_CHROME)"
  exit 2
}

# The forms' fixture (tools/browser/forms.mjs) needs only Chrome, so it runs first.
BROWSER_BIN="$chrome" node tools/browser/forms.mjs

work="$(mktemp -d)"
pids=()
db="ergon_ts10_$"
base="${DATABASE_URL%/*}"
# shellcheck disable=SC2329 # run by the EXIT trap below
cleanup() {
  for p in "${pids[@]}"; do kill "$p" 2>/dev/null || true; done
  wait 2>/dev/null || true
  rm -rf "$work"
  psql "$base/postgres" -qc "drop database if exists $db with (force)" >/dev/null 2>&1 || true
}
trap cleanup EXIT

psql "$base/postgres" -qc "create database $db" >/dev/null || {
  echo "TS-10: could not create database $db"
  exit 2
}

port="${ERGON_TS10_PORT:-8765}"
wsport="${ERGON_TS10_WS_PORT:-8766}"
export DATABASE_URL="$base/$db" APP_ENV=production APP_DEBUG=false APP_URL="http://127.0.0.1:$port" \
  LOG_CHANNEL=stderr LOG_LEVEL=warn SESSION_DRIVER=database CACHE_STORE=database QUEUE_CONNECTION=database \
  BROADCAST_CONNECTION=reverb REVERB_APP_ID=ts10 REVERB_APP_KEY=ts10key REVERB_APP_SECRET=ts10secret \
  REVERB_HOST=127.0.0.1 REVERB_PORT="$wsport" REVERB_SCHEME=http REVERB_APP_ACCEPT_CLIENT_EVENTS_FROM=none \
  INERTIA_SSR=false
export VITE_REVERB_APP_KEY="$REVERB_APP_KEY" VITE_REVERB_HOST="$REVERB_HOST" VITE_REVERB_PORT="$wsport" \
  VITE_REVERB_SCHEME=http

go build -o "$work/ergon" .
pnpm exec vp build >"$work/vite.log" 2>&1 || {
  cat "$work/vite.log"
  echo "TS-10: the pages did not build"
  exit 2
}
APP_KEY="$("$work/ergon" key:generate --show)"
export APP_KEY
"$work/ergon" migrate --force >/dev/null 2>&1
"$work/ergon" credential:owner-token >"$work/token.out" 2>/dev/null
phrase="ts10-$(openssl rand -hex 12)"
printf '%s\n' "$phrase" | "$work/ergon" user:owner-login ts10@example.com >/dev/null 2>&1

"$work/ergon" serve --port="$port" >"$work/serve.log" 2>&1 &
pids+=("$!")
"$work/ergon" reverb:start --host=127.0.0.1 --port="$wsport" >"$work/reverb.log" 2>&1 &
pids+=("$!")
"$work/ergon" queue:work --sleep=1 >"$work/queue.log" 2>&1 &
pids+=("$!")

for _ in $(seq 1 60); do
  curl -fsS "http://127.0.0.1:$port/up" >/dev/null 2>&1 && break
  sleep 0.5
done
curl -fsS "http://127.0.0.1:$port/up" >/dev/null || {
  tail -40 "$work/serve.log"
  echo "TS-10: the web process did not answer /up"
  exit 2
}

status=0
ERGON_URL="http://127.0.0.1:$port" ERGON_TOKEN_FILE="$work/token.out" ERGON_EMAIL=ts10@example.com \
  ERGON_PASSWORD="$phrase" ERGON_CHROME="$chrome" node tools/browser/ts10.mjs || status=$?
if [ "$status" -ne 0 ]; then
  echo "--- serve.log (tail)"
  tail -30 "$work/serve.log"
  echo "--- queue.log (tail)"
  tail -15 "$work/queue.log"
fi
exit "$status"

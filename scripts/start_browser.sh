#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PID_FILE="$ROOT/tmp/browser.pid"
URL="${1:-http://localhost:8000}"
CDP_PORT="${CDP_PORT:-9222}"

if [[ -f "$PID_FILE" ]]; then
    OLD_PID=$(cat "$PID_FILE")
    if kill -0 "$OLD_PID" 2>/dev/null; then
        echo "stopping existing browser (pid $OLD_PID)"
        kill "$OLD_PID"
    fi
    rm -f "$PID_FILE"
fi

CHROMIUM=$(command -v chromium-browser || command -v chromium || command -v google-chrome || true)
if [[ -z "$CHROMIUM" ]]; then
    echo "error: chromium not found in PATH" >&2; exit 1
fi

mkdir -p "$ROOT/tmp"
LOG_FILE="$ROOT/tmp/browser.log"

"$CHROMIUM" \
    --no-sandbox \
    --remote-debugging-port="$CDP_PORT" \
    --window-size=640,1360 \
    "$URL" &>"$LOG_FILE" &

echo $! > "$PID_FILE"
echo "browser started (pid $!, CDP port $CDP_PORT, log: tmp/browser.log)"

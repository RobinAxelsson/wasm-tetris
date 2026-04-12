#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
mkdir -p "$ROOT/tmp"
PID_FILE="$ROOT/tmp/backend.pid"
LOG_FILE="$ROOT/tmp/backend.log"

if [[ -f "$PID_FILE" ]]; then
    OLD_PID=$(cat "$PID_FILE")
    if kill -0 "$OLD_PID" 2>/dev/null; then
        echo "stopping existing backend (pid $OLD_PID)"
        kill "$OLD_PID"
        sleep 0.3
    fi
    rm -f "$PID_FILE"
fi

# Also clear anything still holding :8000 (e.g. stale pid file)
PORT_PIDS=$(lsof -ti:8000 2>/dev/null || true)
if [[ -n "$PORT_PIDS" ]]; then
    echo "clearing port 8000 (pids $PORT_PIDS)"
    kill $PORT_PIDS 2>/dev/null || true
    sleep 0.3
fi

cd "$ROOT/backend"
go run main.go &>"$LOG_FILE" &
echo $! > "$PID_FILE"
echo "backend started (pid $!, log: tmp/backend.log)"

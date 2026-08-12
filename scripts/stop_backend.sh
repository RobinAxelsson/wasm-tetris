#!/usr/bin/env bash
set -euo pipefail

source "$(dirname "$0")/env.sh"
PID_FILE="$ROOT/tmp/backend.pid"

# Kill both the recorded pid and whatever holds the port — they differ if
# SERVER_PORT changed while a backend was already running.
if [[ -f "$PID_FILE" ]]; then
    PID=$(cat "$PID_FILE")
    if kill -0 "$PID" 2>/dev/null; then
        kill "$PID" && echo "stopped pid $PID (from pid file)"
    fi
    rm -f "$PID_FILE"
fi

PIDS=$(lsof -ti:"$SERVER_PORT" -sTCP:LISTEN 2>/dev/null || true)
if [[ -z "$PIDS" ]]; then
    echo "nothing running on :$SERVER_PORT"
elif ps -o command= -p $PIDS | grep -q tetris-backend; then
    kill $PIDS && echo "stopped (pids $PIDS)"
else
    # Not ours — say so rather than killing a stranger's process.
    echo "port $SERVER_PORT held by a non-tetris process, left alone:" >&2
    ps -o pid=,command= -p $PIDS >&2
fi

#!/usr/bin/env bash
set -euo pipefail

source "$(dirname "$0")/env.sh"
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

# Our own backend is stopped above. Anything still on the port belongs to
# someone else — killing it would be rude, and starting anyway would leave
# env.json claiming a port we do not actually serve. Stop instead.
# -sTCP:LISTEN is essential: without it lsof also matches clients with an
# open connection to the port (the browser's SSE stream), which made a
# restart look like a port conflict.
PORT_PIDS=$(lsof -ti:"$SERVER_PORT" -sTCP:LISTEN 2>/dev/null || true)
if [[ -n "$PORT_PIDS" ]]; then
    echo "error: port $SERVER_PORT is already in use — not started" >&2
    ps -o pid=,command= -p $PORT_PIDS >&2
    echo "change SERVER_PORT in env.json, or stop that process" >&2
    exit 1
fi

# Build both: a backend with no dist/ to serve is useless (fresh clone 404s).
bash "$ROOT/scripts/build.sh"

cd "$ROOT"
./bin/tetris-backend -dir dist -addr ":$SERVER_PORT" &>"$LOG_FILE" &
BACKEND_PID=$!
echo $BACKEND_PID > "$PID_FILE"

# The Go binary exits on a bind failure; make sure it is actually serving
# before claiming success, so a started backend always means a live port.
for _ in $(seq 40); do
    if curl -sf --max-time 1 "$BASE_URL/health" >/dev/null 2>&1; then
        echo "backend started (pid $BACKEND_PID, port $SERVER_PORT, log: tmp/backend.log)"
        exit 0
    fi
    kill -0 "$BACKEND_PID" 2>/dev/null || break
    sleep 0.1
done

echo "error: backend failed to come up on $SERVER_PORT — see tmp/backend.log" >&2
tail -3 "$LOG_FILE" >&2
rm -f "$PID_FILE"
exit 1

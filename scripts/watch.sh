#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
mkdir -p "$ROOT/tmp"
PID_FILE="$ROOT/tmp/watch.pid"
LOG_FILE="$ROOT/tmp/watch.log"

# If "bg" arg passed, redirect output to log file first, then write PID
if [[ "${1:-}" == "bg" ]]; then
    exec &>> "$LOG_FILE"
fi

echo $$ > "$PID_FILE"

rebuild() {
    echo "[$(date '+%H:%M:%S')] building..."
    if bash "$ROOT/scripts/build.sh"; then
        bash "$ROOT/scripts/reload.sh"
        echo "[$(date '+%H:%M:%S')] done"
    else
        echo "[$(date '+%H:%M:%S')] build failed"
    fi
}

if command -v inotifywait &>/dev/null; then
    echo "[$(date '+%H:%M:%S')] watching src/ with inotifywait (Ctrl-C to stop)"
    while inotifywait -q -e close_write "$ROOT/src/"; do
        rebuild
    done
else
    echo "[$(date '+%H:%M:%S')] watching src/ with stat polling (Ctrl-C to stop)"
    LAST=$(stat -c %Y "$ROOT/src/tetris.c")
    while true; do
        sleep 0.5
        NOW=$(stat -c %Y "$ROOT/src/tetris.c")
        if [[ "$NOW" != "$LAST" ]]; then
            LAST=$NOW
            rebuild
        fi
    done
fi

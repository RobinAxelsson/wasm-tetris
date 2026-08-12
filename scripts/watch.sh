#!/usr/bin/env bash
set -euo pipefail

source "$(dirname "$0")/env.sh"
mkdir -p "$ROOT/tmp"
PID_FILE="$ROOT/tmp/watch.pid"
LOG_FILE="$ROOT/tmp/watch.log"

# If "bg" arg passed, redirect output to log file first, then write PID
if [[ "${1:-}" == "bg" ]]; then
    exec &>> "$LOG_FILE"
fi

echo $$ > "$PID_FILE"

# Frontend change: rebuild wasm + copy assets, reload the browser tab.
rebuild_fe() {
    echo "[$(date '+%H:%M:%S')] building fe..."
    if bash "$ROOT/scripts/build.sh" fe; then
        bash "$ROOT/scripts/reload.sh" || echo "reload failed (browser not running?)"
        echo "[$(date '+%H:%M:%S')] done"
    else
        echo "[$(date '+%H:%M:%S')] fe build failed"
    fi
}

# Backend change: rebuild binary, restart the process, reload the browser tab
# so it reconnects its SSE stream.
rebuild_be() {
    echo "[$(date '+%H:%M:%S')] building be..."
    if bash "$ROOT/scripts/start_backend.sh"; then   # builds, then restarts
        sleep 0.5
        bash "$ROOT/scripts/reload.sh" || echo "reload failed (browser not running?)"
        echo "[$(date '+%H:%M:%S')] done"
    else
        echo "[$(date '+%H:%M:%S')] be build failed"
    fi
}

rebuild_for() {
    case "$1" in
        "$ROOT"/src/be/*) rebuild_be ;;
        *)                rebuild_fe ;;
    esac
}

if command -v inotifywait &>/dev/null; then
    echo "[$(date '+%H:%M:%S')] watching src/ with inotifywait (Ctrl-C to stop)"
    while CHANGED=$(inotifywait -q -r -e close_write --format '%w%f' "$ROOT/src/"); do
        rebuild_for "$CHANGED"
    done
else
    echo "[$(date '+%H:%M:%S')] watching src/ with stat polling (Ctrl-C to stop)"
    LAST=$(find "$ROOT/src" -type f -printf '%p %T@\n' | sort)
    while true; do
        sleep 0.5
        NOW=$(find "$ROOT/src" -type f -printf '%p %T@\n' | sort)
        if [[ "$NOW" != "$LAST" ]]; then
            CHANGED=$(comm -13 <(echo "$LAST") <(echo "$NOW") | head -1 | cut -d' ' -f1)
            LAST=$NOW
            [[ -n "$CHANGED" ]] && rebuild_for "$CHANGED"
        fi
    done
fi

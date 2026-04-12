#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"

rebuild() {
    echo "==> building..."
    if bash "$ROOT/scripts/build.sh"; then
        bash "$ROOT/scripts/reload.sh"
    else
        echo "build failed"
    fi
}

if command -v inotifywait &>/dev/null; then
    echo "watching src/ with inotifywait (Ctrl-C to stop)"
    while inotifywait -q -e close_write "$ROOT/src/"; do
        rebuild
    done
else
    echo "watching src/ with stat polling (Ctrl-C to stop)"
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

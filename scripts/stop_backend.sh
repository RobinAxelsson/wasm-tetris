#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PID_FILE="$ROOT/tmp/backend.pid"

PIDS=$(lsof -ti:8000 2>/dev/null || true)
if [[ -z "$PIDS" ]]; then
    echo "nothing running on :8000"
else
    kill $PIDS && echo "stopped (pids $PIDS)"
fi
rm -f "$PID_FILE"

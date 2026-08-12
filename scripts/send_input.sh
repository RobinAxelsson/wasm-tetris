#!/usr/bin/env bash
# Usage: ./scripts/send_input.sh restart right left space space down rotate
#
# Maps game-level names to the DOM key codes tetris.js switches on (e.code),
# then dispatches them through tools/browser in one CDP session.
set -euo pipefail

source "$(dirname "$0")/env.sh"

if [[ $# -eq 0 ]]; then
    echo "usage: $0 <input>...  (left right down rotate drop|space restart)" >&2
    exit 1
fi

CODES=()
for name in "$@"; do
    case "${name,,}" in
        left)         CODES+=("ArrowLeft") ;;
        right)        CODES+=("ArrowRight") ;;
        down)         CODES+=("ArrowDown") ;;
        rotate)       CODES+=("ArrowUp") ;;
        drop|space)   CODES+=("Space") ;;
        restart)      CODES+=("KeyR") ;;
        *)
            echo "unknown input '$name', valid: left right down rotate drop|space restart" >&2
            exit 1
            ;;
    esac
done

bash "$ROOT/scripts/browser.sh" key "${CODES[@]}"

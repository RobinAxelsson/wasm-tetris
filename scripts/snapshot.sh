#!/usr/bin/env bash
# Screenshot of the current game tab → tmp/snapshots/TIMESTAMP-<name>.png
# (the browser tool prefixes the timestamp itself)
set -euo pipefail

source "$(dirname "$0")/env.sh"
bash "$ROOT/scripts/browser.sh" screenshot "${1:-game}"

#!/usr/bin/env bash
# Starts headless Chromium via tools/browser and points it at the game.
set -euo pipefail

source "$(dirname "$0")/env.sh"
URL="${1:-$BASE_URL}"

bash "$ROOT/scripts/browser.sh" start
# The board is tall — the default headless viewport clips it out of screenshots.
bash "$ROOT/scripts/browser.sh" viewport 640 1360
bash "$ROOT/scripts/browser.sh" navigate "$URL"
echo "browser ready at $URL (CDP port $CDP_PORT, headless, 640x1360)"

#!/usr/bin/env bash
# Reloads the game tab. navigate waits for Page.loadEventFired, so when this
# returns the new WASM + JS are actually live.
set -euo pipefail

source "$(dirname "$0")/env.sh"
bash "$ROOT/scripts/browser.sh" navigate "$BASE_URL"

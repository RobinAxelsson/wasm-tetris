#!/usr/bin/env bash
# Thin wrapper around bin/browser (tools/browser) — builds it on first use and
# pins CDP_PORT + screenshot dir to this project's config.
#
# Pass through any subcommand:  scripts/browser.sh eval 'document.title'
set -euo pipefail

source "$(dirname "$0")/env.sh"

if [[ ! -x "$ROOT/bin/browser" ]]; then
    bash "$ROOT/scripts/build.sh" tools >&2
fi

export CDP_PORT
export SCREENSHOT_DIR="$ROOT/tmp/snapshots"
# Keep browser state (pid, chromium profile, logs, event buffers) in the repo's
# tmp/ alongside the backend/watch process files, instead of the OS temp dir.
export BROWSER_STATE_DIR="$ROOT/tmp/browser"

exec "$ROOT/bin/browser" "$@"

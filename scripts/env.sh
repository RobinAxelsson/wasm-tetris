#!/usr/bin/env bash
# Sourced by every script in this directory. Defines ROOT and the config vars.
#
#   env vars > env.json > env.template.json
#
# so `SERVER_PORT=9000 scripts/start_backend.sh` still works for one-offs.

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

if ! command -v jq &>/dev/null; then
    echo "error: jq not found in PATH (apt install jq)" >&2
    exit 1
fi

ENV_FILE="$ROOT/env.json"
[[ -f "$ENV_FILE" ]] || ENV_FILE="$ROOT/env.template.json"

SERVER_PORT="${SERVER_PORT:-$(jq -r '.SERVER_PORT // 8000' "$ENV_FILE")}"
CDP_PORT="${CDP_PORT:-$(jq -r '.CDP_PORT // 9222' "$ENV_FILE")}"
BASE_URL="http://localhost:$SERVER_PORT"

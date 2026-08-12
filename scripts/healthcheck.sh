#!/usr/bin/env bash
source "$(dirname "$0")/env.sh"

PASS=0; FAIL=0

ok()   { printf "  \033[32m✓\033[0m %s\n" "$*"; ((PASS++)); }
fail() { printf "  \033[31m✗\033[0m %s\n" "$*"; ((FAIL++)); }
info() { printf "    \033[2m%s\033[0m\n" "$*"; }
head() { printf "\n\033[1m%s\033[0m\n" "$*"; }

# ---- assets ----
head "Assets"

for f in dist/tetris.wasm dist/tetris.js dist/index.html bin/tetris-backend; do
    path="$ROOT/$f"
    if [[ -s "$path" ]]; then
        ok "$f  ($(wc -c < "$path") bytes)"
    else
        fail "$f  missing or empty — run scripts/build.sh"
    fi
done

# ---- backend ----
head "Backend"

PID_FILE="$ROOT/tmp/backend.pid"
LOG_FILE="$ROOT/tmp/backend.log"

if [[ -f "$PID_FILE" ]] && kill -0 "$(cat "$PID_FILE")" 2>/dev/null; then
    PID=$(cat "$PID_FILE")
    ELAPSED=$(ps -o etime= -p "$PID" 2>/dev/null | tr -d ' ' || echo "?")
    ok "process  pid=$PID  up=$ELAPSED"
else
    fail "process not running"
fi

if curl -sf --max-time 2 "$BASE_URL/" > /dev/null 2>&1; then
    ok "HTTP GET /  → 200"
else
    fail "HTTP GET /  no response"
fi

HEALTH=$(curl -sf --max-time 2 "$BASE_URL/health" 2>/dev/null || true)
if [[ -n "$HEALTH" ]]; then
    clients=$(echo "$HEALTH" | jq -r '.clients // "?"')
    ok "GET /health  clients=$clients"
else
    fail "GET /health  no response"
fi

if [[ -f "$LOG_FILE" ]]; then
    ERRORS=$(grep -iE "error|panic|fatal" "$LOG_FILE" 2>/dev/null | grep -v "game over" | tail -3 || true)
    if [[ -n "$ERRORS" ]]; then
        fail "errors in backend.log:"
        echo "$ERRORS" | while IFS= read -r line; do info "$line"; done
    else
        ok "no errors in backend.log"
    fi
    info "last: $(tail -1 "$LOG_FILE")"
fi

# ---- browser ----
head "Browser"

STATUS=$(bash "$ROOT/scripts/browser.sh" status 2>/dev/null || true)
if [[ "$STATUS" == *"running"* ]]; then
    ok "${STATUS%%$'\n'*}"   # note: `head` is a section-header function here
else
    fail "not running  (start with: scripts/start_browser.sh)"
fi

# Ask the page itself, not GET /json — chromium's target list keeps reporting
# the pre-navigation URL (chrome://newtab/) for a tab navigated over CDP.
TAB_URL=$(bash "$ROOT/scripts/browser.sh" eval 'location.href' 2>/dev/null | tr -d '"' || true)
if [[ -z "$TAB_URL" ]]; then
    fail "CDP port $CDP_PORT  no response from page"
elif [[ "$TAB_URL" == "$BASE_URL"* ]]; then
    ok "CDP port $CDP_PORT  tab=$TAB_URL"
else
    fail "CDP port $CDP_PORT  unexpected tab: $TAB_URL"
fi

CHROMIUM_LOG="$ROOT/tmp/browser/chromium.log"
if [[ -f "$CHROMIUM_LOG" ]]; then
    # Filter known harmless Chromium noise
    ERRORS=$(grep -iE "error|crash|segfault" "$CHROMIUM_LOG" 2>/dev/null \
        | grep -vE "dbus|ibus|GCM|DEPRECATED_ENDPOINT|UPower|google_apis|gcm/engine" \
        | tail -3 || true)
    if [[ -n "$ERRORS" ]]; then
        fail "errors in browser.log:"
        echo "$ERRORS" | while IFS= read -r line; do info "$line"; done
    else
        ok "no significant errors in browser.log"
    fi
fi

# ---- watch ----
head "Watch"

PID_FILE="$ROOT/tmp/watch.pid"
LOG_FILE="$ROOT/tmp/watch.log"

if [[ -f "$PID_FILE" ]] && kill -0 "$(cat "$PID_FILE")" 2>/dev/null; then
    PID=$(cat "$PID_FILE")
    ELAPSED=$(ps -o etime= -p "$PID" 2>/dev/null | tr -d ' ' || echo "?")
    ok "process  pid=$PID  up=$ELAPSED"
    [[ -f "$LOG_FILE" ]] && info "last: $(tail -1 "$LOG_FILE")"
else
    fail "not running  (start with: scripts/watch.sh)"
fi

# ---- summary ----
TOTAL=$((PASS + FAIL))
printf "\n"
if [[ $FAIL -eq 0 ]]; then
    printf "\033[32m%d/%d checks passed\033[0m\n\n" "$PASS" "$TOTAL"
else
    printf "\033[31m%d/%d checks passed, %d failed\033[0m\n\n" "$PASS" "$TOTAL" "$FAIL"
fi

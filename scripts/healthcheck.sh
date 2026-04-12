#!/usr/bin/env bash
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

PASS=0; FAIL=0

ok()   { printf "  \033[32m✓\033[0m %s\n" "$*"; ((PASS++)); }
fail() { printf "  \033[31m✗\033[0m %s\n" "$*"; ((FAIL++)); }
info() { printf "    \033[2m%s\033[0m\n" "$*"; }
head() { printf "\n\033[1m%s\033[0m\n" "$*"; }

# ---- assets ----
head "Assets"

for f in web/tetris.wasm web/tetris.js web/index.html; do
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

if curl -sf --max-time 2 http://localhost:8000/ > /dev/null 2>&1; then
    ok "HTTP GET /  → 200"
else
    fail "HTTP GET /  no response"
fi

HEALTH=$(curl -sf --max-time 2 http://localhost:8000/health 2>/dev/null || true)
if [[ -n "$HEALTH" ]]; then
    clients=$(echo "$HEALTH" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d['clients'])" 2>/dev/null || echo "?")
    score=$(echo "$HEALTH"   | python3 -c "import sys,json; d=json.load(sys.stdin); print(d['score'])"   2>/dev/null || echo "?")
    level=$(echo "$HEALTH"   | python3 -c "import sys,json; d=json.load(sys.stdin); print(d['level'])"   2>/dev/null || echo "?")
    ok "GET /health  clients=$clients  score=$score  level=$level"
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

PID_FILE="$ROOT/tmp/browser.pid"
LOG_FILE="$ROOT/tmp/browser.log"

if [[ -f "$PID_FILE" ]] && kill -0 "$(cat "$PID_FILE")" 2>/dev/null; then
    PID=$(cat "$PID_FILE")
    ELAPSED=$(ps -o etime= -p "$PID" 2>/dev/null | tr -d ' ' || echo "?")
    ok "process  pid=$PID  up=$ELAPSED"
else
    fail "process not running"
fi

CDP=$(curl -sf --max-time 2 http://localhost:9222/json 2>/dev/null || true)
if [[ -n "$CDP" ]]; then
    TAB_URL=$(echo "$CDP" | python3 -c "import sys,json; p=json.load(sys.stdin); print(p[0]['url'] if p else 'no tabs')" 2>/dev/null || echo "?")
    if [[ "$TAB_URL" == "http://localhost:8000/"* ]]; then
        ok "CDP port 9222  tab=$TAB_URL"
    else
        fail "CDP port 9222  unexpected tab: $TAB_URL"
    fi
else
    fail "CDP port 9222  not responding"
fi

if [[ -f "$LOG_FILE" ]]; then
    # Filter known harmless Chromium noise
    ERRORS=$(grep -iE "error|crash|segfault" "$LOG_FILE" 2>/dev/null \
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

#!/usr/bin/env bash
# Usage: build.sh [fe|be|tools]   (no arg = fe + be; tools is built on demand)
set -e

source "$(dirname "$0")/env.sh"
TARGET="${1:-all}"

mkdir -p "$ROOT/dist" "$ROOT/bin"

if [[ "$TARGET" == "fe" || "$TARGET" == "all" ]]; then
    clang \
        --target=wasm32-unknown-unknown \
        -nostdlib \
        -Wl,--no-entry \
        -Wl,--export=init \
        -Wl,--export=update \
        -Wl,--export=get_framebuffer \
        -Wl,--export=set_input \
        -Wl,--export=get_board_ptr \
        -Wl,--export=set_piece_state \
        -Wl,--export=render_frame \
        -O2 \
        -fno-builtin \
        -o "$ROOT/dist/tetris.wasm" \
        "$ROOT/src/fe/tetris.c"

    cp "$ROOT/src/fe/index.html" "$ROOT/dist/index.html"
    cp "$ROOT/src/fe/tetris.js"  "$ROOT/dist/tetris.js"

    echo "Built dist/tetris.wasm ($(wc -c < "$ROOT/dist/tetris.wasm") bytes) + copied index.html, tetris.js"
fi

if [[ "$TARGET" == "be" || "$TARGET" == "all" ]]; then
    cd "$ROOT/src/be"
    go build -o "$ROOT/bin/tetris-backend" .
    echo "Built bin/tetris-backend ($(wc -c < "$ROOT/bin/tetris-backend") bytes)"
fi

# Not part of "all" — the browser tool changes rarely, and building it on every
# watch rebuild would be wasted work. scripts/browser.sh builds it on demand.
if [[ "$TARGET" == "tools" ]]; then
    cd "$ROOT/tools/browser"
    GOTOOLCHAIN=local go build -o "$ROOT/bin/browser" .
    echo "Built bin/browser ($(wc -c < "$ROOT/bin/browser") bytes)"
fi

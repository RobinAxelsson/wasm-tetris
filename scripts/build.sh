#!/usr/bin/env bash
set -e

ROOT="$(cd "$(dirname "$0")/.." && pwd)"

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
    -o "$ROOT/web/tetris.wasm" \
    "$ROOT/src/tetris.c"

echo "Built web/tetris.wasm ($(wc -c < "$ROOT/web/tetris.wasm") bytes)"

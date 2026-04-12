#!/usr/bin/env bash
set -e

clang \
    --target=wasm32-unknown-unknown \
    -nostdlib \
    -Wl,--no-entry \
    -Wl,--export=init \
    -Wl,--export=update \
    -Wl,--export=get_framebuffer \
    -Wl,--export=set_input \
    -O2 \
    -fno-builtin \
    -o web/tetris.wasm \
    src/tetris.c

echo "Built web/tetris.wasm ($(wc -c < web/tetris.wasm) bytes)"

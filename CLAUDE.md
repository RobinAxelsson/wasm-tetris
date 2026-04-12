# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build

```sh
bash build.sh          # produces web/tetris.wasm
```

Requires `clang` with wasm32 support (`clang --target=wasm32-unknown-unknown`). No Emscripten, no libc. `-fno-builtin` is required to avoid implicit `memset`/`memcpy` calls.

## Run

```sh
cd web && python3 -m http.server 8000
# open http://localhost:8000
```

Must be served over HTTP — `file://` won't work for WASM + `fetch`.

## Snapshot / visual validation

After any UI change (HTML, JS, CSS, C rendering code), take a snapshot to verify visually:

```sh
./scripts/snapshot.sh
# saves to tmp/snapshots/TIMESTAMP.png
```

**Requires** a browser already running with CDP enabled:
```sh
./scripts/start_browser.sh   # once per session
```

Always run `./scripts/snapshot.sh` after UI edits and read the resulting image to confirm the change looks correct before reporting done.

## Architecture

All game code lives in `src/tetris.c`. The JS (`web/tetris.js`) is minimal glue only.

**Data flow each frame:**
1. JS calls `set_input(bitmask)` with current keyboard state
2. JS calls `update(dt)` — C advances sim and writes pixels into `g.framebuffer`
3. JS reads framebuffer via `get_framebuffer()` pointer into WASM linear memory, blits to canvas with `putImageData`

**C-side exports:** `init`, `update`, `set_input`, `get_framebuffer`

**`GameState g`** — single static struct, no malloc. Fields: board (u8[20][10]), active piece (type/x/y/rot), input bitmasks (current + prev for edge detection), drop timer, score/lines/level, game_over flag, rng_state.

**Piece table:** `PIECES[7][4]` — 7 tetrominoes × 4 rotations as 16-bit bitmasks (4×4 grid, bit 15 = row0/col0).

**Color encoding:** `PIECE_COLORS[8]` stored as `0xAABBGGRR` (little-endian RGBA matching Canvas ImageData byte order).

**Input bitmask (shared C ↔ JS):**
```
BTN_LEFT=1, BTN_RIGHT=2, BTN_DOWN=4, BTN_ROTATE=8, BTN_DROP=16, BTN_RESTART=32
```

**Rendering** is pure software: `fill_rect` writes directly into `g.framebuffer`. No alpha, no blending.

**No wall kicks** — basic rotation only (SRS not implemented).

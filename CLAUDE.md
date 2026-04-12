# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build

```sh
bash scripts/build.sh    # produces web/tetris.wasm
```

Requires `clang` with wasm32 support (`clang --target=wasm32-unknown-unknown`). No Emscripten, no libc. `-fno-builtin` is required to avoid implicit `memset`/`memcpy` calls.

## Run

The game requires the Go backend — not a static file server. The backend serves static files from `web/` and holds all game state.

```sh
bash scripts/start_backend.sh    # starts Go backend on :8000, logs to tmp/backend.log
bash scripts/start_browser.sh    # opens Chromium with CDP on port 9222
```

Open `http://localhost:8000` in the browser. Must be HTTP — `file://` won't work for WASM + SSE.

To stop:
```sh
bash scripts/stop_backend.sh
```

## Healthcheck

```sh
bash scripts/healthcheck.sh
```

Checks assets, backend process + HTTP endpoints, browser CDP, watch process. Run this to confirm the dev environment is healthy.

## Hot reload (run this at the start of every session)

```sh
bash scripts/watch.sh bg     # rebuilds WASM + reloads browser on src/ changes, logs to tmp/watch.log
```

For changes to `web/` files (JS, HTML, CSS) the watch script does not rebuild — trigger a manual reload:

```sh
bash scripts/reload.sh
```

## Snapshot / visual validation

Take a snapshot to verify UI changes visually. Only needed for changes that affect rendering (HTML, JS, CSS, C rendering code) — not for logic-only changes.

```sh
bash scripts/snapshot.sh
# saves to tmp/snapshots/TIMESTAMP.png
```

Read the resulting image to confirm the change looks correct before reporting done.

## Scripted input

```sh
bash scripts/send_input.sh restart right left space space ...
```

Sends keypresses via CDP with human-like delays. Valid args: `left`, `right`, `down`, `rotate`, `drop`/`space`, `restart`.

## Architecture

**Game logic runs in Go** (`backend/main.go`) at 60 Hz. The browser is a pure renderer — it receives state via SSE and renders via WASM.

**Data flow:**
1. Browser sends key events to `POST /input` as `{event: "down"/"up", bit: N}`
2. Go tick loop (60 Hz) advances game state, broadcasts `renderState` JSON to all SSE clients on change
3. Browser receives SSE event, writes board into WASM memory via `get_board_ptr()`, calls `set_piece_state()` + `render_frame()`
4. WASM writes pixels into framebuffer; JS blits to canvas with `putImageData`

**Backend routes:**
- `GET /events` — SSE stream of `renderState` JSON
- `POST /input` — `{event: "down"/"up", bit: N}` key events
- `GET /health` — JSON: `{ok, clients, game_over, score, lines, level}`
- `GET /` — static files from `../web/`

**WASM exports (renderer only):** `init`, `update`, `set_input`, `get_framebuffer`, `get_board_ptr`, `set_piece_state`, `render_frame`

**Input bitmask (shared C ↔ JS ↔ Go):**
```
BTN_LEFT=1, BTN_RIGHT=2, BTN_DOWN=4, BTN_ROTATE=8, BTN_DROP=16, BTN_RESTART=32
```

**`GameState g`** in C — single static struct, no malloc. Used only for rendering: board, active piece, score/lines/level, game_over. Canonical state lives in Go.

**Piece table:** `PIECES[7][4]` — 7 tetrominoes × 4 rotations as 16-bit bitmasks (4×4 grid, bit 15 = row0/col0).

**Color encoding:** `PIECE_COLORS[8]` stored as `0xAABBGGRR` (little-endian RGBA matching Canvas ImageData byte order).

**Rendering** is pure software: `fill_rect` writes directly into `g.framebuffer`. No alpha, no blending.

**No wall kicks** — basic rotation only (SRS not implemented).

## Process files

All PIDs and logs go in `tmp/` (gitignored):
- `tmp/backend.pid` / `tmp/backend.log`
- `tmp/browser.pid` / `tmp/browser.log`
- `tmp/watch.pid` / `tmp/watch.log`

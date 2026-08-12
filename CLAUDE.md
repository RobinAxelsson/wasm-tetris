# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Layout

```
src/fe/     frontend source — tetris.c, index.html, tetris.js
src/be/     backend source — main.go, go.mod
tools/      vendored agent tooling (browser: headless Chromium driver)
dist/       built frontend, served over HTTP (gitignored)
bin/        built backend binary (gitignored)
tmp/        pids, logs, snapshots (gitignored)
```

## Config

`env.json` (gitignored, copy from `env.template.json`) holds `SERVER_PORT` and
`CDP_PORT`. Every script sources `scripts/env.sh`, which resolves them as
**env var > env.json > env.template.json** and exports `ROOT`, `SERVER_PORT`,
`CDP_PORT`, `BASE_URL`. One-off override:

```sh
SERVER_PORT=9000 bash scripts/start_backend.sh
```

Requires `jq`.

**Ports are asserted, not assumed.** `start_backend.sh` and `browser start`
refuse to start if their port is already held by a process they do not own —
they never kill a stranger's process and never fall back to a different port.
`start_backend.sh` also waits for `/health` to answer before reporting success.
So if a start command succeeded, `env.json` describes what is actually running;
if the port was taken, you get a non-zero exit and the offending pid.

## Build

```sh
bash scripts/build.sh       # both
bash scripts/build.sh fe    # src/fe → dist/ (wasm compile + copy html/js)
bash scripts/build.sh be    # src/be → bin/tetris-backend
```

Requires `clang` with wasm32 support (`clang --target=wasm32-unknown-unknown`). No Emscripten, no libc. `-fno-builtin` is required to avoid implicit `memset`/`memcpy` calls.

## Run

The game requires the Go backend — not a static file server. The backend serves static files from `dist/` and holds all game state.

```sh
bash scripts/start_backend.sh    # builds bin/tetris-backend, starts it on $SERVER_PORT, logs to tmp/backend.log
bash scripts/start_browser.sh    # headless Chromium on $CDP_PORT, 640x1360, navigated to the game
bash scripts/stop_browser.sh
```

Open `http://localhost:$SERVER_PORT` in the browser. Must be HTTP — `file://` won't work for WASM + SSE.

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
bash scripts/watch.sh bg     # rebuilds on any src/ change, logs to tmp/watch.log
```

It watches `src/` recursively and picks the action from the changed path: a `src/fe/`
change rebuilds `dist/` and reloads the browser tab; a `src/be/` change rebuilds the
binary, restarts the backend, and reloads. A backend restart drops all game state.

To force a browser reload without touching source:

```sh
bash scripts/reload.sh
```

## Browser automation (`tools/browser`)

Headless Chromium driven over raw CDP by a vendored Go binary
(`tools/browser`, copied from `~/rax/ctx/main/agent-toolkit/browser`). This
backs every browser script, so snapshots and debugging need no display.

```sh
bash scripts/browser.sh help          # full command list
bash scripts/browser.sh eval 'document.title'
bash scripts/browser.sh subscribe     # start capturing console + network
bash scripts/browser.sh console 5000  # console output from the last 5s
bash scripts/browser.sh requests 5000 # network activity from the last 5s
bash scripts/browser.sh unsubscribe
```

`scripts/browser.sh` builds `bin/browser` on first use and pins `CDP_PORT` and
`SCREENSHOT_DIR`. See `tools/browser/CLAUDE.md` — including the locally added
`key` command, which is what `send_input.sh` uses.

## Snapshot / visual validation

Take a snapshot to verify UI changes visually. Only needed for changes that affect rendering (HTML, JS, CSS, C rendering code) — not for logic-only changes.

```sh
bash scripts/snapshot.sh [name]
# saves to tmp/snapshots/TIMESTAMP-name.png (default name: game)
```

Read the resulting image to confirm the change looks correct before reporting done.

## Scripted input

```sh
bash scripts/send_input.sh restart right left space space ...
```

Sends keypresses via CDP (`browser key`, 60ms hold / 120ms gap). Valid args: `left`, `right`, `down`, `rotate`, `drop`/`space`, `restart`.

## Architecture

**Game logic runs in Go** (`src/be/main.go`) at 60 Hz. The browser is a pure renderer — it receives state via SSE and renders via WASM.

**Data flow:**
1. Browser sends key events to `POST /input` as `{event: "down"/"up", bit: N}`
2. Go tick loop (60 Hz) advances game state, broadcasts `renderState` JSON to all SSE clients on change
3. Browser receives SSE event, writes board into WASM memory via `get_board_ptr()`, calls `set_piece_state()` + `render_frame()`
4. WASM writes pixels into framebuffer; JS blits to canvas with `putImageData`

**Backend routes:**
- `GET /events` — SSE stream of `renderState` JSON
- `POST /input` — `{event: "down"/"up", bit: N}` key events
- `GET /health` — JSON: `{ok, clients}`
- `GET /` — static files from `dist/` (override with `-dir`; listen address with `-addr`, set from `SERVER_PORT`)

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
- `tmp/browser/` — browser pid, chromium log, profile, console/network buffers
  (set via `BROWSER_STATE_DIR` in `scripts/browser.sh`)
- `tmp/snapshots/` — screenshots
- `tmp/watch.pid` / `tmp/watch.log`

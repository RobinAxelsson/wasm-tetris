# browser — agent-toolkit: headless Chromium control

A single Go binary that drives headless Chromium via raw Chrome DevTools
Protocol (CDP). Built for agents that need to check whether a web feature
actually works, capture screenshots, tail console/network activity, and script
pages.

Vendored from `~/rax/ctx/main/agent-toolkit/browser`. Local additions are
marked below; keep them in mind before re-syncing from upstream.

In this repo it backs `scripts/start_browser.sh`, `reload.sh`, `snapshot.sh`
and `send_input.sh` — see the root `CLAUDE.md`. Call it through
`scripts/browser.sh`, which builds it on demand and pins `CDP_PORT` +
`SCREENSHOT_DIR` to `env.json`.

## Local changes vs. upstream
- Added `$BROWSER_STATE_DIR` — overrides the state directory so a project can
  keep browser state next to its own process files. `scripts/browser.sh` sets it
  to `tmp/browser/`. Unset, behaviour is unchanged (`$TMPDIR/agent-browser-<port>`).
- `start` now refuses to launch when the CDP port already answers but is not
  the browser this state dir owns. Upstream printed "browser started" and then
  silently drove the foreign browser, because the new chromium fails to bind
  the port while the old one keeps answering the probe. The startup wait also
  checks our pid is still alive before trusting a 200 from the port.
- Added `browser key [-hold ms] [-gap ms] <code>...` — dispatches real
  keydown/keyup pairs via `Input.dispatchKeyEvent`, taking DOM `code` values
  (`ArrowLeft`, `Space`, `KeyR`, `Digit1`). Needed because the game reads
  `e.code`, and upstream had no key input at all.

## Why a rewrite (vs. the Node version in `sk/main/scripts/browser-automation/`)
- **Cross-platform.** No bash wrapper, no Node install. Single binary runs on
  Linux, macOS, and Windows. Chromium path auto-detected; override with
  `$BROWSER_BIN`.
- **Fast startup.** A Go binary cold-starts in ~10ms vs. Node's ~200ms. Every
  subcommand opens a short-lived WebSocket to the running browser — the browser
  process is persistent, the client is cheap.
- **No chromedp dep.** We tried chromedp; it aggressively closed our page target
  on context cancel even with `WithTargetID`. Dropping to raw CDP over
  `gorilla/websocket` is ~200 LOC and fully predictable.

## Build and run
```
bash scripts/build.sh tools     # from the repo root → bin/browser
bash scripts/browser.sh help
```

`tools` is deliberately not part of `build.sh` with no args — the tool changes
rarely and rebuilding it on every watch cycle would be wasted work.
`scripts/browser.sh` builds it automatically if `bin/browser` is missing.

## State directory
Everything (pid file, event buffers, chromium user-data-dir, logs) goes under
`$BROWSER_STATE_DIR`, defaulting to `$TMPDIR/agent-browser-<CDP_PORT>/` — the
CDP port is in the default path so browsers on different ports don't collide.

**In this repo `scripts/browser.sh` sets it to `tmp/browser/`**, so browser
state sits with the backend and watch process files and is cleaned by wiping
`tmp/`.

```
tmp/browser/            (default: /tmp/agent-browser-9222/)
  browser.pid            main chromium pid
  chromium.log           browser stdout/stderr
  subscribe.pid          background subscriber pid (if running)
  subscribe.log          subscriber stdout/stderr
  user-data-dir/         chromium profile
  buffers/
    console.jsonl
    requests.jsonl
    state.json           last-read offsets per buffer
```

## Commands (quick reference)

| Command | Notes |
|---|---|
| `browser start` | launches `--headless=new` chromium on `$CDP_PORT` (default 9222) |
| `browser stop` | kills browser + subscriber |
| `browser status` | pid + port; also prints subscriber pid if running |
| `browser navigate <url>` | navigates active tab |
| `browser screenshot [name] [url] [-full] [-out path]` | writes PNG; default dir `./tmp/screenshots/` |
| `browser eval <js>` | evaluates JS in the page, prints stringified result |
| `browser html [sel]` / `text [sel]` / `dom [sel]` | inner/outer/text of a selector (default body) |
| `browser fill <sel> <val>` | sets input value using native setter — works with Vue/React |
| `browser click <sel>` | clicks element |
| `browser key [-hold ms] [-gap ms] <code>...` | **local addition** — real keydown/keyup by DOM code |
| `browser wait <sel> [ms]` | polls querySelector until found or timeout (default 5000ms) |
| `browser subscribe` / `unsubscribe` | background console + network capture |
| `browser console [ms]` / `requests [ms]` | dump since last read (or since N ms ago) |
| `browser clear-buffers` | reset subscribe buffers |
| `browser viewport <preset\|w h> [orient]` | device metrics; `orient` is `landscape`/`portrait` (swaps a preset's w/h) |
| `browser mobile [preset] [orient]` | shortcut; `mobile landscape`, `mobile iphone-se landscape`, etc. |
| `browser desktop` | clears device override |
| `browser safe-area <preset> [orient]` | translucent overlay where the iOS notch + home indicator would sit |
| `browser safe-area <t r b l>` / `off` | explicit insets / remove overlay |

### Reviewing UI on mobile

Headless 844x390 screenshots **don't simulate the notch**, so a right-rail
that ducks under `safe-area-inset-right` looks fine in CI but clips on a
real iPhone. When reviewing a mobile UI change, pair viewport emulation
with `safe-area`:

```
./browser mobile landscape
./browser navigate http://127.0.0.1:7777/...
./browser safe-area iphone13 landscape           # notch on left  (rotated CCW)
./browser screenshot foo-landscape-l
./browser safe-area iphone13 landscape-right     # notch on right (rotated CW)
./browser screenshot foo-landscape-r
./browser safe-area off
```

If a translucent red rectangle covers a control or text, that control sits
under the notch / home indicator on the real device. Fix the CSS, not the
screenshot.

## Env

| Var | Default |
|---|---|
| `CDP_PORT` | `9222` |
| `BROWSER_BIN` | auto-detect |
| `SCREENSHOT_DIR` | `./tmp/screenshots` |
| `BROWSER_STATE_DIR` | `$TMPDIR/agent-browser-<CDP_PORT>` |

## Design rules (keep it grug)

- **One binary.** No subpackages, no framework. `main.go` + `cdp.go` +
  `platform_{unix,windows}.go` is it.
- **Reuse the tab.** `browser start` leaves a persistent tab. Every other
  subcommand talks to that tab. `Target.createTarget` is invoked on first use
  if no page tab exists (fresh `--headless=new` starts with none).
- **Raw CDP, no wrapper.** Talking JSON-RPC over a WebSocket is simpler than
  reading chromedp source to find out why it just closed your tab.
- **Flat buffer files, no DB.** `.jsonl` + an offset file in `state.json`.
- **Short-lived connections.** Each subcommand opens, runs, closes. The
  exception is `subscribe`, which stays connected to stream events.

## Latency (localhost, Linux)

| Command | Time |
|---|---:|
| `start` cold (chromium boot) | ~300ms |
| `start` warm (already running) | ~5ms |
| `navigate` | ~40–60ms |
| `screenshot` (no URL) | ~60ms |
| `screenshot <name> <url>` | ~100–120ms |
| `eval`, `text`, `html`, `wait` | ~10ms |

navigate and screenshot+url don't sleep — they register a one-shot listener
for `Page.loadEventFired` BEFORE sending `Page.navigate`, and return as soon
as the event arrives (falls through after 5s for SPAs that never fire load).

## Known trade-offs

- **SPA hash routes** never fire `Page.loadEventFired`; navigate hits the 5s
  fallback. Chain `browser wait <sel>` for those cases.
- **`eval` uses `returnByValue: true`.** DOM nodes serialize as `{}`. Return
  primitives or stringify explicitly.
- **Cross-origin iframes** aren't tracked — we attach to the first page
  target only. If you need iframe access, extend with `Target.getTargets` +
  `Target.attachToTarget`.
- **Screenshot `-full` uses `captureBeyondViewport`.** Works on modern
  chromium; older versions clip.

## Typical agent flow

```bash
browser start
browser navigate http://localhost:7777
browser wait '#tree'
browser screenshot home
browser click 'a.f'
browser wait '.md'
browser screenshot md-view
browser text 'article.md h1'
browser subscribe
# do something
browser requests 5000    # requests in last 5s
browser console 5000
browser stop
```

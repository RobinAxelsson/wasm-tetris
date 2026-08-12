// browser — cross-platform headless Chromium control for agents.
//
// Design: a single binary. `browser start` launches chromium with a CDP port
// and writes a pid file. Every other subcommand opens a short-lived WebSocket
// to the first page target and sends raw CDP JSON-RPC. No chromedp wrapper,
// no hidden lifecycle — the tab stays alive as long as the browser does.
//
// Runs on Linux, macOS, and Windows. Chromium is auto-detected; override with
// $BROWSER_BIN. State (pid, event buffers) lives in $BROWSER_STATE_DIR,
// defaulting to the OS temp dir.
package main

import (
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ----- config -----

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func cdpPort() string    { return envOr("CDP_PORT", "9222") }
func browserBin() string { return envOr("BROWSER_BIN", detectChromium()) }

// stateDir holds the pid file, chromium profile, logs and event buffers.
// $BROWSER_STATE_DIR keeps it inside a project (this repo points it at tmp/browser);
// otherwise it lands in the OS temp dir, keyed by port so two ports don't collide.
func stateDir() string {
	return envOr("BROWSER_STATE_DIR", filepath.Join(os.TempDir(), "agent-browser-"+cdpPort()))
}
func pidFile() string      { return filepath.Join(stateDir(), "browser.pid") }
func chromiumLog() string  { return filepath.Join(stateDir(), "chromium.log") }
func userDataDir() string  { return filepath.Join(stateDir(), "user-data") }
func bufferDir() string    { return filepath.Join(stateDir(), "buffers") }
func consoleBuf() string   { return filepath.Join(bufferDir(), "console.jsonl") }
func requestsBuf() string  { return filepath.Join(bufferDir(), "requests.jsonl") }
func stateFile() string    { return filepath.Join(bufferDir(), "state.json") }
func subscribePid() string { return filepath.Join(stateDir(), "subscribe.pid") }

func detectChromium() string {
	var candidates []string
	switch runtime.GOOS {
	case "linux":
		candidates = []string{
			"/usr/bin/chromium", "/usr/bin/chromium-browser",
			"/usr/bin/google-chrome", "/usr/bin/google-chrome-stable",
			"/snap/bin/chromium",
		}
	case "darwin":
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	case "windows":
		candidates = []string{
			`C:\Program Files\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files\Chromium\Application\chrome.exe`,
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "chrome"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

// ----- entry -----

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "start":
		err = cmdStart()
	case "stop":
		err = cmdStop()
	case "status":
		err = cmdStatus()
	case "navigate":
		err = cmdNavigate(args)
	case "screenshot":
		err = cmdScreenshot(args)
	case "eval":
		err = cmdEval(args)
	case "html":
		err = cmdSelect(args, "innerHTML")
	case "text":
		err = cmdSelect(args, "text")
	case "dom":
		err = cmdSelect(args, "outerHTML")
	case "fill":
		err = cmdFill(args)
	case "click":
		err = cmdClick(args)
	case "tap":
		err = cmdTap(args)
	case "key":
		err = cmdKey(args)
	case "wait":
		err = cmdWait(args)
	case "subscribe":
		err = cmdSubscribe()
	case "unsubscribe":
		err = cmdUnsubscribe()
	case "console":
		err = cmdConsole(args)
	case "requests":
		err = cmdRequests(args)
	case "clear-buffers":
		err = cmdClearBuffers()
	case "viewport":
		err = cmdViewport(args)
	case "mobile":
		// mobile [preset] [orientation] — defaults preset to iphone13 when
		// the first arg is missing or is itself an orientation keyword.
		a := args
		if len(a) == 0 || a[0] == "landscape" || a[0] == "portrait" {
			a = append([]string{"iphone13"}, a...)
		}
		err = cmdViewport(a)
	case "safe-area":
		err = cmdSafeArea(args)
	case "desktop":
		err = cmdViewport([]string{"1280", "800"})
	case "-h", "--help", "help", "":
		printUsage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s (try: browser help)\n", cmd)
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`browser — headless Chromium control via CDP (cross-platform).

  browser start                          launch chromium on $CDP_PORT (default 9222)
  browser stop                           kill chromium + remove pid file
  browser status                         pid + CDP port
  browser navigate <url>                 navigate active tab
  browser screenshot [name] [url] [-full]
                                         capture PNG; defaults to ./tmp/screenshots/
  browser eval <js>                      evaluate JS, print result
  browser html [selector]                innerHTML of element (default body)
  browser text [selector]                innerText of element
  browser dom  [selector]                outerHTML of element
  browser fill <selector> <value>        set input value + fire input/change
  browser click <selector>               click element (synthetic HTMLElement.click)
  browser tap <selector>                 tap element via real touchStart/End
                                         (use for mobile-only bugs that
                                         "click" doesn't reproduce)
  browser key [-hold ms] [-gap ms] <code>...
                                         dispatch real keydown/keyup by DOM
                                         code (ArrowLeft, Space, KeyR, Digit1)
  browser wait <selector> [timeout_ms]   wait for selector (default 5000)
  browser subscribe                      background capture of console + network
  browser unsubscribe                    stop background capture
  browser console [since_ms]             dump console entries since last call
  browser requests [since_ms]            dump network entries since last call
  browser clear-buffers                  reset subscribe buffers
  browser viewport <preset|w h> [orient] override device metrics; orient is
                                         landscape|portrait (swaps w/h on
                                         a preset). presets: iphone13,
                                         iphone-se, pixel7, ipad
                                         "clear" or "desktop" to reset
  browser mobile [preset] [orient]       shortcut for "viewport iphone13";
                                         e.g. "browser mobile landscape"
                                         or "browser mobile iphone-se"
  browser desktop                        shortcut for "viewport clear"
  browser safe-area <preset> [orient]    overlay translucent rects where
                                         the iOS notch / home indicator
                                         would sit. presets accept
                                         landscape, landscape-right (notch
                                         on right) or portrait.
  browser safe-area <t r b l>            overlay with explicit insets
  browser safe-area off                  remove overlay

Env:
  CDP_PORT         CDP port (default 9222)
  BROWSER_BIN      path to chromium/chrome binary (default: auto-detect)
  SCREENSHOT_DIR   screenshot output dir (default ./tmp/screenshots)
  BROWSER_STATE_DIR  pid/profile/logs/buffers dir
                     (default $TMPDIR/agent-browser-$CDP_PORT)
`)
}

// cmdViewport overrides chromium's device metrics so screenshots/render
// match a target screen. Presets cover the common phones/tablets; "clear"
// (or "desktop") resets the override. Custom width/height also accepted:
//   browser viewport 1280 800
//   browser viewport iphone13
//   browser viewport clear
//
// Resets `Emulation.setDeviceMetricsOverride` and `setTouchEmulationEnabled`
// so toggling between mobile and desktop is clean.
func cmdViewport(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: browser viewport <preset|w h|clear>")
	}
	type preset struct {
		w, h     int
		dpr      float64
		mobile   bool
		touch    bool
		ua       string
	}
	presets := map[string]preset{
		"iphone13":  {390, 844, 3.0, true, true, "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1"},
		"iphone-se": {375, 667, 2.0, true, true, "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1"},
		"pixel7":    {412, 915, 2.625, true, true, "Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Mobile Safari/537.36"},
		"ipad":      {820, 1180, 2.0, true, true, "Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1"},
	}

	if args[0] == "clear" || args[0] == "desktop" || args[0] == "off" {
		return withPage(func(c *cdpClient) error {
			if _, err := c.Call("Emulation.clearDeviceMetricsOverride", map[string]any{}, 5*time.Second); err != nil {
				return err
			}
			_, _ = c.Call("Emulation.setTouchEmulationEnabled", map[string]any{"enabled": false}, 5*time.Second)
			_, _ = c.Call("Emulation.setUserAgentOverride", map[string]any{"userAgent": ""}, 5*time.Second)
			fmt.Println("OK desktop (override cleared)")
			return nil
		})
	}

	var p preset
	if hit, ok := presets[args[0]]; ok {
		p = hit
		// Optional orientation: "landscape" swaps w/h, "portrait" is the
		// default. Trailing position so callers can write
		// `viewport iphone13 landscape` or `mobile iphone13 landscape`.
		if len(args) >= 2 {
			switch args[1] {
			case "landscape":
				p.w, p.h = p.h, p.w
			case "portrait":
				// default — explicit no-op
			default:
				return fmt.Errorf("unknown orientation %q (use landscape|portrait)", args[1])
			}
		}
	} else if len(args) >= 2 {
		w, err1 := strconv.Atoi(args[0])
		h, err2 := strconv.Atoi(args[1])
		if err1 != nil || err2 != nil || w <= 0 || h <= 0 {
			return fmt.Errorf("usage: browser viewport <preset|w h|clear> (got %v)", args)
		}
		p = preset{w: w, h: h, dpr: 1.0, mobile: false, touch: false}
	} else {
		known := []string{}
		for k := range presets {
			known = append(known, k)
		}
		return fmt.Errorf("unknown preset %q (try: %v) or pass <w> <h>", args[0], known)
	}

	return withPage(func(c *cdpClient) error {
		if _, err := c.Call("Emulation.setDeviceMetricsOverride", map[string]any{
			"width":             p.w,
			"height":            p.h,
			"deviceScaleFactor": p.dpr,
			"mobile":            p.mobile,
		}, 5*time.Second); err != nil {
			return err
		}
		_, _ = c.Call("Emulation.setTouchEmulationEnabled", map[string]any{"enabled": p.touch}, 5*time.Second)
		if p.ua != "" {
			_, _ = c.Call("Emulation.setUserAgentOverride", map[string]any{"userAgent": p.ua}, 5*time.Second)
		}
		fmt.Printf("OK viewport: %dx%d @%.1fx mobile=%v touch=%v\n", p.w, p.h, p.dpr, p.mobile, p.touch)
		return nil
	})
}

// cmdSafeArea injects a translucent overlay marking the regions that the
// iOS notch / home indicator would occupy on a real device. CDP can't
// override `env(safe-area-inset-*)` directly, so this is a *visualization*:
// when overlay rectangles cover real UI, that UI will sit under the notch
// or home indicator on the actual phone — exactly the bug a 844x390
// headless screenshot misses.
//
// Usage:
//
//	browser safe-area <preset> [orientation]
//	browser safe-area <top> <right> <bottom> <left>
//	browser safe-area off
//
// Presets bundle device + orientation as one key. iPhone landscape comes
// in two flavors because iOS lets the user rotate either CW or CCW: the
// notch ends up on the left or the right. IMG_3509 was the
// "landscape-right" case — most likely missed in headless review.
func cmdSafeArea(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: browser safe-area <preset> [orientation] | <t r b l> | off")
	}
	if args[0] == "off" || args[0] == "clear" {
		return withPage(func(c *cdpClient) error {
			_, err := c.Call("Runtime.evaluate", map[string]any{
				"expression": `(function(){
					var e=document.getElementById('__safe_area_overlay'); if(e) e.remove();
					var s=document.getElementById('__safe_area_style'); if(s) s.remove();
					return 'cleared';
				})()`,
				"returnByValue": true,
			}, 5*time.Second)
			if err != nil {
				return err
			}
			fmt.Println("OK safe-area cleared")
			return nil
		})
	}

	// Explicit numbers: safe-area 47 0 21 0
	if len(args) == 4 {
		if t, r, b, l, ok := parseInts4(args); ok {
			return injectSafeArea(t, r, b, l, "manual")
		}
	}

	// Preset path: safe-area iphone13 [landscape|landscape-right|portrait]
	type sa struct{ t, r, b, l int }
	presets := map[string]sa{
		// iPhone 13/14/15 family (Face-ID notch). Portrait: notch top, home
		// indicator bottom. Landscape: notch on the leading edge of the
		// rotation. "landscape-right" = phone rotated CW (notch on right).
		"iphone13":                 {47, 0, 34, 0},
		"iphone13-landscape":       {0, 0, 21, 47},
		"iphone13-landscape-right": {0, 47, 21, 0},
		// iPhone SE — no notch, slim home indicator only on newer SE2/SE3.
		"iphone-se":           {0, 0, 0, 0},
		"iphone-se-landscape": {0, 0, 0, 0},
		// Pixel 7 — small punch-hole top, no bottom safe area in Android.
		"pixel7":           {32, 0, 0, 0},
		"pixel7-landscape": {0, 0, 0, 32},
		// iPad — symmetric small inset, home indicator on bottom.
		"ipad":           {24, 0, 20, 0},
		"ipad-landscape": {0, 0, 20, 24},
	}
	key := args[0]
	if len(args) >= 2 && args[1] != "portrait" {
		key = key + "-" + args[1]
	}
	p, ok := presets[key]
	if !ok {
		known := []string{}
		for k := range presets {
			known = append(known, k)
		}
		return fmt.Errorf("unknown safe-area preset %q (try one of: %v) or pass <t r b l>", key, known)
	}
	return injectSafeArea(p.t, p.r, p.b, p.l, key)
}

func parseInts4(args []string) (int, int, int, int, bool) {
	if len(args) != 4 {
		return 0, 0, 0, 0, false
	}
	out := [4]int{}
	for i, a := range args {
		n, err := strconv.Atoi(a)
		if err != nil || n < 0 {
			return 0, 0, 0, 0, false
		}
		out[i] = n
	}
	return out[0], out[1], out[2], out[3], true
}

// injectSafeArea writes a fixed-position overlay with one translucent
// rectangle per non-zero edge plus a small label chip. Pointer-events
// are disabled so the page underneath stays interactive.
func injectSafeArea(t, r, b, l int, label string) error {
	js := fmt.Sprintf(`(function(){
		var prev=document.getElementById('__safe_area_overlay'); if(prev) prev.remove();
		var ps=document.getElementById('__safe_area_style');   if(ps) ps.remove();
		var s=document.createElement('style');
		s.id='__safe_area_style';
		s.textContent = ` + "`" + `
			#__safe_area_overlay { position: fixed; inset: 0; pointer-events: none; z-index: 2147483647; }
			#__safe_area_overlay > div { position: absolute; background: rgba(255,40,40,0.32); box-shadow: inset 0 0 0 1px rgba(255,255,255,0.45); }
			#__safe_area_overlay .t { top:0;    left:0;  right:0;  height:%dpx; }
			#__safe_area_overlay .r { top:0;    right:0; bottom:0; width:%dpx; }
			#__safe_area_overlay .b { bottom:0; left:0;  right:0;  height:%dpx; }
			#__safe_area_overlay .l { top:0;    left:0;  bottom:0; width:%dpx; }
			#__safe_area_overlay .lbl { position:absolute; bottom:6px; left:50%%; transform:translateX(-50%%); font: 10px/1.2 system-ui,sans-serif; color:#fff; background:rgba(0,0,0,0.7); padding:2px 6px; border-radius:4px; white-space: nowrap; }
		` + "`" + `;
		document.head.appendChild(s);
		var o=document.createElement('div');
		o.id='__safe_area_overlay';
		var html='';
		if (%d>0) html += '<div class="t"></div>';
		if (%d>0) html += '<div class="r"></div>';
		if (%d>0) html += '<div class="b"></div>';
		if (%d>0) html += '<div class="l"></div>';
		html += '<div class="lbl">safe-area %s · %d/%d/%d/%d</div>';
		o.innerHTML = html;
		(document.body || document.documentElement).appendChild(o);
		return 'ok';
	})()`, t, r, b, l, t, r, b, l, label, t, r, b, l)

	return withPage(func(c *cdpClient) error {
		_, err := c.Call("Runtime.evaluate", map[string]any{
			"expression":    js,
			"returnByValue": true,
		}, 5*time.Second)
		if err != nil {
			return err
		}
		fmt.Printf("OK safe-area: %s (t=%d r=%d b=%d l=%d)\n", label, t, r, b, l)
		return nil
	})
}

// ----- helpers -----

func ensureDir(p string) {
	if err := os.MkdirAll(p, 0o755); err != nil {
		panic(err)
	}
}

func browserRunning() bool {
	resp, err := http.Get("http://127.0.0.1:" + cdpPort() + "/json/version")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}

func readPid(path string) (int, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return 0, false
	}
	return pid, true
}

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	if runtime.GOOS != "windows" {
		return p.Signal(syscallZero()) == nil
	}
	return true
}

// ----- start/stop/status -----

func cmdStart() error {
	ensureDir(stateDir())
	ensureDir(userDataDir())
	ensureDir(bufferDir())

	if pid, ok := readPid(pidFile()); ok && pidAlive(pid) && browserRunning() {
		fmt.Printf("browser already running pid=%d cdp=localhost:%s\n", pid, cdpPort())
		return nil
	}

	// The port answers but it is not the browser we track (the check above
	// would have returned). Launching now would bind-fail silently while the
	// foreign browser keeps answering CDP, so every later command would drive
	// someone else's browser. Refuse instead.
	if browserRunning() {
		return fmt.Errorf("CDP port %s is already in use by a browser this state dir does not own\n"+
			"  state dir: %s\n"+
			"  stop that browser, or pick another CDP_PORT", cdpPort(), stateDir())
	}

	bin := browserBin()
	if bin == "" {
		return fmt.Errorf("no chromium/chrome binary found; set BROWSER_BIN")
	}

	args := []string{
		"--headless=new",
		"--remote-debugging-port=" + cdpPort(),
		"--disable-gpu",
		"--disable-dev-shm-usage",
		"--ignore-certificate-errors",
		"--allow-insecure-localhost",
		"--user-data-dir=" + userDataDir(),
	}
	if runtime.GOOS == "linux" {
		args = append(args, "--no-sandbox")
	}

	logF, err := os.Create(chromiumLog())
	if err != nil {
		return err
	}
	cmd := exec.Command(bin, args...)
	cmd.Stdout = logF
	cmd.Stderr = logF
	detach(cmd)
	if err := cmd.Start(); err != nil {
		logF.Close()
		return err
	}
	pid := cmd.Process.Pid
	go func() { _ = cmd.Process.Release() }()

	if err := os.WriteFile(pidFile(), []byte(strconv.Itoa(pid)), 0o644); err != nil {
		return err
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		// Check liveness first: if our process died (failed to bind the port,
		// say) then a 200 from the CDP port is somebody else answering.
		if !pidAlive(pid) {
			return fmt.Errorf("browser exited during startup (see %s)", chromiumLog())
		}
		if browserRunning() {
			fmt.Printf("browser started pid=%d cdp=localhost:%s\n", pid, cdpPort())
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("browser failed to start within 10s (see %s)", chromiumLog())
}

func cmdStop() error {
	if pid, ok := readPid(subscribePid()); ok && pidAlive(pid) {
		killPid(pid)
		os.Remove(subscribePid())
	}
	pid, ok := readPid(pidFile())
	if !ok {
		fmt.Println("browser stopped (no pid file)")
		return nil
	}
	if pidAlive(pid) {
		killPid(pid)
	}
	os.Remove(pidFile())
	fmt.Println("browser stopped")
	return nil
}

func cmdStatus() error {
	pid, ok := readPid(pidFile())
	if ok && pidAlive(pid) && browserRunning() {
		fmt.Printf("browser running pid=%d cdp=localhost:%s\n", pid, cdpPort())
	} else {
		fmt.Println("browser stopped")
	}
	if subPid, sok := readPid(subscribePid()); sok && pidAlive(subPid) {
		fmt.Printf("subscribe running pid=%d\n", subPid)
	}
	return nil
}

// ----- CDP command subcommands -----

func cmdNavigate(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: browser navigate <url>")
	}
	url := args[0]
	return withPage(func(c *cdpClient) error {
		return navigateAndWait(c, url, 5*time.Second)
	})
}

// navigateAndWait enables Page, registers a loadEventFired listener, then
// fires Page.navigate. Returns as soon as the event arrives or timeout hits.
// On localhost this is typically <50ms vs. a 400ms fixed sleep.
func navigateAndWait(c *cdpClient, url string, timeout time.Duration) error {
	if _, err := c.Call("Page.enable", nil, 5*time.Second); err != nil {
		return err
	}
	loaded, remove := c.eventWaiter("Page.loadEventFired")
	defer remove()
	if _, err := c.Call("Page.navigate", map[string]any{"url": url}, 15*time.Second); err != nil {
		return err
	}
	select {
	case <-loaded:
	case <-time.After(timeout):
		// Some pages (hash navigation, SPAs mid-route) never fire load.
		// Proceed silently; the next command (e.g. `wait <sel>`) handles it.
	}
	fmt.Println("OK navigated:", url)
	return nil
}

func cmdScreenshot(args []string) error {
	fs := flag.NewFlagSet("screenshot", flag.ExitOnError)
	out := fs.String("out", "", "output file (default: ./tmp/screenshots/<ts>-<name>.png)")
	url := fs.String("url", "", "navigate to URL before capturing")
	full := fs.Bool("full", false, "full-page screenshot")
	fs.Parse(args)

	name := "screenshot"
	pos := fs.Args()
	if len(pos) > 0 {
		name = pos[0]
	}
	if len(pos) > 1 && *url == "" {
		*url = pos[1]
	}

	if *out == "" {
		dir := envOr("SCREENSHOT_DIR", "./tmp/screenshots")
		ensureDir(dir)
		ts := time.Now().Format("20060102-150405")
		*out = filepath.Join(dir, fmt.Sprintf("%s-%s.png", ts, name))
	} else {
		ensureDir(filepath.Dir(*out))
	}

	return withPage(func(c *cdpClient) error {
		if *url != "" {
			// Same as cmdNavigate — wait for loadEventFired, not a sleep.
			// Use a short-but-not-too-short cap; images etc. may still be decoding.
			if err := navigateAndWait(c, *url, 5*time.Second); err != nil {
				return err
			}
		}
		params := map[string]any{"format": "png"}
		if *full {
			params["captureBeyondViewport"] = true
		}
		raw, err := c.Call("Page.captureScreenshot", params, 20*time.Second)
		if err != nil {
			return err
		}
		var res struct {
			Data string `json:"data"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			return err
		}
		data, err := base64.StdEncoding.DecodeString(res.Data)
		if err != nil {
			return err
		}
		if err := os.WriteFile(*out, data, 0o644); err != nil {
			return err
		}
		fmt.Println(*out)
		return nil
	})
}

func cmdEval(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: browser eval <js>")
	}
	js := strings.Join(args, " ")
	return withPage(func(c *cdpClient) error { return evalPrint(c, js) })
}

func cmdSelect(args []string, mode string) error {
	selector := "body"
	if len(args) > 0 {
		selector = args[0]
	}
	selJS, _ := json.Marshal(selector)
	var expr string
	switch mode {
	case "innerHTML":
		expr = fmt.Sprintf(`(document.querySelector(%s)||{innerHTML:'(not found)'}).innerHTML`, selJS)
	case "outerHTML":
		expr = fmt.Sprintf(`(document.querySelector(%s)||{outerHTML:'(not found)'}).outerHTML`, selJS)
	case "text":
		expr = fmt.Sprintf(`((document.querySelector(%s)||{textContent:'(not found)'}).textContent||'').trim()`, selJS)
	}
	return withPage(func(c *cdpClient) error { return evalPrint(c, expr) })
}

func cmdFill(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: browser fill <selector> <value>")
	}
	sel, val := args[0], args[1]
	selJS, _ := json.Marshal(sel)
	valJS, _ := json.Marshal(val)
	// Native setter so Vue/React reactive inputs pick up the change.
	js := fmt.Sprintf(`(function(){
  var el = document.querySelector(%s);
  if (!el) throw new Error('fill: selector not found: ' + %s);
  var proto = el.tagName === 'TEXTAREA' ? window.HTMLTextAreaElement.prototype : window.HTMLInputElement.prototype;
  var setter = Object.getOwnPropertyDescriptor(proto, 'value').set;
  setter.call(el, %s);
  el.dispatchEvent(new Event('input',  { bubbles: true }));
  el.dispatchEvent(new Event('change', { bubbles: true }));
  return 'OK filled ' + %s;
})()`, selJS, selJS, valJS, selJS)
	return withPage(func(c *cdpClient) error { return evalPrint(c, js) })
}

func cmdClick(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: browser click <selector>")
	}
	sel := args[0]
	selJS, _ := json.Marshal(sel)
	js := fmt.Sprintf(`(function(){
  var el = document.querySelector(%s);
  if (!el) throw new Error('click: selector not found: ' + %s);
  el.click();
  return 'OK clicked ' + %s;
})()`, selJS, selJS, selJS)
	return withPage(func(c *cdpClient) error { return evalPrint(c, js) })
}

// cmdTap fires a real touchStart/touchEnd at the element's viewport center
// via CDP Input.dispatchTouchEvent. This is different from `click`, which
// only invokes HTMLElement.click(): tap goes through the page's touch event
// pipeline (touchstart/touchend, then synthetic mouse + click), so it
// reproduces mobile-only bugs (sticky :hover, iOS first-tap-is-hover, etc.)
// that the synthetic click path skips.
//
// Resolves coordinates by scrolling the element into view first so an
// off-screen target can still be tapped. The element must be in mobile
// viewport mode for the page to actually receive touch events as touch
// (otherwise Chromium routes them as mouse). Pair with `browser mobile`.
func cmdTap(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: browser tap <selector>")
	}
	sel := args[0]
	selJS, _ := json.Marshal(sel)
	js := fmt.Sprintf(`(function(){
  var el = document.querySelector(%s);
  if (!el) throw new Error('tap: selector not found: ' + %s);
  el.scrollIntoView({block:'center', inline:'center'});
  var r = el.getBoundingClientRect();
  return JSON.stringify({x: r.left + r.width/2, y: r.top + r.height/2});
})()`, selJS, selJS)
	return withPage(func(c *cdpClient) error {
		raw, err := evalValue(c, js)
		if err != nil {
			return err
		}
		// raw is a JSON string containing JSON — unwrap once, then parse.
		var inner string
		if err := json.Unmarshal([]byte(raw), &inner); err != nil {
			return fmt.Errorf("tap: bad rect payload: %v", err)
		}
		var pt struct {
			X float64 `json:"x"`
			Y float64 `json:"y"`
		}
		if err := json.Unmarshal([]byte(inner), &pt); err != nil {
			return fmt.Errorf("tap: bad rect: %v", err)
		}
		// Two-step: touchStart then touchEnd. dispatchTouchEvent's touchEnd
		// takes an empty touchPoints list (the points lifted, none remain).
		if _, err := c.Call("Input.dispatchTouchEvent", map[string]any{
			"type": "touchStart",
			"touchPoints": []map[string]any{
				{"x": pt.X, "y": pt.Y, "id": 0},
			},
		}, 5*time.Second); err != nil {
			return fmt.Errorf("tap touchStart: %v", err)
		}
		if _, err := c.Call("Input.dispatchTouchEvent", map[string]any{
			"type":        "touchEnd",
			"touchPoints": []map[string]any{},
		}, 5*time.Second); err != nil {
			return fmt.Errorf("tap touchEnd: %v", err)
		}
		fmt.Printf("OK tapped %s at (%.0f,%.0f)\n", sel, pt.X, pt.Y)
		return nil
	})
}

// keyInfo is what Input.dispatchKeyEvent needs: the DOM "key" value and the
// legacy virtual key code. The command takes DOM "code" values (ArrowLeft,
// KeyR, Space) since that is what page handlers usually switch on.
type keyInfo struct {
	key string
	vk  int
	// text is sent only for keys that produce a character, so typing works.
	text string
}

var namedKeys = map[string]keyInfo{
	"ArrowLeft":  {key: "ArrowLeft", vk: 37},
	"ArrowUp":    {key: "ArrowUp", vk: 38},
	"ArrowRight": {key: "ArrowRight", vk: 39},
	"ArrowDown":  {key: "ArrowDown", vk: 40},
	"Space":      {key: " ", vk: 32, text: " "},
	"Enter":      {key: "Enter", vk: 13, text: "\r"},
	"Tab":        {key: "Tab", vk: 9},
	"Escape":     {key: "Escape", vk: 27},
	"Backspace":  {key: "Backspace", vk: 8},
}

// lookupKey resolves a DOM code to dispatch parameters. KeyA-KeyZ and
// Digit0-Digit9 are derived rather than listed.
func lookupKey(code string) (keyInfo, bool) {
	if k, ok := namedKeys[code]; ok {
		return k, true
	}
	if len(code) == 4 && strings.HasPrefix(code, "Key") {
		c := code[3]
		if c >= 'A' && c <= 'Z' {
			lower := strings.ToLower(string(c))
			return keyInfo{key: lower, vk: int(c), text: lower}, true
		}
	}
	if len(code) == 6 && strings.HasPrefix(code, "Digit") {
		c := code[5]
		if c >= '0' && c <= '9' {
			return keyInfo{key: string(c), vk: int(c), text: string(c)}, true
		}
	}
	return keyInfo{}, false
}

func cmdKey(args []string) error {
	holdMs, gapMs := 60, 120
	var codes []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-hold", "-gap":
			if i+1 >= len(args) {
				return fmt.Errorf("usage: browser key [-hold ms] [-gap ms] <code>...")
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil {
				return fmt.Errorf("bad %s value: %s", args[i], args[i+1])
			}
			if args[i] == "-hold" {
				holdMs = n
			} else {
				gapMs = n
			}
			i++
		default:
			codes = append(codes, args[i])
		}
	}
	if len(codes) == 0 {
		return fmt.Errorf("usage: browser key [-hold ms] [-gap ms] <code>... (e.g. ArrowLeft Space KeyR)")
	}

	// Resolve everything before opening the connection so a typo fails fast.
	infos := make([]keyInfo, len(codes))
	for i, code := range codes {
		k, ok := lookupKey(code)
		if !ok {
			return fmt.Errorf("unknown key code: %s (try ArrowLeft, Space, KeyR, Digit1)", code)
		}
		infos[i] = k
	}

	return withPage(func(c *cdpClient) error {
		for i, k := range infos {
			params := map[string]any{
				"type":                  "keyDown",
				"code":                  codes[i],
				"key":                   k.key,
				"windowsVirtualKeyCode": k.vk,
				"nativeVirtualKeyCode":  k.vk,
			}
			if k.text != "" {
				params["text"] = k.text
			}
			if _, err := c.Call("Input.dispatchKeyEvent", params, 5*time.Second); err != nil {
				return fmt.Errorf("keyDown %s: %v", codes[i], err)
			}
			time.Sleep(time.Duration(holdMs) * time.Millisecond)

			params["type"] = "keyUp"
			delete(params, "text")
			if _, err := c.Call("Input.dispatchKeyEvent", params, 5*time.Second); err != nil {
				return fmt.Errorf("keyUp %s: %v", codes[i], err)
			}
			if i < len(infos)-1 {
				time.Sleep(time.Duration(gapMs) * time.Millisecond)
			}
		}
		fmt.Printf("OK sent %d key(s): %s\n", len(codes), strings.Join(codes, " "))
		return nil
	})
}

func cmdWait(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: browser wait <selector> [timeout_ms]")
	}
	sel := args[0]
	timeout := 5000
	if len(args) > 1 {
		if n, err := strconv.Atoi(args[1]); err == nil {
			timeout = n
		}
	}
	selJS, _ := json.Marshal(sel)
	expr := fmt.Sprintf(`!!document.querySelector(%s)`, selJS)
	return withPage(func(c *cdpClient) error {
		deadline := time.Now().Add(time.Duration(timeout) * time.Millisecond)
		for time.Now().Before(deadline) {
			val, err := evalValue(c, expr)
			if err != nil {
				return err
			}
			if val == "true" {
				fmt.Println("OK found:", sel)
				return nil
			}
			time.Sleep(150 * time.Millisecond)
		}
		return fmt.Errorf("TIMEOUT waiting for: %s", sel)
	})
}

// ----- subscribe -----

func cmdSubscribe() error {
	if os.Getenv("BROWSER_SUBSCRIBE_CHILD") == "1" {
		return runSubscribe()
	}
	if pid, ok := readPid(subscribePid()); ok && pidAlive(pid) {
		fmt.Printf("subscribe already running pid=%d\n", pid)
		return nil
	}
	ensureDir(bufferDir())
	self, err := os.Executable()
	if err != nil {
		return err
	}
	logPath := filepath.Join(stateDir(), "subscribe.log")
	logF, err := os.Create(logPath)
	if err != nil {
		return err
	}
	cmd := exec.Command(self, "subscribe")
	cmd.Env = append(os.Environ(), "BROWSER_SUBSCRIBE_CHILD=1")
	cmd.Stdout = logF
	cmd.Stderr = logF
	detach(cmd)
	if err := cmd.Start(); err != nil {
		logF.Close()
		return err
	}
	pid := cmd.Process.Pid
	go func() { _ = cmd.Process.Release() }()
	os.WriteFile(subscribePid(), []byte(strconv.Itoa(pid)), 0o644)
	time.Sleep(300 * time.Millisecond)
	fmt.Printf("subscribe started pid=%d (log: %s)\n", pid, logPath)
	return nil
}

func cmdUnsubscribe() error {
	pid, ok := readPid(subscribePid())
	if !ok {
		fmt.Println("subscribe stopped (no pid file)")
		return nil
	}
	if pidAlive(pid) {
		killPid(pid)
	}
	os.Remove(subscribePid())
	fmt.Println("subscribe stopped")
	return nil
}

func runSubscribe() error {
	ensureDir(bufferDir())
	if !browserRunning() {
		return fmt.Errorf("browser not running")
	}
	c, err := dialFirstPage()
	if err != nil {
		return err
	}
	defer c.Close()

	cf, err := os.OpenFile(consoleBuf(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer cf.Close()
	rf, err := os.OpenFile(requestsBuf(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer rf.Close()

	appendJSONL := func(f *os.File, v map[string]any) {
		b, _ := json.Marshal(v)
		f.Write(append(b, '\n'))
		f.Sync()
	}

	c.OnEvent(func(method string, params json.RawMessage) {
		switch method {
		case "Runtime.consoleAPICalled":
			var p struct {
				Type string `json:"type"`
				Args []struct {
					Type        string          `json:"type"`
					Value       json.RawMessage `json:"value"`
					Description string          `json:"description"`
				} `json:"args"`
			}
			if json.Unmarshal(params, &p) != nil {
				return
			}
			parts := make([]string, 0, len(p.Args))
			for _, a := range p.Args {
				if len(a.Value) > 0 {
					parts = append(parts, strings.Trim(string(a.Value), `"`))
				} else if a.Description != "" {
					parts = append(parts, a.Description)
				} else {
					parts = append(parts, a.Type)
				}
			}
			appendJSONL(cf, map[string]any{
				"ts": time.Now().UnixMilli(), "level": p.Type, "msg": strings.Join(parts, " "),
			})
		case "Runtime.exceptionThrown":
			var p struct {
				ExceptionDetails struct {
					Text      string `json:"text"`
					Exception struct {
						Description string `json:"description"`
					} `json:"exception"`
				} `json:"exceptionDetails"`
			}
			if json.Unmarshal(params, &p) != nil {
				return
			}
			desc := p.ExceptionDetails.Exception.Description
			if desc == "" {
				desc = p.ExceptionDetails.Text
			}
			appendJSONL(cf, map[string]any{"ts": time.Now().UnixMilli(), "level": "exception", "msg": desc})
		case "Network.requestWillBeSent":
			var p struct {
				RequestID string `json:"requestId"`
				Request   struct {
					Method string `json:"method"`
					URL    string `json:"url"`
				} `json:"request"`
			}
			if json.Unmarshal(params, &p) != nil {
				return
			}
			appendJSONL(rf, map[string]any{
				"ts": time.Now().UnixMilli(), "id": p.RequestID,
				"kind": "request", "method": p.Request.Method, "url": p.Request.URL,
			})
		case "Network.responseReceived":
			var p struct {
				RequestID string `json:"requestId"`
				Response  struct {
					Status int    `json:"status"`
					URL    string `json:"url"`
				} `json:"response"`
			}
			if json.Unmarshal(params, &p) != nil {
				return
			}
			appendJSONL(rf, map[string]any{
				"ts": time.Now().UnixMilli(), "id": p.RequestID,
				"kind": "response", "status": p.Response.Status, "url": p.Response.URL,
			})
		}
	})

	if _, err := c.Call("Runtime.enable", nil, 5*time.Second); err != nil {
		return err
	}
	if _, err := c.Call("Network.enable", nil, 5*time.Second); err != nil {
		return err
	}
	fmt.Println("OK subscribed")
	// Block until WS closes or SIGTERM.
	<-c.closed
	return nil
}

// ----- buffer readers -----

type bufState struct {
	LastConsole  int `json:"lastConsole"`
	LastRequests int `json:"lastRequests"`
}

func loadBufState() bufState {
	var s bufState
	b, err := os.ReadFile(stateFile())
	if err == nil {
		_ = json.Unmarshal(b, &s)
	}
	return s
}

func saveBufState(s bufState) {
	b, _ := json.Marshal(s)
	os.WriteFile(stateFile(), b, 0o644)
}

func cmdConsole(args []string) error {
	return dumpBuf(args, consoleBuf(), true, func(e map[string]any) string {
		ts := time.UnixMilli(int64(e["ts"].(float64))).Format("15:04:05")
		return fmt.Sprintf("[%s] %s: %s", ts, e["level"], e["msg"])
	})
}

func cmdRequests(args []string) error {
	return dumpBuf(args, requestsBuf(), false, func(e map[string]any) string {
		ts := time.UnixMilli(int64(e["ts"].(float64))).Format("15:04:05")
		if e["kind"] == "request" {
			return fmt.Sprintf("[%s] → %s %s", ts, e["method"], e["url"])
		}
		status := ""
		if s, ok := e["status"].(float64); ok {
			status = strconv.Itoa(int(s))
		}
		return fmt.Sprintf("[%s]   %s %s", ts, status, e["url"])
	})
}

func dumpBuf(args []string, path string, isConsole bool, format func(map[string]any) string) error {
	var sinceMs int64
	if len(args) > 0 {
		if n, err := strconv.Atoi(args[0]); err == nil {
			sinceMs = time.Now().UnixMilli() - int64(n)
		}
	}
	f, err := os.Open(path)
	if err != nil {
		fmt.Println("(no buffer — is `browser subscribe` running?)")
		return nil
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	s := loadBufState()
	start := 0
	if sinceMs > 0 {
		for i, l := range lines {
			var m map[string]any
			if json.Unmarshal([]byte(l), &m) == nil {
				if int64(m["ts"].(float64)) >= sinceMs {
					start = i
					break
				}
			}
		}
	} else {
		if isConsole {
			start = s.LastConsole
		} else {
			start = s.LastRequests
		}
		if start > len(lines) {
			start = 0
		}
	}
	for _, l := range lines[start:] {
		if l == "" {
			continue
		}
		var m map[string]any
		if json.Unmarshal([]byte(l), &m) != nil {
			continue
		}
		fmt.Println(format(m))
	}
	if sinceMs == 0 {
		if isConsole {
			s.LastConsole = len(lines)
		} else {
			s.LastRequests = len(lines)
		}
		saveBufState(s)
	}
	return nil
}

func cmdClearBuffers() error {
	os.Remove(consoleBuf())
	os.Remove(requestsBuf())
	os.Remove(stateFile())
	ensureDir(bufferDir())
	fmt.Println("OK buffers cleared")
	return nil
}

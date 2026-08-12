package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// cdpClient is a minimal Chrome DevTools Protocol client over a single
// WebSocket. One connection, concurrent-safe Call(), multi-listener events.
type cdpClient struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
	id      int64

	mu      sync.Mutex
	pending map[int64]chan cdpResponse

	evMu      sync.Mutex
	listeners []listener
	nextLID   int64

	closed    chan struct{}
	closeOnce sync.Once
}

type listener struct {
	id int64
	fn func(method string, params json.RawMessage)
}

type cdpResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *cdpErr         `json:"error"`
}

type cdpErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type cdpTarget struct {
	ID                   string `json:"id"`
	Type                 string `json:"type"`
	URL                  string `json:"url"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

// dialFirstPage opens a WS to the first page target of the running browser.
// If no page tabs exist (fresh --headless=new launches with none), one is
// created via Target.createTarget and its returned id is used to build the
// page WS URL directly — no polling /json.
func dialFirstPage() (*cdpClient, error) {
	if t, ok := findPageTarget(); ok {
		return dialCDP(t.WebSocketDebuggerURL)
	}
	return createAndDialPage()
}

func createAndDialPage() (*cdpClient, error) {
	resp, err := http.Get("http://127.0.0.1:" + cdpPort() + "/json/version")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var v struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return nil, err
	}
	bc, err := dialCDP(v.WebSocketDebuggerURL)
	if err != nil {
		return nil, err
	}
	defer bc.Close()
	raw, err := bc.Call("Target.createTarget", map[string]any{"url": "about:blank"}, 5*time.Second)
	if err != nil {
		return nil, err
	}
	var res struct {
		TargetID string `json:"targetId"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	pageWS := fmt.Sprintf("ws://127.0.0.1:%s/devtools/page/%s", cdpPort(), res.TargetID)
	return dialCDP(pageWS)
}

func findPageTarget() (cdpTarget, bool) {
	resp, err := http.Get("http://127.0.0.1:" + cdpPort() + "/json")
	if err != nil {
		return cdpTarget{}, false
	}
	defer resp.Body.Close()
	var targets []cdpTarget
	if err := json.NewDecoder(resp.Body).Decode(&targets); err != nil {
		return cdpTarget{}, false
	}
	for _, t := range targets {
		if t.Type == "page" {
			return t, true
		}
	}
	return cdpTarget{}, false
}


func dialCDP(wsURL string) (*cdpClient, error) {
	d := websocket.DefaultDialer
	conn, _, err := d.Dial(wsURL, nil)
	if err != nil {
		return nil, err
	}
	c := &cdpClient{
		conn:    conn,
		pending: map[int64]chan cdpResponse{},
		closed:  make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

// withPage opens a short-lived connection to the first page, runs the action,
// and closes. This is the path for every non-subscribe subcommand.
func withPage(fn func(c *cdpClient) error) error {
	if !browserRunning() {
		return fmt.Errorf("browser not running (try: browser start)")
	}
	c, err := dialFirstPage()
	if err != nil {
		return err
	}
	defer c.Close()
	return fn(c)
}

func (c *cdpClient) readLoop() {
	defer c.markClosed()
	for {
		_, msg, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		var frame struct {
			ID     *int64          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  *cdpErr         `json:"error"`
		}
		if err := json.Unmarshal(msg, &frame); err != nil {
			continue
		}
		if frame.ID != nil {
			c.mu.Lock()
			ch, ok := c.pending[*frame.ID]
			if ok {
				delete(c.pending, *frame.ID)
			}
			c.mu.Unlock()
			if ok {
				ch <- cdpResponse{Result: frame.Result, Error: frame.Error}
			}
			continue
		}
		if frame.Method != "" {
			c.evMu.Lock()
			ls := append([]listener(nil), c.listeners...)
			c.evMu.Unlock()
			for _, l := range ls {
				l.fn(frame.Method, frame.Params)
			}
		}
	}
}

func (c *cdpClient) markClosed() {
	c.closeOnce.Do(func() { close(c.closed) })
	// Release any in-flight callers.
	c.mu.Lock()
	for _, ch := range c.pending {
		close(ch)
	}
	c.pending = map[int64]chan cdpResponse{}
	c.mu.Unlock()
}

func (c *cdpClient) Close() error {
	err := c.conn.Close()
	c.markClosed()
	return err
}

// Call sends a CDP method and waits for the response.
func (c *cdpClient) Call(method string, params any, timeout time.Duration) (json.RawMessage, error) {
	id := atomic.AddInt64(&c.id, 1)
	req := map[string]any{"id": id, "method": method}
	if params != nil {
		req["params"] = params
	}
	ch := make(chan cdpResponse, 1)
	c.mu.Lock()
	c.pending[id] = ch
	c.mu.Unlock()

	c.writeMu.Lock()
	err := c.conn.WriteJSON(req)
	c.writeMu.Unlock()
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, err
	}

	select {
	case resp, ok := <-ch:
		if !ok {
			return nil, fmt.Errorf("connection closed")
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("%s: %s", method, resp.Error.Message)
		}
		return resp.Result, nil
	case <-c.closed:
		return nil, fmt.Errorf("connection closed")
	case <-time.After(timeout):
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("%s: timeout after %s", method, timeout)
	}
}

// AddListener registers a callback for unsolicited CDP events. The returned
// remove() drops the listener. Safe to call concurrently with the read loop.
func (c *cdpClient) AddListener(fn func(method string, params json.RawMessage)) (remove func()) {
	c.evMu.Lock()
	c.nextLID++
	id := c.nextLID
	c.listeners = append(c.listeners, listener{id: id, fn: fn})
	c.evMu.Unlock()
	return func() {
		c.evMu.Lock()
		for i, l := range c.listeners {
			if l.id == id {
				c.listeners = append(c.listeners[:i], c.listeners[i+1:]...)
				break
			}
		}
		c.evMu.Unlock()
	}
}

// OnEvent is a back-compat single-listener sugar on top of AddListener.
func (c *cdpClient) OnEvent(fn func(method string, params json.RawMessage)) {
	c.AddListener(fn)
}

// eventWaiter registers a listener for a single CDP method and returns a
// channel that fires once (the first time) that method arrives. The caller
// MUST call remove() (or defer it) to drop the listener.
//
// Register this BEFORE sending the trigger call, otherwise fast events race
// the listener registration and get missed.
func (c *cdpClient) eventWaiter(method string) (ch <-chan struct{}, remove func()) {
	out := make(chan struct{}, 1)
	remove = c.AddListener(func(m string, _ json.RawMessage) {
		if m == method {
			select {
			case out <- struct{}{}:
			default:
			}
		}
	})
	return out, remove
}

// evalValue evaluates js and returns the raw JSON-encoded value string.
func evalValue(c *cdpClient, js string) (string, error) {
	raw, err := c.Call("Runtime.evaluate", map[string]any{
		"expression":    js,
		"awaitPromise":  true,
		"returnByValue": true,
	}, 20*time.Second)
	if err != nil {
		return "", err
	}
	var res struct {
		Result struct {
			Type  string          `json:"type"`
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", err
	}
	if res.ExceptionDetails != nil {
		msg := res.ExceptionDetails.Text
		if res.ExceptionDetails.Exception != nil && res.ExceptionDetails.Exception.Description != "" {
			msg = res.ExceptionDetails.Exception.Description
		}
		return "", fmt.Errorf("%s", msg)
	}
	if len(res.Result.Value) == 0 {
		return "", nil
	}
	return string(res.Result.Value), nil
}

// evalPrint evaluates js and prints the result in a readable form.
func evalPrint(c *cdpClient, js string) error {
	raw, err := evalValue(c, js)
	if err != nil {
		return err
	}
	if raw == "" {
		fmt.Println("(undefined)")
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		fmt.Println(raw)
		return nil
	}
	switch vv := v.(type) {
	case string:
		fmt.Println(vv)
	case nil:
		fmt.Println("null")
	case float64:
		if vv == float64(int64(vv)) {
			fmt.Println(int64(vv))
		} else {
			fmt.Println(vv)
		}
	case bool:
		fmt.Println(vv)
	default:
		b, _ := json.MarshalIndent(v, "", "  ")
		fmt.Println(string(b))
	}
	return nil
}

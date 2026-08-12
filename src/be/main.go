package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
)

// ---- constants (mirror of tetris.c) ----

const (
	boardW = 10
	boardH = 20
)

var pieces = [7][4]uint32{
	{0x0F00, 0x2222, 0x00F0, 0x4444}, // I
	{0x6600, 0x6600, 0x6600, 0x6600}, // O
	{0x0E40, 0x4C40, 0x4E00, 0x4640}, // T
	{0x06C0, 0x4620, 0x06C0, 0x4620}, // S
	{0x0C60, 0x2640, 0x0C60, 0x2640}, // Z
	{0x08E0, 0x6440, 0x0E20, 0x44C0}, // J
	{0x02E0, 0x4460, 0x0E80, 0xC440}, // L
}

const (
	btnLeft    = 1 << 0
	btnRight   = 1 << 1
	btnDown    = 1 << 2
	btnRotate  = 1 << 3
	btnDrop    = 1 << 4
	btnRestart = 1 << 5
)

// ---- game state ----

type gameState struct {
	board        [boardH][boardW]byte
	pieceType    int
	pieceX       int
	pieceY       int
	pieceRot     int
	nextPiece    int
	dropTimer    float64
	dropInterval float64
	score        int
	lines        int
	level        int
	gameOver     bool
	rngState     uint32
	input        uint32
	inputPrev    uint32
}

func (g *gameState) xorshift32() uint32 {
	x := g.rngState
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	g.rngState = x
	return x
}

func (g *gameState) randPiece() int {
	return int(g.xorshift32() % 7)
}

func (g *gameState) collides(typ, rot, px, py int) bool {
	mask := pieces[typ][rot]
	for row := 0; row < 4; row++ {
		for col := 0; col < 4; col++ {
			if mask&(1<<uint(15-row*4-col)) == 0 {
				continue
			}
			bx := px + col
			by := py + row
			if bx < 0 || bx >= boardW || by >= boardH {
				return true
			}
			if by >= 0 && g.board[by][bx] != 0 {
				return true
			}
		}
	}
	return false
}

func (g *gameState) lockPiece() {
	mask := pieces[g.pieceType][g.pieceRot]
	for row := 0; row < 4; row++ {
		for col := 0; col < 4; col++ {
			if mask&(1<<uint(15-row*4-col)) == 0 {
				continue
			}
			bx := g.pieceX + col
			by := g.pieceY + row
			if by >= 0 && by < boardH && bx >= 0 && bx < boardW {
				g.board[by][bx] = byte(g.pieceType + 1)
			}
		}
	}
}

func (g *gameState) clearLines() {
	linePoints := [5]int{0, 100, 300, 500, 800}
	cleared := 0
	for row := boardH - 1; row >= 0; row-- {
		full := true
		for col := 0; col < boardW; col++ {
			if g.board[row][col] == 0 {
				full = false
				break
			}
		}
		if !full {
			continue
		}
		for r := row; r > 0; r-- {
			g.board[r] = g.board[r-1]
		}
		g.board[0] = [boardW]byte{}
		row++
		cleared++
	}
	if cleared == 0 {
		return
	}
	if cleared > 4 {
		cleared = 4
	}
	g.score += linePoints[cleared] * (g.level + 1)
	g.lines += cleared
	g.level = g.lines / 10
	interval := 1.0 - float64(g.level)*0.09
	if interval < 0.05 {
		interval = 0.05
	}
	g.dropInterval = interval
}

func (g *gameState) spawnPiece() {
	g.pieceType = g.nextPiece
	g.nextPiece = g.randPiece()
	g.pieceRot = 0
	g.pieceX = 3
	g.pieceY = 0
	g.dropTimer = 0
	if g.collides(g.pieceType, g.pieceRot, g.pieceX, g.pieceY) {
		g.gameOver = true
	}
}

func (g *gameState) init() {
	*g = gameState{}
	g.rngState = 0xDEADBEEF
	g.dropInterval = 1.0
	g.nextPiece = g.randPiece()
	g.spawnPiece()
}

var pieceNames = [7]string{"I", "O", "T", "S", "Z", "J", "L"}

// tick advances the game by dt seconds; returns true if state changed.
func (g *gameState) tick(dt float64) bool {
	pressed := g.input & ^g.inputPrev

	// Restart works at any time. Save current input before init() zeros
	// everything so we can restore inputPrev and prevent re-triggering on
	// a still-held key.
	if pressed&btnRestart != 0 {
		currentInput := g.input
		log.Printf("restart | score=%d lines=%d level=%d", g.score, g.lines, g.level)
		g.init()
		g.inputPrev = currentInput
		return true
	}

	if g.gameOver {
		g.inputPrev = g.input
		return false
	}

	changed := false

	if pressed&btnLeft != 0 {
		if !g.collides(g.pieceType, g.pieceRot, g.pieceX-1, g.pieceY) {
			g.pieceX--
			changed = true
		}
	}
	if pressed&btnRight != 0 {
		if !g.collides(g.pieceType, g.pieceRot, g.pieceX+1, g.pieceY) {
			g.pieceX++
			changed = true
		}
	}
	if pressed&btnRotate != 0 {
		nr := (g.pieceRot + 1) % 4
		if !g.collides(g.pieceType, nr, g.pieceX, g.pieceY) {
			g.pieceRot = nr
			changed = true
		}
	}
	if pressed&btnDrop != 0 {
		for !g.collides(g.pieceType, g.pieceRot, g.pieceX, g.pieceY+1) {
			g.pieceY++
		}
		g.lockPiece()
		linesBefore := g.lines
		g.clearLines()
		if g.lines > linesBefore {
			log.Printf("lines cleared=%d | total=%d score=%d level=%d", g.lines-linesBefore, g.lines, g.score, g.level)
		}
		g.spawnPiece()
		if g.gameOver {
			log.Printf("game over | score=%d lines=%d level=%d", g.score, g.lines, g.level)
		}
		log.Printf("drop | piece=%s x=%d next=%s", pieceNames[g.pieceType], g.pieceX, pieceNames[g.nextPiece])
		g.inputPrev = g.input
		return true
	}

	effectiveInterval := g.dropInterval
	if g.input&btnDown != 0 {
		effectiveInterval *= 0.1
	}

	g.dropTimer += dt
	if g.dropTimer >= effectiveInterval {
		g.dropTimer = 0
		if !g.collides(g.pieceType, g.pieceRot, g.pieceX, g.pieceY+1) {
			g.pieceY++
		} else {
			g.lockPiece()
			linesBefore := g.lines
			g.clearLines()
			if g.lines > linesBefore {
				log.Printf("lines cleared=%d | total=%d score=%d level=%d", g.lines-linesBefore, g.lines, g.score, g.level)
			}
			g.spawnPiece()
			if g.gameOver {
				log.Printf("game over | score=%d lines=%d level=%d", g.score, g.lines, g.level)
			}
		}
		changed = true
	}

	g.inputPrev = g.input
	return changed
}

// ---- render state (sent to browser) ----

type renderState struct {
	Board     [boardH][boardW]byte `json:"board"`
	PieceType int                  `json:"piece_type"`
	PieceX    int                  `json:"piece_x"`
	PieceY    int                  `json:"piece_y"`
	PieceRot  int                  `json:"piece_rot"`
	NextPiece int                  `json:"next_piece"`
	Score     int                  `json:"score"`
	Lines     int                  `json:"lines"`
	Level     int                  `json:"level"`
	GameOver  bool                 `json:"game_over"`
}

// ---- server ----

type server struct {
	mu      sync.Mutex
	gs      gameState
	clients map[chan renderState]struct{}
}

func (s *server) snapshot() renderState {
	return renderState{
		Board:     s.gs.board,
		PieceType: s.gs.pieceType,
		PieceX:    s.gs.pieceX,
		PieceY:    s.gs.pieceY,
		PieceRot:  s.gs.pieceRot,
		NextPiece: s.gs.nextPiece,
		Score:     s.gs.score,
		Lines:     s.gs.lines,
		Level:     s.gs.level,
		GameOver:  s.gs.gameOver,
	}
}

func (s *server) tickLoop() {
	ticker := time.NewTicker(time.Second / 60)
	defer ticker.Stop()
	for range ticker.C {
		s.mu.Lock()
		changed := s.gs.tick(1.0 / 60)
		var rs renderState
		var targets []chan renderState
		if changed {
			rs = s.snapshot()
			// Copy the receivers while holding the lock; sending below is done
			// unlocked, and iterating the map there would race with connects.
			targets = make([]chan renderState, 0, len(s.clients))
			for ch := range s.clients {
				targets = append(targets, ch)
			}
		}
		s.mu.Unlock()

		for _, ch := range targets {
			select {
			case ch <- rs:
			default: // drop if client is slow
			}
		}
	}
}

func (s *server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	ch := make(chan renderState, 8)
	s.mu.Lock()
	s.clients[ch] = struct{}{}
	initial := s.snapshot()
	s.mu.Unlock()

	log.Printf("client connected | addr=%s total=%d", r.RemoteAddr, len(s.clients))

	// Send current state immediately so reload resumes without a tick wait
	data, _ := json.Marshal(initial)
	fmt.Fprintf(w, "data: %s\n\n", data)
	flusher.Flush()

	defer func() {
		s.mu.Lock()
		delete(s.clients, ch)
		remaining := len(s.clients)
		s.mu.Unlock()
		// Deliberately not closed: tickLoop sends outside the lock, so closing
		// here could panic it. The reader returns via r.Context().Done().
		log.Printf("client disconnected | addr=%s remaining=%d", r.RemoteAddr, remaining)
	}()

	for {
		select {
		case rs, ok := <-ch:
			if !ok {
				return
			}
			data, _ := json.Marshal(rs)
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func (s *server) handleInput(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// Each browser sends individual bit press/release events rather than the
	// full bitmask, so multiple browsers can't overwrite each other's buttons.
	var payload struct {
		Event string `json:"event"` // "down" or "up"
		Bit   uint32 `json:"bit"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	if payload.Event == "down" {
		s.gs.input |= payload.Bit
		log.Printf("input down | bit=%d", payload.Bit)
	} else {
		s.gs.input &^= payload.Bit
	}
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	clients := len(s.clients)
	gameOver := s.gs.gameOver
	score := s.gs.score
	lines := s.gs.lines
	level := s.gs.level
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"ok":        true,
		"clients":   clients,
		"game_over": gameOver,
		"score":     score,
		"lines":     lines,
		"level":     level,
	})
}

func main() {
	dir := flag.String("dir", "dist", "directory of static files to serve")
	addr := flag.String("addr", ":8000", "listen address")
	flag.Parse()

	// One shared game: every browser drives and watches the same board.
	s := &server{clients: make(map[chan renderState]struct{})}
	s.gs.init()

	go s.tickLoop()

	http.HandleFunc("/events", s.handleSSE)
	http.HandleFunc("/input", s.handleInput)
	http.HandleFunc("/health", s.handleHealth)
	http.Handle("/", http.FileServer(http.Dir(*dir)))

	log.Printf("listening on %s, serving %s", *addr, *dir)
	log.Fatal(http.ListenAndServe(*addr, nil))
}

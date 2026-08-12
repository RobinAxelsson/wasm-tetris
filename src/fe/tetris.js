const BOARD_W   = 10;
const BOARD_H   = 20;
const CELL_PX   = 32;
const SIDEBAR_W = 120;
const SCREEN_W  = BOARD_W * CELL_PX + SIDEBAR_W;
const SCREEN_H  = BOARD_H * CELL_PX;

const KEYMAP = {
    'ArrowLeft':  1 << 0,
    'ArrowRight': 1 << 1,
    'ArrowDown':  1 << 2,
    'ArrowUp':    1 << 3,
    'KeyZ':       1 << 3,
    'Space':      1 << 4,
    'KeyR':       1 << 5,
    'Enter':      1 << 5,  // fallback restart — R can be intercepted by some browsers
};

async function main() {
    // crypto.randomUUID() would be simpler but only exists in secure contexts,
    // so it threw when the page was served over anything but localhost.
    // getRandomValues() has no such restriction.
    const sid = [...crypto.getRandomValues(new Uint8Array(16))].map(b => b.toString(16).padStart(2, '0')).join('');
    const canvas = document.getElementById('c');
    canvas.width  = SCREEN_W;
    canvas.height = SCREEN_H;
    const ctx = canvas.getContext('2d');

    const result = await WebAssembly.instantiateStreaming(fetch('tetris.wasm'), {});
    const exports = result.instance.exports;
    const memory  = exports.memory;

    exports.init();

    // ---- input: send individual bit press/release to backend ----
    // Using bit events instead of full bitmask so multiple browser tabs
    // can each send input without overwriting each other.
    function sendInput(event, bit) {
        if (event === 'down' && inputPendingSince === null) {
            inputPendingSince = Date.now();
            setTimeout(() => {
                if (inputPendingSince !== null) {
                    console.error('[input] key pressed but no SSE update received after 2s — fetch may be blocked or SSE stream is dead. Check Network tab for /input and /events.');
                    inputPendingSince = null;
                }
            }, 2000);
        }
        fetch('/input?s=' + sid, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ event, bit }),
        }).catch(err => console.error(`[input] fetch failed (event=${event} bit=${bit}):`, err));
    }

    document.addEventListener('keydown', e => {
        const bit = KEYMAP[e.code];
        if (!bit) return;
        e.preventDefault();
        sendInput('down', bit);
    });
    document.addEventListener('keyup', e => {
        const bit = KEYMAP[e.code];
        if (!bit) return;
        sendInput('up', bit);
    });

    // ---- SSE: receive state from backend, render via WASM ----
    let lastMessageAt = null;
    let inputPendingSince = null;

    const es = new EventSource('/events?s=' + sid);

    // If onopen fires but no message arrives within 3s, SSE is likely being
    // silently filtered (e.g. Brave Shields stripping the event-stream body).
    es.onopen = () => {
        console.log('[sse] connected — waiting for first message');
        setTimeout(() => {
            if (lastMessageAt === null) {
                console.error('[sse] connected but no message received after 3s — stream may be silently blocked (e.g. Brave Shields, proxy). Check Network tab: /events should show a streaming response with data: lines.');
            }
        }, 3000);
    };

    es.onmessage = e => {
        const wasFirst = lastMessageAt === null;
        lastMessageAt = Date.now();
        if (wasFirst) console.log('[sse] first message received — stream is working');

        // If a key was pressed and we hadn't seen a message yet, clear the pending flag
        inputPendingSince = null;

        const s = JSON.parse(e.data);

        // write board bytes into WASM memory
        const boardPtr = exports.get_board_ptr();
        const board = new Uint8Array(memory.buffer, boardPtr, BOARD_H * BOARD_W);
        board.set(s.board.flat());

        // set scalar render fields
        exports.set_piece_state(
            s.piece_type, s.piece_x, s.piece_y, s.piece_rot,
            s.next_piece, s.score, s.lines, s.level,
            s.game_over ? 1 : 0,
        );

        // render and blit to canvas
        exports.render_frame();
        const ptr    = exports.get_framebuffer();
        const pixels = new Uint8ClampedArray(memory.buffer, ptr, SCREEN_W * SCREEN_H * 4);
        ctx.putImageData(new ImageData(pixels, SCREEN_W, SCREEN_H), 0, 0);
    };

    es.onerror = () => {
        const states = { 0: 'CONNECTING', 1: 'OPEN', 2: 'CLOSED' };
        const age = lastMessageAt
            ? `last message ${((Date.now() - lastMessageAt) / 1000).toFixed(1)}s ago`
            : 'no messages received yet';
        console.error(`[sse] error — readyState=${states[es.readyState]}, ${age}`);
    };
}

main().catch(console.error);

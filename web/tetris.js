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
};

async function main() {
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
    document.addEventListener('keydown', e => {
        const bit = KEYMAP[e.code];
        if (!bit) return;
        e.preventDefault();
        fetch('/input', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ event: 'down', bit }),
        });
    });
    document.addEventListener('keyup', e => {
        const bit = KEYMAP[e.code];
        if (!bit) return;
        fetch('/input', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ event: 'up', bit }),
        });
    });

    // ---- SSE: receive state from backend, render via WASM ----
    const es = new EventSource('/events');
    es.onmessage = e => {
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
    es.onerror = () => console.error('SSE connection lost, will retry');
}

main().catch(console.error);

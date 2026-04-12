const BOARD_W   = 10;
const BOARD_H   = 20;
const CELL_PX   = 32;
const SIDEBAR_W = 120;
const SCREEN_W  = BOARD_W * CELL_PX + SIDEBAR_W;
const SCREEN_H  = BOARD_H * CELL_PX;

const BTN_LEFT    = 1 << 0;
const BTN_RIGHT   = 1 << 1;
const BTN_DOWN    = 1 << 2;
const BTN_ROTATE  = 1 << 3;
const BTN_DROP    = 1 << 4;
const BTN_RESTART = 1 << 5;

const KEYMAP = {
    'ArrowLeft':  BTN_LEFT,
    'ArrowRight': BTN_RIGHT,
    'ArrowDown':  BTN_DOWN,
    'ArrowUp':    BTN_ROTATE,
    'KeyZ':       BTN_ROTATE,
    'Space':      BTN_DROP,
    'KeyR':       BTN_RESTART,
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

    let input_state = 0;
    document.addEventListener('keydown', e => {
        const bit = KEYMAP[e.code];
        if (bit) { input_state |= bit; e.preventDefault(); }
    });
    document.addEventListener('keyup', e => {
        const bit = KEYMAP[e.code];
        if (bit) { input_state &= ~bit; }
    });

    let prev_ts = 0;
    function frame(ts) {
        const dt = prev_ts === 0 ? 0 : (ts - prev_ts) / 1000;
        prev_ts = ts;

        exports.set_input(input_state);
        exports.update(dt);

        const ptr    = exports.get_framebuffer();
        const pixels = new Uint8ClampedArray(memory.buffer, ptr, SCREEN_W * SCREEN_H * 4);
        const img    = new ImageData(pixels, SCREEN_W, SCREEN_H);
        ctx.putImageData(img, 0, 0);

        requestAnimationFrame(frame);
    }
    requestAnimationFrame(frame);
}

main().catch(console.error);

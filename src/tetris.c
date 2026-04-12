typedef unsigned char  u8;
typedef unsigned int   u32;
typedef int            i32;
typedef float          f32;

#define BOARD_W   10
#define BOARD_H   20
#define CELL_PX   32
#define SIDEBAR_W 120
#define SCREEN_W  (BOARD_W * CELL_PX + SIDEBAR_W)
#define SCREEN_H  (BOARD_H * CELL_PX)

#define BTN_LEFT   (1 << 0)
#define BTN_RIGHT  (1 << 1)
#define BTN_DOWN   (1 << 2)
#define BTN_ROTATE (1 << 3)
#define BTN_DROP   (1 << 4)
#define BTN_RESTART (1 << 5)

// 7 pieces x 4 rotations, each as a 4x4 bitmask (row-major, top row = bits 15-12)
// Bit layout: row0[3..0]=bits15..12, row1=bits11..8, row2=bits7..4, row3=bits3..0
static const u32 PIECES[7][4] = {
    // I
    { 0x0F00, 0x2222, 0x00F0, 0x4444 },
    // O
    { 0x6600, 0x6600, 0x6600, 0x6600 },
    // T
    { 0x0E40, 0x4C40, 0x4E00, 0x4640 },
    // S
    { 0x06C0, 0x4620, 0x06C0, 0x4620 },
    // Z
    { 0x0C60, 0x2640, 0x0C60, 0x2640 },
    // J
    { 0x08E0, 0x6440, 0x0E20, 0x44C0 },
    // L
    { 0x02E0, 0x4460, 0x0E80, 0xC440 },
};

// Canvas ImageData: bytes are R,G,B,A. In little-endian u32: 0xAABBGGRR
static const u32 PIECE_COLORS[8] = {
    0xFF1A1A2E,  // empty bg
    0xFFFFFF00,  // I - cyan  (R=0,G=255,B=255,A=255) -> 0xFFFFFF00
    0xFF00FFFF,  // O - yellow (R=255,G=255,B=0,A=255) -> 0xFF00FFFF
    0xFF800080,  // T - purple (R=128,G=0,B=128,A=255) -> 0xFF800080
    0xFF008000,  // S - green  (R=0,G=128,B=0,A=255)   -> 0xFF008000
    0xFF0000FF,  // Z - red    (R=255,G=0,B=0,A=255)   -> 0xFF0000FF
    0xFFFF0000,  // J - blue   (R=0,G=0,B=255,A=255)   -> 0xFFFF0000
    0xFF0088FF,  // L - orange (R=255,G=136,B=0,A=255) -> 0xFF0088FF
};

typedef struct {
    u32 framebuffer[SCREEN_W * SCREEN_H];
    u8  board[BOARD_H][BOARD_W];  // 0=empty, 1-7=piece color index

    i32 piece_type;
    i32 piece_x;
    i32 piece_y;
    i32 piece_rot;

    u32 input;
    u32 input_prev;

    f32 drop_timer;
    f32 drop_interval;

    i32 score;
    i32 lines;
    i32 level;
    i32 game_over;

    i32 next_piece;
    u32 rng_state;
} GameState;

static GameState g;

static u32 xorshift32(u32 *s) {
    u32 x = *s;
    x ^= x << 13;
    x ^= x >> 17;
    x ^= x << 5;
    return *s = x;
}

static i32 rand_piece(void) {
    return (i32)(xorshift32(&g.rng_state) % 7);
}

static void fill_rect(i32 x, i32 y, i32 w, i32 h, u32 color) {
    for (i32 row = y; row < y + h; row++) {
        if (row < 0 || row >= SCREEN_H) continue;
        for (i32 col = x; col < x + w; col++) {
            if (col < 0 || col >= SCREEN_W) continue;
            g.framebuffer[row * SCREEN_W + col] = color;
        }
    }
}

static void draw_cell(i32 board_x, i32 board_y, u32 color) {
    i32 px = board_x * CELL_PX;
    i32 py = board_y * CELL_PX;
    fill_rect(px + 1, py + 1, CELL_PX - 2, CELL_PX - 2, color);
}

// Check if piece at (px,py,rot) collides with board or walls
static i32 collides(i32 type, i32 rot, i32 px, i32 py) {
    u32 mask = PIECES[type][rot];
    for (i32 row = 0; row < 4; row++) {
        for (i32 col = 0; col < 4; col++) {
            if (!(mask & (1 << (15 - row*4 - col)))) continue;
            i32 bx = px + col;
            i32 by = py + row;
            if (bx < 0 || bx >= BOARD_W || by >= BOARD_H) return 1;
            if (by >= 0 && g.board[by][bx]) return 1;
        }
    }
    return 0;
}

static void lock_piece(void) {
    u32 mask = PIECES[g.piece_type][g.piece_rot];
    for (i32 row = 0; row < 4; row++) {
        for (i32 col = 0; col < 4; col++) {
            if (!(mask & (1 << (15 - row*4 - col)))) continue;
            i32 bx = g.piece_x + col;
            i32 by = g.piece_y + row;
            if (by >= 0 && by < BOARD_H && bx >= 0 && bx < BOARD_W)
                g.board[by][bx] = (u8)(g.piece_type + 1);
        }
    }
}

static void clear_lines(void) {
    i32 cleared = 0;
    for (i32 row = BOARD_H - 1; row >= 0; row--) {
        i32 full = 1;
        for (i32 col = 0; col < BOARD_W; col++) {
            if (!g.board[row][col]) { full = 0; break; }
        }
        if (!full) continue;
        // shift rows down
        for (i32 r = row; r > 0; r--) {
            for (i32 c = 0; c < BOARD_W; c++)
                g.board[r][c] = g.board[r-1][c];
        }
        for (i32 c = 0; c < BOARD_W; c++) g.board[0][c] = 0;
        row++;  // recheck this row
        cleared++;
    }
    if (cleared == 0) return;
    static const i32 line_points[5] = { 0, 100, 300, 500, 800 };
    if (cleared > 4) cleared = 4;
    g.score += line_points[cleared] * (g.level + 1);
    g.lines += cleared;
    g.level = g.lines / 10;
    // drop interval: starts at 1.0s, min 0.05s
    f32 interval = 1.0f - g.level * 0.09f;
    if (interval < 0.05f) interval = 0.05f;
    g.drop_interval = interval;
}

static void spawn_piece(void) {
    g.piece_type = g.next_piece;
    g.next_piece = rand_piece();
    g.piece_rot  = 0;
    g.piece_x    = 3;
    g.piece_y    = 0;
    g.drop_timer = 0;
    if (collides(g.piece_type, g.piece_rot, g.piece_x, g.piece_y))
        g.game_over = 1;
}

static void render(void) {
    // Clear
    fill_rect(0, 0, SCREEN_W, SCREEN_H, PIECE_COLORS[0]);

    // Board cells
    for (i32 row = 0; row < BOARD_H; row++) {
        for (i32 col = 0; col < BOARD_W; col++) {
            u8 v = g.board[row][col];
            if (v) draw_cell(col, row, PIECE_COLORS[v]);
        }
    }

    // Active piece
    if (!g.game_over) {
        u32 mask = PIECES[g.piece_type][g.piece_rot];
        u32 color = PIECE_COLORS[g.piece_type + 1];
        for (i32 row = 0; row < 4; row++) {
            for (i32 col = 0; col < 4; col++) {
                if (!(mask & (1 << (15 - row*4 - col)))) continue;
                i32 bx = g.piece_x + col;
                i32 by = g.piece_y + row;
                if (by >= 0) draw_cell(bx, by, color);
            }
        }
    }

    // Board border
    i32 bw = BOARD_W * CELL_PX;
    fill_rect(0,  0,      1,      SCREEN_H, 0xFF444444);
    fill_rect(bw, 0,      1,      SCREEN_H, 0xFF444444);
    fill_rect(0,  SCREEN_H - 1, bw, 1,     0xFF444444);

    // Sidebar: next piece preview, score
    i32 sx = BOARD_W * CELL_PX + 8;

    // Next piece label area (draw 4x4 grid of next piece)
    u32 nmask = PIECES[g.next_piece][0];
    u32 ncolor = PIECE_COLORS[g.next_piece + 1];
    for (i32 row = 0; row < 4; row++) {
        for (i32 col = 0; col < 4; col++) {
            i32 px = sx + col * 16;
            i32 py = 8 + row * 16;
            u32 c = (nmask & (1 << (15 - row*4 - col))) ? ncolor : 0xFF222222;
            fill_rect(px + 1, py + 1, 14, 14, c);
        }
    }

    // Game over indicator: dim the board
    if (g.game_over) {
        for (i32 i = 0; i < BOARD_W * CELL_PX * SCREEN_H; i++) {
            i32 x = i % (BOARD_W * CELL_PX);
            i32 y = i / (BOARD_W * CELL_PX);
            u32 c = g.framebuffer[y * SCREEN_W + x];
            // halve each channel
            u32 r = ((c >> 0) & 0xFF) >> 1;
            u32 gg2 = ((c >> 8) & 0xFF) >> 1;
            u32 b = ((c >> 16) & 0xFF) >> 1;
            g.framebuffer[y * SCREEN_W + x] = (0xFF << 24) | (b << 16) | (gg2 << 8) | r;
        }
    }
}

__attribute__((export_name("get_framebuffer")))
u32 *get_framebuffer(void) {
    return g.framebuffer;
}

__attribute__((export_name("set_input")))
void set_input(u32 buttons) {
    g.input = buttons;
}

static void zero_state(void) {
    // manual memset — no libc
    u8 *p = (u8 *)&g;
    u32 n = sizeof(g);
    while (n--) *p++ = 0;
}

__attribute__((export_name("init")))
void init(void) {
    zero_state();
    g.rng_state    = 0xDEADBEEF;
    g.drop_interval = 1.0f;
    g.next_piece   = rand_piece();
    spawn_piece();
}

__attribute__((export_name("get_board_ptr")))
u8 *get_board_ptr(void) {
    return &g.board[0][0];
}

__attribute__((export_name("set_piece_state")))
void set_piece_state(i32 type, i32 x, i32 y, i32 rot,
                     i32 next, i32 score, i32 lines, i32 level, i32 game_over) {
    g.piece_type = type;
    g.piece_x    = x;
    g.piece_y    = y;
    g.piece_rot  = rot;
    g.next_piece = next;
    g.score      = score;
    g.lines      = lines;
    g.level      = level;
    g.game_over  = game_over;
}

__attribute__((export_name("render_frame")))
void render_frame(void) {
    render();
}

__attribute__((export_name("update")))
void update(f32 dt) {
    if (g.game_over) {
        if ((g.input & BTN_RESTART) && !(g.input_prev & BTN_RESTART))
            init();
        render();
        g.input_prev = g.input;
        return;
    }

    u32 pressed = g.input & ~g.input_prev;

    // Horizontal movement
    if (pressed & BTN_LEFT) {
        if (!collides(g.piece_type, g.piece_rot, g.piece_x - 1, g.piece_y))
            g.piece_x--;
    }
    if (pressed & BTN_RIGHT) {
        if (!collides(g.piece_type, g.piece_rot, g.piece_x + 1, g.piece_y))
            g.piece_x++;
    }

    // Rotate
    if (pressed & BTN_ROTATE) {
        i32 nr = (g.piece_rot + 1) % 4;
        if (!collides(g.piece_type, nr, g.piece_x, g.piece_y))
            g.piece_rot = nr;
    }

    // Hard drop
    if (pressed & BTN_DROP) {
        while (!collides(g.piece_type, g.piece_rot, g.piece_x, g.piece_y + 1))
            g.piece_y++;
        lock_piece();
        clear_lines();
        spawn_piece();
        g.input_prev = g.input;
        render();
        return;
    }

    // Soft drop
    f32 effective_interval = g.drop_interval;
    if (g.input & BTN_DOWN) effective_interval *= 0.1f;

    g.drop_timer += dt;
    if (g.drop_timer >= effective_interval) {
        g.drop_timer = 0;
        if (!collides(g.piece_type, g.piece_rot, g.piece_x, g.piece_y + 1)) {
            g.piece_y++;
        } else {
            lock_piece();
            clear_lines();
            spawn_piece();
        }
    }

    render();
    g.input_prev = g.input;
}

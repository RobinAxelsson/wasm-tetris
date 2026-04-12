#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SNAP_DIR="$ROOT/tmp/snapshots"
mkdir -p "$SNAP_DIR"
OUT="$SNAP_DIR/$(date +%Y%m%d_%H%M%S).png"
CDP_PORT="${CDP_PORT:-9222}"

python3 - "$OUT" "$CDP_PORT" <<'PYEOF'
import sys, json, socket, struct, random, base64, urllib.request
from urllib.parse import urlparse

out, port = sys.argv[1], int(sys.argv[2])

pages = json.loads(urllib.request.urlopen(f'http://localhost:{port}/json').read())
if not pages:
    print("error: no open pages", file=sys.stderr); sys.exit(1)

p = urlparse(pages[0]['webSocketDebuggerUrl'])
sock = socket.create_connection((p.hostname, p.port))
key = base64.b64encode(bytes(random.getrandbits(8) for _ in range(16))).decode()
sock.sendall((
    f"GET {p.path} HTTP/1.1\r\nHost: {p.netloc}\r\n"
    "Upgrade: websocket\r\nConnection: Upgrade\r\n"
    f"Sec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n\r\n"
).encode())
buf = b""
while b"\r\n\r\n" not in buf:
    buf += sock.recv(1024)

def ws_send(s, msg):
    data = msg.encode()
    mask = bytes(random.getrandbits(8) for _ in range(4))
    masked = bytes(b ^ mask[i % 4] for i, b in enumerate(data))
    s.sendall(bytes([0x81, len(data) | 0x80]) + mask + masked)

def ws_recv(s):
    def read(n):
        d = b""
        while len(d) < n: d += s.recv(n - len(d))
        return d
    h = read(2)
    length = h[1] & 0x7f
    if length == 126: length = struct.unpack('>H', read(2))[0]
    elif length == 127: length = struct.unpack('>Q', read(8))[0]
    return json.loads(read(length))

ws_send(sock, json.dumps({"id": 1, "method": "Page.captureScreenshot", "params": {"format": "png"}}))
while True:
    msg = ws_recv(sock)
    if msg.get('id') == 1: break

sock.close()
with open(out, 'wb') as f: f.write(base64.b64decode(msg['result']['data']))
print(f"saved: {out}")
PYEOF

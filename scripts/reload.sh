#!/usr/bin/env bash
set -euo pipefail

CDP_PORT="${CDP_PORT:-9222}"

python3 - "$CDP_PORT" <<'PYEOF'
import sys, json, socket, random, base64, urllib.request
from urllib.parse import urlparse

port = int(sys.argv[1])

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

ws_send(sock, json.dumps({"id": 1, "method": "Page.reload"}))
sock.close()
print("reloaded")
PYEOF

#!/usr/bin/env bash
# Usage: ./scripts/send_input.sh restart right left space space down rotate
set -euo pipefail

CDP_PORT="${CDP_PORT:-9222}"

python3 - "$CDP_PORT" "$@" <<'PYEOF'
import sys, json, socket, random, base64, time, urllib.request
from urllib.parse import urlparse

port = int(sys.argv[1])
inputs = sys.argv[2:]

KEYMAP = {
    'left':    {'code': 'ArrowLeft',  'key': 'ArrowLeft',  'keyCode': 37},
    'right':   {'code': 'ArrowRight', 'key': 'ArrowRight', 'keyCode': 39},
    'down':    {'code': 'ArrowDown',  'key': 'ArrowDown',  'keyCode': 40},
    'rotate':  {'code': 'ArrowUp',    'key': 'ArrowUp',    'keyCode': 38},
    'drop':    {'code': 'Space',      'key': ' ',          'keyCode': 32},
    'space':   {'code': 'Space',      'key': ' ',          'keyCode': 32},
    'restart': {'code': 'KeyR',       'key': 'r',          'keyCode': 82},
}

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

msg_id = 0

def ws_send(s, msg):
    global msg_id
    msg_id += 1
    data = msg.encode()
    mask = bytes(random.getrandbits(8) for _ in range(4))
    masked = bytes(b ^ mask[i % 4] for i, b in enumerate(data))
    length = len(data)
    if length < 126:
        header = bytes([0x81, length | 0x80]) + mask
    else:
        header = bytes([0x81, 126 | 0x80]) + length.to_bytes(2, 'big') + mask
    s.sendall(header + masked)

def drain(s):
    s.setblocking(False)
    try:
        while True: s.recv(4096)
    except BlockingIOError:
        pass
    s.setblocking(True)

def press(name):
    k = KEYMAP[name]
    params = {'type': 'keyDown', 'code': k['code'], 'key': k['key'], 'windowsVirtualKeyCode': k['keyCode']}
    ws_send(sock, json.dumps({"id": msg_id, "method": "Input.dispatchKeyEvent", "params": params}))
    drain(sock)
    time.sleep(random.uniform(0.05, 0.12))   # hold duration
    params['type'] = 'keyUp'
    ws_send(sock, json.dumps({"id": msg_id, "method": "Input.dispatchKeyEvent", "params": params}))
    drain(sock)

for name in inputs:
    name = name.lower()
    if name not in KEYMAP:
        print(f"unknown input '{name}', valid: {', '.join(KEYMAP)}", file=sys.stderr)
        sys.exit(1)
    print(f"  {name}")
    press(name)
    time.sleep(random.uniform(0.1, 0.25))    # inter-key gap

sock.close()
print("done")
PYEOF

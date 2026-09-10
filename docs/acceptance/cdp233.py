#!/usr/bin/env python3
"""Minimal CDP driver for TOR-233: pure-stdlib WebSocket, no third-party deps.

Usage:
  cdp233.py eval  <js-file>            -> Runtime.evaluate (awaitPromise), prints result
  cdp233.py shot  <out.png> [full]     -> Page.captureScreenshot
  cdp233.py nav   <url>                -> Page.navigate + wait for load
  cdp233.py info                       -> list targets
"""
import base64, hashlib, json, os, socket, struct, sys, time, urllib.request

PORT = int(os.environ.get("CDP_PORT", "9333"))


def http_json(path):
    with urllib.request.urlopen("http://127.0.0.1:%d%s" % (PORT, path), timeout=10) as r:
        return json.loads(r.read().decode())


class WS:
    def __init__(self, url):
        # ws://127.0.0.1:PORT/devtools/page/XXXX
        rest = url[len("ws://"):]
        hostport, _, path = rest.partition("/")
        host, _, port = hostport.partition(":")
        self.sock = socket.create_connection((host, int(port)), timeout=15)
        self.sock.settimeout(120)
        key = base64.b64encode(os.urandom(16)).decode()
        req = (
            "GET /%s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
            "Sec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n" % (path, hostport, key)
        )
        self.sock.sendall(req.encode())
        buf = b""
        while b"\r\n\r\n" not in buf:
            buf += self.sock.recv(4096)
        accept = base64.b64encode(
            hashlib.sha1((key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").encode()).digest()
        ).decode()
        if accept.encode() not in buf:
            raise RuntimeError("bad ws handshake: %r" % buf[:200])
        self.buf = buf.split(b"\r\n\r\n", 1)[1]
        self.next_id = 0

    def _recv_exact(self, n):
        while len(self.buf) < n:
            chunk = self.sock.recv(65536)
            if not chunk:
                raise RuntimeError("ws closed")
            self.buf += chunk
        out, self.buf = self.buf[:n], self.buf[n:]
        return out

    def send(self, obj):
        payload = json.dumps(obj).encode()
        mask = os.urandom(4)
        n = len(payload)
        header = bytes([0x81])
        if n < 126:
            header += bytes([0x80 | n])
        elif n < 65536:
            header += bytes([0x80 | 126]) + struct.pack(">H", n)
        else:
            header += bytes([0x80 | 127]) + struct.pack(">Q", n)
        masked = bytes(b ^ mask[i % 4] for i, b in enumerate(payload))
        self.sock.sendall(header + mask + masked)

    def recv(self):
        while True:
            b0, b1 = self._recv_exact(2)
            opcode = b0 & 0x0F
            ln = b1 & 0x7F
            if ln == 126:
                ln = struct.unpack(">H", self._recv_exact(2))[0]
            elif ln == 127:
                ln = struct.unpack(">Q", self._recv_exact(8))[0]
            data = self._recv_exact(ln)
            if opcode == 0x8:
                raise RuntimeError("ws close frame")
            if opcode == 0x9:  # ping -> pong
                continue
            if opcode in (0x1, 0x2):
                return json.loads(data.decode())

    def call(self, method, params=None, timeout=110):
        self.next_id += 1
        mid = self.next_id
        self.send({"id": mid, "method": method, "params": params or {}})
        deadline = time.time() + timeout
        while time.time() < deadline:
            msg = self.recv()
            if msg.get("id") == mid:
                if "error" in msg:
                    raise RuntimeError("%s: %s" % (method, msg["error"]))
                return msg.get("result", {})
        raise RuntimeError("timeout waiting for %s" % method)


def page_ws():
    for _ in range(40):
        try:
            targets = [t for t in http_json("/json") if t.get("type") == "page"]
            if targets:
                return WS(targets[0]["webSocketDebuggerUrl"])
        except Exception:
            pass
        time.sleep(0.5)
    raise RuntimeError("no page target on :%d" % PORT)


def main():
    cmd = sys.argv[1]
    if cmd == "info":
        print(json.dumps(http_json("/json"), indent=1))
        return
    ws = page_ws()
    if cmd == "js":
        src = open(sys.argv[2]).read()
        wrapped = "(async () => { %s })()" % src
        r = ws.call("Runtime.evaluate", {
            "expression": wrapped, "awaitPromise": True,
            "returnByValue": True, "timeout": 100000,
        })
        if r.get("exceptionDetails"):
            print("EXCEPTION:", json.dumps(r["exceptionDetails"])[:2000])
            sys.exit(1)
        v = r.get("result", {}).get("value")
        print(v if isinstance(v, str) else json.dumps(v, indent=1, ensure_ascii=False))
    elif cmd == "navlog":
        # navigate with console/exception collection armed BEFORE the load
        ws.call("Runtime.enable")
        ws.call("Log.enable")
        ws.call("Page.enable")
        ws.next_id += 1
        mid = ws.next_id
        ws.send({"id": mid, "method": "Page.navigate", "params": {"url": sys.argv[2]}})
        events = []
        deadline = time.time() + float(os.environ.get("NAV_WAIT", "9"))
        while time.time() < deadline:
            try:
                ws.sock.settimeout(max(0.2, deadline - time.time()))
                msg = ws.recv()
            except Exception:
                break
            m = msg.get("method")
            if m in ("Runtime.consoleAPICalled", "Runtime.exceptionThrown", "Log.entryAdded"):
                events.append({"method": m, "params": json.dumps(msg.get("params"))[:600]})
        ws.sock.settimeout(120)
        print(json.dumps({"events": events, "count": len(events)}, indent=1))
    elif cmd == "nav":
        ws.call("Page.enable")
        ws.call("Page.navigate", {"url": sys.argv[2]})
        time.sleep(float(os.environ.get("NAV_WAIT", "4")))
        print("navigated")
    elif cmd == "shot":
        out = sys.argv[2]
        full = len(sys.argv) > 3 and sys.argv[3] == "full"
        ws.call("Page.enable")
        params = {"format": "png"}
        if full:
            m = ws.call("Page.getLayoutMetrics")
            css = m.get("cssContentSize") or m.get("contentSize")
            params["clip"] = {"x": 0, "y": 0, "width": css["width"],
                              "height": min(css["height"], 30000), "scale": 1}
            params["captureBeyondViewport"] = True
        r = ws.call("Page.captureScreenshot", params)
        open(out, "wb").write(base64.b64decode(r["data"]))
        print("wrote", out, os.path.getsize(out), "bytes")
    else:
        raise SystemExit("unknown cmd %s" % cmd)


main()

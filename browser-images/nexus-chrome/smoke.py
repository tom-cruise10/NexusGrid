import base64
import json
import os
import socket
import sys
import time
from urllib.request import Request, urlopen

version, mode, driver_port, cdp_port, vnc_port = sys.argv[1:]
driver = "http://127.0.0.1:" + driver_port

def call(url, method="GET", data=None):
    body = json.dumps(data).encode() if data is not None else None
    with urlopen(Request(url, data=body, method=method, headers={"Content-Type": "application/json"}), timeout=15) as response:
        return json.load(response)

for attempt in range(30):
    try:
        if call(driver + "/status")["value"]["ready"]:
            break
    except OSError:
        pass
    time.sleep(1)
else:
    raise RuntimeError("ChromeDriver did not become ready")

created = call(driver + "/session", "POST", {"capabilities": {"alwaysMatch": {"browserName": "chrome"}}})["value"]
session = driver + "/session/" + created["sessionId"]
try:
    caps = created["capabilities"]
    assert caps["browserVersion"] == version, caps["browserVersion"]
    assert caps["chrome"]["chromedriverVersion"].split()[0] == version
    call(session + "/url", "POST", {"url": "data:text/html,<title>Nexus Chrome smoke test</title>"})
    assert call(session + "/title")["value"] == "Nexus Chrome smoke test"
    assert call("http://127.0.0.1:" + cdp_port + "/json/protocol").get("domains")
    with socket.create_connection(("127.0.0.1", int(cdp_port)), timeout=5) as bridge:
        key = base64.b64encode(os.urandom(16)).decode()
        bridge.sendall(f"GET / HTTP/1.1\r\nHost: localhost\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n\r\n".encode())
        assert b" 101 " in bridge.makefile("rb").readline(), "CDP upgrade failed"
    if mode == "vnc":
        with socket.create_connection(("127.0.0.1", int(vnc_port)), timeout=5) as vnc:
            assert vnc.makefile("rb").read(12).startswith(b"RFB ")
    print(f"Chrome and ChromeDriver {version}: {mode} session and CDP passed")
finally:
    call(session, "DELETE")

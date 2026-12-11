"""Run a local WebDriver fixture on each browser in the bundle."""
import json
import subprocess
import sys
import time
from urllib.request import Request, urlopen

image = sys.argv[1]

def request(url, host, method="GET", payload=None):
    body = json.dumps(payload).encode() if payload is not None else None
    req = Request(url, data=body, method=method, headers={"Content-Type": "application/json", "Host": host})
    with urlopen(req, timeout=20) as reply:
        return json.load(reply)["value"]

for engine, name in (("chrome", "chrome"), ("firefox", "firefox"), ("edge", "MicrosoftEdge"), ("opera", "opera")):
    result = subprocess.run(["docker", "run", "--rm", "-d", "--cap-add", "SYS_ADMIN", "--shm-size", "256m",
                             "-p", "127.0.0.1::4444", "-e", f"NEXUS_BROWSER={engine}", image],
                            check=True, capture_output=True, text=True)
    container = result.stdout.strip()
    try:
        address = subprocess.check_output(["docker", "port", container, "4444/tcp"], text=True).strip()
        base = "http://" + address
        hostname = subprocess.check_output(
            ["docker", "inspect", "--format", "{{.Config.Hostname}}", container], text=True
        ).strip()
        host = hostname + ":4444"
        for _ in range(20):
            try:
                if request(base + "/status", host)["ready"]:
                    break
            except OSError:
                pass
            time.sleep(1)
        else:
            raise RuntimeError(f"{engine} driver did not become ready")
        created = request(base + "/session", host, "POST", {"capabilities": {"alwaysMatch": {"browserName": name}}})
        session = base + "/session/" + created["sessionId"]
        try:
            assert created["capabilities"]["browserName"].lower() == name.lower()
            request(session + "/url", host, "POST", {"url": "data:text/html,<title>Nexus bundle smoke test</title>"})
            assert request(session + "/title", host) == "Nexus bundle smoke test"
            print(f"{engine}: {created['capabilities']['browserVersion']} passed", flush=True)
        finally:
            request(session, host, "DELETE")
    except Exception:
        subprocess.run(["docker", "logs", "--tail", "25", container], check=False)
        raise
    finally:
        subprocess.run(["docker", "stop", "-t", "3", container], check=False, stdout=subprocess.DEVNULL)

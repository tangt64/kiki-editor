"""One-use loopback rehearsal. No public DNS, real accounts or production certificates."""
import concurrent.futures
import http.client
import json
import os
from pathlib import Path
import secrets
import socket
import ssl
import subprocess
import tempfile
import time

host = "editor.dustbox.kr"
origin = "https://" + host
name = "kiki-qa-" + secrets.token_hex(6)
password = secrets.token_urlsafe(22)
root = Path(__file__).resolve().parent
nginx = "docker.io/library/nginx:1.29-alpine"


def port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


class LocalTLS(http.client.HTTPSConnection):
    def connect(self):
        raw = socket.create_connection(("127.0.0.1", self.port), timeout=15)
        self.sock = self._context.wrap_socket(raw, server_hostname=host)


def send(path, body=None, key="login", site=origin, status=200, authority=host):
    client = LocalTLS(host, tls_port, context=tls)
    try:
        client.request("POST" if body is not None else "GET", "/" + path,
                       json.dumps(body) if body is not None else None,
                       {"Host": authority, "X-Kiki": key, "Origin": site,
                        "Content-Type": "application/json"})
        r = client.getresponse()
        data = r.read()
        assert r.status == status, (path, r.status, status)
        if status == 200:
            return data if body is None else json.loads(data)
    finally:
        client.close()


def script(*args, **kwargs):
    subprocess.run(["bash", "dustbox.sh" if os.environ.get("KIKI_DUSTBOX_TEST") else "preview.sh", *args], cwd=root, env=env,
                   check=True, text=True, **kwargs)


def state(_):
    start = time.monotonic()
    result = send("api", {"Action": "state"}, key)
    assert result["Beta"] and not result["PreviewRun"]
    return time.monotonic() - start


with tempfile.TemporaryDirectory(prefix="kiki-qa-") as folder:
    tmp = Path(folder)
    backend, tls_port = port(), port()
    while tls_port == backend:
        tls_port = port()
    env = dict(os.environ, KIKI_DATA=str(tmp / "data"), KIKI_NAME=name,
               KIKI_MANUAL_HEALTH="1", KIKI_FRONT="local-test", KIKI_PORT=str(backend))
    cert = tmp / "cert"
    cert.mkdir()
    subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes",
                    "-days", "1", "-subj", "/CN=" + host, "-addext",
                    "subjectAltName=DNS:" + host, "-keyout", "privkey.pem",
                    "-out", "fullchain.pem"], cwd=cert, check=True, stderr=subprocess.PIPE)
    tls = ssl.create_default_context(cafile=str(cert / "fullchain.pem"))
    conf = (root / "preview.nginx.conf").read_text()
    conf = conf.replace("listen 443 ssl;", f"listen 127.0.0.1:{tls_port} ssl;")
    conf = conf.replace("127.0.0.1:8191", f"127.0.0.1:{backend}")
    conf = conf.replace("/etc/letsencrypt/live/" + host, "/cert")
    (cert / "nginx.conf").write_text("events {}\nhttp {\n" + conf + "\n}\n")
    try:
        script("admin", "add", "tester", input=password + "\n")
        script("run")
        subprocess.run(["podman", "run", "-d", "--pull=never", "--name", name + "-tls",
                        "--network=host", "-v", str(cert) + ":/cert:ro,Z",
                        "--entrypoint", "nginx", nginx, "-c", "/cert/nginx.conf",
                        "-g", "daemon off;"], check=True)
        for i in range(50):
            try:
                assert b"data-beta" in send("")
                break
            except ConnectionRefusedError:
                if i == 49:
                    raise
                time.sleep(.1)
        send("", authority="other.invalid", status=421)
        send("terminal", status=404)
        send("api", {}, status=401)
        send("login", {}, site="https://other.invalid", status=403)
        login = dict(User="tester", Password=password, Project="demo")
        key = send("login", login)["Key"]
        send("api", {"Action": "play"}, key, status=403)
        send("api", {"Action": "build"}, key, status=403)
        with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
            times = sorted(pool.map(state, range(32)))
        print("32 TLS state requests, 8 threads, p95 %.1f ms" % (times[30] * 1000))
        source = next((tmp / "data/admin/workspaces").glob("*/stars.py"))
        base = source.read_text()
        change = dict(Path="stars.py", Base=base, Text="print(41)\n")
        for i, action in enumerate(["edit", "decide", "final", "approve"]):
            assert source.read_text() == base
            cmd = dict(Action=action, Version=i)
            if i == 0:
                cmd["Changes"] = [change]
            if i == 1:
                cmd["Choice"] = "keep"
            send("api", cmd, key)
        assert source.read_text() == change["Text"]
        assert list((tmp / "data/private").rglob("approvals.jsonl"))
        script("stop")
        script("run")
        send("api", {"Action": "state"}, key, status=401)
        key = send("login", login)["Key"]
        assert send("api", {"Action": "read", "Path": "stars.py"}, key)["Base"] == change["Text"]
        script("admin", "disable", "tester")
        send("api", {"Action": "state"}, key, status=401)
        print("PASS TLS, authentication, origin, permissions, review, persistence, revocation")
    finally:
        subprocess.run(["podman", "rm", "-f", "--ignore", name + "-tls", name + "-relay", name], check=True)

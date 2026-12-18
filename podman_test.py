"""Run after bash podman.sh build in a rootless Linux Podman environment."""
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import tempfile
import urllib.error
import urllib.request

root = Path(__file__).resolve().parent
password = secrets.token_hex(20)
name = "kiki-test-" + secrets.token_hex(6)


def script(command, **options):
    subprocess.run(["bash", "podman.sh", command], cwd=root, env=env,
                   check=True, text=True, **options)


def post(path, data, key="login", origin=None):
    headers = {"Host": public.split("://")[1], "Origin": origin or public,
               "Content-Type": "application/json", "X-Kiki": key}
    req = urllib.request.Request(local + path, json.dumps(data).encode(), headers)
    with client.open(req, timeout=10) as response:
        return json.load(response)


def verify(restart):
    try:
        script("run")
        script("check")
        try:
            post("/identity", {}, origin="https://wrong.invalid")
        except urllib.error.HTTPError as exc:
            assert exc.code == 403
        else:
            raise AssertionError("wrong origin accepted")
        key = post("/login", {"User": "demo", "Password": password, "Project": "demo"})["Key"]
        file = Path(data, "projects/demo/example.txt")
        base = post("/api", {"Action": "read", "Path": "example.txt"}, key)["Base"]
        if restart:
            assert base == "Saved in Podman\n"
            assert list(Path(data, "private").rglob("approvals.jsonl"))
            return
        assert base == "Hello KIKI\n"
        change = {"Path": "example.txt", "Base": base, "Text": "Saved in Podman\n"}
        for i, action in enumerate(["edit", "decide", "final", "approve"]):
            assert file.read_text() == base
            cmd = {"Action": action, "Version": i}
            if action == "edit":
                cmd["Changes"] = [change]
            if action == "decide":
                cmd["Choice"] = "keep"
            post("/api", cmd, key)
        assert file.read_text() == change["Text"]
    finally:
        subprocess.run(["podman", "rm", "-f", "--ignore", name], check=True)


client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
with tempfile.TemporaryDirectory(prefix="kiki-podman-") as data:
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = str(sock.getsockname()[1])
    local = "http://127.0.0.1:" + port
    env = dict(os.environ, KIKI_DATA=data, KIKI_NAME=name, KIKI_PORT=port)
    env.pop("KIKI_MODEL_SECRET", None)
    env.pop("KIKI_PUBLIC_ORIGIN", None)
    script("init", input=password + "\n")
    public = local
    verify(False)
    public = env["KIKI_PUBLIC_ORIGIN"] = "https://editor.example.test"
    verify(True)
    print("PASS login, origin, approval, persistent workspace and audit log")

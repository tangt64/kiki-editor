"""Smoke-test the exact Linux tarball from the workspace under Linux or WSL."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import urllib.request

archive = Path(sys.argv[1]).resolve()
expected = (archive.with_name(archive.name.replace("linux-amd64.tar.gz", "SHA256SUMS.txt"))
            .read_text().splitlines())
assert f"{hashlib.sha256(archive.read_bytes()).hexdigest()}  {archive.name}" in expected
root = Path(".cache")
root.mkdir(exist_ok=True)
with tempfile.TemporaryDirectory(dir=root) as work:
    folder = Path(work).resolve()
    with tarfile.open(archive) as tar:
        assert set(tar.getnames()) == {"kiki","example.txt","README.md","README.en.md","TERMINAL_LAB.md","web/portal-launcher.mjs"}
        for member in tar:
            assert member.isfile()
            target = folder / member.name
            target.parent.mkdir(exist_ok=True)
            target.write_bytes(tar.extractfile(member).read())
            target.chmod(member.mode)
        assert tar.getmember("kiki").mode == 0o755
    version = subprocess.check_output(["./kiki","-version"],cwd=folder,text=True).strip()
    assert version.split()[-1] in archive.name
    env = {k:v for k,v in os.environ.items() if not k.startswith("KIKI_")}
    env["KIKI_CONFIG_HOME"] = str(folder / ".user")
    with subprocess.Popen(["./kiki","-gui","example.txt"],cwd=folder,env=env,
                          stdout=subprocess.PIPE,text=True) as editor:
        try:
            url, key = editor.stdout.readline().strip().split("#")
            opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
            assert opener.open(url, timeout=5).status == 200
            def call(action, **data):
                req = urllib.request.Request(url+"api", json.dumps(dict(data,Action=action)).encode(), {"X-Kiki":key})
                with opener.open(req,timeout=5) as reply:
                    return json.load(reply)
            p = folder / "example.txt"
            base = p.read_bytes().decode()
            assert call("state")["Files"] == ["example.txt"]
            text = base.replace("Hello","Preview")
            candidate = call("edit", Changes=[dict(Path=p.name,Base=base,Text=text)])
            assert p.read_bytes().decode() == base
            call("reject",Version=candidate["Version"])
            assert p.read_bytes().decode() == base
        finally:
            editor.terminate()
            editor.wait(10)
    print("PASS Linux amd64 package, version, local API, review and discard")

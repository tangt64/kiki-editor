"""Run as an unprivileged Linux user with a dedicated input directory and rootless Podman."""
import json
import os
from pathlib import Path
import re
import selectors
import stat
import subprocess
import time

# No host files, network, inherited credentials or expected answers enter the container.
HARNESS = r"""
import json, sys, contextlib, os
job = json.load(sys.stdin)
out = []
scope = {"__name__":"candidate"}
with open(os.devnull, "w") as null, contextlib.redirect_stdout(null):
    exec(compile(job["Code"], "candidate.py", "exec"), scope)
    for case in job["Calls"]:
        out.append(scope[case["Function"]](*case["Args"]))
print(json.dumps(out, allow_nan=False, separators=(",",":")))
"""
SUITE = r"""
import contextlib, json, os, pathlib, re, sys, traceback, unittest

root = pathlib.Path("/suite")
job = json.load(sys.stdin)
files = job["Files"]
if not isinstance(files, dict) or not 1 <= len(files) <= 16:
    raise ValueError("Invalid file count")
for name, source in files.items():
    if len(name) > 200 or not re.fullmatch(r"([A-Za-z_][A-Za-z0-9_]*/)*[A-Za-z_][A-Za-z0-9_]*\.py", name):
        raise ValueError("Invalid module path")
    path = root / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(source, encoding="utf-8")

def location(err):
    error = err[1]
    frames = [(t.filename, t.lineno) for t in traceback.extract_tb(err[2])]
    if isinstance(error, SyntaxError):
        frames.append((error.filename, error.lineno))
    for path, line in reversed(frames):
        if path and path.startswith("/suite/") and path[7:] in files and line:
            return path[7:], line
    return "", 0

class Results(unittest.TestResult):
    def __init__(self):
        super().__init__()
        self.rows = {}
        self.groups = 0

    def startTest(self, test):
        super().startTest(test)
        if self.testsRun > 64:
            raise ValueError("Test limit exceeded")

    def row(self, test, status, err=None):
        name = test.id()
        if not re.fullmatch(r"[A-Za-z0-9_]+(\.[A-Za-z0-9_]+){1,15}", name):
            self.groups += 1
            name = f"unittest.setup_{self.groups}"
        path, line = location(err) if err else ("", 0)
        self.rows[name] = {"Name": name, "Status": status, "Path": path, "Line": line}

    def addSuccess(self, test):
        self.row(test, "pass")

    def addFailure(self, test, err):
        self.row(test, "fail", err)

    def addError(self, test, err):
        self.row(test, "fail", err)

    def addSkip(self, test, reason):
        self.row(test, "skip")

    def addExpectedFailure(self, test, err):
        self.row(test, "skip")

    def addUnexpectedSuccess(self, test):
        self.row(test, "fail")

    def addSubTest(self, test, subtest, err):
        if err:
            self.row(test, "fail", err)

sys.path.insert(0, str(root))
results = Results()
with open(os.devnull, "w") as null, contextlib.redirect_stdout(null), contextlib.redirect_stderr(null):
    names = [p[:-3].replace("/", ".") for p in sorted(files) if pathlib.Path(p).name.startswith("test_")]
    unittest.defaultTestLoader.loadTestsFromNames(names).run(results)
print(json.dumps(list(results.rows.values()), separators=(",", ":")))
"""

queue = Path(os.environ["KIKI_PYTHON_QUEUE"])
image = os.environ["KIKI_PYTHON_IMAGE"]
if not re.fullmatch(r"[0-9a-f]{64}",image):
    raise ValueError("A pinned local image ID is required")
os.umask(0o007)

def isolated(data):
    suite = "Files" in json.loads(data)
    mounts = ["--tmpfs=/suite:rw,noexec,nosuid,nodev,size=4m,mode=1777"] if suite else []
    cmd = ["podman","run","--rm","--pull=never","-i","--network=none",
           "--user=65534:65534","--read-only","--read-only-tmpfs=false",
           "--cap-drop=all","--security-opt=no-new-privileges","--pids-limit=16",
           "--ulimit=cpu=3:3","--ulimit=nofile=64:64","--ulimit=fsize=131072:131072",
           "--memory=128m","--memory-swap=128m",
           "--timeout=8","--log-driver=none",*mounts,image,"python3","-I","-B","-S","-c",SUITE if suite else HARNESS]
    # Limit file size inside the sandbox, never on Podman's own database.
    # Stop reading at the protocol limit even for raw writes to fd 1.
    import tempfile
    raw = bytearray()
    deadline = time.monotonic() + 18
    with tempfile.TemporaryFile() as request, selectors.DefaultSelector() as events:
        request.write(data)
        request.seek(0)
        with subprocess.Popen(cmd, stdin=request, stdout=subprocess.PIPE,
                              stderr=subprocess.DEVNULL) as process:
            try:
                events.register(process.stdout, selectors.EVENT_READ)
                while True:
                    remaining = deadline - time.monotonic()
                    if remaining <= 0 or not events.select(remaining):
                        return {"Error":"timeout"}
                    block = os.read(process.stdout.fileno(), 32769-len(raw))
                    if not block:
                        break
                    raw.extend(block)
                    if len(raw)>32768:
                        return {"Error":"output"}
                rc = process.wait(timeout=max(0, deadline-time.monotonic()))
            except subprocess.TimeoutExpired:
                return {"Error":"timeout"}
            finally:
                if process.poll() is None:
                    process.kill()
            if rc:
                return {"Error":"environment" if rc in (125,126,127) else "execution"}
    values = json.loads(raw)
    if not isinstance(values,list):
        return {"Error":"output"}
    return {"Tests" if suite else "Values":values}

def serve(request):
    fd = os.open(request,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK)
    with os.fdopen(fd,"rb") as stream:
        meta=os.fstat(fd)
        if not stat.S_ISREG(meta.st_mode) or meta.st_nlink!=1 or meta.st_size>524288:
            return
        data=stream.read(524289)
    request.unlink(missing_ok=True)
    if len(data)>524288 or time.time()-meta.st_mtime>12:
        return
    try:
        result=isolated(data)
        text=json.dumps(result,allow_nan=False)
    except (ValueError,RecursionError,OverflowError,TypeError):
        text='{"Error":"output"}'
    tmp=request.with_suffix(".tmp")
    with tmp.open("x") as f:
        f.write(text)
    tmp.replace(request.with_suffix(".out"))

while True:
    for item in queue.iterdir():
        if not re.fullmatch(r"[0-9a-f]{32}\.(in|out|tmp|new)",item.name):
            continue
        try:
            if time.time()-item.lstat().st_mtime>60:
                item.unlink(missing_ok=True)
            elif item.suffix==".in":
                serve(item)
        except OSError:
            time.sleep(0.1)
    time.sleep(0.15)

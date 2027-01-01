"""Run as an unprivileged Linux user with a dedicated input directory and rootless Podman."""
import hashlib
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
import contextlib, hashlib, json, os, pathlib, re, sys, traceback, unittest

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
        self.rows[name] = {"ID": self.ids[report.nodeid], "Name": name, "Status": status, "Path": path, "Line": line}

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


test_paths = [p for p in sorted(files) if pathlib.Path(p).name.startswith("test_") or p.endswith("_test.py")]

def run_pytest():
    import importlib.metadata
    import sysconfig

    if "LockedPackages" in job:
        roots = sorted({sysconfig.get_path("purelib"), sysconfig.get_path("platlib")})
        installed = {}
        for dist in importlib.metadata.distributions(path=roots):
            name = re.sub(r"[-_.]+", "-", dist.metadata["Name"].lower())
            if name in installed:
                return {"Error":"profile"}
            installed[name] = dist.version
        if installed != job["LockedPackages"]:
            return {"Error":"profile"}

    # Keep isolated startup and load only libraries installed into the pinned image.
    sys.path.append(sysconfig.get_path("purelib"))
    import pytest

    class Reports:
        names = {}
        rows = {}
        catalog = []
        ids = {}

        def pytest_collection_modifyitems(self, config, items):
            if len(items) > 64:
                pytest.exit("Test limit exceeded", returncode=4)
            used = set()
            for number, item in enumerate(items, 1):
                parts = item.nodeid.split("::")
                parts[0] = parts[0].removesuffix(".py").replace("/", ".")
                name = ".".join(parts)
                if "[" in name:
                    name = name.split("[", 1)[0] + f"__case_{number}"
                if len(name) > 256 or name in used or not re.fullmatch(r"[A-Za-z0-9_]+(\.[A-Za-z0-9_]+){1,15}", name):
                    name = f"pytest.case_{number}"
                used.add(name)
                self.names[item.nodeid] = name
                ident = hashlib.sha256(item.nodeid.encode()).hexdigest()[:32]
                self.ids[item.nodeid] = ident
                path, lineno, _ = item.location
                path = str(path).removeprefix("/suite/")
                self.catalog.append({"ID": ident, "Name": name, "Path": path, "Line": lineno + 1 if lineno is not None else 1})
            if job.get("Selected"):
                selected_ids = set(job["Selected"])
                selected = [i for i in items if self.ids[i.nodeid] in selected_ids]
                if len(selected) != len(selected_ids):
                    pytest.exit("Selected tests changed", returncode=4)
                config.hook.pytest_deselected(items=[i for i in items if self.ids[i.nodeid] not in selected_ids])
                items[:] = selected

        def pytest_runtest_logreport(self, report):
            name = self.names.get(report.nodeid)
            if not name or (report.when != "call" and report.passed):
                return
            path = ""
            line = 0
            if report.failed:
                crash = getattr(report.longrepr, "reprcrash", None)
                if crash:
                    rel = str(crash.path).removeprefix("/suite/")
                    if rel in files:
                        path, line = rel, crash.lineno
                if not path and report.location[0] in files and report.location[1] is not None:
                    path, line = report.location[0], report.location[1] + 1
            if self.rows.get(name, {}).get("Status") != "fail":
                status = "fail" if report.failed else "skip" if report.skipped else "pass"
                self.rows[name] = {"ID": self.ids[report.nodeid], "Name": name, "Status": status, "Path": path, "Line": line}

    sys.path.insert(0, str(root))
    os.environ["PYTEST_DISABLE_PLUGIN_AUTOLOAD"] = "1"
    os.chdir(root)
    reports = Reports()
    options = ["--collect-only"] if job.get("Collect") else []
    code = pytest.main(["-q", "-c", "/dev/null", "--rootdir", str(root), "--confcutdir", str(root),
                        "-p", "no:cacheprovider", *options, *test_paths], plugins=[reports])
    if job.get("Collect"):
        return reports.catalog if code == 0 else []
    return list(reports.rows.values()) if code in (0, 1) else []

with open(os.devnull, "w") as null, contextlib.redirect_stdout(null), contextlib.redirect_stderr(null):
    if job.get("Runner") == "pytest":
        rows = run_pytest()
    else:
        sys.path.insert(0, str(root))
        results = Results()
        names = [p[:-3].replace("/", ".") for p in test_paths]
        unittest.defaultTestLoader.loadTestsFromNames(names).run(results)
        rows = list(results.rows.values())
print(json.dumps(rows, separators=(",", ":")))
"""

queue = Path(os.environ["KIKI_PYTHON_QUEUE"])
image = os.environ["KIKI_PYTHON_IMAGE"]
pytest_image = os.environ.get("KIKI_PYTEST_IMAGE", "")
profile_file = os.environ.get("KIKI_PYTEST_PROFILES", "")
if not re.fullmatch(r"[0-9a-f]{64}", image) or (pytest_image and not re.fullmatch(r"[0-9a-f]{64}", pytest_image)):
    raise ValueError("A pinned local image ID is required")
os.umask(0o007)

def isolated(data):
    request = json.loads(data)
    suite = "Files" in request
    runner = request.get("Runner", "unittest")
    if runner not in ("unittest", "pytest") or (not suite and runner == "pytest"):
        return {"Error": "execution"}
    selected_image = pytest_image if runner == "pytest" else image
    if request.get("Profile"):
        if runner != "pytest" or not os.path.isabs(profile_file):
            return {"Error":"profile"}
        try:
            with open(profile_file, "rb") as profiles:
                raw_profiles = profiles.read(65537)
            if len(raw_profiles) > 65536:
                return {"Error":"profile"}
            profile = json.loads(raw_profiles)[request["Profile"]]
            selected_image = profile["Image"]
            packages = profile["Packages"]
            if not re.fullmatch(r"[a-f0-9]{64}", selected_image) or not 1 <= len(packages) <= 128:
                return {"Error":"profile"}
            lock = selected_image + "\n" + "".join(f"{k}=={packages[k]}\n" for k in sorted(packages))
            if hashlib.sha256(lock.encode()).hexdigest() != request.get("ProfileDigest"):
                return {"Error":"profile"}
            request["LockedPackages"] = packages
        except (OSError, ValueError, KeyError, TypeError):
            return {"Error":"profile"}
        data = json.dumps(request, ensure_ascii=False).encode()
    if not selected_image:
        return {"Error": "pytest_unavailable"}
    mounts = ["--tmpfs=/suite:rw,noexec,nosuid,nodev,size=4m,mode=1777"] if suite else []
    if runner == "pytest":
        mounts.append("--tmpfs=/tmp:rw,noexec,nosuid,nodev,size=4m,mode=1777")
    cmd = ["podman","run","--rm","--pull=never","-i","--network=none",
           "--user=65534:65534","--read-only","--read-only-tmpfs=false",
           "--cap-drop=all","--security-opt=no-new-privileges","--pids-limit=16",
           "--ulimit=cpu=3:3","--ulimit=nofile=64:64","--ulimit=fsize=131072:131072",
           "--memory=128m","--memory-swap=128m",
           "--timeout=8","--log-driver=none",*mounts,selected_image,"python3","-I","-B","-S","-c",SUITE if suite else HARNESS]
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
    if values == {"Error":"profile"}:
        return values
    if not isinstance(values,list):
        return {"Error":"output"}
    return {"Tests" if suite else "Values":values, "Image":selected_image}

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

#!/usr/bin/env python3
"""Measure disposable light/full HopAxis installations. See docs/idle-resources.md."""
import argparse
from collections import Counter
import contextlib
import gzip
import hashlib
import http.client
import json
import os
from pathlib import Path
import platform
import re
import secrets
import socket
import ssl
import statistics
import subprocess
import sys
import tempfile
import time


HOST = "127.0.0.1"
WORK = Path(__file__).resolve().parents[1] / "bin/next/test-35"


def emit(kind, **values):
    print(json.dumps(dict(event=kind, **values), ensure_ascii=False), flush=True)


@contextlib.contextmanager
def process(binary, root, role, *args, **env):
    # No inherited controller, database, proxy, driver search path or update settings.
    with (root / f"{role}.log").open("wb") as log:
        child = subprocess.Popen(
            [binary, role, "--data", root / role, *args], cwd=root,
            start_new_session=True, stdin=subprocess.DEVNULL, stdout=log, stderr=log,
            env=dict(PATH=str(root), HOME=str(root), TMPDIR=str(root), GOMAXPROCS="2", **env),
        )
        try:
            yield child
        finally:
            if child.poll() is None:
                child.terminate()
                try:
                    child.wait(timeout=15)
                except subprocess.TimeoutExpired:
                    child.kill()
                    child.wait()
                    raise
            if child.returncode:
                raise RuntimeError(f"{role} exited with {child.returncode}")


def until(check):
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        value = check()
        if value:
            return value
        time.sleep(.2)
    raise TimeoutError(check.__name__)


class Admin:
    """Set up the test Node with the controller's own CA and a short-lived cookie."""

    def __init__(self, case):
        self.case = case
        tls = ssl.create_default_context(cafile=case.root / "controller/controller-ca.pem")
        self.conn = http.client.HTTPSConnection(HOST, case.port, context=tls, timeout=10)
        self.headers = {"Content-Type": "application/json"}

    def call(self, path, body=None):
        self.case.check()
        self.conn.request("GET" if body is None else "POST", "/api/v2/" + path,
                          None if body is None else json.dumps(body), self.headers)
        resp = self.conn.getresponse()
        if resp.status != 200:
            raise RuntimeError(f"{path}: HTTP {resp.status}")
        if path == "login":
            self.headers["Cookie"] = resp.getheader("Set-Cookie").split(";")[0]
        return json.loads(resp.read())

    def apply(self, revision, catalog):
        plan = self.call("plans", {"revision": revision, "catalog": catalog})
        job = self.call(f"plans/{plan['id']}/apply", {})["job"]

        def finished():
            status = self.call("jobs/" + job["id"])["status"]
            return status if status in ("failed", "succeeded") else None

        assert until(finished) == "succeeded", self.case.name


class Case:
    def __init__(self, stack, work, binary, profile, node):
        self.name = profile + ("-node" if node else "-empty")
        self.root = root = work / self.name
        root.mkdir()
        self.password = secrets.token_urlsafe(24)
        self.roles = {}

        def start(role, *args, **env):
            proc = stack.enter_context(process(binary, root, role, *args, **env))
            self.roles[role] = proc

        initial = root / "initial-password"
        initial.write_text(self.password)
        initial.chmod(0o600)
        start("controller", "--profile", profile, "--listen", HOST + ":0",
              HOPAXIS_ADMIN_PASSWORD_FILE=str(initial.resolve()), HOPAXIS_UNATTENDED_SETUP="1")

        def listen_port():
            self.check()
            # The kernel assigns the port. Never connect to a pre-existing server.
            return re.search(rb"Controller https://127\.0\.0\.1:(\d+) ",
                             (root / "controller.log").read_bytes())

        self.port = int(until(listen_port)[1])
        self.origin = f"https://{HOST}:{self.port}"
        if not node:
            return

        # The only target is a socket we own. No business traffic during sampling.
        target = stack.enter_context(socket.socket())
        target.bind((HOST, 0))
        target.listen()
        admin = Admin(self)
        with contextlib.closing(admin.conn), socket.socket() as reserved:
            reserved.bind((HOST, 0))
            port = reserved.getsockname()[1]
            catalog = {"nodes": [{"id": "a", "address": HOST, "bind": HOST, "pool": str(port)}]}
            admin.call("login", {"password": self.password})
            pin = admin.call("state")["fingerprint"]
            admin.apply(0, catalog)
            token = root / "enrollment"
            token.write_text(admin.call("nodes/a/enroll", {})["token"])
            start("node", "--controller", self.origin, "--id", "a",
                  "--fingerprint", pin, "--token-file", token)
            until(lambda: admin.call("state")["nodes"][0]["online"])
            token.unlink(missing_ok=True)
            catalog.update(
                templates=[dict(id="t", protocol="tcp", driver="native", paths=[{"entry": "a"}],
                                allow=[HOST])],
                services=[dict(id="s", template_id="t", target=f"{HOST}:{target.getsockname()[1]}",
                               port=port)],
            )
            reserved.close()
            admin.apply(1, catalog)
            admin.call("logout", {})

    def check(self):
        for role, proc in self.roles.items():
            if proc.poll() is not None:
                raise RuntimeError(f"{self.name} {role} stopped")


def resources(proc):
    # Include all members of the dedicated process group (Linux: session).
    # ps TIME on Linux lacks fractions, so use user+system ticks from procfs.
    mac = sys.platform == "darwin"
    output = subprocess.check_output(
        ["/bin/ps", "-g" if mac else "-s", str(proc.pid), "-o", "pid=,rss=,time="],
        env={"LC_ALL": "C"}, text=True)
    members = {}
    for line in output.splitlines():
        pid, rss, duration = line.split()
        if mac:
            cpu = 0
            for part in duration.split(":"):
                cpu = 60 * cpu + float(part)
        else:
            fields = Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()
            cpu = (int(fields[11]) + int(fields[12])) / os.sysconf("SC_CLK_TCK")
        members[int(pid)] = (int(rss), cpu)
    assert proc.pid in members
    return (sorted(members), sum(v[0] for v in members.values()), sum(v[1] for v in members.values()))


def disk(root):
    files = {str(p.relative_to(root)): p.stat() for p in root.rglob("*") if p.is_file()}
    sizes = {name: stat.st_size for name, stat in files.items()}
    return dict(bytes=sum(sizes.values()), allocated=sum(s.st_blocks * 512 for s in files.values()),
                files=sizes)


def measure(cases, seconds):
    samples = {case: [] for case in cases}
    deadline = None
    while True:
        tick = time.monotonic()
        for case in cases:
            case.check()
            roles = {name: resources(proc) for name, proc in case.roles.items()}
            samples[case].append((time.monotonic(), roles, disk(case.root)))
        if deadline is None:
            deadline = time.monotonic() + seconds
        if tick >= deadline:
            break
        time.sleep(max(0, min(tick + 5, deadline) - time.monotonic()))
    for case, rows in samples.items():
        first, last = rows[0], rows[-1]
        elapsed = last[0] - first[0]
        steady = [roles for t, roles, _ in rows if t >= first[0] + elapsed / 2]
        data = {}
        for key in case.roles:
            if any(roles[key][0] != first[1][key][0] for _, roles, _ in rows):
                raise RuntimeError(f"{case.name} {key} process set changed")
        for role in [*case.roles, "total"]:
            keys = [role] if role != "total" else list(case.roles)
            cpu = sum(last[1][k][2] - first[1][k][2] for k in keys)
            data[role] = dict(
                processes=sum(len(first[1][k][0]) for k in keys),
                cpu_seconds=round(cpu, 4), cpu_pct=round(cpu * 100 / elapsed, 4),
                rss_kib=statistics.median(sum(r[k][1] for k in keys) for r in steady),
                peak_kib=max(sum(r[k][1] for k in keys) for _, r, _ in rows),
            )
        emit("idle", case=case.name, seconds=round(elapsed, 3), samples=len(rows),
             **data, initial=first[2], final=last[2], growth=last[2]["bytes"] - first[2]["bytes"],
             peak_bytes=max(row[2]["bytes"] for row in rows))


STATE = "/api/v2/state"


def traffic(case, phase, requests):
    sizes, groups, static = Counter(), Counter(), Counter()
    modes = Counter()
    for req in requests:
        path = req.url.removeprefix(case.origin)
        resp = req.response()
        if not resp.ok:
            assert phase in ("home", "portal_home") and (
                (path in (STATE, "/api/v2/portal/state") and resp.status == 401)
                or (path == "/api/v2/public/theme" and resp.status == 404)
            ), (path, resp.status)
        body = resp.body()
        size = req.sizes()
        sizes.update(size)
        if path.startswith("/api/"):
            groups[path] += len(body)
        else:
            groups[Path(path).suffix or ".html"] += len(body)
            static[path] += len(body)
            sizes["static_gzip6"] += len(gzip.compress(body, compresslevel=6, mtime=0))
        if path == STATE and resp.ok:
            modes[json.loads(body).get("refresh", {}).get("mode", "legacy")] += 1
    http_bytes = sum(sizes[k] for k in ("requestBodySize", "requestHeadersSize",
                                      "responseBodySize", "responseHeadersSize"))
    emit(phase, case=case.name, requests=len(requests), body_bytes=sum(groups.values()),
         http_bytes=http_bytes,
         groups=groups, **sizes, modes=modes, largest=static.most_common(6))


class Capture:
    def __init__(self, browser, case):
        self.case = case
        self.errors = []
        self.requests = []
        self.page = page = browser.new_page(
            ignore_https_errors=True, locale="zh-CN", service_workers="block")
        page.set_default_timeout(12000)

        def local(route):
            if route.request.url.startswith(case.origin + "/"):
                return route.continue_()
            self.errors.append("non-local request")
            route.abort()

        page.route("**/*", local)
        page.on("requestfinished", lambda req: self.requests.append(req))
        page.on("requestfailed", lambda req: self.errors.append(req.failure))
        page.on("pageerror", lambda exc: self.errors.append(str(exc)))


def portal_test(browser, case):
    # Run after the admin measurements so that creating the customer does
    # not influence idle disk growth or dashboard refreshes.
    admin = Admin(case)
    with contextlib.closing(admin.conn):
        if case.name.startswith("light"):
            admin.conn.request("GET", "/portal")
            status = admin.conn.getresponse().status
            assert status == 404
            emit("portal_disabled", case=case.name, status=status)
            return
        email, password = "idle@example.test", secrets.token_urlsafe(24)
        admin.call("login", {"password": case.password})
        admin.call("commerce/accounts", dict(email=email, password=password))
        admin.call("logout", {})
    capture = Capture(browser, case)
    page = capture.page
    page.goto(case.origin + "/portal", wait_until="networkidle")
    page.locator("#portal-login [name=email]").fill(email)
    page.locator("#portal-login [name=password]").fill(password)
    first = len(capture.requests)
    page.locator('#portal-login [type="submit"]').click()
    page.locator(".portal-identity").wait_for()
    page.wait_for_load_state("networkidle")
    assert not capture.errors, capture.errors
    traffic(case, "portal_home", capture.requests[:first])
    traffic(case, "portal_login", capture.requests[first:])
    page.close()


class Console(Capture):
    def __init__(self, browser, case, *, baseline):
        super().__init__(browser, case)
        page = self.page
        page.goto(case.origin + ("/" if baseline else "/admin"), wait_until="networkidle")
        page.locator("#password").fill(case.password)
        self.home = len(self.requests)
        page.locator('#login [type="submit"]').click()
        page.locator(".console main").wait_for()
        page.wait_for_load_state("networkidle")
        self.first = len(self.requests)

    def verify(self, args):
        case, page = self.case, self.page
        case.check()
        assert not self.errors, self.errors
        home, login, polls = (self.requests[:self.home], self.requests[self.home:self.first],
                              self.requests[self.first:])
        traffic(case, "home", home)
        traffic(case, "login", login)
        traffic(case, "poll", polls)
        states = [r for r in login if r.url == case.origin + STATE]
        assert len(states) == 1 and len(polls) == args.polls
        duration = (polls[-1].timing["startTime"] - states[0].timing["startTime"]) / 1000
        assert duration >= 11.9 * args.polls
        previous, day = "", None
        for i, req in enumerate(states + polls):
            assert req.url == case.origin + STATE
            reply = req.response().json()
            hint = req.header_value("x-hopaxis-state")
            if not args.baseline and "node" not in case.roles:
                assert "refresh" not in reply and not reply.get("nodes") and not reply.get("usage")
                assert hint == (None if i else "pulse-v1")
                assert "catalog" in reply and "history" in reply
            elif args.baseline:
                assert not hint and "refresh" not in reply
                assert "catalog" in reply and "history" in reply
            else:
                assert hint == ("pulse-v1 " + previous if i else "pulse-v1")
                cursor = reply["refresh"]
                if i and day == cursor["day"]:
                    assert cursor["mode"] in ("unchanged", "today")
                else:
                    assert cursor["mode"] == "full"
                previous, day = cursor["token"], cursor["day"]
                assert previous
        assert not page.locator("#unavailable:visible").count()
        # The default SDK request must still contain every large field. Compare
        # it with the in-memory merged state, without exporting session data.
        result = page.evaluate("""async () => {
            const {ui, normalize} = await import('/assets/state.js')
            const res = await fetch('/api/v2/state', {cache:'no-store', redirect:'error',
                headers:{'Content-Type':'application/json', Accept:'application/json'}})
            const raw = await res.arrayBuffer()
            const sdk = JSON.parse(new TextDecoder().decode(raw))
            if (sdk.refresh || !['catalog','plan','history','usage'].every(k => k in sdk))
                throw Error('incomplete default GET /state')
            normalize(sdk)
            if (!['catalog','plan','history'].every(
                k => JSON.stringify(sdk[k]) === JSON.stringify(ui.state[k])))
                throw Error('dashboard state differs from SDK')
            // The optional audit plugin is absent in both fresh profiles.
            const disabled = (sdk.disabled_pages || []).filter(id => id !== 'security-records')
            return {sdk_bytes:raw.byteLength, disabled:disabled.length > 0,
                nodes:sdk.nodes.length, routes:sdk.plan.routes.length,
                online:sdk.nodes.every(n=>n.online && !n.error && n.revision===sdk.revision)}
        }""")
        assert result["disabled"] == case.name.startswith("light")
        assert result["online"] and result["nodes"] == result["routes"] == int("node" in case.roles)
        control = self.requests[-1]
        assert control.url == case.origin + STATE and not control.header_value("x-hopaxis-state")
        emit("sdk", case=case.name, poll_seconds=round(duration, 3), **control.sizes(), **result)
        # Manual refresh must ignore the cursor. Exclude it from all poll totals.
        with page.expect_response(case.origin + STATE) as response:
            page.locator('footer [data-do="refresh"]:visible').click()
        manual = response.value
        assert manual.ok and "history" in manual.json()
        if not args.baseline:
            assert manual.request.header_value("x-hopaxis-state") == "pulse-v1"
            if "node" in case.roles:
                assert manual.json()["refresh"]["mode"] == "full"
            else:
                assert "refresh" not in manual.json()
        assert not self.errors, self.errors
        page.close()


def browser_test(work, cases, args):
    from playwright.sync_api import sync_playwright
    os.environ["TMPDIR"] = str(work)
    with sync_playwright() as pw:
        with pw.chromium.launch(
            channel=None if Path(pw.chromium.executable_path).exists() else "chrome",
            env=dict(HOME=str(work), TMPDIR=str(work), PATH="/usr/bin:/bin"),
            args=["--disable-background-networking", "--no-proxy-server", "--disable-http2",
                  "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1"],
        ) as browser:
            emit("browser", version=browser.version)
            views = [Console(browser, case, baseline=args.baseline) for case in cases]
            deadline = time.monotonic() + 15 * args.polls + 10
            while any(len(view.requests) < view.first + args.polls for view in views):
                if time.monotonic() >= deadline:
                    raise TimeoutError("background polling stalled")
                views[0].page.wait_for_timeout(500)
            for view in views:
                view.verify(args)
            for case in cases:
                if "node" not in case.roles:
                    portal_test(browser, case)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--seconds", type=int, default=180, help="idle window, 0 to skip")
    parser.add_argument("--polls", type=int, default=15, help="foreground polls, 0 to skip browser")
    parser.add_argument("--baseline", action="store_true", help="expect pre-pulse console")
    args = parser.parse_args()
    if min(args.polls, args.seconds) < 0 or not (args.polls or args.seconds):
        parser.error("choose at least one positive duration or poll count")
    if sys.platform not in ("linux", "darwin") or not __debug__:
        parser.error("run on Linux or macOS with assertions enabled")
    binary = args.binary.resolve(strict=True)
    emit("binary", bytes=binary.stat().st_size, sha256=hashlib.sha256(binary.read_bytes()).hexdigest(),
         system=platform.system(), arch=platform.machine(), release=platform.release())
    WORK.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=WORK) as tmp:
        work = Path(tmp)
        with contextlib.ExitStack() as stack:
            cases = [Case(stack, work, binary, profile, node)
                     for profile in ("light", "full") for node in (False, True)]
            if args.seconds:
                time.sleep(10)
                measure(cases, args.seconds)
            if args.polls:
                browser_test(work, cases, args)
        for case in cases:
            emit("stopped", case=case.name, **disk(case.root))


if __name__ == "__main__":
    main()

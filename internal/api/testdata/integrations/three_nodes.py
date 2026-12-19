"""Disposable integration test. No host ports, existing service, or user data needed."""

import argparse
import json
import re
import secrets
import selectors
import shutil
import subprocess
import tempfile
from pathlib import Path

if not __debug__:
    raise SystemExit("Run without -O so that all verification steps execute.")
root = Path(__file__).resolve().parent
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument(
    "--realmctl",
    type=Path,
    required=True,
    help="Linux binary for Docker architecture",
)
parser.add_argument(
    "--realm",
    type=Path,
    required=True,
    help="Realm Linux binary for Docker architecture (2.9.6)",
)
parser.add_argument(
    "--reverse",
    action="store_true",
    help="B dials A, then stop B's management listener during the data-plane check",
)
parser.add_argument(
    "--trace", type=Path, help="optional, only projected app responses, no keys"
)
parser.add_argument(
    "--ssh-image", help="Run SSH tunnel test with the local Dockerfile.ssh image."
)
args = parser.parse_args()
if args.ssh_image and (
    args.reverse
    or not re.fullmatch(r"[a-z0-9][a-z0-9._-]*:[a-z0-9._-]+", args.ssh_image)
):
    parser.error(
        "Use one local image name:tag for --ssh-image, separately from --reverse."
    )
test_id = "realmctl-it-" + secrets.token_hex(5)
clients = {}
traces = []
passed = []


def ok(msg):
    passed.append(msg)
    print("OK", msg, flush=True)


def run(*cmd):
    return subprocess.check_output(cmd, timeout=80, text=True).strip()


def ask(node, op, **params):
    p = clients[node]
    p.stdin.write(json.dumps(dict(op=op, **params)) + "\n")
    p.stdin.flush()
    with selectors.DefaultSelector() as sel:
        sel.register(p.stdout, selectors.EVENT_READ)
        if not sel.select(55):
            raise TimeoutError(f"{node}/{op}")
    line = p.stdout.readline()
    if not line:
        raise RuntimeError(f"{node}/{op} stopped, code {p.poll()}")
    answer = json.loads(line)
    if "error" in answer:
        raise RuntimeError(f"{node}/{op} {answer['error']}")
    return answer["ok"]


def name(node):
    return test_id + "-" + node.lower()


def boot(directory):
    arch = run("docker", "version", "--format", "{{.Server.Arch}}")
    if arch not in ("amd64", "arm64"):
        raise SystemExit("Use amd64 or arm64 Docker.")
    for src, dest in [
        (args.realmctl, "realmctl"),
        (args.realm, "realm"),
        (root / "node.mjs", "node.mjs"),
    ]:
        shutil.copyfile(src, directory / dest)
        (directory / dest).chmod(0o755)
    run("docker", "network", "create", "--internal", test_id)
    for node in "ABC":
        clients[node] = subprocess.Popen(
            [
                "docker",
                "run",
                "--rm",
                "-i",
                "--pull=never",
                "--network",
                test_id,
                "--name",
                name(node),
                "--hostname",
                name(node),
                "--cap-drop",
                "ALL",
                "--user",
                "node",
                "--read-only",
                "--security-opt",
                "no-new-privileges",
                "--tmpfs",
                "/tmp:exec",
                "-e",
                "RCTL_ISOLATED_DEMO=yes",
                "-v",
                f"{directory}:/lab:ro",
                "-w",
                "/lab",
                *(
                    ["--tmpfs", "/home/node/.ssh:uid=1000,gid=1000,mode=0700"]
                    if args.ssh_image
                    else []
                ),
                args.ssh_image or "node:24-bookworm-slim",
                "node",
                "/lab/node.mjs",
            ],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            text=True,
        )


def teardown():
    for p in clients.values():
        if not p.stdin.closed:
            p.stdin.close()
    for node, p in clients.items():
        try:
            p.wait(10)
        except subprocess.TimeoutExpired:
            subprocess.run(
                ["docker", "stop", "-t", "2", name(node)],
                stdout=subprocess.DEVNULL,
                check=True,
                timeout=15,
            )
            p.wait(15)
    if clients:
        run("docker", "network", "rm", test_id)


def link(x, y):
    tunnel = bool(args.ssh_image) and y == "B"
    invite = ask(y, "invite", name="127.0.0.1" if tunnel else name(y))
    result = ask(
        x,
        "connect",
        code=invite,
        name=y,
        ssh=("node@" + name(y) + ":2222") if tunnel else "",
    )
    assert re.fullmatch("[a-f0-9]{64}", result)
    return result


def api(path, status=200, **data):
    result = ask("A", "app", path=path, **data)
    assert result["status"] == status, (path, status, result)
    assert re.fullmatch("[a-f0-9]{24}", result["rid"]) and result["cache"] == "no-store"
    expected = (
        "application/problem+json"
        if status >= 400
        else ("text/event-stream" if path == "/stream" else "application/json")
    )
    assert result["mime"] == expected
    if status >= 400:
        assert result["body"]["request_id"] == result["rid"]
    traces.append(
        {"method": "patch" if "body" in data else "get", "path": path, **result}
    )
    return result


def patch(path, tag, value, status=200, key=None):
    return api(
        path, status, body={"enabled": value}, tag=tag, key=key or secrets.token_hex(16)
    )


def test():
    info = {
        n: ask(n, "init", ssh=bool(args.ssh_image) and n == "B")["rules"] for n in "ABC"
    }
    if args.ssh_image:
        host = ask("B", "ssh-key", host=True)
        pubs = [ask(n, "ssh-key", host=False) for n in "AC"]
        assert ask("B", "ssh-start", pubs=pubs)
        for n in "AC":
            assert ask(n, "ssh-allow", pub=host, name=name("B"))
    ok("A, B, C run serve without panel")
    b = link("C", "B")
    if args.reverse:
        code = ask("A", "receive", name=name("A"))
        assert ask("B", "reverse", code=code) == 2
        assert ask("A", "links")["controls"] == [b]
    else:
        assert b == link("A", "B")
    a = link("B", "A")
    c = link("B", "C")
    assert set(ask("B", "links")["controllers"]) == {a, c}
    assert set(ask("B", "links")["controls"]) == {a, c}
    ok("independently authorized mTLS links A ↔ B ↔ C")
    if args.ssh_image:
        for n in "AC":
            assert ask(n, "check-direct", id=b)["kind"] == ["ssh"]
        ok("SSH-only access to B on 2222 using pinned host keys, mTLS on B loopback")
    assert ask("A", "quota", id=b) == 15
    f, g = info["B"]
    ask("A", "issue", server=b, rule=f, local=info["A"][0])
    assert ask("A", "verify-internal") == 401
    api("/capabilities", 401, bad=True)
    cap = api("/capabilities")["body"]
    assert cap["version"] == "v1" and "targets:read" not in cap["scopes"]
    ok("separate app key, no panel login, no internal API access")
    assert isinstance(api("/alerts")["body"]["items"], list)
    servers = api("/servers")["body"]["items"]
    assert {s["id"] for s in servers} == {"local", b} and all(
        s["online"] for s in servers
    )
    snapshot = [dict(item) for item in api("/stream")["body"]["items"]]
    for item in snapshot:
        sample = item.pop("metrics")
        assert sample["server_id"] == item["id"] and isinstance(
            sample["available"], bool
        )
        assert set(sample["forwarding"]) == {"client", "upstream", "combined"}
        assert all(
            "quota_paused" in row and "combined" in row and "upstream" in row
            for row in sample["rules"]
        )
        if item["id"] == b:
            assert sample["quotas"][0]["reset_day"] == 15
            assert sample["quotas"][0]["bytes"] == 1073741824
    assert snapshot == servers
    for sv in ["local", b]:
        assert len(api(f"/servers/{sv}/rules")["body"]["items"]) == 2
        assert api(f"/servers/{sv}/metrics")["body"]["server_id"] == sv
    api(f"/servers/{c}/rules", 404)
    api("/users", 404)
    api("/ssh/jobs", 404)
    ok("projected rules, metrics and snapshot SSE, C is not transitively visible")
    local = "/servers/local/rules/" + info["A"][0]

    def toggle_local(value):
        t = api(local)["tag"]
        assert patch(local, t, value)["body"]["status"] == "applied"

    toggle_local(True)
    assert ask("A", "echo")
    toggle_local(False)
    assert not ask("A", "echo", expect=False)
    ok("local round-trip over real Realm TCP and shutdown")
    ask("A", "runtime", good=False)
    failed = patch(local, api(local)["tag"], True)["body"]
    assert failed["status"] == "saved_with_errors" and api(local)["body"]["enabled"]
    assert not ask("A", "echo", expect=False)
    toggle_local(False)
    ask("A", "runtime", good=True)
    ok("saved configuration with unavailable Realm is not reported as applied")
    base = f"/servers/{b}/rules/"
    path = base + f
    initial = api(path)
    assert initial["body"]["enabled"] is False and initial["body"]["can_toggle"]
    assert not api(base + g)["body"]["can_toggle"]
    tag = initial["tag"]
    patch(base + g, tag, True, 403)
    patch(path, None, True, 428)
    api(
        path,
        400,
        body={"enabled": True, "remote_host": "example.invalid"},
        tag=tag,
        key=secrets.token_hex(16),
    )
    ok("reject ungranted rule, missing If-Match and extra fields")
    assert ask("C", "other-writer", id=b, rule=g, enabled=True)["applied"]
    patch(path, tag, True, 412)
    next_read = api(path)
    assert not next_read["body"]["enabled"] and next_read["tag"] != tag
    ok("real concurrent-editor conflict from C changing B, stale A gets 412")
    if args.reverse:
        assert ask("A", "check-direct", id=b)["kind"] == ["reverse"]
        assert not ask("B", "listen", on=False)
        assert ask("A", "check-direct", id=b)["status"] == 200
    tag = next_read["tag"]
    key = secrets.token_hex(16)
    receipt = patch(path, tag, True, key=key)
    assert receipt["body"]["status"] == "applied"
    oid = receipt["body"]["operation_id"]
    assert receipt["location"] == "/api/v1/operations/" + oid
    assert ask("B", "echo") and ask("B", "running")
    assert ask("B", "check-history")
    ok("A enables B, real TCP echo through B and operator recorded in B history")
    if not args.reverse:
        assert ask("A", "restart")
        ok("controller restarted with only its private state directory")
    assert patch(path, tag, True, key=key)["body"] == receipt["body"]
    patch(path, tag, False, 409, key)
    assert api("/operations/" + oid)["body"] == receipt["body"]
    tag = api(path)["tag"]
    assert patch(path, tag, True)["body"]["status"] == "unchanged"
    ok(
        "same idempotency key returns receipt, changed request gets 409, no-op recognized"
    )
    assert patch(path, tag, False)["body"]["status"] == "applied"
    assert not ask("B", "echo", expect=False)
    assert api(base + g)["body"]["enabled"]
    if args.reverse:
        assert ask("B", "listen", on=True)
        ok("outbound mTLS management worked while B's management listener was closed")
    assert ask("C", "other-writer", id=b, rule=g, enabled=False)["applied"]
    ok("B stops forwarding on the authorized port and C's other rule is preserved")
    tag = api(path)["tag"]
    ask("B", "role", id=a, role="read")
    downgraded = api(path)
    assert not downgraded["body"]["enabled"] and not downgraded["body"]["can_toggle"]
    assert downgraded["tag"] != tag
    patch(path, tag, True, 403)
    api("/operations/" + oid, 403)
    ask("B", "role", id=a, role="")
    api(path, 503 if args.reverse else 403)
    assert ask("C", "other-writer", id=b, rule=g, enabled=True)["applied"]
    assert ask("C", "other-writer", id=b, rule=g, enabled=False)["applied"]
    ok("B downgrades then revokes A without disrupting C")
    api("/stream", rotate=True)
    ok(
        "rotating the application key stops an existing SSE stream before the next frame"
    )
    api("/capabilities", 401)
    assert not any(ask(n, "panel") for n in "ABC")
    ok("application rotation cuts access, no panel listening on any node")
    if args.trace:
        args.trace.write_text(
            json.dumps(traces, ensure_ascii=False, indent=2), encoding="utf-8"
        )
    print(f"PASS {len(passed)} groups / {len(traces)} app responses", flush=True)


with tempfile.TemporaryDirectory(prefix="realmctl-three-") as temp:
    try:
        boot(Path(temp))
        test()
    finally:
        teardown()

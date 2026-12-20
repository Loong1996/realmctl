"""Disposable integration test. No host ports, existing service, or user data needed."""

import argparse
import json
import re
import secrets
import selectors
import shutil
import subprocess
import tempfile
import time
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
parser.add_argument(
    "--paths",
    action="store_true",
    help="Six isolated nodes and real TCP/UDP path management.",
)
args = parser.parse_args()
if args.paths and (args.ssh_image or args.reverse):
    parser.error("Use --paths independently.")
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
    for node in "ABCDEF" if args.paths else "ABC":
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
        {
            "method": data.get("method", "PATCH" if "body" in data else "GET").lower(),
            "path": path,
            **result,
        }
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


def test_paths():
    for k in "ABCDEF":
        ask(k, "init")
    ips = {
        k: run("docker", "exec", name(k), "hostname", "-i").split()[0] for k in "BCDEF"
    }
    ids = {k: link("A", k) for k in "BCDE"}
    assert ask("F", "destination", on=True)
    scopes = [
        "servers:read",
        "business:read",
        "ports:read",
        "rules:read",
        "targets:read",
        "rules:create",
        "rules:manage_own",
        "paths:read",
        "paths:write",
        "proposals:read",
        "proposals:submit",
        "proposals:cancel",
        "health:read",
        "health:check",
        "events:read",
    ]
    grants = []
    profiles = {}
    for k, server in ids.items():
        row = {
            "allow_apps": True,
            "probe_entry": k in "BC",
            "probe_targets": True,
            "addresses": [
                {
                    "id": "main",
                    "kind": "client" if k in "BC" else "private",
                    "host": ips[k],
                }
            ],
            "ports": [
                {
                    "start": 20000 if k in "BC" else 30000,
                    "end": 20999 if k in "BC" else 30999,
                }
            ],
            "listen_addresses": ["0.0.0.0"],
            "protocols": ["tcp", "udp"],
        }
        if k in "BC":
            row["next_servers"] = [ids["D"]]
        if k in "DE":
            row["targets"] = [{"host": ips["F"], "ports": [{"start": 18446}]}]
        if k == "D":
            row["next_servers"] = [ids["E"]]
        profiles[server] = row
        grants.append(
            {
                "server_id": server,
                "mode": "request" if k == "D" else "direct",
                "scopes": scopes,
                "own_only": True,
            }
        )
    assert ask("A", "prepare-paths", profiles=profiles, grants=grants)
    ok("isolated manager A, front B + C, relay D + E, TCP and UDP endpoint F")

    def hop(k, port):
        return {"server_id": ids[k], "listen_addr": "0.0.0.0", "listen_port": port}

    def spec(k, extra=False):
        hops = [hop(k, 20001), hop("D", 30001)]
        if extra:
            hops.append(hop("E", 30002))
        return {
            "name": "route-" + k,
            "external_id": "lab-" + k,
            "group": "lab",
            "enabled": True,
            "tcp": True,
            "udp": True,
            "hops": hops,
            "target_host": ips["F"],
            "target_port": 18446,
        }

    def preview(intent):
        return api("/paths/preview", method="POST", body=intent)

    def submit(intent, plan, path="/paths", status=202):
        return api(
            path,
            status,
            method="POST",
            body=intent,
            key=secrets.token_hex(16),
            tag=plan["tag"],
            preview=plan["body"]["preview_id"],
        )["body"]

    def finish(job):
        for _ in range(80):
            state = api("/operations/" + job["id"])["body"]
            if state["status"] not in ("approved", "executing"):
                assert state["status"] == "success", (
                    state["status"],
                    state.get("code"),
                )
                return state
            time.sleep(0.15)
        raise TimeoutError("work queue")

    def works(k):
        return ask("F", "path-echo", host=ips[k])

    def healthy(pid, expected):
        prior = api("/paths/" + pid + "/health")["body"]
        for _ in range(6):
            if prior["status"] == expected:
                assert prior["udp"] == "unverified"
                return prior
            time.sleep(3.3)
            api("/paths/" + pid + "/check", 202, method="POST")
            for _ in range(24):
                time.sleep(0.2)
                next_row = api("/paths/" + pid + "/health")["body"]
                if next_row["sample_id"] != prior["sample_id"]:
                    break
            prior = next_row
        raise AssertionError((expected, prior))

    intent = {"paths": [{"action": "create", "path": spec(k)} for k in "BC"]}
    plan = preview(intent)
    assert plan["body"]["requires_approval"] and plan["body"]["actions"] == 3
    submit(intent, plan, status=403)
    pending = submit(intent, plan, "/proposals")
    assert pending["status"] == "pending"
    assert not works("B") and not works("C")
    assert ask("A", "approve", id=pending["id"]) == "approved"
    result = finish(pending)
    assert result["steps"][0]["server_id"] == ids["D"]
    b, c = result["path_ids"]
    assert works("B") and works("C")
    first = api("/paths/" + b)["body"]
    second = api("/paths/" + c)["body"]
    assert first["hops"][1]["rule_id"] == second["hops"][1]["rule_id"]
    assert healthy(c, "up")["entry_tcp"] == "ok"
    ok(
        "mixed authorization held all writes; two 20001 listeners sharing IX 30001 passed TCP + UDP"
    )
    assert ask("A", "stop-controller")
    assert works("B") and works("C")
    assert ask("A", "start-controller")
    assert finish(pending)["id"] == pending["id"]
    ok("both paths served while controller offline; original receipt survived restart")
    for g in grants:
        g["mode"] = "direct"
    assert ask("A", "permit-direct", grants=grants)
    remove = {"paths": [{"action": "delete", "id": b}]}
    deletion = preview(remove)
    assert deletion["body"]["actions"] == 1
    finish(submit(remove, deletion))
    assert not works("B") and works("C")
    ok("deletion preserved shared relay and live second path")
    migrate = {"paths": [{"action": "update", "id": c, "path": spec("C", True)}]}
    switched = finish(submit(migrate, preview(migrate)))
    assert [s["server_id"] for s in switched["steps"]] == [ids["E"], ids["D"]]
    assert works("C")
    assert len(healthy(c, "up")["hops"]) == 3
    ok(
        "migrated to three real forwarding hops, downstream E then D, stable path ID and TCP + UDP"
    )
    assert ask("F", "destination", on=False)
    down = healthy(c, "down")
    assert down["failed_hop"] == 3 and down["consecutive_failures"] >= 3
    assert ask("F", "destination", on=True)
    assert healthy(c, "up")["consecutive_successes"] >= 2 and works("C")
    ok("consecutive failures isolated to third hop and recovery observed")
    remaining = {"paths": [{"action": "delete", "id": c}]}
    finish(submit(remaining, preview(remaining)))
    assert not works("C") and not api("/paths")["body"]["items"]
    ok("last-reference cleanup removed the managed rules")
    if args.trace:
        args.trace.write_text(json.dumps(traces, ensure_ascii=False), encoding="utf-8")
    print(f"PASS {len(passed)} groups / {len(traces)} app responses", flush=True)


with tempfile.TemporaryDirectory(prefix="realmctl-three-") as temp:
    try:
        boot(Path(temp))
        test_paths() if args.paths else test()
    finally:
        teardown()

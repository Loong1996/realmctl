"""Known-byte traffic and quota end-to-end test. Requires a local Linux test image and binaries."""

import argparse
import json
import secrets
import selectors
import subprocess
import sys
import time
from contextlib import contextmanager, nullcontext
from pathlib import Path

if not __debug__:
    raise SystemExit("Run without -O. Verification requires assertions.")
root = Path(__file__).resolve().parent
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument(
    "binaries", type=Path, help="Dedicated directory with only test realm and realmctl"
)
parser.add_argument("--image", default="realmctl-meter-test:local")
parser.add_argument("--client-image")
parser.add_argument("--legacy", action="store_true")
parser.add_argument(
    "--switch",
    action="store_true",
    help="exercise both counters on an image containing both tools",
)
parser.add_argument("--ipv6", action="store_true")
parser.add_argument(
    "--during-edits",
    action="store_true",
    help="compare actual UDP requests and replies during repeated rule additions",
)
opts = parser.parse_args()
packet = 1024 + (48 if opts.ipv6 else 28)
name = "rct-m-" + secrets.token_hex(5)
net = name + "-net"
peer = name + "-echo"
gateway = name + "-relay"


def docker(*args, timeout=45):
    return subprocess.check_output(
        ["docker", *args], text=True, timeout=timeout
    ).strip()


def ask(op):
    p.stdin.write(op + "\n")
    p.stdin.flush()
    with selectors.DefaultSelector() as selector:
        selector.register(p.stdout, selectors.EVENT_READ)
        if not selector.select(40):
            raise TimeoutError(op)
    out = json.loads(p.stdout.readline())
    if "error" in out:
        raise RuntimeError(out["error"])
    return out["ok"]


def send(protocol, count):
    docker("exec", peer, "python3", "/test/echo.py", info["ip"], protocol, str(count))


@contextmanager
def hold_connection():
    pid = ask("workers")["18313"]
    with subprocess.Popen(
        [
            "docker",
            "exec",
            "-i",
            peer,
            "python3",
            "/test/echo.py",
            info["ip"],
            "hold",
            "1",
        ],
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        text=True,
    ) as stream:

        def ping():
            assert ask("workers")["18313"] == pid, "unrelated TCP listener replaced"
            stream.stdin.write("ping\n")
            stream.stdin.flush()
            with selectors.DefaultSelector() as selector:
                selector.register(stream.stdout, selectors.EVENT_READ)
                assert selector.select(8), "TCP session stalled"
                assert stream.stdout.readline() == "ok\n", "TCP session lost"

        try:
            ping()
            yield ping
            ping()
        finally:
            stream.stdin.close()
            stream.wait(timeout=10)


def total(data, proto="udp"):
    r = data["rules"][ids[proto]]
    assert r["available"], data.get("problem")
    return r["total"]["rx"], r["total"]["tx"]


def check(label, before, after, count, legacy=False):
    change = tuple(b - a for a, b in zip(total(before), total(after)))
    print(label, "rx/tx", change, flush=True)
    expected = 0 if opts.legacy and legacy else count * packet
    assert change == (expected, expected), (label, expected, change)


base = [
    "run",
    "--rm",
    "--pull",
    "never",
    "--read-only",
    "--network",
    net,
    "--cap-drop",
    "ALL",
    "--tmpfs",
    "/tmp:exec",
    "--tmpfs",
    "/run",
    "--security-opt",
    "no-new-privileges",
    "-v",
    str(root) + ":/test:ro",
]
lab = opts.binaries.resolve()
assert {f.name for f in lab.iterdir()} == {"realm", "realmctl"}
p = None
docker("network", "create", "--internal", *(["--ipv6"] if opts.ipv6 else []), net)
try:
    docker(
        *base,
        "--name",
        peer,
        "-d",
        "--user",
        "1000",
        "-e",
        "IPV6=" + str(int(opts.ipv6)),
        opts.client_image or opts.image,
        "python3",
        "/test/echo.py",
    )
    ip = next(
        x
        for x in docker("exec", peer, "hostname", "-i").split()
        if (":" in x) == opts.ipv6
    )
    p = subprocess.Popen(
        [
            "docker",
            *base,
            "--name",
            gateway,
            "--cap-add",
            "NET_ADMIN",
            "--cap-add",
            "NET_RAW",
            "-e",
            "REALMCTL_METER_TEST=1",
            "-e",
            "BASELINE=" + str(int(opts.legacy)),
            "-i",
            "-v",
            str(lab) + ":/lab:ro",
            opts.image,
            "python3",
            "-u",
            "/test/gateway.py",
            ip,
        ],
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        text=True,
    )
    info = ask("init")
    ids = info["ids"]
    print("Firewall", info["backend"], flush=True)
    start = ask("fresh")
    send("udp", 32)
    a = ask("fresh")
    check("stable", start, a, 32)
    send("udp", 32)
    ask("add")
    b = ask("fresh")
    check("rule added", a, b, 32, True)
    send("udp", 32)
    ask("restart")
    c = ask("fresh")
    check("restart", b, c, 32, True)
    send("udp", 32)
    ask("crash")
    d = ask("fresh")
    check("forced exit", c, d, 32, True)
    if not opts.legacy:

        def update(**params):
            return ask("set " + json.dumps(params))

        def quota(scope, ref, limit, action="pause", side="client", direction="rx"):
            return {
                "scope": scope,
                "ref": ref,
                "bytes": limit,
                "warn_percent": 80,
                "action": action,
                "side": side,
                "direction": direction,
                "reset_day": 1,
            }

        def ensure_listen(want):
            for _ in range(40):
                if ask("listen") == want:
                    return
                time.sleep(0.08)
            raise AssertionError("unexpected listener state")

        mark = 4 * 32 * packet
        rule = d["rules"][ids["udp"]]
        assert rule["upstream"]["total"] == {"rx": mark, "tx": mark}, rule
        assert rule["combined"]["total"]["rx"] == mark * 2
        assert ask("history-port")["days"][-1]["rx"] == mark
        assert ask("history-up")["months"][-1]["tx"] == mark
        print("UPSTREAM, NIC AND HISTORY", flush=True)
        names = ask("interfaces")
        assert any(x["name"] == "eth0" for x in names)
        update(interfaces=["eth0"])
        start = ask("fresh")
        send("tcp", 8)
        sample = ask("fresh")
        for key in ("rx", "tx"):
            assert sample["rules"][ids["tcp"]]["total"][key] >= 8 * 65536
            assert sample["rules"][ids["tcp"]]["upstream"]["total"][key] >= 8 * 65536
            assert sample["host"]["total"][key] > start["host"]["total"][key]
        # Ignore container veth when explicitly selecting physical devices.
        if any(x["name"] == "eth0" and x["virtual"] for x in names):
            update(interfaces=[], exclude_virtual=True)
            before = ask("fresh")
            send("udp", 2)
            after = ask("fresh")
            assert (
                not after["host"]["available"]
                and before["host"]["total"] == after["host"]["total"]
            )
            check("virtual excluded", before, after, 2)
        update(interfaces=["eth0"], exclude_virtual=False)
        baseline = total(ask("metrics"))[0]
        limit = baseline + 4096
        view = update(quotas=[quota("port", "18314", limit)])
        assert view["quotas"][0]["status"] == "warning"
        ensure_listen(True)
        with hold_connection() if opts.during_edits else nullcontext():
            send("udp", 8)
            sample = ask("fresh")
            assert (
                sample["quotas"][0]["paused"] and sample["rules"][ids["udp"]]["paused"]
            )
            ensure_listen(False)
            assert all(ask("rules"))
            send("tcp", 1)
            assert any("超额" in item for item in ask("alerts"))
        ask("restart")
        assert ask("fresh")["quotas"][0]["paused"]
        ensure_listen(False)
        update(quotas=[])
        ensure_listen(True)
        send("udp", 1)
        print("PORT QUOTA, RESTART AND RESUME", flush=True)
        view = update(
            quotas=[quota("target", ip, 1), quota("server", "", 1, side="host")]
        )
        assert all(q["paused"] for q in view["quotas"])
        ensure_listen(False)
        view = update(quotas=[quota("target", ip, 1)])
        assert all(v.get("paused") for v in view["rules"].values())
        view = update(quotas=[quota("server", "", 1, action="warn", side="host")])
        assert (
            view["quotas"][0]["status"] == "exceeded"
            and not view["quotas"][0]["paused"]
        )
        ensure_listen(True)
        update(quotas=[])
        assert ask("cli")
        ask("detach")
        repaired = ask("fresh")
        assert "修复" in repaired.get("problem", "") or any(
            "修复" in item for item in ask("alerts")
        )
        assert ask("history-port")["incomplete_days"]
        send("udp", 4)
        check("repaired", repaired, ask("fresh"), 4)
        if opts.switch:
            for wanted in ("iptables", "nft"):
                before = ask("metrics")
                send("udp", 4)
                changed = update(backend=wanted)
                assert changed["backend"] == wanted, changed.get("problem")
                check("switch " + wanted, before, changed, 4)
            update(backend="auto")
        if opts.during_edits:
            with hold_connection() as ping:
                assert ask("isolate")
                ping()
                print(
                    "TCP SURVIVED EDIT, DISABLE, DELETE, CRASH AND PORT CONFLICT",
                    flush=True,
                )
                assert ask("fresh")["rules"][ids["tcp"]]["tcp_connections"] >= 1
                count = 4096
                before = ask("fresh")
                with subprocess.Popen(
                    [
                        "docker",
                        "exec",
                        peer,
                        "python3",
                        "/test/echo.py",
                        info["ip"],
                        "during-edits",
                        str(count),
                    ],
                    stdout=subprocess.PIPE,
                    text=True,
                ) as source:
                    for i in range(8):
                        time.sleep(0.38)
                        assert source.poll() is None, (
                            "sender finished before the last edit"
                        )
                        ask("during-edits " + str(i))
                        ping()
                    echoed = int(source.communicate(timeout=60)[0])
                    assert source.returncode == 0 and echoed == count, (echoed, count)
                after = ask("fresh")
                delta = tuple(b - a for a, b in zip(total(before), total(after)))
                print(
                    "During edits, sent",
                    count,
                    "received",
                    echoed,
                    "RX/TX",
                    delta,
                    flush=True,
                )
                assert delta == (count * packet, echoed * packet)
            assert ask("mode")
            send("tcp", 1)
            send("udp", 1)
        shared = ask("shared")
        before = ask("fresh")
        send("udp", 4)
        after = ask("fresh")
        assert after["rules"][shared]["upstream_shared"]
        assert not after["rules"][ids["udp"]]["upstream"]["available"]
        delta = (
            after["targets"][ip]["upstream"]["total"]["tx"]
            - before["targets"][ip]["upstream"]["total"]["tx"]
        )
        assert delta == 4 * packet, delta
        print("SERVER AND TARGET QUOTAS, SHARED ENDPOINT", flush=True)
    print("PASS", flush=True)
finally:
    if p:
        if p.poll() is None:
            try:
                ask("stop")
            except (ValueError, OSError, RuntimeError) as err:
                print("Stopping test gateway:", err, file=sys.stderr)
        p.stdin.close()
        try:
            p.wait(timeout=6)
        except subprocess.TimeoutExpired:
            subprocess.run(
                ["docker", "stop", "-t", "1", gateway], capture_output=True, check=False
            )
    subprocess.run(
        ["docker", "stop", "-t", "1", peer], capture_output=True, check=False
    )
    subprocess.run(["docker", "network", "rm", net], capture_output=True, check=False)

"""Used only inside a disposable test container. Never mount real user data."""

import http.client
import json
import os
import socket
import subprocess
import sys
import time
from pathlib import Path

if (
    not __debug__
    or not os.path.isfile("/.dockerenv")
    or os.environ.get("REALMCTL_METER_TEST") != "1"
):
    raise SystemExit("Use run.py with a fresh disposable container.")
directory = "/tmp/fixture"
assert not os.path.exists(directory)
peer = sys.argv[1]
bind = "::" if ":" in peer else "0.0.0.0"


def start():
    p = subprocess.Popen(
        ["/lab/realmctl", "--data", directory, "serve"], stdout=subprocess.DEVNULL
    )
    for _ in range(150):
        assert p.poll() is None
        if os.path.isfile(directory + "/state.json"):
            try:
                socket.create_connection(("127.0.0.1", 8687), timeout=0.4).close()
                return p
            except OSError:
                pass
        time.sleep(0.04)
    raise TimeoutError("serve startup")


proc = start()
token = json.loads(Path(directory, "state.json").read_text())["settings"]["token"]


def api(path, body=None, method="GET", rev=None):
    conn = http.client.HTTPConnection("127.0.0.1", 8687, timeout=24)
    headers = {"Authorization": "Bearer " + token, "Content-Type": "application/json"}
    if rev:
        headers["If-Match"] = '"' + rev + '"'
    conn.request(
        method, "/api/" + path, json.dumps(body) if body is not None else None, headers
    )
    res = conn.getresponse()
    value = json.load(res)
    conn.close()
    if res.status != 200:
        raise ValueError((path, res.status, value.get("error", "unknown error")))
    return value


def add(port):
    return api(
        "rules",
        {
            "name": "case" + str(port),
            "listen_addr": bind,
            "listen_port": port,
            "remote_host": peer,
            "remote_port": port + 1000,
            "enabled": True,
            "tcp": port != 18314,
            "udp": port == 18314,
        },
        "POST",
    )["id"]


def sample():
    before = api("metrics")["at"]
    for _ in range(120):
        time.sleep(0.06)
        data = api("metrics")
        if data["at"] != before:
            return data
    raise TimeoutError("no samples")


def call(op):
    global proc, ids
    if op == "init":
        api(
            "settings",
            {"metering": True, "realm_bin": "/lab/realm", "firewall": "auto"},
            "PUT",
        )
        api("allows", {"kind": "ip", "value": peer, "enabled": True}, "POST")
        ids = {"tcp": add(18313), "udp": add(18314)}
        ov = api("overview")
        assert ov["realm_running"] and not ov["firewall_error"], ov.get(
            "firewall_error"
        )
        return {
            "ip": socket.getaddrinfo(
                socket.gethostname(),
                None,
                socket.AF_INET6 if ":" in peer else socket.AF_INET,
            )[0][4][0],
            "ids": ids,
            "backend": ov["firewall_backend"],
        }
    if op == "workers":
        data = api("overview")
        assert data["reload"]["mode"] == "ports"
        return data["realm_workers"]
    if op == "isolate":
        original = call("workers")
        rules = api("rules")
        target = next(r for r in rules["rules"] if r["listen_port"] == 18315)
        path = "rules/" + target["id"]
        target["name"] = "rename only"
        api(path, target, "PUT", rules["revisions"][target["id"]])
        assert call("workers") == original
        target["remote_port"] += 10
        api(path, target, "PUT")
        new = call("workers")
        assert new["18315"] != original["18315"]
        api(path, {"enabled": False}, "PATCH")
        assert "18315" not in call("workers")
        api(path, {"enabled": True}, "PATCH")
        previous = call("workers")["18315"]
        assert previous > 1
        os.kill(previous, 9)
        for _ in range(160):
            time.sleep(0.05)
            now = call("workers").get("18315")
            if now and now != previous:
                break
        else:
            raise AssertionError("worker not recovered")
        api(path, method="DELETE")
        assert "18315" not in call("workers")
        # A different program holding a TCP socket cannot count as Realm.
        with socket.socket(socket.AF_INET6 if ":" in peer else socket.AF_INET) as used:
            used.bind((bind, 18318))
            used.listen(1)
            bad = add(18318)
            data = api("overview")
            assert data["realm_error"] and data["reload"]["failed_ports"] == [18318]
            assert "18318" not in call("workers")
        api("sync", {}, "POST")
        assert call("workers")["18318"] > 1
        assert not api("overview")["realm_error"]
        api("rules/" + bad, method="DELETE")
        assert call("workers") == {k: v for k, v in original.items() if k != "18315"}
        return True
    if op == "mode":
        api("settings", {"reload_mode": "single"}, "PUT")
        data = api("overview")
        assert data["reload"]["mode"] == "single" and data["reload"]["workers"] == 1
        assert not data["realm_workers"] and data["realm_running"]
        api("settings", {"reload_mode": "ports"}, "PUT")
        assert len(call("workers")) > 1
        return True
    if op == "fresh":
        return sample()
    if op == "history-up":
        return api("usage/target/" + peer + "/upstream")
    if op == "history-port":
        return api("usage/port/18314/client")
    if op == "interfaces":
        return api("traffic")["interfaces"]
    if op == "rules":
        return [x["enabled"] for x in api("rules")["rules"]]
    if op == "alerts":
        return [x["message"] for x in api("alerts")["alerts"]]
    if op == "listen":
        rows = Path("/proc/net/udp").read_text() + Path("/proc/net/udp6").read_text()
        return any(f":{18314:04X} " in row for row in rows.splitlines())
    if op.startswith("set "):
        policy = json.loads(op[4:])
        cfg = api("traffic")
        cfg["policy"].update(policy)
        return api(
            "traffic",
            {"metering": True, "revision": cfg["revision"], "policy": cfg["policy"]},
            "PUT",
        )["live"]
    if op == "shared":
        return api(
            "rules",
            {
                "name": "shared",
                "listen_addr": bind,
                "listen_port": 18316,
                "remote_host": peer,
                "remote_port": 19314,
                "enabled": True,
                "tcp": False,
                "udp": True,
            },
            "POST",
        )["id"]
    if op == "metrics":
        return api("metrics")
    if op.startswith("during-edits "):
        return add(18340 + int(op.split()[1]))
    if op == "add":
        return add(18315)
    if op == "detach":
        backend = api("metrics")["backend"]
        if backend == "nft":
            subprocess.run(
                ["nft", "flush", "chain", "inet", "realmctl_meter", "incoming"],
                check=True,
            )
        else:
            tool = "ip6tables" if ":" in peer else "iptables"
            subprocess.run([tool, "-t", "mangle", "-F", "RCTL_METER_IN"], check=True)
        return True
    if op == "cli":

        def cli(*args):
            out = subprocess.check_output(
                ["/lab/realmctl", "--data", directory, "--json", "traffic", *args]
            )
            return json.loads(out)

        configured = cli(
            "quota",
            "set",
            "--scope",
            "port",
            "--ref",
            "18314",
            "--limit",
            "1.5GiB",
            "--day",
            "20",
        )
        assert configured["quotas"][0]["bytes"] == 1610612736
        assert cli("quota", "list")[0]["reset_day"] == 20
        assert (
            cli("report", "--scope", "port", "--ref", "18314", "--side", "client")[
                "total"
            ]["rx"]
            > 0
        )
        assert not cli("quota", "remove", "--scope", "port", "--ref", "18314")["quotas"]
        assert "months" in cli()
        return True
    if op in ("restart", "stop", "crash"):
        if op == "crash":
            child = api("overview")["realm_pid"]
            proc.kill()
            proc.wait(10)
            if child > 1 and os.environ.get("BASELINE") == "1":
                try:
                    os.kill(child, 15)
                except ProcessLookupError:
                    pass
            for _ in range(40):
                if not call("listen"):
                    break
                time.sleep(0.05)
            else:
                raise RuntimeError("orphaned realm process holds listeners")
        else:
            proc.terminate()
            proc.wait(15)
        if op != "stop":
            proc = start()
        return True
    raise ValueError("Unknown test")


for row in sys.stdin:
    try:
        result = call(row.strip())
        print(json.dumps({"ok": result}), flush=True)
    except (
        AssertionError,
        ValueError,
        OSError,
        RuntimeError,
        http.client.HTTPException,
        subprocess.SubprocessError,
    ) as exc:
        print(json.dumps({"error": str(exc)[:250]}), flush=True)

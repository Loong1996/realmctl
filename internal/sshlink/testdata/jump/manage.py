"""Run within the manager only. Never transfer its private control token."""

import http.client
import json
import os
import subprocess
import sys
from pathlib import Path

assert (
    Path("/.dockerenv").exists() and os.environ["REALMCTL_QEMU_FIXTURE"] == "isolated"
)
token = json.loads(Path("/tmp/ctl/state.json").read_text())["settings"]["token"]


def call(path, data=None, method="GET", match=None):
    client = http.client.HTTPConnection("127.0.0.1", 8687, timeout=45)
    headers = {"Authorization": "Bearer " + token, "Content-Type": "application/json"}
    if match:
        headers["If-Match"] = '"' + match + '"'
    client.request(
        method,
        "/api" + path,
        body=None if data is None else json.dumps(data),
        headers=headers,
    )
    r = client.getresponse()
    raw = r.read()
    client.close()
    if not 200 <= r.status < 300:
        raise RuntimeError(f"HTTP {r.status} for {method} {path}")
    return json.loads(raw)


peers = call("/peers")["servers"]
assert len(peers) == 1 and peers[0]["ssh"] == sys.argv[2] and peers[0]["role"] == "manage"
assert peers[0]["address"] == "127.0.0.1:8688"
base = "/peers/servers/" + peers[0]["id"]
action = sys.argv[1]
if action == "create":
    new = call(
        base + "/rules",
        {
            "name": "preserved",
            "listen_addr": "127.0.0.1",
            "listen_port": 19144,
            "remote_host": "127.0.0.1",
            "remote_port": 19145,
            "tcp": True,
            "udp": False,
            "enabled": True,
        },
        "POST",
    )
    assert new["id"]
    traffic = call(base + "/traffic")
    traffic["policy"]["quotas"] = [
        {
            "scope": "server",
            "side": "host",
            "direction": "both",
            "bytes": 1073741824,
            "reset_day": 15,
            "warn_percent": 80,
            "action": "warn",
        }
    ]
    call(
        base + "/traffic",
        {k: traffic[k] for k in ("metering", "revision", "policy")},
        "PUT",
    )
    Path("/tmp/original.json").write_text(json.dumps([peers[0]["id"], new["id"]]))
elif action == "denied":
    try:
        call(base + "/snapshot")
    except RuntimeError:
        sys.exit(0)
    raise AssertionError("removed route was still live")

snapshot = call(base + "/snapshot")
server, rule = json.loads(Path("/tmp/original.json").read_text())
assert peers[0]["id"] == server


# Adoption keeps pre-existing rules; the newly created fixture can be at
# any index. Check the unique ID and port, including after every rollback.
def fixture_rule(data):
    matches = [row for row in data["rules"] if row["id"] == rule]
    assert len(matches) == 1 and matches[0]["listen_port"] == 19144
    return matches[0]


fixture_rule(snapshot)
if action in ("disable", "enable"):
    call(
        base + "/changes",
        {"ids": [rule], "action": action, "preview": False},
        "POST",
        snapshot["revision"],
    )
    assert fixture_rule(call(base + "/snapshot"))["enabled"] == (action == "enable")
traffic = call(base + "/traffic")
assert traffic["policy"]["quotas"][0]["reset_day"] == 15
assert traffic["policy"]["quotas"][0]["bytes"] == 1073741824
app_key = Path("/tmp/readonly.key")
if action == "create":
    subprocess.run(
        [
            "/tmp/realmctl",
            "--data",
            "/tmp/ctl",
            "--json",
            "app",
            "grant",
            "legacy-observer",
            "--server",
            server,
            "--scope",
            "servers:read,rules:read",
            "--rules",
            rule,
            "--key-out",
            str(app_key),
        ],
        check=True,
        stdout=subprocess.DEVNULL,
    )
client = http.client.HTTPConnection("127.0.0.1", 8687, timeout=30)
client.request(
    "GET",
    "/api/v1/servers/" + server + "/rules",
    headers={"Authorization": "Bearer " + app_key.read_text().strip()},
)
response = client.getresponse()
assert response.status == 200
rows = json.loads(response.read())["items"]
assert (
    len(rows) == 1
    and rows[0]["id"] == rule
    and not rows[0]["can_edit"]
    and "target" not in rows[0]
)
client.close()
print("identity, rule, quota, projected app grant and current role verified")

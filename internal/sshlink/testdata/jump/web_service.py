"""Run inside the disposable test guest only."""

import http.client
import json
import secrets
import subprocess
import time
from pathlib import Path

assert Path("/etc/hostname").read_text().strip() == "realmctl-disposable-ix"


def request(port, path, status=200, token="", body=None, method="GET"):
    h = {"Content-Type": "application/json"}
    if token:
        h["Authorization"] = "Bearer " + token
    with_client = http.client.HTTPConnection("127.0.0.1", port, timeout=25)
    with_client.request(method, path, json.dumps(body) if body else None, h)
    res = with_client.getresponse()
    assert res.status == status, (path, res.status)
    result = res.read()
    with_client.close()
    return json.loads(result) if status == 200 else None


login = Path("/run/realmctl-panel/login")
original = login.read_text().strip()
assert len(original) == 32
journal = subprocess.check_output(
    ["journalctl", "-q", "-u", "realmctl-panel"], text=True
)
assert original not in journal
view = request(9866, "/api/services", token=original)
assert view["core"]["active"] and view["panel"]["enabled"] and view["panel"]["managed"]
assert view["api"]["active"] and view["web"]["listen"] == "127.0.0.1:9866"
request(9943, "/api/services", 404)
request(9943, "/api/v1/servers", 401)
account = request(9866, "/api/panel/security", token=original)
assert account["managed"]
secret = secrets.token_urlsafe(25)
request(
    9866,
    "/api/panel/account",
    token=original,
    body={
        "revision": account["account"]["revision"],
        "username": "fixture",
        "password": secret,
        "confirm": True,
    },
    method="PUT",
)
assert not login.exists()
request(9866, "/api/services", 401, original)
session = request(
    9866, "/api/login", body={"username": "fixture", "token": secret}, method="POST"
)["session"]
assert session != secret
request(9866, "/api/services", token=session)
assert secret not in Path("data/panel-account/owner.json").read_text()

# Use the exact requests the owner console makes. Service actions are
# acknowledged before systemd reconfigures the current panel process.
for action, expected in [("disable", False), ("enable", True)]:
    request(
        9866,
        "/api/services/panel/" + action,
        202,
        session,
        {"confirm": True, "revision": view["web_revision"]},
        "POST",
    )
    before = time.monotonic()
    while True:
        time.sleep(0.55)
        current = request(9866, "/api/services", token=session)
        assert not current.get("problem")
        if not current.get("pending"):
            assert current["panel"]["enabled"] == expected
            break
        assert time.monotonic() - before < 20

# A managed account reversion must issue a fresh temporary password both to
# the verified owner and in the protected systemd runtime directory.
auth = request(9866, "/api/panel/security", token=session)
replacement = request(
    9866,
    "/api/panel/account",
    token=session,
    method="DELETE",
    body={
        "confirm": True,
        "revision": auth["account"]["revision"],
        "current_password": secret,
    },
)["temporary"]
assert replacement != original and len(replacement) == 32
assert login.read_text().strip() == replacement
request(9866, "/api/services", 401, session)
request(9866, "/api/services", 401, original)
owner = request(9866, "/api/panel/security", token=replacement)
request(
    9866,
    "/api/panel/account",
    token=replacement,
    method="PUT",
    body={
        "confirm": True,
        "revision": owner["account"]["revision"],
        "username": "fixture",
        "password": secret,
    },
)
assert not login.exists()

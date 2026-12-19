"""Called only by TestSDKs against newly provisioned loopback test servers."""

import base64
import http.client
import json
import os
import re
import ssl
import sys
from contextlib import closing
from pathlib import Path
from urllib.parse import urlencode, urlsplit
from uuid import uuid4

sys.path.insert(0, str(Path(__file__).resolve().parents[4] / "sdk/python"))
from realmctl import Client, OAuth, Problem, connector_response, verify_delivery


def key():
    return uuid4().hex


def env(name):
    return os.environ["RSDK_" + name]


origin, control = map(urlsplit, (env("ORIGIN"), env("CONTROL")))
assert origin.hostname == control.hostname == "127.0.0.1"
api = Client(env("KEY"), env("ORIGIN"), ca_file=env("CA"))
assert api.capabilities()["version"] == "v1"
assert api.servers()[0]["id"] == "local"
api.alerts()
api.metrics("local")
with closing(api.snapshots()) as frames:
    assert next(frames)["items"][0]["id"] == "local"
listing, etag = api.rules("local")
assert listing["can_create"]
definition = {
    "name": "测试",
    "listen_addr": "127.0.0.1",
    "listen_port": 17443,
    "remote_host": "192.0.2.1",
    "remote_port": 443,
    "tcp": True,
    "udp": False,
    "enabled": False,
}
receipt = api.create("local", definition, etag, key())
rid = receipt["rule_id"]
row, tag = api.rule("local", rid)
assert row["target"]["port"] == 443
receipt = api.toggle("local", rid, True, tag, key())
assert api.operation(receipt["operation_id"]) == receipt
try:
    api.delete("local", rid, tag, key())
    raise AssertionError("stale version accepted")
except Problem as problem:
    assert problem.status == 412 and problem.request_id
_, tag = api.rule("local", rid)
api.update("local", rid, {**definition, "remote_port": 444}, tag, key())
assert api.rule("local", rid)[0]["target"]["port"] == 444
_, etag = api.rules("local")
changes = [
    {"action": "enable", "id": rid},
    {"action": "create", "rule": {**definition, "listen_port": 17444}},
]
preview = api.preview("local", changes, etag)
assert preview["changed"] == 2
result = api.commit("local", changes, etag, key(), preview["preview_id"])
assert result["status"] == "applied"
for rule in result["rule_ids"]:
    api.delete("local", rule, api.rule("local", rule)[1], key())


def approve(code):
    c = http.client.HTTPConnection(control.hostname, control.port, timeout=5)
    c.request(
        "POST",
        "/api/authorizations/approve",
        json.dumps({"code": code}),
        headers={
            "Content-Type": "application/json",
            "Authorization": "Bearer " + env("OWNER"),
        },
    )
    assert c.getresponse().status == 200
    c.close()


oauth = OAuth(
    env("CLIENT"), env("SECRET"), env("REDIRECT"), env("ORIGIN"), ca_file=env("CA")
)
start, state, verifier = oauth.authorize(["servers:read"])
tls = ssl.create_default_context(cafile=env("CA"))
c = http.client.HTTPSConnection(origin.hostname, origin.port, context=tls, timeout=8)
c.request("GET", "/oauth/authorize?" + urlsplit(start).query)
html = c.getresponse().read().decode()
approve(re.search(r"<strong>([0-9A-F-]+)</strong>", html)[1])
ticket = re.search(r'name="ticket" value="([a-zA-Z0-9_-]+)"', html)[1]
c.request(
    "POST",
    "/oauth/finish",
    urlencode({"ticket": ticket}),
    headers={"Content-Type": "application/x-www-form-urlencoded"},
)
callback = c.getresponse().getheader("Location")
c.close()
tokens = oauth.exchange(callback, state, verifier)
rotated = oauth.refresh(tokens["refresh_token"])
assert Client(rotated["access_token"], env("ORIGIN"), ca_file=env("CA")).servers()
oauth.revoke(rotated["access_token"])
device = oauth.device(["servers:read"])
approve(device["user_code"])
oauth.revoke(oauth.poll(device["device_code"])["refresh_token"])

sample = json.loads(env("SIGNATURE"))
body = base64.b64decode(sample["raw"])
headers = {
    "X-Realmctl-Timestamp": sample["timestamp"],
    "X-Realmctl-Delivery": sample["id"],
    "X-Realmctl-Signature": sample["signature"],
}
assert verify_delivery(sample["secret"], headers, body)["id"] == sample["id"]
try:
    verify_delivery(sample["secret"], headers, body + b" ")
    raise AssertionError("accepted modified message")
except ValueError:
    pass
_, signature = connector_response(
    sample["secret"],
    sample["id"],
    {
        "id": "0123456789abcdef",
        "action": "servers",
        "expires_at": "2026-12-19T12:01:00Z",
    },
)
assert signature == sample["reply"]

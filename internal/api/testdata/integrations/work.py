"""Exercise all workflow operations through the distributed Python client."""

import os
import sys
import time
from pathlib import Path
from urllib.parse import urlsplit
from uuid import uuid4

sys.path.insert(0, str(Path(__file__).resolve().parents[4] / "sdk/python"))
from realmctl import Client, Problem


def key():
    return uuid4().hex


def finish(job):
    for _ in range(160):
        row = api.operation(job["operation_id"])
        if row["status"] not in ("executing", "approved"):
            assert row["status"] == "success", row
            return row
        time.sleep(0.05)
    raise TimeoutError("queue did not drain")


origin = os.environ["RSDK_ORIGIN"]
assert urlsplit(origin).hostname == "127.0.0.1"
api = Client(os.environ["RSDK_KEY"], origin, ca_file=os.environ["RSDK_CA"])
relay = os.environ["RSDK_RELAY"]
assert "paths" in api.capabilities()["features"]
assert api.server_page(limit=1)["has_more"]
assert api.server_page(limit=1, offset=1)["items"][0]["id"] == relay
assert api.server("local")["business"]["addresses"][0]["id"] == "main"
assert api.permissions("local")["can_create"]
assert api.ports("local")["reserved"][0]["start"] == 20006
probe = {"listen_addr": "0.0.0.0", "tcp": True, "udp": True}
found = api.check_ports("local", {**probe, "start": 20001, "count": 2, "step": 2})
assert not found["reserved"]
assert [p["port"] for p in found["items"]] == [20001, 20003]
assert (
    api.check_ports("local", {**probe, "ports": [20005]})["items"][0]["reason"]
    == "excluded_port"
)
assert api.usage()["max_paths"] == 50
spec = {
    "name": "HK-A",
    "group": "HK",
    "priority": 2,
    "external_id": "py-31",
    "client_address_id": "main",
    "tcp": True,
    "udp": True,
    "enabled": True,
    "hops": [
        {"server_id": "local", "listen_addr": "0.0.0.0", "listen_port": 20001},
        {
            "server_id": relay,
            "listen_addr": "0.0.0.0",
            "listen_port": 30001,
            "address_id": "inside",
        },
    ],
    "target_host": "192.0.2.6",
    "target_port": 443,
}
intent = {"paths": [{"action": "create", "path": spec}]}
plan = api.preview_paths(intent)
assert plan[0]["can_execute"] and plan[0]["actions"] == 2
token = key()
job = api.submit_paths(intent, plan, token)
assert job["duplicate"] is False
row = finish(job)
pid = row["path_ids"][0]
assert api.submit_paths(intent, plan, token)["duplicate"] is True
assert row["steps"][0]["server_id"] == relay and row["steps"][0]["status"] == "verified"
assert row["steps"][0]["changes"][0]["rule_id"]
assert api.paths(limit=1, since="2020-01-01T00:00:00Z")["items"][0]["id"] == pid
assert api.path(pid)[0]["permissions"]["can_update"]
assert api.rule_page("local", limit=1)[0]["items"][0]["path_ids"] == [pid]
assert api.check_path(pid)["queued"] and api.check_paths([pid])["queued"]
assert api.health()["items"][0]["path_id"] == pid
assert api.path_health(pid)["udp"] == "unverified"
assert not api.test_points()["items"]
assert api.events(limit=10)["stream_id"]
change = {**spec, "priority": 4}
update = {"paths": [{"action": "update", "id": pid, "path": change}]}
finish(api.update_path(pid, change, api.preview_paths(update), key()))
assert api.path(pid)[0]["priority"] == 4
delete = {"paths": [{"action": "delete", "id": pid}]}
draft = api.preview_proposal(delete)
pending = api.submit_proposal(delete, draft, key())
assert pending["status"] == "pending"
listing = api.proposals()
assert (
    listing["items"][0]["id"] == pending["id"] and "reviewer" not in listing["items"][0]
)
read, etag = api.proposal(pending["id"])
assert read["status"] == "pending"
assert api.cancel_proposal(pending["id"], etag)["status"] == "cancelled"
finish(api.delete_path(pid, api.preview_paths(delete), key()))
assert not api.paths()["items"]
try:
    api.path(pid)
    raise AssertionError("deleted path returned")
except Problem as e:
    assert e.status == 404 and e.code == "not_found"
rule = {
    "name": "node",
    "listen_addr": "0.0.0.0",
    "listen_port": 20300,
    "remote_host": "192.0.2.6",
    "remote_port": 443,
    "tcp": True,
    "udp": False,
    "enabled": False,
}
edit = {
    "rules": [{"server_id": "local", "changes": [{"action": "create", "rule": rule}]}]
}
saved = finish(api.submit_intent(edit, api.preview_intent(edit), key()))
rid = saved["steps"][0]["changes"][0]["rule_id"]
assert api.rule("local", rid)[0]["owned"]
remove = {
    "rules": [{"server_id": "local", "changes": [{"action": "delete", "id": rid}]}]
}
finish(api.submit_intent(remove, api.preview_intent(remove), key()))
assert not api.rules("local")[0]["items"]

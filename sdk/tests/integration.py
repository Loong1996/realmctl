"""Run all three clients against a temporary TLS controller and independent Node."""
import contextlib
from copy import deepcopy
import http.cookiejar
import http.server
import json
import os
from pathlib import Path
import socket
import ssl
import subprocess
import sys
import tempfile
import threading
import time
import urllib.request

SDK = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(SDK / "python"))
from hopaxis import APIError, Client


def check_schema(name, value):
    if "--schema" in sys.argv:
        from schema import validator
        validator(name).validate(value)


def extended_previews(writer, state, raw_preview):
    """Exercise planner-only options without deploying tunnels or contacting any target."""
    catalog = deepcopy(state["catalog"])
    catalog["nodes"][0].update(pool="24000-24003", egress_ip="10.0.0.1")
    hops = [f"hop-{i}" for i in range(8)]
    catalog["nodes"].extend([
        {"id": "x", "address": "10.0.0.2", "pool": "25001"},
        {"id": "y", "address": "10.0.0.3", "pool": "25002", "reachable_from": {"edge": "10.0.1.3"}},
        {"id": "second", "address": "10.0.0.4", "pool": "24000-24003"},
    ])
    catalog["nodes"].extend({"id": hop, "address": f"10.0.2.{i}", "pool": "25003-25010"}
                            for i, hop in enumerate(hops, 1))
    template = catalog["templates"][0]
    service = catalog["services"][0]
    catalog["services"] = [service]
    service["port"] = 24001

    def preview():
        check_schema("Catalog", catalog)
        result = writer.preview(state["revision"], catalog)
        check_schema("Preview", result)
        plan = result["plan"]
        # Check the wire response too. SDK redaction must not hide a leak in
        # the controller itself, even in runs without the schema dependencies.
        assert raw_preview(catalog)["plan"] == plan
        for listener in plan["listeners"]:
            links = [listener.get("fxp", {}), *listener.get("fxp_alternates", [])]
            assert all(link.keys() <= {"link_id", "protocol", "endpoint", "v3_transport", "v3_options", "routed", "next"}
                       for link in links)
            assert "self_targets" not in listener and "shared" not in listener
            tunnels = [listener.get("tunnel", {}), *listener.get("alternatives", []),
                       *listener.get("relay_chain", [])]
            for path in listener.get("relay_paths", []):
                tunnels.extend(path["relay_chain"] + path["exits"])
            for tunnel in tunnels:
                assert tunnel.keys() <= {"relay_id", "protocol", "endpoint", "targets", "carrier"}
        return plan

    transport = template.pop("transport", None)
    template["policy"] = dict(strategy="failover", exits=["x","y"], retry_seconds=10,
                              dial_timeout_ms=1250, probe_seconds=15, probe_failures=3, probe_successes=2, no_failback=True)
    native = preview()
    assert all("checks" not in l["native_route"] and "tunnel" not in l for l in native["listeners"])
    front, = (l for l in native["listeners"] if l["role"] == "entry")
    assert not front["target"] and front["native_route"]["branches"] == native["routes"][0]["exits"]
    del template["policy"]
    if transport is not None:
        template["transport"] = transport
    template["wireguard"] = "wg-edge"
    catalog["destinations"][0]["target"] = "10.0.0.8:443"
    assert preview()["listeners"][0]["wireguard"] == "wg-edge"
    del template["wireguard"]
    template["driver"] = "gost"
    template["paths"].append({"entry": "second"})
    template["policy"] = {"strategy": "reverse", "exits": ["x"]}
    plan = preview()
    connectors = [l for l in plan["listeners"] if l["strategy"] == "reverse-exit"]
    assert len(plan["routes"]) == len(connectors) == 2
    assert all(l["port"] == 0 for l in connectors)
    assert len({l["tunnel"]["relay_id"] for l in connectors}) == 2

    for strategy in ("failover", "round_robin", "latency", "random", "ip_hash"):
        template["policy"] = {"strategy": strategy, "exits": ["x", "y"]}
        template["paths"] = [{"entry": "edge"}, {"entry": "second", "hops": hops}]
        plan = preview()
        for route in plan["routes"]:
            assert [branch["node_id"] for branch in route["exits"]] == ["x", "y"]
        entries = {l["node_id"]: l for l in plan["listeners"] if l["role"] == "entry"}
        assert entries["edge"]["strategy"] == strategy
        assert entries["edge"]["alternatives"][0]["endpoint"] == "10.0.1.3:25002"
        assert entries["second"]["strategy"] == "chain-" + strategy
        assert [t["endpoint"] for t in entries["second"]["relay_chain"]] == [
            f"10.0.2.{i}:25003" for i in range(1, 9)]
        assert {l["node_id"] for l in plan["listeners"] if l.get("relay_hop")} == set(hops)
    # The same WireGuard peer must have one inner address from every upstream.
    del catalog["nodes"][2]["reachable_from"]
    template["wireguard"] = "wg-mesh"
    assert all(l["wireguard"] == "wg-mesh" for l in preview()["listeners"])
    template["paths"] = [{"entry": "edge"}]
    for carrier in ("tcp", "mux-tcp"):
        template["carrier"] = carrier
        plan = preview()
        assert len(plan["listeners"]) == 3
        for listener in plan["listeners"]:
            assert listener["wireguard"] == "wg-mesh"
            assert listener["tunnel"]["carrier"] == carrier
        assert plan["listeners"][0]["alternatives"][0]["carrier"] == carrier
    del template["carrier"]
    del template["policy"], template["wireguard"], template["transport"]
    template["paths"] = [{"entry": "edge", "hops": ["x"]}]
    for driver, protocol in (("fxp-v1", "both"), ("fxp-v2udp", "udp"), ("fxp-v2udp", "tcp"),
                             ("fxp-v2udp", "both"), ("fxp-v3", "both")):
        template.update(driver=driver, protocol=protocol)
        plan = preview()
        entry, exit_node = plan["listeners"]
        link = {"link_id": exit_node["id"], "protocol": template["protocol"]}
        assert exit_node["fxp"] == link
        assert entry["fxp"] == dict(link, endpoint="10.0.0.2:25001")
    default = plan
    for mode in ("tls", "http", "ws"):
        template["fxp_v3_transport"] = mode
        plan = preview()
        options = dict(multiplex=False, server_name="transport.example") if mode == "tls" else dict(
            multiplex=True, path="/gateway", user_agent="HopAxis SDK", host="transport.example")
        template["fxp_v3_options"] = options
        assert all(x["fxp"]["v3_options"] == options for x in preview()["listeners"])
        del template["fxp_v3_options"]
        if mode == "tls":
            assert plan == default
        else:
            entry, exit_node = plan["listeners"]
            link = {"link_id": exit_node["id"], "protocol": "both", "v3_transport": mode}
            assert exit_node["fxp"] == link
            assert entry["fxp"] == dict(link, endpoint="10.0.0.2:25001")
    del template["fxp_v3_transport"]

    # A01/A05/A07/A09 exercise the combined plan and the unfiltered HTTP payload.
    # Nothing here is applied to the mTLS Node.
    original_limits = deepcopy(catalog["nodes"][0]["limits"])
    original_template = deepcopy(template)
    catalog["nodes"][0]["limits"].update(block_http=True, block_socks=True, block_tls=True,
                                           handshake_ms=600, inspect_reply=True)
    service["shared_quota"] = dict(quota_bytes=134217728, reset="daily", multiplier_milli=1250, direction="max")
    template.update(driver="fxp-v2udp", paths=[dict(entry="edge", hops=hops[:2])],
                    meter=True, policy=dict(strategy="ip_hash", exits=["x", "y"]))
    routed = preview()
    assert len(routed["listeners"]) == 7
    routed_entry, = [l for l in routed["listeners"] if l["role"] == "entry"]
    assert routed_entry["strategy"] == "ip_hash"
    assert routed_entry["node_limits"]["block_http"] and routed_entry["node_limits"]["block_tls"]
    assert routed_entry["node_limits"]["inspect_reply"] and routed_entry["node_limits"]["handshake_ms"] == 600
    for driver in ("fxp-v1", "fxp-v3"):
        template["driver"] = driver
        group = preview()
        edge, = [item for item in group["listeners"] if item["role"] == "entry"]
        assert edge["fxp"]["routed"] and len(edge["fxp_alternates"]) == 1
    primary = routed_entry["fxp"]
    secondary, = routed_entry["fxp_alternates"]
    assert primary["routed"] and secondary["routed"] and primary["next"] != secondary["next"]
    assert all(len(b["listener_ids"]) == 4 for b in routed["routes"][0]["exits"])
    template.clear()
    template.update(original_template)
    catalog["nodes"][0]["limits"] = original_limits
    del service["shared_quota"]

    del service["destination_id"]
    addresses = [service["target"], "127.0.0.1:1236"]
    for driver in ("native", "gost"):
        template.update(driver=driver, paths=[{"entry": "edge", "hops": ["x"] if driver == "gost" else []}])
        for strategy in ("failover", "round_robin", "random", "ip_hash"):
            service["targets"] = {"strategy": strategy, "addresses": addresses}
            plan = preview()
            assert plan["listeners"][0]["targets"] == service["targets"]
            assert len(plan["routes"]) == 1 and plan["routes"][0]["target"] == addresses[0]
            if driver == "gost":
                assert plan["listeners"][1]["tunnel"]["targets"] == addresses

    template.update(driver="native", protocol="tcp", paths=[{"entry": "edge"}])
    service.update(listen_family="ipv4", target_family="ipv4", targets=dict(strategy="failover",
                   addresses=addresses, probe_seconds=10, fail_seconds=20, recover_seconds=40,
                   keep_sessions=True, no_failback=True))
    replica = preview()["listeners"][0]
    assert replica["listen_family"] == replica["target_family"] == "ipv4"
    assert replica["targets"] == service["targets"]
    for field in ("listen_family", "target_family"):
        del service[field]
    service["targets"] = {"strategy": "ip_hash", "addresses": addresses}
    template.update(driver="gost", protocol="both")

    # Exercise the feedback configuration in preview only. No real NIC is needed.
    dynamic = catalog["nodes"][0]["limits"]["dynamic"]
    dynamic.update(interface="eth0", direction="max", burst_ms=8, step_mbps=5)
    primary = {"entry": "edge", "hops": [*hops[:2], "x"], "hop_candidates": [[], [hops[2]]]}
    template.update(paths=[primary], wireguard="wg-mesh")
    fixed = preview()
    assert fixed["listeners"][0]["strategy"] == "chain-backup-fixed"
    assert len(fixed["routes"][0]["relay_paths"]) == 1
    assert "exits" not in fixed["routes"][0]["relay_paths"][0]
    del primary["hop_candidates"]
    assert preview()["listeners"][0]["strategy"] == "chain-fixed"

    catalog["entry_groups"] = [{"id": "in", "name": "入口", "nodes": ["edge", "second"]}]
    catalog["exit_groups"] = [{"id": "out", "name": "出口", "nodes": ["x", "y"]}]
    template.update(entry_group="in", exit_group="out", policy={"strategy": "failover"},
                    paths=[{"entry": "second", "hops": [hops[0]]}],
                    group_path={"hops": hops[:2], "hop_candidates": [[], [hops[2]]]})
    for carrier in ("tls", "wss", "mux-tls", "mux-wss"):
        template["carrier"] = carrier
        plan = preview()
        entries = {l["node_id"]: l for l in plan["listeners"] if l["role"] == "entry"}
        assert entries["edge"]["node_limits"]["dynamic"] == dynamic
        assert entries["second"]["strategy"] == "chain-failover"
        assert entries["edge"]["strategy"] == "chain-backup-failover"
        alt, = entries["edge"]["relay_paths"]
        assert len(alt["relay_chain"]) == len(alt["exits"]) == 2
        assert all(t.get("carrier", "tls") == carrier for t in alt["relay_chain"] + alt["exits"])
        route = next(r for r in plan["routes"] if r["entry"] == "edge")
        assert [e["node_id"] for e in route["relay_paths"][0]["exits"]] == ["x", "y"]
    return catalog


def wait(fn):
    end = time.monotonic() + 20
    while not fn():
        if time.monotonic() > end:
            raise TimeoutError("controller or Node")
        time.sleep(0.1)


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


@contextlib.contextmanager
def run(*args):
    # Never inherit a developer's controller DB, proxy, external drivers or update bridge.
    proc = subprocess.Popen(args, env=local_env())
    try:
        yield
    finally:
        proc.terminate()
        proc.wait(timeout=15)


def local_env():
    return {k: os.environ[k] for k in ("PATH", "TMPDIR", "TEMP", "SYSTEMROOT") if k in os.environ}


@contextlib.contextmanager
def credential_fixture(cert, key):
    """Send deliberately invalid Node-only fields to all three SDKs over loopback."""
    tunnel = {"relay_id": "t", "protocol": "tcp", "endpoint": "192.0.2.1:443", "carrier": "mux-wss"}
    fxp = {"link_id": "f", "protocol": "udp"}
    v3 = {"link_id": "v", "protocol": "both", "v3_transport": "ws"}

    def listener(t):
        return {"tunnel": t, "relay_chain": [t], "alternatives": [t],
                "relay_paths": [{"relay_chain": [t], "exits": [t]}]}

    expected = [{"fxp": fxp}, listener(tunnel), {"fxp": v3},
                {"stream": {"ref": "fixture"}, "native_route": {"probe_seconds": 15}, "fxp_alternates": [fxp, v3]}]
    exposed = dict(tunnel, username="u", password="p", ca="ca", cert="c", key="k", server_name="s")
    listeners = [{"fxp": dict(fxp, key="k")}, listener(exposed), {"fxp": dict(v3, key="k")}]
    listeners.append({"stream": {"ref": "fixture", "material": {"private_key": "private"}},
                      "native_route": {"probe_seconds": 15, "checks": {"ix": "private"}},
                      "fxp_alternates": [dict(fxp, key="secret"), dict(v3, key="hidden")],
                      "shared": [{"id": "private"}], "self_targets": {"public": True}})
    node = dict(id="edge", enrolled=True, online=True, last_seen=None, version="test", revision=1,
                error="", diverged=False, meter_error="", interfaces=["eth0"], rx_rate=1, tx_rate=2,
                limits=dict(upload_limited=False, download_limited=False, connections=0, ips=0),
                exits=[], drivers=["native", "fxp-v3", "fxp-v3-http-v1", "fxp-v3-ws-v1", "gost-wg-tcp-v1"])
    edge = dict(id="edge", address="example.org", primary_ipv4="192.0.2.7", primary_ipv6="2001:db8::7")
    service = dict(id="fixture", shared_quota={"quota_bytes": 32768})
    catalog = dict(nodes=[edge], mappings=None, templates=None, services=[service])
    public = dict(version="test", revision=1, catalog=catalog, plan=dict(listeners=expected),
                  nodes=[node], jobs=[], usage=[], history=[], keys=None, controller="", fingerprint="")
    if "--schema" in sys.argv:
        from schema import schemas
        assert node.keys() == schemas["NodeStatus"]["properties"].keys()
        assert public.keys() == schemas["State"]["properties"].keys()
    hidden_drivers = ["plugins-v1", "bbr-write-v1", "bbr-tuning-v1", "self-target-v1",
                      "management-relay-v1", "management-relay-front-v1", "kernels-v1", "power-off-v1",
                      "support-pack-v1", "ingress-v1", "ingress-nft-v1", "ingress-iptables-v1", "ingress-managed-v1",
                      "host-net-v1-" + "d"*32, "node-auth-v1-" + "1"*15,
                      "bbr-host-v1-native-" + "a"*32, "bbr-no-host-v1", "bbr-kernel-request-v1",
                      "bbr-tuning-v2", "lifecycle-v1", "external-services-v1",
                      "local-address-v1", "source-stats-v1", "source-conntrack-v1",
                      "wg-managed-v1", "forwardxwg-v1", "mimic-0.7.1", "health-probes-v1",
                      "carrier-check-v1", "mimic-needs-module", "forwardxwg-needs-version"]
    private = dict(node, drivers=node["drivers"] + hidden_drivers,
                   resources=dict(primary={"ipv4": {"selected": "hidden"}}), primary={"ipv6": {}},
                   gost_wg_grants={"private": "hidden"})
    private_catalog = dict(catalog, services=[dict(service, self={"managed": True}, grant_quota={"pool_id": "test"})])
    body = json.dumps(dict(public, nodes=[private], plan=dict(listeners=listeners), catalog=private_catalog,
                           entry_visibility={"groups": ["private"]}, site_pages=[{"name": "private"}],
                           keys=["hidden"], controller="private", fingerprint="private", staff={},
                           external_database=True, disabled_pages=[], hidden_pages=[], menu={"favorites": ["traffic"]}, update_available="test",
                           blocked_relays=["x"])).encode()

    class Handler(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *args):
            pass

    tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    tls.load_cert_chain(cert, key)
    with http.server.HTTPServer(("127.0.0.1", 0), Handler) as server:
        server.socket = tls.wrap_socket(server.socket, server_side=True)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            yield f"https://127.0.0.1:{server.server_port}", public
        finally:
            server.shutdown()
            thread.join()


@contextlib.contextmanager
def controller(tmp, binary):
    ca, key = tmp / "cert.pem", tmp / "key.pem"
    subprocess.run(["openssl", "req", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256",
                    "-x509", "-nodes", "-days", "1", "-keyout", key, "-out", ca, "-subj", "/CN=localhost",
                    "-addext", "subjectAltName=IP:127.0.0.1"], check=True, env=local_env())
    addr = f"127.0.0.1:{free_port()}"
    origin = "https://" + addr
    password = tmp / "password"
    password.write_text(os.urandom(20).hex())
    tls = ssl.create_default_context(cafile=str(ca))
    admin = urllib.request.build_opener(
        urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()),
        urllib.request.HTTPSHandler(context=tls),
    )
    # Wire-level checks must not accidentally authenticate with an admin cookie.
    api = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPSHandler(context=tls))

    def ready():
        try:
            with api.open(origin + "/healthz", timeout=2) as response:
                return response.status == 200
        except urllib.error.URLError:
            return False

    def request(path, payload=None, bearer=None):
        body = json.dumps(payload).encode() if payload is not None else None
        req = urllib.request.Request(origin + "/api/v2/" + path, body, {"Content-Type": "application/json"})
        if bearer is not None:
            req.add_header("Authorization", "Bearer " + bearer)
        opener = api if bearer is not None else admin
        with opener.open(req, timeout=5) as response:
            return json.load(response)

    with run(binary, "controller", "--unattended-setup", "--profile", "full", "--listen", addr, "--data", tmp / "ctl", "--password-file", password,
             "--tls-cert", ca, "--tls-key", key):
        wait(ready)
        request("login", {"password": password.read_text()})
        read, write = [request("keys", {"name": scope, "scope": scope})["token"] for scope in ("read", "write")]
        yield origin, ca, key, request, read, write


def integration(tmp, binary):
    with controller(tmp, binary) as (origin, ca, key, request, read, write):
        reader, writer = [Client(origin, k, ca_file=str(ca)) for k in (read, write)]
        request("apps", {"revision": request("apps")["revision"], "action": "favorites", "favorites": ["traffic"]})
        assert request("state")["menu"]["favorites"] == ["traffic"]
        assert "menu" not in request("state", bearer=read)
        assert "menu" not in request("state", bearer=write)
        state = reader.state()
        check_schema("State", state)
        assert state["keys"] is None
        for client in (reader, writer):
            for path in ("audit", "plugins", "observe/history", "staff", "staff/me", "dispatch-quota"):
                try:
                    client._request(path)
                    raise AssertionError(f"admin route accepted API key: {path}")
                except APIError as e:
                    assert e.status == 403, path
        catalog = state["catalog"]
        port = free_port()
        pins = {"primary_ipv4": "192.0.2.7", "primary_ipv6": "2001:db8::7"}
        catalog["nodes"] = [{"id": "edge", "address": "127.0.0.1", "bind": "127.0.0.1", **pins}]
        try:
            reader.preview(state["revision"], catalog)
            raise AssertionError("read-only accepted")
        except APIError as e:
            assert e.status == 403
        plan = writer.preview(state["revision"], catalog)
        job = writer.apply(plan["id"])
        assert reader.job(job["id"])["status"] == "succeeded"
        assert writer.apply(plan["id"])["revision"] == job["revision"]
        registration = request("nodes/edge/enroll", {})
        token = tmp / "token"
        token.write_text(registration["token"])
        with run(binary, "node", "--controller", origin, "--fingerprint", registration["fingerprint"],
                 "--data", tmp / "node", "--id", "edge", "--token-file", token):
            wait(lambda: reader.state()["nodes"][0]["online"])
            catalog["nodes"][0]["limits"] = {
                "max_ips": 12,
                "dynamic": {"trigger_mbps": 90, "limit_mbps": 60, "release_mbps": 30,
                            "trigger_seconds": 10, "release_seconds": 20},
            }
            catalog["destinations"] = [{"id": "land", "name": "本地", "target": "127.0.0.1:1234",
                                        "location": {"latitude": 0, "longitude": 0}}]
            catalog["entry_groups"] = [{"id": "in", "name": "入口", "nodes": ["edge"]}]
            catalog["exit_groups"] = [{"id": "out", "name": "出口", "nodes": ["edge"]}]
            catalog["templates"] = [{"id": "test", "driver": "native", "protocol": "tcp",
                                    "transport": {"proxy_send": "v2"},
                                    "paths": [{"entry": "edge"}], "allow": ["127.0.0.1"]}]
            catalog["services"] = [
                {"id": "app", "template_id": "test", "port": port, "destination_id": "land",
                 "groups": ["测试", "本地"], "restart_token": "batch-1",
                 "limits": {"quota_bytes": 1048576, "reset": "monthly", "reset_day": 3}},
                {"id": "paused", "template_id": "test", "port": 0, "disabled": True, "target": "127.0.0.1:1235",
                 "targets": {"strategy": "ip_hash", "addresses": ["127.0.0.1:1235", "127.0.0.1:1236"]}},
            ]
            check_schema("Catalog", catalog)
            plan = writer.preview(job["revision"], catalog)
            check_schema("Preview", plan)
            listener, = plan["plan"]["listeners"]
            assert listener["node_limits"]["max_ips"] == 12 and listener["restart_token"] == "batch-1"
            created = writer.apply(plan["id"])
            wait(lambda: reader.job(created["id"])["status"] == "succeeded")
            # Nodes negotiate resource sampling on their first exchange.
            privileged = request("state")
            assert privileged["nodes"][0]["resources"]["sampled_at"]
            assert {"ipv4", "ipv6"} <= privileged["nodes"][0]["resources"]["primary"].keys()
            assert privileged["keys"] and privileged["fingerprint"] and privileged["controller"]
            for client in (reader, writer):
                state = client.state()
                assert state["keys"] is None and state["fingerprint"] == state["controller"] == ""
                assert not {"staff", "disabled_pages", "hidden_pages", "menu", "external_database", "update_available"}.intersection(state)
                assert pins.items() <= state["catalog"]["nodes"][0].items()
                assert not {"resources", "primary", "gost_wg_grants"}.intersection(state["nodes"][0])
                drivers = state["nodes"][0]["drivers"]
                assert {"native", "targets-v1", "gost-chain-v1", "exit-policy-v1"}.issubset(drivers)
                assert not {"plugins-v1", "bbr-write-v1", "bbr-tuning-v1"}.intersection(drivers)
                assert state["catalog"]["services"][0]["target"] == "127.0.0.1:1234"
                assert state["catalog"]["services"][1]["targets"] == catalog["services"][1]["targets"]
                for collection in ("entry_groups", "exit_groups", "destinations"):
                    assert state["catalog"][collection] == catalog[collection]
                check_schema("State", state)
            for method, arg in ((reader.cancel, created["id"]), (reader.apply, plan["id"]),
                                (reader.rollback_preview, job["revision"])):
                try:
                    method(arg)
                    raise AssertionError("read-only accepted")
                except APIError as e:
                    assert e.status == 403
            rollback = writer.rollback_preview(job["revision"])
            check_schema("Preview", rollback)
            assert not rollback["plan"]["listeners"]
            grouped = extended_previews(writer, state, lambda c: request(
                "plans", {"revision": state["revision"], "catalog": c}, write))
            entry = f"127.0.0.1:{port}"
            endpoints = reader.endpoints("app")
            check_schema("Endpoints", endpoints)
            assert endpoints["endpoints"] == [{"entry": "edge", "endpoint": entry}]
            env = dict(local_env(), SDK_ORIGIN=origin, SDK_READ=read, SDK_WRITE=write, SDK_ENTRY=entry,
                       SDK_CA=str(ca), NODE_EXTRA_CA_CERTS=str(ca), NO_PROXY="127.0.0.1", no_proxy="127.0.0.1")
            with credential_fixture(ca, key) as (fixture, expected):
                assert Client(fixture, "fixture", ca_file=str(ca)).state() == expected
                env.update(SDK_FIXTURE=fixture, SDK_EXPECTED=json.dumps(expected), SDK_GROUP_CATALOG=json.dumps(grouped))
                for exe, name in [("php", "sdk.php"), ("node", "sdk.ts")]:
                    cmd = [exe, "-d", "error_reporting=-1"] if exe == "php" else [exe]
                    subprocess.run([*cmd, SDK / "tests" / name], env=env, check=True, timeout=30)
                    saved = reader.state()["catalog"]
                    assert pins.items() <= saved["nodes"][0].items()
                    for collection in ("entry_groups", "exit_groups", "destinations"):
                        assert saved[collection] == catalog[collection]
            # Only an explicit empty list should remove an optional collection.
            latest = reader.state()
            clear = latest["catalog"]
            clear["nodes"][0].update(primary_ipv4="", primary_ipv6="")
            for collection in ("entry_groups", "exit_groups", "destinations"):
                clear[collection] = []
            del clear["services"][0]["destination_id"]  # keep the materialized target
            cleared = writer.apply(writer.preview(latest["revision"], clear)["id"])
            wait(lambda: reader.job(cleared["id"])["status"] == "succeeded")
            saved = reader.state()["catalog"]
            assert not any(saved.get(k) for k in ("entry_groups", "exit_groups", "destinations"))
            assert not pins.keys() & saved["nodes"][0].keys()
            assert saved["nodes"][0]["address"] == "127.0.0.1"
            assert saved["services"][0]["target"] == "127.0.0.1:1234"
            print("PASS Python, PHP, TypeScript: TLS, scopes, redaction, batch, limits, transport, "
                  "target pools, reverse, 8-hop chains, groups, standby paths, GOST carriers, NIC limits, "
                  "WireGuard mesh, FXP multi-hop and alternate exits, shared quota, protocol filters, "
                  "primary IPs, apply, retry, job, published endpoints")


if __name__ == "__main__":
    binary = str(Path(sys.argv[1]).resolve())
    with tempfile.TemporaryDirectory() as directory:
        integration(Path(directory), binary)

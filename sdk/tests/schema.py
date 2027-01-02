"""Check the Bearer API against internal/spec, the router and all three SDKs."""
from pathlib import Path
import json
import re

from jsonschema import Draft202012Validator
from openapi_spec_validator import validate
import yaml

import models

root = Path(__file__).resolve().parents[2]
doc = yaml.safe_load((root / "sdk/openapi.yaml").read_text())
schemas = doc["components"]["schemas"]

# Explicit allowlists: new admin or Node-session structs must never become
# public simply because they were added to internal/spec.
public = set("""
    AccessGroup AccessRule Catalog Location Destination EntryGroup ExitGroup Node PortMap Mapping Template Path Service SharedQuota TargetPool
    BonusGrant BonusUse BonusPolicy BonusReport DynamicLimit NodeLimits ServiceLimits LimitReport NICLimitReport LimitUsage Transport RelayPath RelayBranch
    ExitPolicy NativeRoute ExitBranch ExitStatus Plan Route Listener Tunnel FXPLink FXPV3Options StreamLink StageEdge State History
    NodeStatus Job Usage Preview
""".split())
private = {
    "Service": {"self", "grant_quota"},
    "Listener": {"self_targets", "shared"},
    "Tunnel": {"username", "password", "ca", "cert", "key", "server_name"},
    "FXPLink": {"key"},
    "NativeRoute": {"checks"},
    "StreamLink": {"material"},
    "NodeStatus": {"resources", "gost_wg_grants", "update"},
    "State": {"entry_visibility", "site_pages", "external_database", "disabled_pages", "hidden_pages", "menu", "update_available"},  # Administrator session only.
}
routes = {
    "GET /state": "state",
    "GET /jobs/{id}": "job",
    "GET /services/{id}/endpoints": "endpoints",
    "POST /plans": "preview",
    "POST /plans/{id}/apply": "apply",
    "POST /history/{revision}/preview": "rollbackPreview",
    "POST /jobs/{id}/cancel": "cancel",
}


def validator(name):
    return Draft202012Validator({"components": doc["components"], "$ref": f"#/components/schemas/{name}"},
                                format_checker=Draft202012Validator.FORMAT_CHECKER)


def check_type(go_type, spec, field):
    if field == "Template.group_path":
        assert go_type == "Path" and spec["$ref"] == "#/components/schemas/GroupPath"
        return
    if go_type in public:
        assert spec.get("$ref") == f"#/components/schemas/{go_type}", field
        return
    if "$ref" in spec:
        spec = schemas[spec["$ref"].split("/")[-1]]
    kind = spec["type"]
    if go_type.startswith("[]"):
        assert kind in ("array", ["array", "null"]), field
        check_type(go_type[2:], spec["items"], field)
    elif go_type == "map[string]string":
        assert kind == "object" and spec["additionalProperties"]["type"] == "string", field
    else:
        expected = {"string": "string", "bool": "boolean", "float64": "number",
                    "uint16": "integer", "int": "integer", "int64": "integer", "uint64": "integer",
                    "time.Time": "string", "*time.Time": ["string", "null"]}
        assert kind == expected[go_type], (field, kind, go_type)


def check_models():
    sources = (root / "internal/spec").glob("*.go")
    go = "\n".join(p.read_text() for p in sources if not p.name.endswith("_test.go"))
    structs = dict(re.findall(r"type (\w+) struct \{(.*?)\n\}", go, re.S))
    for alias, original in re.findall(r"type (\w+) = (\w+)", go):
        if alias in public:
            structs[alias] = structs[original]
    # ServiceLimits flattens an embedded ProductRate on the wire. Keep the
    # field contract exhaustive even when either Go struct changes.
    structs["ServiceLimits"] = re.sub(r"(?m)^\s*ProductRate\s*$", lambda _: structs["ProductRate"], structs["ServiceLimits"])
    objects = {name for name, spec in schemas.items() if spec.get("type") == "object"}
    expected = public | {"Endpoints", "PublishedEndpoint", "Error", "GroupPath"}
    assert objects == expected, objects ^ expected
    for name in sorted(public):
        fields = {}
        always = set()
        for kind, key, omit in re.findall(r'(\S+)\s+`json:"(\w+)(,omitempty)?"', structs[name]):
            if key not in private.get(name, ()):
                fields[key] = kind.removeprefix("*") if omit else kind
                if not omit:
                    always.add(key)
        spec = schemas[name]
        props = spec["properties"]
        assert spec["additionalProperties"] is False, name
        assert props.keys() == fields.keys(), (name, props.keys() ^ fields.keys())
        # Catalog inputs may omit Go zero values. Response records must still
        # distinguish an absent optional field from a required nullable field.
        if name in {"State", "Job", "History", "Usage", "Preview", "Plan", "Listener", "Route",
                    "ExitBranch", "ExitStatus", "NodeStatus", "LimitReport", "LimitUsage", "Catalog",
                    "BonusGrant", "BonusUse", "BonusPolicy", "BonusReport", "FXPLink", "StreamLink", "StageEdge", "TargetPool", "EntryGroup", "ExitGroup", "NICLimitReport", "RelayPath", "RelayBranch"}:
            assert set(spec["required"]) == always, (name, always ^ set(spec["required"]))
        for key, kind in fields.items():
            if (name, key) == ("State", "keys"):
                # This placeholder is always null for read/write keys.
                assert props[key]["type"] == "null"
            else:
                check_type(kind, props[key], name + "." + key)
    for key in ("fingerprint", "controller"):
        assert schemas["State"]["properties"][key]["const"] == ""
    assert schemas["GroupPath"]["properties"].keys() == schemas["Path"]["properties"].keys()
    assert set(schemas["Tunnel"]["properties"]) == {"relay_id", "endpoint", "protocol", "targets", "carrier"}
    assert set(schemas["FXPLink"]["properties"]) == {"link_id", "endpoint", "protocol", "v3_transport", "v3_options", "routed", "next"}
    assert set(schemas["PublishedEndpoint"]["properties"]) == {"entry", "endpoint"}
    validator("StreamLink").validate({"ref": "stream-demo"})
    assert not validator("StreamLink").is_valid({"ref": "stream-demo", "material": {"private_key": "no"}})
    validator("NativeRoute").validate({})
    assert not validator("NativeRoute").is_valid({"checks": {"x": "private"}})
    native = dict(id="t", driver="native", protocol="both", paths=[dict(entry="a")], allow=["127.0.0.1"],
                  policy=dict(strategy="failover", exits=["x","y"], no_failback=True, dial_timeout_ms=300,
                              retry_seconds=10, probe_seconds=15, probe_failures=2, probe_successes=1))
    validator("Template").validate(native)
    for edit in (dict(driver="gost"),dict(protocol="udp"),dict(paths=[dict(entry="a", hops=["m"])]),
                 dict(transport={"tls_server_name":"sample.test"})):
        assert not validator("Template").is_valid(dict(native, **edit))
    models.sync(schemas)


def check_routes():
    http = (root / "internal/control/http.go").read_text()
    assert doc["security"] == [{"BearerKey": []}]
    assert doc["components"]["securitySchemes"]["BearerKey"]["scheme"] == "bearer"
    actual = {}
    for path, actions in doc["paths"].items():
        for method, operation in actions.items():
            route = method.upper() + " " + path
            assert '"' + route.replace("{revision}", "{id}") + '"' in http, route
            assert operation["x-required-scope"] == ("read" if method == "get" else "write")
            assert operation.get("security", doc["security"]) == doc["security"], route
            actual[route] = operation["operationId"]
    assert actual == routes, actual
    # Match the controller's API-key allowlist independently of the admin
    # router, so a new admin method never expands the SDK by accident.
    dispatch = http.split('else if p.scope != "admin" {', 1)[1].split("default:", 1)[0]
    assert set(re.findall(r'"(/[^"]+)"', dispatch)) == {
        path.replace("{revision}", "{id}") for path in doc["paths"]
    }


def check_examples():
    catalog = doc["paths"]["/plans"]["post"]["requestBody"]["content"]["application/json"]["example"]["catalog"]
    validator("Catalog").validate(catalog)
    service = {"id": "app", "template_id": "tpl", "port": 0}
    assert not validator("Service").is_valid(service)
    service.update(destination_id="land", groups=["香港"], restart_token="r1")
    validator("Service").validate(service)
    for groups in (["a", "a"], ["x" * 33], [str(i) for i in range(17)]):
        assert not validator("Service").is_valid(dict(service, groups=groups))
    assert not validator("ExitPolicy").is_valid({"strategy": "reverse", "exits": ["a", "b"]})
    tunnel = {"protocol": "tcp", "relay_id": "hop"}
    validator("Tunnel").validate(tunnel)
    for key in private["Tunnel"]:
        assert not validator("Tunnel").is_valid({**tunnel, key: "hidden"}), key
    for key in ("password", "totp", "plugin", "maintenance", "batch", "staff", "blocked_relays"):
        assert not validator("Catalog").is_valid({**catalog, key: {}}), key
    status = dict(id="n", enrolled=False, online=False, last_seen=None, version="", drivers=None,
                  revision=0, error="", interfaces=None, rx_rate=0, tx_rate=0)
    validator("NodeStatus").validate(status)
    for key in private["NodeStatus"] | {"primary"}:
        assert not validator("NodeStatus").is_valid({**status, key: None}), key
    assert not validator("Node").is_valid(dict(id="edge", address="edge.example.org", primary={}))
    assert not validator("Template").is_valid({
        "id": "tpl", "driver": "native", "protocol": "tcp", "paths": [{"entry": "n"}],
        "allow": ["127.0.0.1"], "wireguard": {"private_key": "hidden"},
    })


def check_primary_ips():
    example = (root / "docs/primary-ip.md").read_text().split("```json", 1)[1].split("```", 1)[0]
    node = json.loads(example)
    validator("Node").validate(node)
    validator("Node").validate(dict(node, primary_ipv4="", primary_ipv6=""))
    validator("Node").validate(dict(id="edge", address="edge.example.org"))
    validator("Node").validate(dict(node, primary_ipv4="10.0.0.1", primary_ipv6="fd00::1"))
    for v6 in ("ff::1", "fe8::1"):  # Short hextets have implicit leading zeroes.
        validator("Node").validate(dict(node, primary_ipv6=v6))
    for key, invalid in (
        ("primary_ipv4", ["2001:db8::4", "edge.example.org", "192.0.2.7:443", "10.0.0.1/24", None,
                          "0.0.0.0", "127.0.0.1", "169.254.0.10", "224.0.0.1", "255.255.255.255"]),
        ("primary_ipv6", ["192.0.2.7", "edge.example.org", "2001:db8::4%eth0", "[2001:db8::4]", None,
                          "::", "::1", "fe80::1", "ff02::1", "::ffff:192.0.2.7", "0:0:0:0:0:FFFF:c000:207"]),
    ):
        for value in invalid:
            assert not validator("Node").is_valid({**node, key: value}), (key, value)


def check_targets():
    addresses = [f"192.0.2.{i}:443" for i in range(1, 13)]
    service = {"id": "app", "template_id": "tpl", "port": 0, "target": addresses[0]}
    for strategy in ("failover", "round_robin", "ip_hash", "random"):
        pool = {"strategy": strategy, "addresses": addresses[:11]}
        validator("Service").validate(dict(service, targets=pool))
    for invalid in (addresses[:1], addresses, addresses[:1] * 2):
        assert not validator("TargetPool").is_valid(dict(pool, addresses=invalid))
    assert not validator("TargetPool").is_valid(dict(pool, strategy="latency"))
    assert not validator("Service").is_valid(dict(service, targets=pool, destination_id="land"))


def check_access():
    template = dict(id="t", driver="native", protocol="both", paths=[{"entry": "a"}],
                    access_group="office", allow=[])
    group = {"id": "office", "name": "办公入口", "default": "deny",
             "rules": [{"action": "allow", "sources": ["client.example.net", "2001:db8::/32"]},
                       {"action": "allow", "regions": ["CN-GD"], "operators": ["telecom"], "asns": [4134]}]}
    validator("Template").validate(template)
    validator("AccessGroup").validate(group)
    assert not validator("Template").is_valid(dict(template, allow=["0.0.0.0/0"]))
    assert not validator("Template").is_valid({k:v for k,v in template.items() if k != "access_group"})
    for condition in ({}, {"asns":[0]}, {"regions":["XX-123"]}, {"operators":["all"]}, {"sources":[]}):
        assert not validator("AccessRule").is_valid({"action":"allow", **condition})
    assert not validator("AccessGroup").is_valid(dict(group, rules=[]))


def check_groups():
    # Ensure the default-path examples can be submitted without adding
    # placeholder entry IDs or a second copy of the exit group's members.
    api = (root / "docs/api.md").read_text().split("## 入口组、出口组与默认路径", 1)[1]
    validator("Template").validate(json.loads(api.split("```json", 1)[1].split("```", 1)[0]))
    for kind, size in (("EntryGroup", 1000), ("ExitGroup", 8)):
        nodes = [str(i) for i in range(size)]
        group = {"id": "g", "name": "分组", "nodes": nodes}
        validator(kind).validate(group)
        for invalid in ([], ["a", "a"], [*nodes, "overflow"]):
            assert not validator(kind).is_valid(dict(group, nodes=invalid))
    path = {"hops": ["a", "b"], "hop_candidates": [[], ["c"]]}
    template = {"id": "tpl", "driver": "gost", "protocol": "tcp", "allow": ["127.0.0.1"],
                "entry_group": "in", "group_path": path, "exit_group": "out", "policy": {"strategy": "latency"}}
    for carrier in ("tls", "wss", "mux-tls", "mux-wss"):
        validator("Template").validate(dict(template, carrier=carrier))
    for key in ("group_path", "entry_group", "exit_group", "policy"):
        assert not validator("Template").is_valid({k: v for k, v in template.items() if k != key})
    assert not validator("Template").is_valid(dict(template, group_path=dict(path, entry="a")))
    assert not validator("Template").is_valid(dict(template, carrier="http"))
    for choices in (["c"], [["c", "c"]], [[str(i) for i in range(8)]], [[]] * 9):
        assert not validator("GroupPath").is_valid(dict(path, hop_candidates=choices))
    direct = dict(template, paths=[{"entry": "edge"}])
    for key in ("entry_group", "group_path", "exit_group", "policy"):
        del direct[key]
    assert not validator("Template").is_valid(dict(direct, carrier="wss"))
    assert not validator("Template").is_valid(dict(direct, driver="native", paths=[dict(path, entry="edge")]))
    reverse = dict(direct, policy={"strategy": "reverse", "exits": ["x"]}, carrier="mux-wss")
    assert not validator("Template").is_valid(reverse)


def check_nic_limits():
    limit = dict(trigger_mbps=100, limit_mbps=80, release_mbps=50, trigger_seconds=30, release_seconds=60)
    validator("DynamicLimit").validate(limit)
    for direction in ("tx", "rx", "max"):
        validator("DynamicLimit").validate(dict(limit, interface="eth0", direction=direction,
                                                burst_ms=100, step_mbps=20))
    for extra in ({"interface": "lo"}, {"interface": "dev/0"}, {"direction": "rx"}, {"step_mbps": 1},
                  {"interface": "eth0", "burst_ms": 101}, {"interface": "eth0", "direction": "total"}):
        assert not validator("DynamicLimit").is_valid({**limit, **extra})
    report = dict(interface="eth0", direction="tx", rx_rate=42, tx_rate=10, cap_mbps=100, burst_bytes=62500)
    for state in ("sampling", "normal", "reducing", "limited", "recovering", "degraded"):
        validator("LimitReport").validate(dict(upload_limited=False, download_limited=False,
                                               connections=1, ips=1, nic=dict(report, state=state)))
    assert not validator("NICLimitReport").is_valid(dict(report, state="unknown"))


def check_links():
    hops = [f"hop-{i}" for i in range(8)]
    template = {"id": "tpl", "driver": "gost", "protocol": "both", "allow": ["127.0.0.1"],
                "paths": [{"entry": "a"}, {"entry": "b"}]}
    reverse = {"strategy": "reverse", "exits": ["x"]}
    validator("Template").validate(dict(template, policy=reverse))
    assert not validator("Template").is_valid(dict(template, policy=reverse, wireguard="wg"))
    validator("Template").validate(dict(template, paths=[{"entry":"a"}], policy={**reverse,"reverse_address":"10.0.0.1","reverse_port":17001}, wireguard="wg"))
    assert not validator("Template").is_valid(dict(template, wireguard="wg"))
    chained = dict(template, paths=[{"entry": "a", "hops": hops}])
    policy = {"strategy": "round_robin", "exits": ["x", "y"]}
    validator("Template").validate(dict(chained, policy=policy, wireguard="wg"))
    assert not validator("Template").is_valid(dict(chained, policy=reverse))
    validator("Template").validate(chained)
    assert not validator("ExitPolicy").is_valid(dict(policy, strategy="chain-round_robin"))
    tunnel = {"protocol": "tcp", "relay_id": "x", "endpoint": "192.0.2.1:443"}
    chain = [dict(tunnel, relay_id=hop) for hop in hops]
    listener = dict(id="l", node_id="a", driver="gost", bind="", target="192.0.2.4:443",
                    port=443, protocol="tcp", allow=[], meter=False, service_id="app", role="entry")
    entry = dict(listener, tunnel=tunnel, relay_chain=chain, alternatives=[dict(tunnel, relay_id="y")])
    for strategy in ("chain-failover", "chain-round_robin", "chain-latency", "chain-ip_hash", "chain-random"):
        entry["strategy"] = strategy
        validator("Listener").validate(entry)
    for invalid in ([], chain * 2, [dict(tunnel, protocol="udp")], [dict(tunnel, password="hidden")]):
        assert not validator("Listener").is_valid(dict(entry, relay_chain=invalid))
    assert not validator("Listener").is_valid(dict(entry, strategy="chain-reverse"))
    fixed = dict(listener, tunnel=tunnel, relay_chain=chain[:2], strategy="chain-fixed")
    validator("Listener").validate(fixed)
    alt = {"relay_chain": chain[2:4], "exits": [tunnel]}
    backup = dict(fixed, strategy="chain-backup-fixed", relay_paths=[alt])
    validator("Listener").validate(backup)
    assert not validator("Listener").is_valid(dict(fixed, strategy="chain-backup-fixed"))
    assert not validator("Listener").is_valid(dict(backup, relay_paths=[alt] * 8))
    for branch in ("relay_chain", "exits"):
        for key in private["Tunnel"]:
            assert not validator("RelayPath").is_valid({**alt, branch: [{**tunnel, key: "secret"}]})
    status = dict(listener_id="l", service_id="s", connected=True, branch=1, latency_ms=3)
    validator("ExitStatus").validate(dict(status, relay_path=7))
    assert not validator("ExitStatus").is_valid(dict(status, relay_path=8))
    for driver in ("fxp-v1", "fxp-v2udp", "fxp-v3"):
        fxp = dict(template, driver=driver, paths=[{"entry": "a", "hops": ["x"]}])
        for protocol in ("tcp", "udp", "both"):
            validator("Template").validate(dict(fxp, protocol=protocol))
        validator("Template").validate(fxp)
        validator("Template").validate(dict(fxp, wireguard="wg"))
        validator("Template").validate(dict(fxp, paths=[{"entry": "a", "hops": ["x", "y"]}]))
        validator("Template").validate(dict(fxp, policy={"strategy": "ip_hash", "exits": ["x", "y"]}, paths=[{"entry": "a", "hops": ["m", "n"]}]))
        rev = dict(fxp, wireguard="wg", policy={**reverse, "publish_private": True}, paths=[{"entry": "a"}])
        assert validator("Template").is_valid(rev) == (driver == "fxp-v2udp")
        assert not validator("Template").is_valid(dict(fxp, paths=[{"entry": "a", "hops": ["x"], "mapping": "v"}]))
        for invalid in (None, []):
            assert not validator("Template").is_valid(dict(fxp, paths=[{"entry": "a", "hops": invalid}]))
        link = {"link_id": "x", "protocol": fxp["protocol"], "endpoint": "192.0.2.1:443"}
        linked = dict(listener, driver=driver, protocol=fxp["protocol"], fxp=link)
        validator("Listener").validate(linked)
        assert not validator("Listener").is_valid(dict(linked, fxp=dict(link, key="hidden")))


def check_v24():
    direct = dict(id="t", driver="native", protocol="tcp", paths=[dict(entry="edge")], allow=["127.0.0.1"])
    dual = dict(direct, listen_family="ipv6", target_family="ipv4")
    validator("Template").validate(dual)
    for invalid in ({"driver": "fxp-v2udp"}, {"wireguard": "wg"}, {"target_family": "auto"}):
        assert not validator("Template").is_valid({**dual, **invalid})
    for driver in ("socat", "nftables-managed", "iptables-managed"):
        validator("Template").validate(dict(direct, driver=driver, protocol="both"))
    for driver in ("nftables-managed", "iptables-managed"):
        assert not validator("Template").is_valid(dict(direct, driver=driver, paths=[dict(entry="edge", hops=["other"])]))
    opts = dict(multiplex=False, host="peer.example:8443", user_agent="HopAxis SDK", path="/auth")
    v3 = dict(direct, driver="fxp-v3", paths=[dict(entry="edge", hops=["mid", "exit"])],
              fxp_v3_options=opts, fxp_v3_transport="ws")
    validator("Template").validate(v3)
    for option in ({}, {"key": "x"}, {"server_name": "peer.example"}, {"path": "//x"}, {"path": "/a?b"},
                   {"user_agent": "x\ny"}, {"host": "peer@example.org"}):
        assert not validator("Template").is_valid(dict(v3, fxp_v3_options=option)), option
    assert not validator("Template").is_valid(dict(v3, fxp_v3_transport="tls"))
    validator("Template").validate(dict(v3, fxp_v3_options={"server_name": "peer.example"}, fxp_v3_transport="tls"))
    validator("NodeLimits").validate(dict(inspect_reply=True, handshake_ms=200, block_tls=True))
    for delay in (99, 3001):
        assert not validator("NodeLimits").is_valid(dict(block_tls=True, handshake_ms=delay))
    policy = dict(strategy="failover", exits=["a", "b"], publish_private=True)
    assert not validator("ExitPolicy").is_valid(policy)
    config = dict(addresses=["a.example:80", "b.example:80"], strategy="failover",
                  probe_seconds=10, fail_seconds=20, recover_seconds=40, no_failback=True, keep_sessions=True)
    validator("TargetPool").validate(config)
    assert not validator("TargetPool").is_valid(dict(config, probe_seconds=4))
    validator("ServiceLimits").validate(dict(rate_mode="shared", rate_shares=2, trigger_mbps=40,
                         limit_mbps=20, release_mbps=10, trigger_seconds=2, release_seconds=20, cooldown_seconds=5))


def check_transports():
    features = set(schemas["NodeStatus"]["properties"]["drivers"]["examples"][0])
    assert {"fxp-v3-http-v1", "fxp-v3-ws-v1", "gost-wg-tcp-v1"} <= features
    assert not features & {"plugins-v1", "bbr-write-v1", "bbr-tuning-v1"}
    template = dict(id="t", driver="fxp-v3", protocol="both", allow=["127.0.0.1"],
                    paths=[dict(entry="edge", hops=["exit"])])
    listener = dict(id="l", node_id="edge", driver="fxp-v3", bind="", target="127.0.0.1:443",
                    port=443, protocol="both", allow=[], meter=False, service_id="svc", role="entry")
    link = dict(link_id="exit", protocol="both", endpoint="10.0.0.2:23000")
    for mode in ("tls", "http", "ws"):
        fxp = dict(template, fxp_v3_transport=mode)
        for protocol in ("tcp", "both"):
            validator("Template").validate(dict(fxp, protocol=protocol))
        assert not validator("Template").is_valid(dict(fxp, protocol="udp"))
        for driver in ("fxp-v1", "fxp-v2udp", "gost", "native"):
            assert not validator("Template").is_valid(dict(fxp, driver=driver))
        linked = dict(listener, fxp=dict(link, v3_transport=mode))
        if mode == "tls":
            assert not validator("Listener").is_valid(linked)  # TLS is omitted on the wire.
        else:
            validator("Listener").validate(linked)
            assert not validator("Listener").is_valid(dict(linked, driver="fxp-v1"))
            assert not validator("Listener").is_valid(dict(linked, protocol="udp"))
            assert not validator("FXPLink").is_valid(dict(linked["fxp"], protocol="udp"))
            assert not validator("FXPLink").is_valid(dict(linked["fxp"], key="hidden"))
    for mode in ("wss", "tcp", "HTTP", "ws ", None):
        assert not validator("Template").is_valid(dict(template, fxp_v3_transport=mode))
        assert not validator("FXPLink").is_valid(dict(link, v3_transport=mode))

    policy = dict(strategy="failover", exits=["x", "y"])
    for carrier in ("tcp", "mux-tcp"):
        gost = dict(template, driver="gost", carrier=carrier)
        assert not validator("Template").is_valid(gost)
        gost["wireguard"] = "wg-site"
        validator("Template").validate(gost)
        grouped = dict(gost, entry_group="group", group_path=dict(hops=["exit"]))
        validator("Template").validate(grouped)
        for invalid in ({}, {"hops": ["mid", "exit"]}, {"hops": ["exit"], "mapping": "vendor"},
                        {"hops": ["exit"], "hop_candidates": [[]]}):
            assert not validator("Template").is_valid(dict(grouped, group_path=invalid))
            assert not validator("Template").is_valid(dict(gost, paths=[dict(invalid, entry="edge")]))
        direct = dict(grouped, group_path={}, paths=[{"entry": "edge"}], policy=policy)
        validator("Template").validate(direct)
        assert not validator("Template").is_valid(dict(gost, policy=policy))
        assert not validator("Template").is_valid(dict(direct, group_path={"hops": ["mid"]}))
        assert not validator("Template").is_valid(dict(direct, policy=dict(strategy="reverse", exits=["x"])))
        tunnel = dict(relay_id="x", protocol="tcp", carrier=carrier, endpoint="10.0.0.2:23000")
        l = dict(listener, driver="gost", protocol="tcp", tunnel=tunnel)
        assert not validator("Listener").is_valid(l)
        validator("Listener").validate(dict(l, wireguard="wg-site"))
        other = "tcp" if carrier == "mux-tcp" else "mux-tcp"
        mixed = dict(l, wireguard="wg-site", strategy="failover", alternatives=[dict(tunnel, carrier=other)])
        assert not validator("Listener").is_valid(mixed)
        assert not validator("RelayChain").is_valid([tunnel])


if __name__ == "__main__":
    validate(doc)
    check_models()
    check_routes()
    check_examples()
    check_primary_ips()
    check_targets()
    check_access()
    check_groups()
    check_nic_limits()
    check_links()
    check_transports()
    check_v24()
    print(f"PASS OpenAPI 3.1, {len(public)} Go models, {len(routes)} API key paths, Python/PHP/TypeScript types")

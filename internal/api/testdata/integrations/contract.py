"""Validate the OpenAPI document, actual app responses, SSE data and headers."""

import json
import re
import sys
from pathlib import Path

import yaml
from jsonschema import Draft202012Validator, FormatChecker
from openapi_spec_validator import validate

if not __debug__:
    raise SystemExit("Run without -O.")
if len(sys.argv) < 2:
    raise SystemExit("Usage: python contract.py SDK.json NODES.json [TRACE3.json ...]")

spec_path = Path(__file__).resolve().parents[3] / "web/openapi.yaml"
doc = yaml.safe_load(spec_path.read_text(encoding="utf-8"))
validate(doc)


def resolve(v):
    while "$ref" in v:
        path = v["$ref"]
        assert path.startswith("#/components/")
        v = doc
        for p in path[2:].split("/"):
            v = v[p]
    return v


def check(value, schema):
    validator = Draft202012Validator(
        {"components": doc["components"], "allOf": [schema]},
        format_checker=FormatChecker(),
    )
    validator.validate(value)


def route(request):
    for template, route_item in doc["paths"].items():
        pattern = re.sub(r"\{(\w+)\}", r"(?P<\1>[^/]+)", template)
        m = re.fullmatch(pattern, "/api/v1" + request["path"])
        if not m:
            continue
        for item in route_item.get("parameters", []):
            param = resolve(item)
            check(m[param["name"]], param["schema"])
        return route_item[request["method"]]
    if request["path"] in ("/users", "/ssh/jobs") and request["status"] == 404:
        return {
            "operationId": "deniedPrivateRoute",
            "responses": {"404": {"$ref": "#/components/responses/Error404"}},
        }
    raise LookupError(request["path"])


seen = set()
successful = set()
streams = 0
checks = 0
for filename in sys.argv[1:]:
    case = json.loads(Path(filename).read_text(encoding="utf-8"))
    ids = set()
    for r in case:
        operation = route(r)
        opid = operation["operationId"]
        code = str(r["status"])
        assert code in operation["responses"], (opid, code)
        response = resolve(operation["responses"][code])
        assert len(response["content"]) == 1
        mime, content = next(iter(response["content"].items()))
        if "mime" in r:
            assert r["mime"] == mime, (opid, code, r["mime"], mime)
            assert r["rid"] not in ids
            ids.add(r["rid"])
            headers = {
                "ETag": r["tag"],
                "X-Request-ID": r["rid"],
                "Cache-Control": r["cache"],
                "Location": r["location"],
                "WWW-Authenticate": r.get("challenge"),
            }
            for k, head in response.get("headers", {}).items():
                if head.get("required") or headers.get(k) is not None:
                    check(headers[k], head["schema"])
        elif "ETag" in response.get("headers", {}):
            check(r["tag"], response["headers"]["ETag"]["schema"])
        if mime == "text/event-stream":
            streams += 1
            check(r["body"], content["x-event-data-schema"])
        else:
            check(r["body"], content["schema"])
        seen.add((opid, code))
        if code.startswith("2"):
            successful.add(opid)
        checks += 1
    print(Path(filename).name, len(case), "responses")
all_operations = {
    v["operationId"]
    for path, item in doc["paths"].items()
    if path.startswith("/api/v1/")
    for v in item.values()
    if isinstance(v, dict) and "operationId" in v
}
assert successful == all_operations, sorted(all_operations - successful)
print(
    "PASS",
    len(successful),
    "operations,",
    checks,
    "responses,",
    streams,
    "SSE snapshots,",
    len(seen),
    "operation/status combinations",
)

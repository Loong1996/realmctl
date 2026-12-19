"""Read-only by default. Supply an application key through a private file."""

import argparse
import json
from contextlib import closing
from pathlib import Path
from uuid import uuid4

from realmctl import LOCAL, Client, Problem

p = argparse.ArgumentParser(description=__doc__)
p.add_argument("--key-file", type=Path, required=True)
p.add_argument("--origin", default=LOCAL)
p.add_argument("--ca-file")
p.add_argument("--server")
p.add_argument("--rule")
p.add_argument("--set", choices=["on", "off"])
p.add_argument("--snapshot", action="store_true")
args = p.parse_args()
if args.set and not (args.server and args.rule):
    p.error("--set requires --server and --rule")
client = Client(args.key_file.read_text().strip(), args.origin, ca_file=args.ca_file)


def show(row):
    print(json.dumps(row, ensure_ascii=False, indent=2))


try:
    cap = client.capabilities()
    if cap["version"] != "v1":
        raise SystemExit("Unsupported version")
    show(cap)
    show(client.servers())
    if args.server:
        listing, _ = client.rules(args.server)
        show(listing)
    if args.set:
        current, tag = client.rule(args.server, args.rule)
        if not current["can_toggle"]:
            raise SystemExit("No permission to change this rule")
        saved = client.toggle(
            args.server, args.rule, args.set == "on", tag, uuid4().hex
        )
        show(saved)
        show(client.operation(saved["operation_id"]))
        show(client.rule(args.server, args.rule)[0])
        if saved["status"] not in ("applied", "unchanged"):
            raise SystemExit(
                "Check the operation and the running service before continuing."
            )
    if args.snapshot:
        with closing(client.snapshots()) as frames:
            show(next(frames))
except Problem as e:
    raise SystemExit(str(e)) from None

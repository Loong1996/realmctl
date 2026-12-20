// Only used by TestSDKs with an ephemeral app and paired test nodes.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { setTimeout as delay } from "node:timers/promises";
import {
  Realmctl,
  type Job,
  type PathInput,
  type PathIntent,
  type Intent,
} from "../../../../sdk/typescript/realmctl.ts";

const env = (name: string) => process.env["RSDK_" + name]!;
const origin = env("ORIGIN");
assert.equal(new URL(origin).hostname, "127.0.0.1");
const client = new Realmctl(env("KEY"), origin);
async function finish(job: Job) {
  for (let i = 0; i < 160; i++) {
    const row = await client.operation(job.operation_id);
    assert("server_ids" in row);
    if (row.status === "approved" || row.status === "executing") {
      await delay(50);
      continue;
    }
    assert.equal(row.status, "success", row.code);
    return row;
  }
  throw Error("queue did not drain");
}

assert.equal((await client.serverPage({ limit: 1 })).total, 2);
assert.equal((await client.server("local")).business?.group, "test");
assert((await client.permissions("local")).can_create);
assert.equal((await client.ports("local")).excluded[0].start, 20005);
assert.equal(
  (await client.checkPorts("local", { listen_addr: "0.0.0.0", tcp: true, udp: true, ports: [20006] })).items[0]
    .reason,
  "reserved_port",
);
assert.equal((await client.usage()).max_paths, 50);
const path: PathInput = {
  name: "HK-B",
  external_id: "ts-hk-1",
  group: "HK",
  tcp: true,
  udp: true,
  enabled: true,
  hops: [
    { server_id: "local", listen_addr: "0.0.0.0", listen_port: 20002 },
    { server_id: env("RELAY"), listen_addr: "0.0.0.0", listen_port: 30002, address_id: "inside" },
  ],
  target_host: "192.0.2.6",
  target_port: 443,
};
const input: PathIntent = { paths: [{ action: "create", path }] };
const plan = await client.previewPaths(input);
assert(plan.data.can_execute);
const first = await finish(await client.submitPaths(input, plan, randomUUID()));
const pid = first.path_ids[0];
assert.equal((await client.path(pid)).data.client_port, 20002);
assert.deepEqual((await client.rulePage("local")).data.items[0].path_ids, [pid]);
assert.equal((await client.paths({ since: "2020-01-01T00:00:00Z" })).total, 1);
assert((await client.checkPath(pid)).queued);
assert((await client.checkPaths([pid])).queued);
assert.equal((await client.health()).items[0].path_id, pid);
assert.equal((await client.pathHealth(pid)).udp, "unverified");
assert((await client.events()).stream_id);
assert.equal((await client.testPoints()).total, 0);
const next = { ...path, priority: 17 };
const change: PathIntent = { paths: [{ action: "update", id: pid, path: next }] };
await finish(await client.updatePath(pid, next, await client.previewPaths(change), randomUUID()));
assert.equal((await client.path(pid)).data.priority, 17);
const remove: PathIntent = { paths: [{ action: "delete", id: pid }] };
const review = await client.submitProposal(remove, await client.previewProposal(remove), randomUUID());
assert.equal((await client.proposals()).items[0].status, "pending");
const current = await client.proposal(review.id);
assert.equal((await client.cancelProposal(review.id, current.etag)).status, "cancelled");
await finish(await client.deletePath(pid, await client.previewPaths(remove), randomUUID()));
const create: Intent = {
  rules: [
    {
      server_id: "local",
      changes: [
        {
          action: "create",
          rule: {
            name: "new rule",
            listen_addr: "0.0.0.0",
            listen_port: 20301,
            remote_host: "192.0.2.6",
            remote_port: 443,
            tcp: true,
            udp: false,
            enabled: false,
          },
        },
      ],
    },
  ],
};
const saved = await finish(await client.submitIntent(create, await client.previewIntent(create), randomUUID()));
const id = saved.steps![0].changes[0].rule_id!;
assert(id);
const undo: Intent = { rules: [{ server_id: "local", changes: [{ action: "delete", id }] }] };
await finish(await client.submitIntent(undo, await client.previewIntent(undo), randomUUID()));
assert.equal((await client.paths()).total, 0);

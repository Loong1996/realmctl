// Called by TestSDKs against disposable, loopback-only test fixtures.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import {
  Realmctl,
  OAuth,
  Problem,
  verifyDelivery,
  connectorResponse,
  type Change,
} from "../../../../sdk/typescript/realmctl.ts";
const env = (k: string) => process.env["RSDK_" + k]!;
const origin = env("ORIGIN"),
  control = env("CONTROL");
assert.equal(new URL(origin).hostname, "127.0.0.1");
assert.equal(new URL(control).hostname, "127.0.0.1");
const api = new Realmctl(env("KEY"), origin);
assert.equal((await api.capabilities()).version, "v1");
assert.equal((await api.servers())[0].id, "local");
await api.alerts();
await api.metrics("local");
for await (const snap of api.snapshots()) {
  assert.equal(snap.items[0].id, "local");
  break;
}
const definition = {
  name: "测试",
  listen_addr: "127.0.0.1",
  listen_port: 17463,
  remote_host: "192.0.2.2",
  remote_port: 443,
  tcp: true,
  udp: false,
  enabled: false,
};
const receipt = await api.create("local", definition, (await api.rules("local")).etag, randomUUID());
const rid = receipt.rule_id!;
let { etag } = await api.rule("local", rid);
const saved = await api.toggle("local", rid, true, etag, randomUUID());
assert.deepEqual(await api.operation(saved.operation_id), saved);
await assert.rejects(
  api.delete("local", rid, etag, randomUUID()),
  (e: unknown) => e instanceof Problem && e.status === 412,
);
await api.update(
  "local",
  rid,
  { ...definition, remote_port: 555 },
  (await api.rule("local", rid)).etag,
  randomUUID(),
);
assert.equal((await api.rule("local", rid)).data.target?.port, 555);
const changes: Change[] = [
  { action: "enable", id: rid },
  { action: "create", rule: { ...definition, listen_port: 17464 } },
];
etag = (await api.rules("local")).etag;
const preview = await api.preview("local", changes, etag);
assert.equal(preview.changed, 2);
const result = await api.commit("local", changes, etag, randomUUID(), preview.preview_id);
assert.equal(result.status, "applied");
for (const rule of result.rule_ids!) {
  await api.delete("local", rule, (await api.rule("local", rule)).etag, randomUUID());
}
const oauth = new OAuth(env("CLIENT"), env("SECRET"), env("REDIRECT"), origin);
const approve = async (code: string) => {
  const r = await fetch(control + "/api/authorizations/approve", {
    method: "POST",
    headers: { Authorization: "Bearer " + env("OWNER"), "Content-Type": "application/json" },
    body: JSON.stringify({ code }),
    redirect: "error",
  });
  assert.equal(r.status, 200);
};
const { url, state, verifier } = oauth.authorize(["servers:read"]);
const html = await (await fetch(url, { redirect: "error" })).text();
await approve(html.match(/<strong>([0-9A-F-]+)<\/strong>/)![1]);
const ticket = html.match(/name="ticket" value="([a-zA-Z0-9_-]+)"/)![1];
const res = await fetch(origin + "/oauth/finish", {
  method: "POST",
  body: new URLSearchParams({ ticket }),
  redirect: "manual",
});
const token = await oauth.exchange(res.headers.get("location")!, state, verifier);
const next = await oauth.refresh(token.refresh_token);
assert.equal((await new Realmctl(next.access_token, origin).servers())[0].id, "local");
await oauth.revoke(next.access_token);
const device = await oauth.device(["servers:read"]);
await approve(device.user_code);
await oauth.revoke((await oauth.poll(device.device_code)).refresh_token);

const sample = JSON.parse(env("SIGNATURE"));
const body = Buffer.from(sample.raw, "base64");
const headers = new Headers({
  "X-Realmctl-Timestamp": sample.timestamp,
  "X-Realmctl-Delivery": sample.id,
  "X-Realmctl-Signature": sample.signature,
});
const event = verifyDelivery(sample.secret, headers, body);
assert.ok("id" in event && event.id === sample.id);
assert.throws(() => verifyDelivery(sample.secret, headers, Buffer.concat([body, Buffer.from(" ")])));
const signed = connectorResponse(sample.secret, sample.id, {
  id: "0123456789abcdef",
  action: "servers",
  expires_at: "2026-12-19T12:01:00Z",
});
assert.equal(signed.signature, sample.reply);

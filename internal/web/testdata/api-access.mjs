// Node 22+ can run these module tests without npm dependencies.
import assert from "node:assert/strict";
import { accessDefaults, accessEndpoints, accessMode, isLoopback, publicAddress, splitListen } from "../api-access.js";

for (const value of ["127.0.0.1", "127.4.5.6", "::1", "[::1]", "::ffff:127.0.0.1"]) assert.ok(isLoopback(value), value);
for (const value of ["127.0.0.x", "127.1", "0.0.0.0", "10.0.0.1", "example.org", "::", "::ffff:c000:201"])
  assert.ok(!isLoopback(value), value);

const direct = { cert: "/srv/fullchain", key: "/srv/key" };
for (const tls_mode of ["auto", "acme"]) {
  const managed = { listen: "10.0.0.1:9443", origin: "https://api.example.org:8443", tls_mode };
  assert.equal(accessMode(managed), "direct");
  assert.deepEqual(accessDefaults(managed).direct, { ip: "10.0.0.1", port: "8443", listenPort: "9443" });
  assert.equal(accessMode({ ...managed, disabled: true }), "local");
}
const initial = accessDefaults({});
assert.equal(accessMode({}), "direct");
assert.equal(accessMode({ disabled: true }), "local");
assert.deepEqual(accessEndpoints({ ...initial.direct, host: "api.example.org" }), {
  origin: "https://api.example.org:9443",
  listen: "0.0.0.0:9443",
});
assert.deepEqual(accessEndpoints({ ...initial.proxy, host: "api.example.org" }), {
  origin: "https://api.example.org",
  listen: "127.0.0.1:9443",
});
assert.deepEqual(splitListen("[::1]:9443"), { ip: "::1", port: "9443" });
for (const [raw, host, port] of [
  ["api.example.org", "api.example.org", ""],
  ["  https://api.example.org/  ", "api.example.org", "443"],
  ["https://api.example.org:8443/api/v1", "api.example.org", "8443"],
  ["api.example.org:9443", "api.example.org", "9443"],
  ["192.0.2.1:443", "192.0.2.1", "443"],
  ["2001:db8::a", "2001:db8::a", ""],
  ["[2001:db8::a]:8080", "2001:db8::a", "8080"],
  ["https://[2001:db8::a]", "2001:db8::a", "443"],
])
  assert.deepEqual(publicAddress(raw), { host, port }, raw);
for (const bad of [
  "",
  ".",
  "https://",
  "https://api.example.org:0",
  "example.org:65536",
  "example.org:1.5",
  "http://example.org",
  "https://user:secret@example.org",
  "api.example.org/?auth=x",
  "example.org/path",
  "example.org#frag",
  "https://example.org/api/v1/rules",
  "0.0.0.0",
  "::",
  "0x7f000001",
  "127.1",
  "a..b",
  "-invalid",
  "[12::a::b]",
  "example.org:443:80",
])
  assert.throws(() => publicAddress(bad), Error, bad);

// Untouched addresses must round-trip, even on certificate-only reloads.
// Pausing the listener keeps the settings in the saved mode for later use.
for (const config of [
  { ...direct, listen: "10.0.0.5:8443", origin: "https://Api.Example.org:8443" },
  { ...direct, listen: "[::]:9443", origin: "https://[2001:db8::19]:443/" },
  { ...direct, listen: "[2001:db8::1]:443", origin: "https://example.org" },
  { ...direct, listen: "127.0.0.1:4443", origin: "https://test.example.org:4443/" },
  { listen: "[::1]:9090", origin: "https://api.example.org:443" },
  { listen: "127.0.0.2:9555", origin: "https://api.example.org:8888/" },
]) {
  const expected = config.cert ? "direct" : "proxy";
  assert.equal(accessMode(config), expected);
  const disabled = { ...config, disabled: true };
  assert.equal(accessMode(disabled), "local");
  const drafts = accessDefaults(config);
  assert.deepEqual(accessDefaults(disabled), drafts);
  const fields = { ...drafts[expected], host: drafts.host };
  assert.deepEqual(accessEndpoints(fields, config.origin), { origin: config.origin, listen: config.listen });
}
assert.deepEqual(accessEndpoints({ ...initial.direct, host: "2001:db8::a", ip: "::", port: "443" }), {
  origin: "https://[2001:db8::a]",
  listen: "[::]:443",
});
assert.deepEqual(accessEndpoints({ ...initial.direct, host: "edge.example.org", port: "8888", listenPort: "4567" }), {
  origin: "https://edge.example.org:8888",
  listen: "0.0.0.0:4567",
});
console.log("API access modes, pasted URLs, IPv6, NAT and paused settings passed.");

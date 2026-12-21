// Run with Node 22+, without npm dependencies.
import assert from "node:assert/strict";
import { allScopes, orderedScopes, editScope, requiredScopes } from "../grant-scopes.js";
import {
  changesRules,
  identify,
  oldRulePreset,
  parseTargets,
  presets,
  ruleFilter,
  targetPolicies,
  template,
  writable,
} from "../grant-presets.js";

assert.equal(presets.length, 6);
assert.equal(allScopes.length, 22);
for (const ask of [false, true]) {
  const all = template("full", ask);
  assert.deepEqual(all.scopes, allScopes);
  const old = template("toggle", ask);
  old.scopes.push("targets:read", "rules:write");
  assert.equal(identify(old), "custom");
  assert.ok(oldRulePreset(old));
  assert.ok(!oldRulePreset(all));
  const more = orderedScopes([...allScopes, "next:read"]);
  assert.equal(identify(all, more), "custom");
  assert.deepEqual(template("full", ask, more).scopes, more);
  assert.equal(identify(template("full", ask, more), more), "full");
}
assert.deepEqual(requiredScopes(false), ["servers:read"]);
assert.deepEqual(
  new Set(editScope(["servers:read"], "health:check", true)),
  new Set(["servers:read", "health:check", "health:read", "paths:read"]),
);
assert.deepEqual(editScope(["servers:read", "health:check", "health:read", "paths:read"], "paths:read", false), [
  "servers:read",
]);
assert.ok(
  !editScope(allScopes, "targets:read", false).some((k) => ["rules:create", "rules:write", "paths:write"].includes(k)),
);
assert.ok(
  !editScope(allScopes, "rules:delete", false).some((k) =>
    ["rules:manage_own", "rules:write", "rules:delete"].includes(k),
  ),
);
assert.deepEqual(editScope(["servers:read"], "servers:read", false), ["servers:read"]);
assert.throws(() => template("custom"));
for (const [id] of presets.slice(0, 5)) {
  for (const approval of [false, true]) {
    const grant = template(id, approval);
    const canWrite = writable(id);
    assert.equal(identify(grant), id);
    assert.equal(changesRules(grant), canWrite);
    assert.equal(grant.mode, canWrite ? (approval ? "request" : "direct") : "read");
    assert.equal(new Set(grant.scopes).size, grant.scopes.length);
    for (const key of ["servers:read", "metrics:read", "alerts:read", "events:read"])
      assert.ok(grant.scopes.includes(key));
    for (const key of ["proposals:read", "proposals:submit", "proposals:cancel"])
      assert.equal(grant.scopes.includes(key), id === "full" || (canWrite && approval));
    assert.equal(grant.scopes.includes("rules:read"), id !== "monitor");
    assert.equal(grant.scopes.includes("targets:read"), ["own", "full"].includes(id));
    assert.equal(grant.scopes.includes("rules:write"), id === "full");
    assert.equal(grant.scopes.includes("rules:toggle"), ["toggle", "full"].includes(id));
    assert.equal(grant.scopes.includes("rules:create"), ["own", "full"].includes(id));
    assert.equal(grant.scopes.includes("rules:manage_own"), ["own", "full"].includes(id));
    assert.equal(!!grant.own_only, id === "own");
    assert.equal(identify({ ...grant, scopes: [...grant.scopes, "paths:read"] }), "custom");
    assert.equal(identify({ ...grant, mode: undefined }), "custom");
  }
}
assert.equal(identify({ ...template("own"), rule_ids: ["id"] }), "custom");
assert.equal(identify({ ...template("toggle"), policies: [{ mode: "deny" }] }), "custom");
const rules = [
  { listen_port: 80, name: "Landing", remote_host: "a.example.org", remote_port: 8080, tcp: true },
  { listen_port: 10000, name: "同步", remote_host: "a.example.org", remote_port: 8081, tcp: true },
  { listen_port: 10001, name: "同步", remote_host: "a.example.org", remote_port: 8083, tcp: true },
  { listen_port: 10012, name: "VPN", remote_host: "b.example.org", remote_port: 443, udp: true },
  { listen_port: 443, name: "对外", remote_host: "c.example.org", remote_port: 443, tcp: true, udp: true },
];
assert.deepEqual(
  rules.filter(ruleFilter("443，10000-10001")).map((r) => r.listen_port),
  [10000, 10001, 443],
);
assert.deepEqual(
  rules.filter(ruleFilter("443, 10000 - 10001")).map((r) => r.listen_port),
  [10000, 10001, 443],
);
assert.equal(rules.filter(ruleFilter("同步")).length, 2);
assert.equal(rules.filter(ruleFilter("A.EXAMPLE.org")).length, 3);
for (const input of ["0", "10000-80", "---", "1-99000", "-"]) assert.equal(rules.filter(ruleFilter(input)).length, 0);
const rows = targetPolicies(rules, "request");
assert.equal(rows.length, 3);
assert.ok(rows.every((p) => p.mode === "request"));
assert.deepEqual(rows[0].target_ports, [{ start: 8080, end: 8081 }, { start: 8083 }]);
assert.deepEqual(rows[1].protocols, ["udp"]);
assert.deepEqual(rows[2].protocols, ["tcp", "udp"]);
assert.equal(identify({ ...template("toggle", true), policies: rows }), "toggle");
assert.throws(() => targetPolicies([]));
assert.throws(() =>
  targetPolicies(
    Array.from({ length: 33 }, (_, i) => ({ ...rules[0], remote_host: i + ".example.org", remote_port: i + 1 })),
  ),
);
assert.throws(() => targetPolicies([{ ...rules[0], remote_port: 0 }]));
const explicit = parseTargets("a.example.org:443, b.example.org:8080 [2001:db8::1]:443");
assert.deepEqual(explicit[0].target_addresses, ["a.example.org", "2001:db8::1"]);
assert.deepEqual(explicit[0].target_ports, [{ start: 443 }]);
assert.deepEqual(explicit[1].target_addresses, ["b.example.org"]);
assert.deepEqual(explicit[1].target_ports, [{ start: 8080 }]);
for (const bad of [
  "*.example.org:443",
  "https://host.com",
  "test.example.org:0",
  "a.com:65536",
  "user@host:42",
  "[ab:ab]:19",
])
  assert.throws(() => parseTargets(bad));
console.log("Preset, approval and exact target/port/protocol combinations verified.");

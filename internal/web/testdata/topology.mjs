// Run with node internal/web/testdata/topology.mjs. No npm dependencies.
import assert from "node:assert/strict";
import fs from "node:fs";

const source = fs.readFileSync(new URL("../topology.js", import.meta.url));
const { trace } = await import("data:text/javascript;base64," + source.toString("base64"));

const host = (id, port, name, targetPort, proto = "tcp") => ({
  id, name: id, online: true, entry_host: id + ".example.org",
  rules: [{ id, [proto]: true, listen_addr: "0.0.0.0", listen_port: port, remote_host: name, remote_port: targetPort }],
});
const a = host("a", 443, "B.example.org.", 8443);
const b = host("b", 8443, "origin.example.org", 443);
assert.equal(trace([a,b])[0].hops.length, 2);
assert.equal(trace([a,{ ...b, online: false }])[0].hops.length, 1);
assert.equal(trace([a,host("b",8443,"origin.example.org",443,"udp")]).length,2);
const duplicate = { ...host("c",8443,"other.example.org",443), entry_host: b.entry_host };
assert.equal(trace([a,b,duplicate])[0].stop, "下一跳匹配多台机器");
assert.equal(trace([a,host("b",8443,"a.example.org",443)])[0].stop, "检测到循环");
const localOnly = host("b",8443,"origin.example.org",443);
localOnly.rules[0].listen_addr="127.0.0.1";
assert.equal(trace([a,localOnly])[0].hops.length,1);
const indirect = host("not-b",8443,"internal.example.org",443);
indirect.address = "b.example.org:8688";
assert.equal(trace([a,indirect])[0].hops.length,1);
console.log("Topology paths, disabled connectivity, protocol, ambiguity, cycles and management isolation passed.");

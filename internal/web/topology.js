// Resolve only addresses that the directly managed servers actually advertise.
// SSH and management endpoints need not be business endpoints. We never
// resolve aliases behind the operator's back or silently pick an ambiguous hop.
const clean = name => String(name || "").trim().toLowerCase().replace(/^\[|\]$|\.$/g, "");
const wildcard = address => ["::", "0.0.0.0", ""].includes(clean(address));
const loopback = address => ["localhost", "::1"].includes(address) || /^127\./.test(address);

export function trace(servers) {
  const all = [], byPort = new Map();
  for (const node of servers) {
    if (!node.online) continue;
    for (const r of node.rules || []) {
      for (const proto of ["tcp", "udp"]) {
        if (!r[proto]) continue;
        const edge = { node, rule: r, proto, key: [node.id, r.id, proto].join("/") };
        all.push(edge);
        const slot = proto + r.listen_port;
        if (!byPort.has(slot)) byPort.set(slot, []);
        byPort.get(slot).push(edge);
      }
    }
  }
  const connected = new Set();
  for (const edge of all) {
    const { rule, node, proto } = edge;
    const host = clean(rule.remote_host);
    const candidates = (byPort.get(proto + rule.remote_port) || []).filter(next => {
      const peer = next.node, match = next.rule;
      const bind = clean(match.listen_addr);
      if (loopback(host)) return peer.id === node.id && (host === bind || wildcard(bind));
      if (loopback(bind)) return false;
      const entry = peer.entry_host || peer.targets?.[match.remote_host]?.entry_host;
      return [entry, peer.hostname, wildcard(bind) ? "" : bind].some(h => h && clean(h) === host);
    });
    if (candidates.length === 1) {
      edge.next = candidates[0];
      connected.add(edge.next.key);
    } else if (candidates.length > 1) edge.ambiguous = true;
  }
  const visited = new Set(), paths = [];
  function walk(first) {
    const hops = [], keys = new Set();
    let cursor = first;
    while (cursor && !keys.has(cursor.key) && hops.length < 64) {
      hops.push(cursor);
      keys.add(cursor.key);
      visited.add(cursor.key);
      cursor = cursor.next;
    }
    const stop = cursor ? keys.has(cursor.key) ? "检测到循环" : "超过 64 跳"
      : hops.at(-1).ambiguous ? "下一跳匹配多台机器" : "";
    paths.push({ hops, stop, key: first.key, proto: first.proto });
  }
  for (const edge of all) if (!connected.has(edge.key)) walk(edge);
  for (const edge of all) if (!visited.has(edge.key)) walk(edge);
  return paths;
}

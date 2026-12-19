// A comma, whitespace or newline separates mappings. Ranges are expanded in
// the editor so every port can be inspected or changed before the one save.
export function parsePorts(text, fallback = "both") {
  const result = [];
  const seen = new Set();
  for (const part of text.trim().replace(/\s*(->|→|[:：])\s*/g, ":").split(/[\s,，;；]+/).filter(Boolean)) {
    const m = /^(\d+)(?:-(\d+))?(?::(\d+)(?:-(\d+))?)?(?:\/(tcp|udp|both|tcp\+udp))?$/i.exec(part);
    if (!m) throw new Error("无法识别「" + part + "」，请按 8080:80/tcp 的格式填写。");
    const start = Number(m[1]), end = Number(m[2] || m[1]);
    const remote = Number(m[3] || m[1]), last = Number(m[4] || (m[3] ? m[3] : end));
    if (Math.min(start, remote) < 1 || Math.max(end, last) > 65535 || end < start || last < remote) {
      throw new Error("「" + part + "」的端口应在 1 到 65535 之间，范围请从小到大填写。");
    }
    if (end - start !== last - remote) throw new Error("「" + part + "」两端的端口数量不同。");
    if (result.length + end - start + 1 > 256) throw new Error("一次最多展开 256 条，请分段导入。");
    const protocol = (m[5] || fallback).toLowerCase();
    for (let port = start; port <= end; port++) {
      if (seen.has(port)) throw new Error("监听端口 " + port + " 重复。");
      seen.add(port);
      result.push({ listen_port: port, remote_port: remote + port - start, tcp: protocol !== "udp", udp: protocol !== "tcp" });
    }
  }
  if (!result.length) throw new Error("请先填写需要添加的端口。");
  return result;
}

export function address(host, port) {
  host = host.replace(/^\[|\]$/g, "");
  return (host.includes(":") ? "[" + host + "]" : host) + ":" + port;
}

// Prefer the address from the same snapshot as the rules. Older servers and
// pending migrations can still have addresses on individual destinations.
export function entryHost(ctx, target) {
  return (ctx.data.entry_host ?? ctx.ov.entry_host) || target?.entry_host || "";
}

export function protocolName(rule) {
  return rule.tcp && rule.udp ? "TCP + UDP" : rule.tcp ? "TCP" : "UDP";
}

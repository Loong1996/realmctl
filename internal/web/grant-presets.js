import { allScopes } from "./grant-scopes.js";

// Presets compile to the existing API grants. Permissions stay on the
// server; no client-supplied preset name bypasses scope or policy checks.
export const presets = [
  ["monitor", "仅监控", "查看在线状态、流量、实时状态和告警，隐藏规则与目标地址。", "traffic"],
  ["read", "只读管理", "监控并查看规则，隐藏目标地址，不能修改。", "eye"],
  ["toggle", "启停管理", "监控、查看和启停规则，不能修改目标或删除规则。", "rules"],
  ["own", "自主管理", "允许创建规则，仅查看、修改、启停和删除本应用创建的规则。", "shield"],
  ["full", "完整管理", "授予所有第三方 API 权限，包括规则、线路、业务资料、申请和检测。", "settings"],
  ["custom", "自定义", "勾选需要的权限，系统会自动处理依赖。", "edit"],
];
const monitor = ["servers:read", "metrics:read", "events:read", "alerts:read"];
const read = [...monitor, "rules:read"];
const byPreset = {
  monitor,
  read,
  toggle: [...read, "rules:toggle"],
  own: [...read, "targets:read", "rules:create", "rules:manage_own"],
  full: allScopes,
};
const proposals = ["proposals:read", "proposals:submit", "proposals:cancel"];
export const writable = (id) => ["toggle", "own", "full"].includes(id);
export const presetName = (id) => presets.find(([key]) => key === id)?.[1] || "自定义";

export function template(id, approval = false, available = allScopes) {
  if (!Object.hasOwn(byPreset, id)) throw new Error("请选择权限预设。");
  const ask = writable(id) && approval;
  return {
    mode: ask ? "request" : writable(id) ? "direct" : "read",
    scopes: id === "full" ? [...available] : [...byPreset[id], ...(ask ? proposals : [])],
    ...(id === "own" ? { own_only: true } : {}),
  };
}

// Previous releases grouped these eight scopes as "full". Preserve the
// original target restrictions when upgrading such a grant explicitly.
export function oldRulePreset(g) {
  if (
    !g ||
    !["direct", "request"].includes(g.mode) ||
    g.own_only ||
    g.server_group ||
    g.max_rules ||
    g.max_paths ||
    g.path_ids
  )
    return false;
  const keys = [...read, "targets:read", "rules:toggle", "rules:write", ...(g.mode === "request" ? proposals : [])];
  return keys.length === g.scopes.length && keys.every((k) => g.scopes.includes(k)) && basicTargets(g);
}

function basicTargets(g) {
  return !g.policies?.some(
    (p) =>
      p.mode !== g.mode ||
      !p.target_addresses?.length ||
      !p.target_ports?.length ||
      !p.protocols?.length ||
      Object.keys(p).some((k) => !["mode", "target_addresses", "target_ports", "protocols"].includes(k)),
  );
}

export function identify(g, available = allScopes) {
  if (!g || !g.mode || g.server_group || g.path_ids || g.max_rules || g.max_paths) return "custom";
  if (!basicTargets(g)) return "custom";
  for (const id of Object.keys(byPreset)) {
    const p = template(id, g.mode === "request", available);
    if (
      g.mode === p.mode &&
      !!g.own_only === !!p.own_only &&
      p.scopes.length === g.scopes.length &&
      p.scopes.every((s) => g.scopes.includes(s)) &&
      !(id === "own" && (g.rule_ids || g.write_ids))
    )
      return id;
  }
  return "custom";
}
export const changesRules = (g) =>
  g.scopes.some((k) =>
    [
      "rules:toggle",
      "rules:write",
      "rules:create",
      "rules:update",
      "rules:delete",
      "rules:manage_own",
      "paths:write",
    ].includes(k),
  );

// Exact host/port/protocol tuples. Never cross-product destinations from
// different rules. Compress adjacent port numbers, never fill gaps.
function portRanges(values) {
  const out = [];
  for (const port of [...values].sort((a, b) => a - b)) {
    const last = out.at(-1);
    if (last && (last.end || last.start) + 1 === port) last.end = port;
    else out.push({ start: port });
  }
  return out;
}
export function targetPolicies(rules, mode = "direct") {
  const groups = new Map();
  for (const r of rules) {
    const host = r.remote_host,
      port = r.remote_port;
    if (!host || !Number.isInteger(port) || port < 1 || port > 65535 || (!r.tcp && !r.udp))
      throw new Error("现有规则的目标不完整，请检查规则或设置业务资料。");
    const protocols = [...(r.tcp ? ["tcp"] : []), ...(r.udp ? ["udp"] : [])];
    const key = JSON.stringify([host, protocols]);
    if (!groups.has(key)) groups.set(key, { host, protocols, ports: new Set() });
    groups.get(key).ports.add(port);
  }
  const combined = new Map();
  for (const { host, protocols, ports } of groups.values()) {
    const target_ports = portRanges(ports);
    if (target_ports.length > 128) throw new Error("目标端口范围过多，请按业务资料授权。");
    const key = JSON.stringify([protocols, target_ports]);
    if (!combined.has(key)) combined.set(key, { mode, target_addresses: [], target_ports, protocols });
    combined.get(key).target_addresses.push(host);
  }
  const result = [];
  for (const row of combined.values()) {
    for (let i = 0; i < row.target_addresses.length; i += 64)
      result.push({ ...row, target_addresses: row.target_addresses.slice(i, i + 64) });
  }
  if (!result.length) throw new Error("没有可复用的目标，请先登记业务资料，或在「限定转发目标」中填写地址和端口。");
  if (result.length > 32) throw new Error("现有目标超过 32 组，请缩小规则范围或在业务资料中登记目标。");
  return result;
}

export function ruleFilter(query) {
  const text = query.trim().toLowerCase();
  if (!text) return () => true;
  if (/^[\d\s,，-]+$/.test(text)) {
    const parts = text
      .replace(/\s*-\s*/g, "-")
      .split(/[\s,，]+/)
      .filter(Boolean);
    const ranges = parts.map((v) => /^(\d+)(?:-(\d+))?$/.exec(v));
    if (!ranges.length || ranges.some((m) => !m || +m[1] < 1 || +(m[2] || m[1]) > 65535 || +(m[2] || m[1]) < +m[1]))
      return () => false;
    return (r) => ranges.some((m) => r.listen_port >= +m[1] && r.listen_port <= +(m[2] || m[1]));
  }
  return (r) =>
    [r.name, r.remote_host, r.remark, r.listen_addr, r.tcp && "tcp", r.udp && "udp"].some(
      (v) => v && v.toLowerCase().includes(text),
    );
}

// A compact way to authorize exact destinations on a machine without
// business inventory. The Go grant validator remains authoritative.
export function parseTargets(value, mode = "direct") {
  const pairs = [];
  for (const part of value
    .trim()
    .split(/[\s,，;；]+/)
    .filter(Boolean)) {
    const m = /^(\[[\da-f:.]+\]|[\da-z.-]+):(\d+)$/i.exec(part);
    if (!m || +m[2] < 1 || +m[2] > 65535) throw new Error("允许目标请填写 域名:端口、IP:端口 或 [IPv6]:端口。");
    let host = m[1].toLowerCase().replace(/\.$/, "");
    if (host.includes(":")) {
      try {
        host = new URL("https://" + host).hostname.slice(1, -1);
      } catch {
        throw new Error("请检查目标 IPv6 地址。");
      }
    }
    pairs.push({ remote_host: host, remote_port: +m[2], tcp: true, udp: true });
  }
  return pairs.length ? targetPolicies(pairs, mode) : null;
}

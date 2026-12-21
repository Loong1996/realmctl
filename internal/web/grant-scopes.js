// The daemon advertises its authoritative scope list in GET /api/apps.
// Use these labels in both the editor and the final authorization review.
export const scopeLabels = {
  "servers:read": "服务器状态",
  "metrics:read": "流量统计",
  "events:read": "实时状态",
  "alerts:read": "告警",
  "rules:read": "查看规则",
  "targets:read": "查看目标地址",
  "rules:toggle": "启停规则",
  "rules:create": "创建规则",
  "rules:update": "修改规则",
  "rules:delete": "删除规则",
  "rules:manage_own": "管理自建规则",
  "rules:write": "增删改规则",
  "business:read": "业务资料",
  "ports:read": "端口查询",
  "paths:read": "查看线路",
  "paths:write": "编排线路",
  "proposals:read": "查看申请",
  "proposals:submit": "提交申请",
  "proposals:cancel": "取消申请",
  "health:read": "线路健康",
  "health:check": "发起检测",
  "test-points:read": "测试点",
};
export const allScopes = Object.keys(scopeLabels);

export function orderedScopes(advertised) {
  if (!advertised?.length) return allScopes;
  const supported = new Set(advertised);
  return [
    ...allScopes.filter((key) => supported.has(key)),
    ...[...supported].filter((key) => !Object.hasOwn(scopeLabels, key)),
  ];
}

// Match integration.ValidScopes. Never expand an existing saved selection on
// load. Explicit edits include prerequisites or drop dependent actions.
const needs = {
  "targets:read": ["rules:read"],
  "rules:toggle": ["rules:read"],
  "rules:write": ["targets:read", "rules:toggle"],
  "rules:create": ["targets:read"],
  "rules:update": ["targets:read"],
  "rules:delete": ["rules:read"],
  "rules:manage_own": ["targets:read"],
  "paths:write": ["paths:read", "targets:read"],
  "proposals:submit": ["proposals:read"],
  "proposals:cancel": ["proposals:read"],
  "health:read": ["paths:read"],
  "health:check": ["health:read"],
  "test-points:read": ["paths:read"],
};
export const requiredScopes = (approval) =>
  approval ? ["servers:read", "proposals:read", "proposals:submit"] : ["servers:read"];
export const changesExisting = (keys) =>
  keys.some((k) => ["rules:toggle", "rules:update", "rules:delete", "rules:write"].includes(k));
export const writes = (keys) => keys.some((k) => !k.endsWith(":read"));

export function editScope(current, key, checked) {
  const next = new Set(current);
  function select(k) {
    if (next.has(k)) return;
    next.add(k);
    for (const required of needs[k] || []) select(required);
  }
  function deselect(k) {
    if (!next.delete(k)) return;
    for (const [action, prerequisites] of Object.entries(needs)) {
      if (prerequisites.includes(k)) deselect(action);
    }
  }
  if (checked) {
    select(key);
    if (key === "rules:write") {
      for (const verb of ["rules:create", "rules:update", "rules:delete"]) select(verb);
    }
  } else {
    deselect(key);
    // The legacy write scope also authorizes all three verbs. An unticked
    // verb must not remain writable through an overlapping broad grant.
    if (["rules:create", "rules:update", "rules:delete"].includes(key)) deselect("rules:write");
    if (["rules:toggle", "rules:update", "rules:delete"].includes(key)) deselect("rules:manage_own");
  }
  next.add("servers:read");
  return [...next];
}

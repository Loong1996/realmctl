import { h, iconButton, button } from "./ui.js";
import { check, checked, field, hint, line, pick } from "./shared.js";
import { comma, input, grid, numeric, rangeText, ranges, secondary } from "./work-parts.js";

export const scopes = {
  "rules:create": "创建规则",
  "rules:update": "修改规则",
  "rules:delete": "删除规则",
  "rules:manage_own": "管理自建规则",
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
export const workEvents = {
  "path.created": "线路创建",
  "path.changed": "线路修改",
  "path.deleted": "线路删除",
  "path.down": "线路不可用",
  "path.up": "线路恢复",
  "path.degraded": "性能下降",
  "path.drift": "配置漂移",
  "path.paused": "线路暂停",
  "proposal.submitted": "提交申请",
  "proposal.approved": "申请批准",
  "proposal.rejected": "申请拒绝",
  "proposal.cancelled": "申请取消",
  "proposal.expired": "申请过期",
  "execution.success": "执行成功",
  "execution.failed": "执行失败",
  "execution.partial": "部分成功",
  "execution.conflict": "配置冲突",
  "execution.outcome_unknown": "结果未知",
  "execution.rolled_back": "回滚完成",
  "execution.rollback_failed": "补偿失败",
  "grant.expiring": "授权即将过期",
  "capacity.warning": "队列告警",
  "quota.warning": "流量预警",
  "quota.paused": "流量暂停",
};
export function maySubscribe(g, event) {
  const [kind, type] = event.split(".");
  const required = {
    proposal: "proposals:read",
    execution: "rules:read",
    quota: "alerts:read",
    alert: "alerts:read",
    rules: "rules:read",
    path: ["created", "changed", "deleted"].includes(type) ? "paths:read" : "health:read",
  };
  return g.scopes.includes("events:read") && (!required[kind] || g.scopes.includes(required[kind]));
}
export const modes = { read: "只读", request: "申请", direct: "直接管理", deny: "禁止" };
const actions = { create: "创建", update: "修改", delete: "删除", toggle: "启停", reuse: "复用" };
const write = [
  "rules:create",
  "rules:update",
  "rules:delete",
  "rules:manage_own",
  "paths:write",
  "proposals:submit",
  "proposals:cancel",
  "health:check",
];
const names = (list, map) => list?.map((k) => map[k]).join("、");
export function describeGrant(g, nodeName) {
  return h(
    "div",
    { class: "grant-description" },
    hint(
      [
        g.mode ? modes[g.mode] : "按原规则权限",
        g.own_only && "只能管理自建规则",
        g.server_group && "分组 " + g.server_group,
        g.max_rules && "最多 " + g.max_rules + " 条规则",
        g.max_paths && "最多 " + g.max_paths + " 条线路",
        g.path_ids && "限定 " + g.path_ids.length + " 条线路",
      ]
        .filter(Boolean)
        .join(" · "),
    ),
    (g.policies || []).map((p) =>
      hint(
        modes[p.mode],
        " · ",
        [
          names(p.actions, actions) || "全部动作",
          p.listen_addresses?.join("、"),
          rangeText(p.listen_ports),
          p.next_servers && "下一跳 " + p.next_servers.map(nodeName).join("、"),
          p.target_addresses && "目标 " + p.target_addresses.join("、"),
          rangeText(p.target_ports),
          p.protocols?.join("+").toUpperCase(),
        ]
          .filter(Boolean)
          .join(" · "),
      ),
    ),
  );
}

function rowEditor(source, directory, drop) {
  const mode = pick("匹配时处理方式", Object.entries(modes), source.mode || "request");
  const known = new Set(directory.map((n) => n.id));
  const address = input("授权监听地址", source.listen_addresses?.join(", "), "IP 或 CIDR");
  const port = input("授权监听端口", rangeText(source.listen_ports), "20000-29999");
  const target = input("授权目标地址", source.target_addresses?.join(", "), "域名、IP 或 CIDR");
  const dest = input("授权目标端口", rangeText(source.target_ports), "443, 8000-8999");
  const proto = pick(
    "匹配协议",
    [
      ["", "不限协议"],
      ["tcp", "仅 TCP"],
      ["udp", "仅 UDP"],
    ],
    source.protocols?.length === 1 ? source.protocols[0] : "",
  );
  const ops = h(
    "div",
    { class: "grant-checks" },
    Object.entries(actions).map(([key, label]) => check(label, key, source.actions?.includes(key))),
  );
  const next = h(
    "div",
    { class: "grant-checks" },
    [...directory, ...(source.next_servers || []).filter((id) => !known.has(id)).map((id) => ({ id, name: id }))].map(
      (n) => check(n.name, n.id, source.next_servers?.includes(n.id)),
    ),
  );
  const el = h(
    "div",
    { class: "work-hop" },
    line(h("strong", {}, "匹配条件"), iconButton("移除匹配条件", "close", drop, "filled")),
    grid(field("处理方式", mode), field("协议", proto)),
    grid(field("监听地址", address), field("监听端口", port)),
    grid(field("目标地址", target), field("目标端口", dest)),
    hint("操作类型，留空适用全部动作"),
    ops,
    hint("下一跳，留空仍须符合业务资料"),
    next,
  );
  return {
    el,
    read() {
      const rule = { mode: mode.value };
      for (const [key, v] of Object.entries({
        actions: checked(ops),
        listen_addresses: comma(address.value),
        listen_ports: ranges(port.value),
        target_addresses: comma(target.value),
        target_ports: ranges(dest.value),
        next_servers: checked(next),
        protocols: proto.value ? [proto.value] : [],
      })) {
        if (v.length) rule[key] = v;
      }
      return rule;
    },
  };
}

export function policyEditor(g, name, directory, level, target, render) {
  const mode = pick(
    name + " 的授权模式",
    [["", "按已选操作（兼容）"], ...Object.entries(modes).slice(0, 3)],
    g.mode || "",
  );
  const controls = Object.fromEntries(
    Object.entries(scopes).map(([key, label]) => [key, check(label, key, g.scopes.includes(key))]),
  );
  const on = (key) => controls[key].firstChild;
  // Group actions reuse the individual controls and dependency checks. In
  // read-only mode, a bulk selection cannot turn on disabled operations.
  const clusters = [
    ["规则操作", ["rules:create", "rules:update", "rules:delete", "rules:manage_own"]],
    ["业务与线路", ["business:read", "ports:read", "paths:read", "paths:write"]],
    ["申请管理", ["proposals:read", "proposals:submit", "proposals:cancel"]],
    ["线路检测", ["health:read", "health:check", "test-points:read"]],
  ];
  const groups = clusters.map(([label, keys]) => {
    const all = button(
      "全选",
      null,
      () => {
        const selected = keys.filter((key) => !on(key).disabled);
        const next = !selected.every((key) => on(key).checked);
        for (const key of selected) on(key).checked = next;
        choices.dispatchEvent(new Event("change", { bubbles: true }));
      },
      "link",
    );
    return {
      keys,
      label,
      all,
      node: h(
        "section",
        { class: "grant-cluster" },
        line(h("strong", {}, label), all),
        h(
          "div",
          { class: "grant-checks" },
          keys.map((k) => controls[k]),
        ),
      ),
    };
  });
  const choices = h(
    "div",
    { class: "grant-clusters" },
    groups.map((group) => group.node),
  );
  const own = check("仅允许操作本应用创建的规则", "on", g.own_only);
  const group = input("限定服务器分组", g.server_group, "可选，填业务分组名");
  const paths = input("限定线路 ID", g.path_ids?.join(", "), "可选，多个 ID 用逗号分隔");
  const maxRules = numeric("最大规则数", g.max_rules || 0);
  const maxPaths = numeric("最大线路数", g.max_paths || 0, 0, 10000);
  const list = h("div", { class: "policy-list" });
  const policy = new Map();
  const add = secondary("添加匹配条件", () => insert({ mode: mode.value || "request" }), "plus");
  function insert(source) {
    if (policy.size >= 32) return;
    const row = rowEditor(
      source,
      directory.filter((n) => n.id !== g.server_id),
      () => {
        policy.delete(row.el);
        row.el.remove();
        add.disabled = false;
      },
    );
    policy.set(row.el, row.read);
    list.append(row.el);
    add.disabled = policy.size >= 32;
  }
  for (const row of g.policies || []) insert(row);
  const section = h(
    "details",
    { class: "work-help", open: g.mode === "request" || g.scopes.some((k) => k in scopes) || !!g.policies },
    h("summary", {}, "细分操作与资源范围"),
    h(
      "div",
      { class: "grant-policy" },
      choices,
      own,
      hint("创建规则可与指定规则 ID 同时使用。管理自建规则允许修改、删除或启停本应用创建的规则。"),
      grid(field("最大规则数", maxRules), field("最大线路数", maxPaths)),
      hint("0 表示不另设应用额度，仍受系统上限约束。"),
      grid(field("服务器分组", group), field("线路 ID", paths)),
      hint("添加条件后仅授权匹配范围。多条同时命中时，禁止或只读优先，其次申请。申请模式下整条线路等待审批。"),
      list,
      line(add),
    ),
  );
  function sync() {
    for (const key of write) {
      on(key).disabled = mode.value === "read";
      if (on(key).disabled) on(key).checked = false;
    }
    for (const option of level.options)
      if (["toggle", "write"].includes(option.value)) option.disabled = mode.value === "read";
    if (mode.value === "read" && ["toggle", "write"].includes(level.value)) level.value = "read";
    if (mode.value === "request") on("proposals:submit").checked = true;
    if (on("proposals:submit").checked || on("proposals:cancel").checked) on("proposals:read").checked = true;
    if (on("health:check").checked) on("health:read").checked = true;
    if (on("health:read").checked || on("test-points:read").checked || on("paths:write").checked)
      on("paths:read").checked = true;
    if (needsTargets() || on("rules:delete").checked) {
      if (level.value === "status") level.value = "read";
      if (needsTargets()) target.firstChild.checked = true;
    }
    for (const { label, keys, all } of groups) {
      const eligible = keys.filter((key) => !on(key).disabled);
      all.disabled = !eligible.length;
      all.textContent = eligible.length && eligible.every((k) => on(k).checked) ? "清空" : "全选";
      all.setAttribute("aria-label", all.textContent + label);
    }
  }
  const needsTargets = () =>
    ["paths:write", "rules:create", "rules:update", "rules:manage_own"].some((k) => on(k).checked);
  const controlsExisting = () => on("rules:update").checked || on("rules:delete").checked;
  mode.onchange = () => {
    section.open = true;
    sync();
    render();
  };
  choices.onchange = () => {
    sync();
    render();
  };
  sync();
  return {
    section,
    select: field("授权模式", mode),
    needsTargets,
    controlsExisting,
    apply(grant) {
      if (mode.value) grant.mode = mode.value;
      if (own.firstChild.checked) grant.own_only = true;
      if (group.value.trim()) grant.server_group = group.value.trim();
      if (paths.value.trim()) grant.path_ids = comma(paths.value);
      if (+maxRules.value) grant.max_rules = +maxRules.value;
      if (+maxPaths.value) grant.max_paths = +maxPaths.value;
      if (!maxRules.checkValidity() || !maxPaths.checkValidity()) throw new Error("请填写有效的规则和线路上限。");
      if (policy.size) grant.policies = [...policy.values()].map((read) => read());
      grant.scopes.push(...checked(choices));
      if (grant.policies?.some((p) => p.mode === "request") && !grant.scopes.includes("proposals:submit"))
        throw new Error("有需要审批的匹配条件，请勾选提交申请。");
      if (level.value === "status" && (needsTargets() || controlsExisting()))
        throw new Error("修改规则或编排线路需要查看规则。");
      return grant;
    },
  };
}

import { h, iconButton } from "./ui.js";
import { check, checked, field, hint, line, pick } from "./shared.js";
import { comma, input, grid, numeric, rangeText, ranges, secondary } from "./work-parts.js";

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
    hint("限定下一跳服务器，留空不限制"),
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

export function policyEditor(g, directory, currentMode) {
  const own = check("仅允许操作本应用创建的规则", "on", g.own_only);
  const group = input("限定服务器分组", g.server_group, "可选，填业务分组名");
  const paths = input("限定线路 ID", g.path_ids?.join(", "), "可选，多个 ID 用逗号分隔");
  const maxRules = numeric("最大规则数", g.max_rules || 0);
  const maxPaths = numeric("最大线路数", g.max_paths || 0, 0, 10000);
  const list = h("div", { class: "policy-list" });
  const policy = new Map();
  const add = secondary("添加匹配条件", () => insert({ mode: currentMode() }), "plus");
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
    {
      class: "work-help",
      open: !!(g.own_only || g.server_group || g.max_paths || g.max_rules || g.path_ids || g.policies),
    },
    h("summary", {}, "范围与额度"),
    h(
      "div",
      { class: "grant-policy" },
      own,
      grid(field("最大规则数", maxRules), field("最大线路数", maxPaths)),
      hint("0 表示不另设应用额度，仍受系统上限约束。"),
      grid(field("服务器分组", group), field("线路 ID", paths)),
      hint("添加条件后仅授权匹配范围。多条同时命中时，禁止或只读优先，其次申请。申请模式下整条线路等待审批。"),
      list,
      line(add),
    ),
  );
  return {
    section,
    apply(grant) {
      if (own.firstChild.checked) grant.own_only = true;
      if (group.value.trim()) grant.server_group = group.value.trim();
      if (paths.value.trim()) grant.path_ids = comma(paths.value);
      if (+maxRules.value) grant.max_rules = +maxRules.value;
      if (+maxPaths.value) grant.max_paths = +maxPaths.value;
      if (!maxRules.checkValidity() || !maxPaths.checkValidity()) throw new Error("请填写有效的规则和线路上限。");
      if (policy.size) grant.policies = [...policy.values()].map((read) => read());
      if (grant.policies?.some((p) => p.mode === "request") && !grant.scopes.includes("proposals:submit"))
        throw new Error("有需要审批的匹配条件，请勾选提交申请。");
      if (grant.path_ids && !grant.scopes.includes("paths:read")) throw new Error("限定线路需要勾选查看线路。");
      return grant;
    },
  };
}

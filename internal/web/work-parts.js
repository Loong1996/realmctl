import { h, button, formatTime } from "./ui.js";
import { icon } from "./icons.js";
import { hint, line } from "./shared.js";
import { address } from "./ports.js";

export const labels = {
  pending: "待审批",
  approved: "已批准",
  executing: "执行中",
  rolling_back: "正在补偿",
  success: "已完成",
  partial: "部分完成",
  failed: "失败",
  conflict: "配置冲突",
  outcome_unknown: "结果未知",
  rollback_failed: "补偿失败",
  cancelled: "已取消",
  expired: "已过期",
  rejected: "已拒绝",
  archived: "已人工归档",
  rolled_back: "已回滚",
  up: "可用",
  paused: "已暂停",
  down: "不可用",
  degraded: "性能下降",
  drift: "配置漂移",
  unknown: "未知",
  unverified: "未验证",
  disabled: "未启用",
  ok: "通过",
  verified: "已核对",
  sending: "已下发",
  refused: "已拒绝",
  saved: "已保存",
  ready: "已监听",
  create: "创建",
  update: "修改",
  delete: "删除",
  detach: "解除绑定",
  enable: "启用",
  disable: "停用",
};
const reasons = {
  https_status: "HTTPS 状态码异常",
  https_failed: "HTTPS 连接失败",
  sync_uncertain: "正在同步，请稍后检测",
  dns: "目标域名解析失败",
  busy: "检测繁忙",
  timeout: "检测超时",
  protocol_denied: "未获准的协议",
  management_unavailable: "管理连接暂不可用，未确认业务状态",
  listener_unverified: "缺少监听数据",
  probe_unavailable: "检测暂不可用",
  target_changed: "落地地址已变更",
  profile_changed: "线路地址或端口池已变化",
  rule_changed: "实际规则与绑定不一致",
  rule_missing: "规则不存在",
  rule_disabled: "规则已停用",
  rule_limit: "已达到规则上限",
  next_changed: "中转地址已变化",
  entry_changed: "客户端地址已变化",
  quota_paused: "配额暂停",
  firewall_error: "防火墙同步异常",
  listener_missing: "端口未监听",
  tcp_failed: "下一跳连接失败",
  tcp_timeout: "下一跳连接超时",
  sync_pending: "尚未同步",
  entry_unreachable: "入口 TCP 不可达",
  tcp_unverified: "尚未完成入口与逐跳 TCP 探测",
  udp_unverified: "UDP 没有业务回包证据",
  realm_stopped: "转发进程未就绪",
  sample_expired: "上次结果已过期",
  not_checked: "未检测",
  path_disabled: "线路已停用",
  slow: "延迟偏高",
  recovering: "正在确认恢复",
  end_to_end_failed: "HTTPS 业务检测未通过",
  profile_required: "请在服务器管理的地球图标中设置线路地址与允许范围",
  scope_denied: "超出授权范围",
  path_denied: "该服务器不允许编排线路",
  path_exists: "已存在线路绑定，请检查外部关联 ID",
  authorization_changed: "原授权已变更或失效",
  shared_rule_in_use: "其他线路仍在共用此规则，请改用独立端口或一同迁移",
  stale_preview: "计划已变化，请重新预览",
  stale_revision: "配置已变化，请刷新后重试",
  path_in_use: "线路正在使用这条规则",
  listener_conflict: "监听地址、端口或协议冲突",
  exclusive_port: "该端口已被其他规则占用",
  client_port_conflict: "入口地址与端口重复",
  routing_loop: "线路形成回环",
  dependency_cycle: "批次内设备依赖成环，请分批调整",
  configuration_drift: "实际配置与登记不一致",
  invalid_path: "请核对名称、端口和协议",
  entry_denied: "入口地址未授权",
  next_server_denied: "下一跳服务器不可用或未允许应用接入",
  target_denied: "目标地址或端口未获准",
  port_out_of_range: "超出端口池",
  ports_exhausted: "没有符合条件的空闲端口",
  reserved_port: "系统或管理员保留的端口",
  excluded_port: "端口已排除",
  port_held: "端口已被申请预留",
  no_port_pool: "请填写监听端口，或在高级线路设置中指定端口池",
  client_address_required: "入口缺少客户端或公网地址",
  hop_address_required: "中转机缺少可用地址，请点地球图标设置",
  server_denied: "服务器未授权或未允许应用接入",
  server_unavailable: "无法读取服务器状态",
  bind_denied: "监听地址未获准",
  receipt_missing: "尚未找到目标机回执，禁止重发",
  sync_failed: "配置已保存，运行状态异常",
  invalid_hop: "请核对逐跳地址和端口",
  not_reversible: "无法自动恢复已删除的规则",
  operation_limit: "操作回执已满",
  ownership_required: "这条规则不归当前应用管理",
};
export const meaning = (code) => reasons[code] || labels[code] || code || "等待处理";
export const input = (title, value, placeholder = "", attrs = {}) =>
  h("input", { "aria-label": title, value, placeholder, autocomplete: "off", spellcheck: "false", ...attrs });
export const numeric = (name, value, min = 0, max = 65535) =>
  input(name, value, "", { type: "number", min, max, inputmode: "numeric", required: true });
export const comma = (text) => text.split(/[\s,，]+/).filter(Boolean);
export function ranges(value) {
  return comma(value).map((part) => {
    const found = /^(\d+)(?:-(\d+))?(?:\/(\d+))?$/.exec(part);
    if (
      !found ||
      !+found[1] ||
      +found[1] > 65535 ||
      (found[2] && (+found[2] > 65535 || +found[2] < +found[1])) ||
      (found[3] && !+found[3])
    )
      throw new Error("请使用端口或范围，例如 443,20000-20999,30000-31000/2。");
    return { start: +found[1], end: +found[2] || undefined, step: +found[3] || undefined };
  });
}
export const rangeText = (ranges) =>
  (ranges || []).map((r) => r.start + (r.end ? "-" + r.end : "") + (r.step ? "/" + r.step : "")).join(", ");
export const timeText = (t) => (t && !t.startsWith("0001") ? formatTime(t, true) : "暂无");
export const grid = (...children) => h("div", { class: "work-fields" }, children);
export const secondary = (label, fn, symbol) => button(label, symbol, fn, "secondary");
export function status(code) {
  const tone = ["success", "up", "verified", "ready", "ok"].includes(code)
    ? "ready"
    : ["failed", "down", "drift", "conflict", "rollback_failed"].includes(code)
      ? "failure"
      : ["pending", "outcome_unknown", "partial", "paused", "degraded"].includes(code)
        ? "attention"
        : "";
  return h("span", { class: "state-mark " + tone }, meaning(code));
}
export const lookup = (choices, id) =>
  choices.find((item) => item.id === id)?.name || (id === "local" ? "本机" : id?.slice(0, 12) || "未知");
export const protocol = (r) => (r.tcp && r.udp ? "TCP + UDP" : r.tcp ? "TCP" : "UDP");
export function ribbon(path, names, failed) {
  const nodes = (path.hops || []).map((hop, i) =>
    h(
      "span",
      { class: "work-stop" + (failed === i + 1 ? " fault" : "") },
      h("i", {}, icon(i ? "route" : "server", 16)),
      h(
        "span",
        {},
        h("strong", {}, lookup(names, hop.server_id)),
        h(
          "bdi",
          {},
          i
            ? address(path.hops[i - 1].remote_host, path.hops[i - 1].remote_port)
            : address(hop.listen_addr, hop.listen_port),
        ),
      ),
    ),
  );
  const end = path.hops?.at(-1);
  if (end)
    nodes.push(
      h(
        "span",
        { class: "work-stop destination" },
        h("i", {}, icon("monitor", 16)),
        h("span", {}, h("strong", {}, "落地"), h("bdi", {}, address(end.remote_host, end.remote_port))),
      ),
    );
  return h("div", { class: "work-ribbon", role: "group", "aria-label": "逐跳转发路径" }, nodes);
}
function describe(rule) {
  if (!rule) return "";
  return [
    rule.name,
    rule.listen_addr && address(rule.listen_addr, rule.listen_port),
    "→",
    rule.remote_host && address(rule.remote_host, rule.remote_port),
    protocol(rule),
    rule.enabled ? "启用" : "停用",
  ]
    .filter(Boolean)
    .join(" ");
}
export function diffView(row, names) {
  const content = h("div", { class: "work-diff" });
  const info = (p, text) =>
    hint(
      text,
      p.group || "未分组",
      " · 优先级 ",
      p.priority,
      " · ",
      protocol(p),
      p.enabled ? " · 启用" : " · 停用",
      p.client_host && " · " + address(p.client_host, p.client_port),
    );
  for (const b of row.bindings || []) {
    const path = b.after || b.before;
    content.append(
      h(
        "section",
        { class: "group work-binding" },
        h("strong", {}, meaning(b.action) + " " + path.name),
        b.before && info(b.before, b.after ? "变更前　" : ""),
        b.before && ribbon(b.before, names),
        b.after && info(b.after, b.before ? "变更后　" : ""),
        b.after && ribbon(b.after, names),
      ),
    );
  }
  if (row.reused) content.append(hint("复用 ", row.reused, " 个既有或本批次创建的监听。"));
  if (row.affected_paths?.length) {
    const labels = new Map((row.bindings || []).filter((b) => b.before).map((b) => [b.before.id, b.before.name]));
    const paths = [...new Set(row.affected_paths)];
    content.prepend(
      h(
        "p",
        { class: "caution" },
        "共享规则涉及 ",
        paths.length,
        " 条线路，",
        paths.map((id) => labels.get(id) || id).join("、"),
      ),
    );
  }
  for (const s of row.steps || []) {
    content.append(
      h(
        "section",
        { class: "group work-device" },
        line(
          h("strong", {}, lookup(names, s.server_id)),
          s.status && status(s.status),
          hint(s.changes.length + " 个动作"),
        ),
        s.code && hint(meaning(s.code)),
        s.changes.map((change) =>
          h(
            "div",
            { class: "work-delta" },
            h(
              "strong",
              { class: ["delete", "disable"].includes(change.action) ? "work-danger" : "" },
              meaning(change.action),
            ),
            h(
              "div",
              {},
              change.before && h("del", {}, describe(change.before)),
              change.after && h("ins", {}, describe(change.after)),
              change.rule_id && hint("规则 ", change.rule_id),
            ),
          ),
        ),
      ),
    );
  }
  return content;
}

export function pager(v, row, load) {
  const prior = secondary("上一页", () => load(Math.max(0, row.offset - row.limit)));
  const next = secondary("下一页", () => load(row.offset + row.limit));
  prior.disabled = row.offset < 1;
  next.disabled = !row.has_more;
  v.replaceChildren(
    hint(row.total ? row.offset + 1 + "–" + (row.offset + row.items.length) + " / " + row.total : "共 0 条"),
    ...(row.total > row.limit ? [prior, next] : []),
  );
}

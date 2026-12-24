import { openServices } from "./services.js";
import { openUpdates } from "./updates.js";
import { showApps } from "./integrations.js";
import { request } from "./api.js";
import { icon } from "./icons.js";
import { address, protocolName } from "./ports.js";
import { h, button, iconButton, busy, toast, segment, empty, endpoint, formatTime } from "./ui.js";
import { roles, line, hint, pick, workSheet, signalNames, healthState, connectionCount, bytes, badge, call } from "./shared.js";
import { openDeploy, showTeam } from "./administration.js";
import { notificationLabel, notificationControl } from "./live.js";
import { checkButton, ruleEditor } from "./lists.js";
import { trace } from "./topology.js";
import { trafficView } from "./traffic.js";

export const fleetPages = {
  "/fleet": ["全局总览", "grid"],
  "/topology": ["网络拓扑", "route"],
  "/all": ["全部规则", "rules"],
  "/traffic": ["流量统计", "traffic"],
  "/alerts": ["告警", "bell"],
};
export function fleetHeader(ctx, mobilePicker) {
  const status = h("span", { class: "stream" }, "已加载");
  ctx.feedState = ready => {
    status.classList.toggle("connected", ready);
    status.textContent = ready ? "实时" : "重连中";
  };
  const controls = h("div", { class: "tools" }, iconButton("刷新数据", "reload", ctx.reload, "glass"));
  if (ctx.page === "/fleet") {
    controls.append(iconButton("服务器管理","server",ctx.servers,"glass"));
    if (ctx.admin) controls.append(button("添加服务器", "plus", ctx.addServer, "primary"));
  } else if (ctx.page === "/all" && ["admin","manage"].includes(ctx.user.role)) {
    controls.append(button("添加转发","plus",()=>ruleEditor(ctx),"primary"));
  } else if (ctx.page === "/traffic") {
    ctx.meterButton = iconButton("计量设置", "settings", () => ctx.meterSettings?.(), "glass");
    ctx.quotaButton = button("添加配额", "plus", () => ctx.addQuota?.(), "primary quota-add");
    controls.append(ctx.meterButton, ctx.quotaButton);
  } else if (ctx.page === "/alerts") {
    const notification = button(notificationLabel(), null, () => notificationControl(notification), "glass");
    controls.append(notification);
  }
  return h("header", { class: "toolbar" }, mobilePicker, h("h1", {}, fleetPages[ctx.page][0]), status, controls);
}
export function fleetView(ctx) {
  let view;
  if (ctx.page === "/traffic") view = trafficView(ctx);
  else if (ctx.page === "/alerts") view = alerts(ctx);
  else view = browse(ctx);
  return h("div", { class: "view" },
    (ctx.admin || ctx.user.can_approve) && ctx.page === "/fleet" && h("a", { class: "work-link group", href: "#/work" },
      icon("layers", 22), h("div", {}, h("strong", {}, "线路管理"), hint(ctx.admin ? "选择转发路径，配置端口并查看运行状态" : "查看授权范围内的申请")), icon("next", 16)), view,
    ctx.owner && ctx.page==="/fleet" && h("div",{class:"fleet-maintenance"},
      h("span", {}, icon("settings",16),"批量维护"),
      button("SSH 安装","terminal",()=>openDeploy(ctx),"link"),
      button("批量升级","download",()=>openUpdates(ctx),"link")),
    h("div", { class: "fleet-foot" }, hint(ctx.user.name + " · " + roles[ctx.user.role]),
      !ctx.user.legacy && button(ctx.owner?"服务与登录":"登录安全", "settings", () => openServices(ctx), "link"),
      !ctx.user.legacy && button("应用接入", "code", () => showApps(ctx), "link"),
      ctx.admin && button("账号管理", "team", () => showTeam(ctx), "link"),
      button("退出登录", "logout", ctx.signOut, "link")));
}

const allRules = servers => servers.flatMap(n => n.online ? (n.rules || []).map(r => ({ node: n, rule: r })) : []);
const status = node => {
  if (!node.online) return ["failure", "未连接"];
  if (node.realm_error || node.firewall_error) return ["failure", "同步异常"];
  if (!node.rules.some(r => r.enabled)) return ["unknown", "空闲"];
  if (node.rules.every(r => !r.enabled || node.live?.rules?.[r.id]?.paused)) return ["paused", "配额暂停"];
  if (!node.realm_running) return ["failure", "未运行"];
  if (node.rules.some(r => r.enabled && healthState(node, r) === "missing")) return ["failure", "监听异常"];
  return ["ready", "运行中"];
};
function formatPort(node, rule) {
  return address(node.entry_host || node.targets?.[rule.remote_host]?.entry_host || rule.listen_addr, rule.listen_port);
}
function serverIcon(n) {
  return h("span", { class: "node-symbol " + status(n)[0] },
    icon(n.id === "local" ? "monitor" : n.via === "SSH" ? "terminal" : "server", 21));
}
function matches(n, r, query) {
  return !query || [n.name, n.hostname, n.group, n.entry_host, n.address, n.via,
    r?.name, r?.remark, r && formatPort(n, r), r?.listen_addr, r?.listen_port,
    r && n.targets?.[r.remote_host]?.name, r && address(r.remote_host, r.remote_port), r && protocolName(r)]
    .filter(Boolean).join(" ").toLowerCase().includes(query);
}

function browse(ctx) {
  const home = ctx.page === "/fleet", graph = ctx.page === "/topology";
  const search = h("input", { type: "search", "aria-label": "全局搜索", placeholder: home ? "搜索服务器、分组或地址" : "搜索服务器、服务、地址或端口", autocomplete: "off" });
  const group = pick("按服务器分组筛选", [["", "所有分组"]]);
  const output = h("div", { class: "fleet-results" });
  const top = h("div", { class: "summary-bar" });
  let filter = "all", focus = "", cached = "";
  const controls = segment("服务器与规则筛选", home
    ? [["all", "全部"], ["online", "在线"], ["issue", "异常"]]
    : [["all", "全部"], ["enabled", "启用"], ["disabled", "停用"]], filter, id => { filter = id; draw(); });
  function draw() {
    const all = ctx.data.servers;
    const query = search.value.trim().toLowerCase();
    const groups = [...new Set(all.map(n => n.group).filter(Boolean))].sort();
    if (cached !== JSON.stringify(groups) && document.activeElement !== group) {
      cached = JSON.stringify(groups);
      const old = group.value;
      group.replaceChildren(h("option", { value: "" }, "所有分组"),
        ...groups.map(g => h("option", { value: g, selected: g === old }, g)));
      group.hidden = !groups.length;
    }
    const inGroup = n => !group.value || n.group === group.value;
    const nodes = all.filter(inGroup);
    const applies = r => filter === "all" || (filter === "enabled") === r.enabled;
    if (home) {
      const filtered = nodes.filter(n => matches(n, null, query) && (filter === "all" || (filter === "online" ? n.online : status(n)[0] === "failure")));
      summary(ctx, top, nodes);
      const grouped = new Map();
      for (const n of filtered) {
        const title = n.group || (n.id === "local" ? "当前管理端" : "未分组");
        if (!grouped.has(title)) grouped.set(title, []);
        grouped.get(title).push(n);
      }
      output.replaceChildren(...[...grouped.entries()].map(([g, items]) => h("section", {},
        h("h2", { class: "fleet-label" }, g, h("small", {}, items.length)),
        h("div", { class: "group" }, items.map(n => serverRow(ctx, n))))));
    } else if (graph) {
      const paths = trace(all).filter(({ hops }) => hops.some(({ node, rule }) => inGroup(node) && applies(rule) && matches(node, rule, query)));
      if (!paths.some(p => p.key === focus)) focus = "";
      const setFocus = id => { focus = focus === id ? "" : id; draw(); };
      output.replaceChildren(...paths.map(p => pathRow(ctx, p, focus, setFocus)));
    } else {
      const items = allRules(nodes).filter(({ node, rule }) => applies(rule) && matches(node, rule, query));
      output.replaceChildren();
      if (items.length) {
        output.append(h("div", { class: "group global-table" },
          h("div", { class: "global-row usage-label" }, "服务器", h("span", {}, "服务 / 访问地址"), h("span", {}, "目标"), h("span", {}, "状态"), h("span", {}, "协议")),
          items.map(({ node, rule }) => {
            const access = formatPort(node, rule);
            return h("button", { type: "button", class: "global-row", onclick: () => showRule(ctx, node, rule) },
              h("span", { class: "global-owner" }, serverIcon(node), node.name),
              h("span", { class: "global-ingress" }, h("strong", {}, rule.name), h("bdi", {}, access)),
              h("bdi", { class: "global-target" }, address(rule.remote_host, rule.remote_port)),
              badge(healthState(node, rule)), h("small", {}, protocolName(rule)), icon("next", 15));
          })));
      }
    }
    if (!output.children.length) output.append(empty(home ? "server" : "rules", home ? "没有匹配的服务器" : "没有匹配的转发",
      query || group.value || filter !== "all" ? "尝试清除搜索或切换筛选条件。" : "已连接服务器的规则会显示在这里。",
      home && ctx.admin && button("服务器管理", "network", ctx.servers, "secondary")));
  }
  search.oninput = group.onchange = draw;
  ctx.accept = () => { if (!output.contains(document.activeElement) && !document.querySelector("dialog[open]")) draw(); };
  draw();
  return h("div", { class: "fleet-browser" }, home && top,
    h("div", { class: "fleet-filter" }, h("label", { class: "search" }, icon("search", 16), search), group, controls),
    output, graph && h("p", { class: "footnote" },
      "只匹配已授权且在线的服务器。按对外地址、主机名或具体监听 IP，加端口与协议推断。点击连线高亮路径，点击机器查看规则。网络地址转换和域名别名可能让路径提前结束。"));
}

function summary(ctx, top, nodes) {
  const online = nodes.filter(n => n.online);
  const running = allRules(online).filter(x => x.rule.enabled);
  const flows = online.map(n => n.live?.host).filter(f => f?.available);
  const total = key => flows.length ? bytes(flows.reduce((sum, e) => sum + e[key], 0), true) : "—";
  const item = (text, value, symbol, to, detail) => h("button", { type: "button", onclick: to === "servers" ? ctx.servers : () => ctx.go(to) },
    h("span", {}, icon(symbol, 17), text), h("strong", {}, value), hint(detail));
  top.replaceChildren(
    item("在线服务器", online.length + " / " + nodes.length, "server", "servers", "查看管理关系"),
    item("启用转发", String(running.length), "route", "/topology", "查看网络拓扑"),
    item("实时接收", total("rx_speed"), "download", "/traffic", flows.length + " 台有数据"),
    item("实时发送", total("tx_speed"), "up", "/traffic", "整机网卡合计"));
}
function serverRow(ctx, n) {
  const m = n.live?.host;
  const edit = () => ctx.go("/rules", n.id);
  const info = n.error || n.firewall_error || n.realm_error || n.entry_host || n.hostname || "未设置对外地址";
  return h("div", { class: "fleet-server" }, h("button", { type: "button", class: "fleet-identity", onclick: edit },
    serverIcon(n), h("span", {}, h("strong", {}, n.name), hint(info))),
    h("div", { class: "fleet-type" }, h("span", {}, n.via), hint(n.online ? roles[n.role] : "不可用")),
    h("button", { class: "fleet-count", type: "button", onclick: edit },
      n.online ? n.rules.filter(r => r.enabled).length + " / " + n.rules.length : "—", hint("转发规则")),
    h("button", { type: "button", class: "mini-speed", disabled: !n.online, onclick: () => ctx.go("/traffic", n.id) },
      h("span", {}, icon("download", 14), bytes(m?.available ? m.rx_speed : null, true)),
      h("span", {}, icon("up", 14), bytes(m?.available ? m.tx_speed : null, true))),
    badge(...status(n)),
    n.online && ["manage","admin"].includes(n.role) && ["manage","admin"].includes(ctx.user.role)
      ? iconButton("为 " + n.name + " 添加转发","plus",()=>ruleEditor(ctx,null,n.id),"filled")
      : iconButton("查看 " + n.name + " 的规则", "next", edit));
}

function pathRow(ctx, path, focus, select) {
  const { hops, stop, key, proto } = path;
  const last = hops.at(-1).rule;
  const buttonChain = h("div", { class: "topology-chain" });
  for (const { node, rule } of hops) {
    const state = healthState(node, rule);
    const m = node.live?.rules?.[rule.id];
    const info = m?.available ? bytes(m.rx_speed + m.tx_speed, true) : signalNames[state] || "异常";
    buttonChain.append(h("button", { type: "button", class: "hop", onclick: () => showRule(ctx, node, rule) },
      serverIcon(node), h("span", {}, h("strong", {}, node.name), h("bdi", {}, formatPort(node, rule)),
        h("small", {}, signalNames[state] || "异常", " · ", connectionCount(m || {})))),
      h("button", { type: "button", class: "hop-wire " + state, onclick: () => select(key),
        "aria-label": info + "，高亮 " + rule.name + " 的路径", "aria-pressed": String(focus === key) },
        h("span", {}, info), icon("next", 13)));
  }
  buttonChain.append(h("div", { class: "hop destination" }, h("span", { class: "node-symbol" }, icon("globe", 21)),
    h("span", {}, h("strong", {}, hops.at(-1).node.targets?.[last.remote_host]?.name || "目标服务"),
      endpoint(address(last.remote_host, last.remote_port)), stop && h("small", { class: "caution" }, stop))));
  const state = focus === key ? " chosen" : focus ? " muted-path" : "";
  return h("section", { class: "group topology-path" + state },
    h("button", { type: "button", class: "path-title", onclick: () => select(key), "aria-pressed": String(focus === key) },
      h("strong", {}, hops[0].rule.name), h("span", { class: "permission" }, proto.toUpperCase()), hint(hops.length + " 跳"),
      stop && badge("failure", stop)), buttonChain);
}

function showRule(ctx, n, r) {
  const w = workSheet(r.name, "node-sheet");
  const origin = formatPort(n, r);
  const values = [[n.name + " · " + protocolName(r), badge(healthState(n, r))],
    ["访问", endpoint(origin, "访问")], ["实际监听", endpoint(address(r.listen_addr, r.listen_port), "监听")],
    ["目标", endpoint(address(r.remote_host, r.remote_port), "下一跳")],
    ["来源策略", r.policy === "selected" ? "指定来源 · " + (r.source_ids?.length || 0) : "全局白名单"]];
  const stat = n.live?.rules?.[r.id];
  if (stat) {
    const sum = flow => (flow?.available || flow?.total?.rx || flow?.total?.tx) ? bytes(flow.total.rx + flow.total.tx) : "—";
    values.push(["TCP / UDP", connectionCount(stat)], ["客户端侧", sum(stat)], ["下一跳侧", stat.upstream_shared ? "多条规则共享" : sum(stat.upstream)], ["双侧合计", sum(stat.combined)]);
  }
  w.body.replaceChildren(h("div", { class: "group inspector" }, values.map(([label, content]) => line(h("span", {}, label), content))));
  const actions = [button("打开规则", "rules", () => { w.dlg.close(); ctx.go("/rules", n.id); }, "secondary")];
  if (["admin", "manage"].includes(n.role)) {
    actions.push(button("编辑转发", "edit", () => { w.dlg.close(); ctx.openRule(n.id, r.id); }, "primary"));
    if (r.enabled) w.run(async () => {
      const data = await call(n.id, "/api/rules", "GET", undefined, undefined, w.signal);
      if (data.config_revision === n.revision) w.body.append(checkButton({ server: n.id, data, signal: w.signal }, r));
      else w.body.append(hint("配置已变化，请刷新后核对。"));
    });
  }
  w.actions(...actions);
}

function alerts(ctx) {
  const list = h("div", { class: "alerts-list group" });
  const mark = button("全部标为已读", "check", async () => {
    busy(mark, true);
    try {
      const ids = ctx.data.alerts.filter(a => !a.read).map(a => a.id);
      const result = await request("/api/alerts", "POST", { ids });
      ctx.data.alerts = result.alerts;
      render();
    } catch (e) { toast(e.message, "warning"); }
    finally { busy(mark, false); }
  }, "link");
  const count = h("h2");
  function render() {
    const entries = ctx.data.alerts;
    const unread = entries.filter(a => !a.read).length;
    count.textContent = "未读 " + unread;
    mark.hidden = !ctx.admin || !unread;
    list.replaceChildren(...entries.map(a => h("button", {
      type: "button", class: "alert-event" + (a.read ? " seen" : ""), onclick: () => ctx.go("/log", a.server),
    }, icon(a.level === "error" ? "warning" : "check", 20), h("span", {}, h("strong", {}, a.name), hint(a.message)), formatTime(a.time, true))));
    if (!entries.length) list.append(empty("bell", "暂无告警", "连接中断、服务异常和恢复事件会显示在这里。"));
  }
  ctx.accept = render;
  render();
  return h("div", {}, line(count, mark), list,
    h("p", { class: "footnote" }, "系统通知需要浏览器允许并保持面板打开。可在本机设置开启后台离线监测，关闭面板后仍记录状态变化。"));
}

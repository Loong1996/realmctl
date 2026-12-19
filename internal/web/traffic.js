import { editQuota, meterSettings, quotaRow, directionNames, sides } from "./quota.js";
import { icon } from "./icons.js";
import { h, button, segment, empty } from "./ui.js";
import { call, bytes, connectionCount, pick, field, hint, badge, healthState } from "./shared.js";

function svg(type, attrs = {}) {
  const el = document.createElementNS("http://www.w3.org/2000/svg", type);
  for (const [key, value] of Object.entries(attrs)) el.setAttribute(key, value);
  return el;
}
const flowLegend = (label, key, value, speed) => h("span", { class: "flow-value " + key },
  h("i"), label, h("strong", {}, bytes(value, speed)));
function plot(points, speed) {
  if (!points.length) return empty("traffic", "暂无这段时间的数据", "采集到流量后，趋势会显示在这里。");
  const chart = svg("svg", { viewBox: "0 0 720 190", preserveAspectRatio: "none", "aria-hidden": "true" });
  const defs = svg("defs");
  for (const key of ["rx", "tx"]) {
    const paint = svg("linearGradient", { id: "tint-" + key, x1: 0, x2: 0, y1: 0, y2: 1, class: key });
    paint.append(svg("stop", { offset: "0%", "stop-color": "currentColor", "stop-opacity": ".26" }),
      svg("stop", { offset: "100%", "stop-color": "currentColor", "stop-opacity": ".025" }));
    defs.append(paint);
  }
  chart.append(defs);
  const max = Math.max(1, ...points.flatMap(p => [p.rx, p.tx])) * 1.14;
  const height = value => 178 - value / max * 166;
  const x = i => points.length === 1 ? 360 : 5 + i / (points.length - 1) * 710;
  for (let i = 0; i <= 4; i++) {
    const y = height(max * i / 4);
    chart.append(svg("line", { x1: 0, y1: y, x2: 720, y2: y, class: "axis" }));
  }
  for (const key of ["rx", "tx"]) {
    const pointsText = points.map((p, i) => x(i) + "," + height(p[key])).join(" ");
    if (points.length === 1) {
      const y = height(points[0][key]);
      chart.append(svg("rect", { x: key === "rx" ? 332 : 363, y, width: 25, height: Math.max(1, 178 - y), rx: 5, class: "point " + key }));
    } else {
      chart.append(svg("polygon", { points: "5,178 " + pointsText + " 715,178", fill: "url(#tint-" + key + ")", class: "traffic-area " + key }),
        svg("polyline", { points: pointsText, class: "trend " + key, "vector-effect": "non-scaling-stroke" }));
    }
  }
  const info = h("div", { class: "chart-legend", "aria-live": "off" });
  const cursor = svg("line", { y1: 5, y2: 181, class: "crosshair" });
  chart.append(cursor);
  const seeker = h("input", { type: "range", min: 0, max: points.length - 1, value: points.length - 1, step: 1,
    "aria-label": "查看采样值", oninput: () => choose(+seeker.value) });
  function choose(i) {
    const sample = points[i];
    cursor.setAttribute("x1", x(i));
    cursor.setAttribute("x2", x(i));
    seeker.value = i;
    seeker.setAttribute("aria-valuetext", sample.date + " 接收 " + bytes(sample.rx, speed) + " 发送 " + bytes(sample.tx, speed));
    info.replaceChildren(h("time", {}, sample.date), flowLegend("收", "rx", sample.rx, speed), flowLegend("发", "tx", sample.tx, speed));
  }
  const select = e => {
    const box = e.currentTarget.getBoundingClientRect();
    choose(Math.max(0, Math.min(points.length - 1, Math.round((e.clientX - box.left) / box.width * (points.length - 1)))));
  };
  const canvas = h("div", { class: "trend-plot", onpointermove: select, onpointerdown: select,
    onpointerleave: () => choose(points.length - 1) }, chart, seeker);
  choose(points.length - 1);
  return h("div", { class: "chart" }, info, canvas,
    h("div", { class: "axis-labels" }, points[0].date, h("span", {}, points.length > 1 ? points.at(-1).date : "1 个采样周期")));
}

export function trafficView(ctx) {
  const server = pick("统计服务器", []), scope = pick("统计范围", []), side = pick("计量口径", []);
  const head = h("div", { class: "meter-pickers" }, field("服务器", server), field("统计范围", scope), field("计量口径", side));
  const history = h("section", { class: "group history-chart" });
  const chart = h("div"), totals = h("div", { class: "rate-totals" }), notice = h("div"), meta = hint();
  const gapSummary = h("summary"), dates = hint();
  const gaps = h("details", { class: "traffic-gaps", hidden: true }, gapSummary, dates);
  const caps = h("section", { class: "group quota-list" });
  const dashboard = h("div", { class: "meter-layout" }, history, caps);
  const rows = h("div"), table = h("section", { class: "group usage-table" });
  const notes = h("p", { class: "footnote" });
  let node, mode = "live", grouped = false, data, generation = 0, samples = [], lastRead = 0, error = "";
  let chosenServer = ctx.server || "", chosenScope = "server", signature = "";
  const range = segment("时间范围", [["live", "实时"], ["days", "按日"], ["months", "按月"]], mode, id => {
    mode = id;
    render(true);
    if (mode !== "live") read();
  });
  const grouping = segment("汇总方式", [["rules", "按端口"], ["targets", "按目标"]], "rules", id => {
    grouped = id === "targets";
    renderRows();
  });
  const rowTitle = h("h2", {}, "转发明细");
  table.append(h("div", { class: "usage-heading" }, rowTitle, grouping), rows);
  history.append(h("div", { class: "chart-head" }, h("h2", {}, "流量趋势"), range), totals, chart, meta, gaps);

  const localAdmin = () => ctx.admin && node?.id === "local";
  const advanced = () => !!node?.supports_traffic_policy;
  const editable = () => advanced() && ["admin", "manage"].includes(ctx.user.role) && (node.id === "local" || node.role === "manage");
  const rules = () => node?.rules || [];
  const targets = () => [...new Set(rules().map(r => r.remote_host))];
  const label = host => node.targets?.[host]?.name ? node.targets[host].name + " · " + host : host;
  function selected() {
    if (scope.value.startsWith("target/")) return { scope: "target", ref: scope.value.slice(7) };
    if (scope.value.startsWith("rule/")) return { scope: "rule", ref: scope.value.slice(5) };
    return { scope: "server", ref: "all" };
  }
  function onSaved(id, saved) {
    if (!node || node.id !== id || ctx.signal.aborted) return;
    node.live = saved.live;
    reset();
  }
  function openQuota(current) {
    if (!node?.online || !editable()) return;
    const defaults = { ...selected(), side: side.value };
    if (defaults.scope === "server") defaults.ref = "";
    if (defaults.scope === "rule") {
      defaults.scope = "port";
      defaults.ref = String(rules().find(r => r.id === defaults.ref)?.listen_port || "");
    }
    editQuota(node, current, defaults, localAdmin(), onSaved);
  }
  ctx.meterSettings = () => {
    if (node?.online && localAdmin()) meterSettings(node, ctx.owner, onSaved);
  };
  ctx.addQuota = () => openQuota(null);

  function setSides(keep) {
    const isServer = selected().scope === "server";
    const prior = keep ? side.value : "";
    const options = advanced() ? sides(isServer) : sides(isServer).filter(([v]) => v === (isServer ? "host" : "client"));
    side.replaceChildren(...options.map(([value, name]) => h("option", { value, selected: value === prior }, name)));
    side.disabled = options.length <= 1;
  }
  function setScope(value) {
    scope.value = value;
    chosenScope = scope.value;
    setSides(true);
    reset();
  }
  function display() {
    const servers = ctx.data.servers;
    if (!chosenServer) chosenServer = servers.find(n => n.online)?.id || servers[0]?.id;
    const previous = node;
    node = servers.find(n => n.id === chosenServer);
    const change = !previous?.online || previous.id !== node?.id;
    const next = JSON.stringify(servers.map(n => [n.id, n.name, n.online]));
    if (next !== signature && document.activeElement !== server) {
      signature = next;
      server.replaceChildren(...servers.map(n => h("option", { value: n.id, selected: n.id === chosenServer }, n.name + (n.online ? "" : " · 离线"))));
      if (!node) server.selectedIndex = -1;
    }
    ctx.meterButton.hidden = !node?.online || !advanced() || !localAdmin();
    ctx.quotaButton.hidden = !node?.online || !editable();
    dashboard.hidden = table.hidden = notes.hidden = !node?.online;
    scope.disabled = !node?.online;
    if (!node?.online) {
      generation++;
      side.disabled = true;
      notice.replaceChildren(empty("server", "所选服务器不可用", "请检查连接或切换服务器。"));
      return;
    }
    if (change || previous.revision !== node.revision || !!previous.supports_traffic_policy !== advanced()) {
      if (change && previous?.id !== node.id) chosenScope = "server";
      const options = [h("option", { value: "server" }, "整台服务器")];
      if (advanced() && targets().length) options.push(h("optgroup", { label: "目标主机" }, targets().map(host =>
        h("option", { value: "target/" + host }, label(host)))));
      if (rules().length) options.push(h("optgroup", { label: "监听端口" }, rules().map(r =>
        h("option", { value: "rule/" + r.id }, r.name + " · " + r.listen_port))));
      scope.replaceChildren(...options);
      scope.value = [...scope.options].some(o => o.value === chosenScope) ? chosenScope : "server";
      setSides(!change);
      reset();
    } else {
      render();
      if (Date.now() - lastRead > 30000) read();
    }
  }
  function reset() {
    samples = [];
    data = null;
    error = "";
    gaps.open = false;
    render(true);
    read();
  }
  async function read() {
    if (!node?.online) return;
    const current = ++generation;
    const sel = selected(), ref = encodeURIComponent(sel.ref);
    const url = advanced() ? "/api/usage/" + sel.scope + "/" + ref + "/" + side.value :
      "/api/metrics" + (sel.scope === "rule" ? "/" + ref : "");
    lastRead = Date.now();
    try {
      const result = await call(node.id, url, "GET", undefined, undefined, ctx.signal);
      if (ctx.signal.aborted || generation !== current) return;
      data = result;
      error = "";
      render();
    } catch (e) {
      if (current === generation && !ctx.signal.aborted) {
        error = e.message;
        render();
      }
    }
  }
  function render(force = false) {
    if (!node?.online) return;
    const stats = node.live || {}, current = selected(), leg = side.value;
    const rule = current.scope === "rule" && stats.rules?.[current.ref];
    const group = current.scope === "target" ? stats.targets?.[current.ref] : stats.sides;
    const flow = leg === "host" ? stats.host : rule ? leg === "client" ? rule : rule[leg] :
      current.scope === "rule" ? null : group?.[leg];
    notice.replaceChildren();
    let problem = stats.problem;
    if (!advanced()) problem ||= "当前服务器使用旧版统计，升级该机后可按目标汇总和设置配额。";
    if (!stats.enabled && (leg !== "host" || rules().length)) problem ||= localAdmin()
      ? "端口计量已关闭。打开计量设置后可按目标和端口查看用量。"
      : "端口计量已关闭。请由该服务器的本机管理员开启。";
    if (leg !== "host" && leg !== "client" && rule?.upstream_shared) problem = "多条规则共用该下一跳，无法可靠分摊流量。请查看目标主机汇总。";
    if (rule?.paused) problem = "该端口已因配额暂停，历史记录仍可查看。";
    if (problem || error) notice.append(h("div", { class: "notice" }, icon("info", 16), h("span", {}, error || problem),
      !ctx.meterButton.hidden && button("计量设置", null, ctx.meterSettings, "link")));
    const sample = stats.at;
    if (sample && flow?.available && samples.at(-1)?.at !== sample) {
      samples.push({ at: sample, date: new Date(sample).toLocaleTimeString("zh-CN", { hour12: false }), rx: flow.rx_speed, tx: flow.tx_speed });
      samples = samples.slice(-60);
    }
    const today = data?.days?.at(-1), month = data?.months?.at(-1);
    const sum = point => point && point.rx + point.tx;
    const [rx, tx] = directionNames(leg);
    const values = [[rx, bytes(flow?.available ? flow.rx_speed : null, true)], [tx, bytes(flow?.available ? flow.tx_speed : null, true)],
      [today?.date || "最近一天", bytes(sum(today))], [month?.date || "最近一月", bytes(sum(month))]];
    totals.replaceChildren(...values.map(([k, v], i) => h("div", {}, hint(i < 2 && icon(i ? "up" : "download", 13), k), h("strong", {}, v))));
    if (force || !chart.contains(document.activeElement) && !chart.querySelector(".trend-plot:hover")) {
      chart.replaceChildren(plot(mode === "live" ? samples : data?.[mode] || [], mode === "live"));
    }
    const ifaces = stats.interfaces?.filter(i => i.selected).map(i => i.name) || [];
    const source = leg === "host" ? (ifaces.length ? ifaces.join("、") : "整机网卡") : stats.backend === "nft" ? "nftables" : stats.backend;
    meta.textContent = [source, mode === "live" ? "最近 60 次采样" : mode === "days" ? "最近 93 个记录日" : "最近 24 个记录月",
      flow?.available ? "" : "实时计量不可用"].filter(Boolean).join(" · ");
    gaps.hidden = !data?.incomplete_days?.length;
    if (!gaps.hidden) {
      gapSummary.textContent = data.incomplete_days.length + " 个日期计量不完整";
      dates.textContent = data.incomplete_days.join("、");
    }
    notes.textContent = "接收与发送均以服务器为准。" + ({
      host: "整机流量包含其他服务。下方转发明细按客户端侧统计。",
      client: "客户端上传对应本机接收，下载对应本机发送。",
      upstream: "下一跳侧按目标地址和端口统计，可能含其他进程访问。共享或无法解析时，单条规则显示 —。",
      combined: "双侧合计会计算同一次中转的两段流量，下一跳共用时请查看汇总。",
    })[leg] + " 可拖动图表或使用方向键查看数值。";
    const quotas = stats.quotas || [];
    if (!caps.contains(document.activeElement) || force) {
      const change = editable() ? openQuota : null;
      caps.replaceChildren(h("div", { class: "quota-heading" }, h("h2", {}, "流量配额"),
        h("span", { class: "hint" }, quotas.length ? quotas.length + " 项" : "按月重置")),
        quotas.length ? h("div", { class: "quota-rows", tabindex: change ? null : 0 }, quotas.map(q => quotaRow(node, q, change))) :
          h("div", { class: "cap-empty" }, icon("traffic", 25), h("strong", {}, "尚未设置配额"),
            hint(advanced() ? "可按整机、目标主机或端口预警，达到上限时可自动暂停。" : "请先升级所选服务器。"),
            change && button("为当前范围设置", "plus", ctx.addQuota, "secondary")));
    }
    grouping.hidden = !advanced();
    renderRows(force);
  }
  function renderRows(force = false) {
    if (!node?.online || !force && rows.contains(document.activeElement)) return;
    const byTarget = grouped && advanced(), stats = node.live || {};
    const leg = side.value === "host" ? "client" : side.value;
    rowTitle.textContent = "转发明细";
    const counts = new Map();
    if (byTarget) for (const r of rules()) counts.set(r.remote_host, (counts.get(r.remote_host) || 0) + 1);
    const choices = byTarget ? [...counts.keys()] : rules();
    rows.replaceChildren(h("div", { class: "usage-row usage-label" }, byTarget ? "目标主机" : "转发规则",
      h("span", {}, byTarget ? "关联端口" : "并发 / 会话"), h("span", {}, "累计接收"), h("span", {}, "累计发送")),
      ...choices.map(r => {
        const key = byTarget ? "target/" + r : "rule/" + r.id;
        const stat = byTarget ? stats.targets?.[r] : stats.rules?.[r.id];
        const flow = !byTarget && leg === "client" ? stat : stat?.[leg];
        const unavailable = leg !== "client" && stat?.upstream_shared;
        const value = k => unavailable ? "共享" : bytes(flow?.available || flow?.total?.[k] ? flow.total[k] : null);
        const title = byTarget ? node.targets?.[r]?.name || r : r.name + " · " + r.listen_port;
        return h("button", { class: "usage-row", type: "button", "aria-pressed": String(scope.value === key),
          onclick: () => { setScope(key); history.scrollIntoView({ block: "nearest" }); } },
          h("span", {}, h("strong", {}, title), byTarget ? h("small", { class: "hint" }, title === r ? "" : r) : badge(healthState(node, r))),
          h("span", {}, byTarget ? counts.get(r) + " 个端口" : connectionCount(stat || {})), h("span", {}, value("rx")), h("span", {}, value("tx")));
      }));
    if (!choices.length) rows.append(empty("rules", "还没有转发规则", "添加后会在这里显示端口统计。"));
  }
  server.onchange = () => { chosenServer = server.value; display(); };
  scope.onchange = () => setScope(scope.value);
  side.onchange = reset;
  ctx.accept = display;
  display();
  return h("div", { class: "traffic-content" }, head, notice, dashboard, table, notes);
}

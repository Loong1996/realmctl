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
      chart.append(svg("polygon", { points: "5,178 " + pointsText + " 715,178", class: "area " + key }),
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
  const scope = pick("统计服务器", []), rule = pick("统计范围", []);
  const history = h("section", { class: "group history-chart" });
  const chart = h("div"), totals = h("div", { class: "rate-totals" }), notice = h("div");
  const table = h("section", { class: "group usage-table" });
  let node, mode = "live", data, generation = 0, samples = [], lastRead = 0;
  const range = segment("时间范围", [["live", "实时"], ["days", "按日"], ["months", "按月"]], mode, id => {
    mode = id;
    render();
    if (mode !== "live") read();
  });
  history.append(h("div", { class: "chart-head" }, h("h2", {}, "流量趋势"), range), totals, chart);
  function display() {
    const servers = ctx.data.servers.filter(n => n.online);
    const id = scope.value || ctx.server || "local";
    const next = servers.find(n => n.id === id) || servers[0];
    if (document.activeElement !== scope) scope.replaceChildren(...servers.map(n =>
      h("option", { value: n.id, selected: next?.id === n.id }, n.name)));
    const previous = node;
    node = next;
    if (!node) {
      table.hidden = history.hidden = true;
      notice.replaceChildren(empty("server", "没有在线服务器", "重新连接后会自动更新。"));
      return;
    }
    table.hidden = history.hidden = false;
    const changed = previous?.id !== node.id;
    if (changed || previous?.revision !== node.revision) {
      const before = changed ? "" : rule.value;
      rule.replaceChildren(h("option", { value: "" }, "整机 · 非回环网卡"),
        ...node.rules.map(r => h("option", { value: r.id, selected: r.id === before }, r.name + " · " + r.listen_port)));
      reset();
    }
    render();
    if (Date.now() - lastRead > 30000 && mode !== "live") read();
  }
  function reset() {
    samples = []; data = null;
    read();
  }
  async function read() {
    if (!node) return;
    const current = ++generation;
    lastRead = Date.now();
    try {
      const result = await call(node.id, "/api/metrics" + (rule.value ? "/" + encodeURIComponent(rule.value) : ""), "GET", undefined, undefined, ctx.signal);
      if (ctx.signal.aborted || generation !== current) return;
      data = result;
      render();
    } catch (e) { if (current === generation && !ctx.signal.aborted) chart.replaceChildren(hint(e.message)); }
  }
  function render() {
    if (!node) return;
    const stats = node.live || {};
    const flow = rule.value ? stats.rules?.[rule.value] : stats.host;
    notice.replaceChildren();
    if (stats.problem || !stats.enabled) notice.append(h("div", { class: "notice" }, icon("info", 16),
      h("span", {}, stats.problem || "整机流量独立采集。可在服务器本机的「设置」开启端口流量计量。"),
      ctx.admin && node.id === "local" && button("打开设置", null, () => ctx.go("/settings", "local"), "link")));
    const sample = stats.at;
    if (sample && flow?.available && samples.at(-1)?.at !== sample) {
      samples.push({ at: sample, date: new Date(sample).toLocaleTimeString("zh-CN", { hour12: false }), rx: flow.rx_speed, tx: flow.tx_speed });
      samples = samples.slice(-60);
    }
    const today = data?.days?.at(-1), month = data?.months?.at(-1);
    const sum = point => point && point.rx + point.tx;
    const values = [
      ["当前接收", bytes(flow?.available ? flow.rx_speed : null, true)],
      ["当前发送", bytes(flow?.available ? flow.tx_speed : null, true)],
      [today?.date || "最近一天", bytes(sum(today))], [month?.date || "最近一月", bytes(sum(month))],
    ];
    totals.replaceChildren(...values.map(([k, v]) => h("div", {}, hint(k), h("strong", {}, v))));
    if (!chart.contains(document.activeElement) && !chart.querySelector(".trend-plot:hover")) chart.replaceChildren(plot(mode === "live" ? samples : data?.[mode] || [], mode === "live"));
    table.replaceChildren(h("div", { class: "usage-row usage-label" }, "转发规则", h("span", {}, "并发 / 会话"), h("span", {}, "累计接收"), h("span", {}, "累计发送")),
      ...node.rules.map(r => {
        const stat = stats.rules?.[r.id] || {};
        return h("button", { class: "usage-row", type: "button", "aria-pressed": String(rule.value === r.id),
          onclick: () => { rule.value = r.id; reset(); render(); history.scrollIntoView({ block: "nearest" }); } },
          h("span", {}, h("strong", {}, r.name + " · " + r.listen_port), badge(healthState(node, r))),
          h("span", {}, connectionCount(stat)), h("span", {}, bytes(stat.available || stat.total?.rx ? stat.total?.rx : null)),
          h("span", {}, bytes(stat.available || stat.total?.tx ? stat.total?.tx : null)));
      }));
    if (!node.rules.length) table.append(empty("rules", "还没有转发规则", "添加后会在这里显示端口统计。"));
  }
  scope.onchange = display;
  rule.onchange = () => { reset(); render(); };
  ctx.accept = display;
  display();
  return h("div", { class: "traffic-content" }, h("div", { class: "stat-pickers" }, field("服务器", scope), field("统计范围", rule)), notice, history, table,
    h("p", { class: "footnote" }, "折线按实际采样绘制，拖动或使用方向键查看。整机汇总非回环网卡，规则统计客户端一侧。TCP 为已建立连接，UDP 为内核跟踪的会话。缺少数据时显示 —。"));
}

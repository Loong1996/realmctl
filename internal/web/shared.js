import { icon } from "./icons.js";
import { h, button, sheet, busy, errorLine, showError } from "./ui.js";
import { request } from "./api.js";

export const roles = { admin: "管理员", manage: "可管理", operate: "仅启停", read: "只读" };
export const sshMode = mode => mode === "session" ? "SSH 专用会话" : mode === "forward" ? "SSH 隧道" : "SSH";
// Never substitute a display label for a network hostname.
export const localLabel = (item) => item.local_name || item.hostname || "本机";
export const markedLocal = (name) => !name || name === "本机" ? "本机" : name + "（本机）";
export const keyOf = id => id === "local" ? "" : id;
export const urlFor = (id, path) => keyOf(id) ? "/api/peers/servers/" + encodeURIComponent(id) + path.slice(4) : path;
export const call = (id, path, method = "GET", data, revision, signal) => request(urlFor(id, path), method, data, signal, revision);
export const field = (name, input, detail) => h("label", { class: "field" }, name, input, detail && h("span", { class: "hint" }, detail));
export const pick = (title, options, selected) => h("select", { "aria-label": title },
  options.map(([value, label]) => h("option", { value, selected: value === selected }, label)));
export const line = (...children) => h("div", { class: "tool-line" }, children);
export const hint = (...parts) => h("p", { class: "hint" }, parts);
export const check = (label, value, selected = false) => h("label", { class: "check" },
  h("input", { type: "checkbox", value, checked: selected }), label);
export const checked = el => [...el.querySelectorAll("input:checked")].map(input => input.value);
export const selection = (label, boxes) => h("fieldset", { class: "pick-list group" },
  h("legend", { class: "sr-only" }, label), boxes);
export const live = (n, rule) => n?.live?.rules?.[rule.id] || {};
export const signalNames = { ready: "已监听", paused: "配额暂停", stopped: "未运行", missing: "未监听", unknown: "待确认", disabled: "已停用" };
export function crossesLimit(ov, extra) {
  const r = ov?.reload;
  return r?.mode === "ports" && r.auto_limit > 0 && ov.rule_enabled + extra > r.auto_limit;
}
export function reloadNote(ov, extra = 0) {
  if (crossesLimit(ov, extra)) return "启用数量将超过 " + ov.reload.auto_limit + "，自动切换为单进程会重启全部转发。";
  return ov?.reload?.mode === "ports" ? "按端口更新。改动监听、协议或下一跳会中断对应端口的连接。"
    : "单进程运行。生效中的转发配置改变时会重启全部转发。";
}
export function healthState(n, rule) {
  if (!rule.enabled) return "disabled";
  const failed = n?.reload?.failed_ports ?? n?.failed_ports;
  if (n?.firewall_error || (n?.realm_error && (!failed?.length || failed.includes(rule.listen_port)))) return "failure";
  return live(n, rule).listen || "unknown";
}
export function badge(state, text) {
  return h("span", { class: "state-mark " + state }, text || signalNames[state] || "异常");
}
export function bytes(value, speed = false) {
  if (!Number.isFinite(value)) return "—";
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) { value /= 1024; unit++; }
  return (unit ? value.toFixed(value < 10 ? 2 : 1) : Math.round(value)) + " " + units[unit] + (speed ? "/s" : "");
}
export function connectionCount(item) {
  return [item.tcp_connections >= 0 && item.tcp_connections + " TCP", item.udp_flows != null && item.udp_flows + " UDP"].filter(Boolean).join(" · ") || "—";
}
// A write makes the sheet inert until its promise settles. Let the browser
// focus the first invalid field after that guard has been released.
export function validateInputs(...controls) {
  for (const el of controls) {
    if (el.checkValidity()) continue;
    requestAnimationFrame(() => { if (el.isConnected) el.reportValidity(); });
    return false;
  }
  return true;
}

export function workSheet(title, style = "") {
  const dlg = sheet(title, "work-sheet " + style), error = errorLine();
  const body = h("div", { class: "work-body", tabindex: "0" }), foot = h("footer", { class: "sheet-actions" });
  const cancel = button("关闭", null, () => dlg.close(), "secondary");
  foot.append(cancel);
  const tasks = new AbortController();
  dlg.addEventListener("close", () => tasks.abort(), { once: true });
  dlg.append(body, error, foot);
  dlg.showModal();
  async function run(fn, control, writing = false) {
    if (dlg.getAttribute("aria-busy") === "true") return;
    error.textContent = "";
    if (writing) dlg.setAttribute("aria-busy", "true");
    if (control) busy(control, true);
    if (writing) { body.inert = true; foot.inert = true; }
    try { return await fn(); }
    catch (e) { if (dlg.open) showError(error, e.message); }
    finally {
      if (control) busy(control, false);
      if (writing) { dlg.removeAttribute("aria-busy"); body.inert = false; foot.inert = false; }
    }
  }
  const loading = () => body.replaceChildren(hint("正在读取…"));
  return { dlg, body, error, foot, cancel, signal: tasks.signal, run, loading,
    actions: (...items) => foot.replaceChildren(cancel, ...items.filter(Boolean)) };
}

export function serverLabel(name) {
  return h("p", { class: "target-on" }, icon("server", 16), "操作服务器", h("strong", {}, name));
}

import { icon } from "./icons.js";
import { preference } from "./api.js";

// Append text as text nodes, including all names, addresses, errors and logs.
export function h(tag, attrs, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(attrs || {})) {
    if (value == null || value === false) continue;
    if (key.startsWith("on") && typeof value === "function") node.addEventListener(key.slice(2), value);
    else node.setAttribute(key, value === true ? "" : value);
  }
  for (const child of children.flat()) {
    if (child != null && child !== false) node.append(child);
  }
  return node;
}

export function button(label, symbol, action, style = "plain") {
  return h("button", { type: "button", class: "btn " + style, onclick: action },
    symbol && icon(symbol, 18), label);
}

export function iconButton(label, symbol, action, style = "") {
  return h("button", {
    class: "icon-btn " + style, type: "button", title: label, "aria-label": label, onclick: action,
  }, icon(symbol, 19));
}

export function logo(size) {
  return h("img", { class: "mark", src: "mark.svg", alt: "", width: size, height: size });
}

export function errorLine() {
  return h("p", { class: "error", role: "alert", tabindex: "-1" });
}

export function showError(target, message) {
  target.textContent = message;
  target.focus({ preventScroll: true });
  target.scrollIntoView({ block: "nearest" });
}

export function busy(control, active) {
  control.disabled = active;
  control.setAttribute("aria-busy", String(active));
}

let toastTimer;
export function toast(message, kind = "success") {
  const el = document.getElementById("toast");
  clearTimeout(toastTimer);
  el.className = kind;
  el.replaceChildren(icon(kind === "success" ? "check" : "warning", 18), h("span", {}, message));
  toastTimer = setTimeout(() => el.replaceChildren(), kind === "success" ? 3000 : 5500);
}

function selectSegment(group, id) {
  [...group.children].forEach((item, index) => {
    const current = item.value === id;
    item.setAttribute("aria-pressed", String(current));
    if (current) group.style.setProperty("--index", index);
  });
}

export function segment(label, items, current, change, className = "") {
  const group = h("div", { class: "segment " + className, role: "group", "aria-label": label });
  group.style.setProperty("--items", items.length);
  for (const [id, name, symbol] of items) {
    group.append(h("button", {
      type: "button", value: id, "aria-label": name, title: name,
      onclick: () => {
        selectSegment(group, id);
        change(id);
      },
    }, symbol && icon(symbol, 17), h("span", {}, name)));
  }
  selectSegment(group, current);
  return group;
}

export function themeSwitch() {
  return segment("外观", [["system", "跟随系统", "system"], ["light", "浅色", "sun"], ["dark", "深色", "moon"]],
    document.documentElement.dataset.theme || "system", (id) => {
      preference("theme", id);
      if (id === "system") delete document.documentElement.dataset.theme;
      else document.documentElement.dataset.theme = id;
      resolveTheme();
      document.querySelectorAll(".theme").forEach(group => selectSegment(group, id));
    }, "theme");
}

export function formatTime(value, compact = false) {
  if (!value) return "暂无";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  const time = d.toLocaleTimeString("zh-CN", { hour12: false, hour: "2-digit", minute: "2-digit", second: "2-digit" });
  const date = d.toLocaleDateString("zh-CN", { month: "2-digit", day: "2-digit",
    year: d.getFullYear() === new Date().getFullYear() ? undefined : "numeric" });
  return h("time", { datetime: value, title: d.toLocaleString("zh-CN", { timeZoneName: "short" }) },
    compact && d.toDateString() === new Date().toDateString() ? time : date + " " + time);
}

export function empty(symbol, title, hint, action) {
  return h("div", { class: "empty" }, icon(symbol, 34), h("h3", {}, title), hint && h("p", {}, hint), action);
}

// Native dialogs contain keyboard focus, restore it on close and support Esc.
export function sheet(title, className = "", canDismiss) {
  const dlg = h("dialog", { class: "sheet " + className, "aria-label": title });
  const close = async () => {
    if (dlg.getAttribute("aria-busy") === "true") return;
    if (!canDismiss || await canDismiss()) dlg.close();
  };
  const header = h("header", { class: "sheet-head" }, h("h2", {}, title), iconButton("关闭", "close", close, "filled"));
  dlg.append(header);
  dlg.addEventListener("cancel", (event) => {
    event.preventDefault();
    close();
  });
  dlg.addEventListener("close", () => dlg.remove(), { once: true });
  document.body.append(dlg);
  return dlg;
}

export function confirmAction(title, explanation, submit, destructive = true) {
  return new Promise((resolve) => {
    const dlg = sheet(title, "confirm");
    const cancel = button("取消", null, () => dlg.close(), "secondary");
    cancel.autofocus = true;
    dlg.append(h("p", {}, explanation), h("footer", { class: "sheet-actions" },
      cancel, button(submit, null, () => dlg.close("confirmed"), destructive ? "danger" : "primary")));
    dlg.addEventListener("close", () => resolve(dlg.returnValue === "confirmed"), { once: true });
    dlg.showModal();
  });
}

export async function copyText(text, control) {
  // The panel can run over plain HTTP where navigator.clipboard is unavailable.
  let copied = false;
  try {
    await navigator.clipboard.writeText(text);
    copied = true;
  } catch {
    const area = h("textarea", { class: "copy-source", readonly: true, "aria-label": "复制内容" }, text);
    (control.closest("dialog") || document.body).append(area);
    area.select();
    try { copied = document.execCommand("copy"); } catch {}
    area.remove();
    control.focus({ preventScroll: true });
  }
  if (control.closest("dialog")) {
    control.textContent = copied ? "已复制" : "请手动复制";
    setTimeout(() => control.replaceChildren(icon("copy", 17), "复制"), 1800);
  } else if (copied) toast("已复制 " + text);
  else toast("浏览器未允许复制，请选中文本手动复制。", "warning");
}

// Keep filters while a list is redrawn after an edit or a refresh.
const filters = new Map();
export function filterList(page, entries, placeholder, choices, matches, render, layout) {
  const state = filters.get(page) || { query: "", filter: "all" };
  filters.set(page, state);
  const count = h("span", { class: "match-count", role: "status" });
  const list = h("div", { class: "results" });
  const input = h("input", {
    type: "search", placeholder, "aria-label": placeholder, value: state.query,
    id: "search", autocomplete: "off", spellcheck: "false", oninput: update,
  });
  const segments = segment("筛选", choices, state.filter, id => {
    state.filter = id;
    update();
  });
  function update() {
    state.query = input.value;
    const query = state.query.trim().toLowerCase();
    const results = entries.filter(entry => matches(entry, state.filter, query));
    count.textContent = results.length === entries.length ? entries.length + " 条" : results.length + " / " + entries.length + " 条";
    list.replaceChildren(results.length ? render(results) :
      empty("search", "没有匹配项", "试试其他关键词，或清除筛选条件。", button("清除筛选", null, () => {
        input.value = "";
        segments.firstChild.click();
        input.focus();
      }, "secondary")));
  }
  update();
  return h("section", { class: "collection" },
    layout?.(update),
    h("div", { class: "filter-bar" }, h("label", { class: "search" }, icon("search", 18), input), segments, count), list);
}

export function clearFilters() {
  filters.clear();
}

export function endpoint(value, side = "") {
  const label = "复制" + (side ? side + "地址" : "") + " " + value;
  return h("button", {
    type: "button", class: "endpoint", title: label, "aria-label": label, "data-side": side,
    onclick: event => copyText(value, event.currentTarget),
  }, h("bdi", { dir: "ltr" }, value), icon("copy", 14));
}

export function protocols(rule) {
  return h("span", { class: "protocols" }, rule.tcp && h("span", {}, "TCP"), rule.udp && h("span", {}, "UDP"));
}

import { authenticated, login, logout, request } from "./api.js";
import { lens } from "./glass.js";
import { icon } from "./icons.js";
import { h, clearFilters, logo, button, iconButton, themeSwitch, errorLine, showError, busy, toast, empty, confirmAction } from "./ui.js";
import { overviewView, logView } from "./overview.js";
import { listView, ruleEditor, allowEditor } from "./lists.js";
import { settingsView } from "./settings.js";

const app = document.getElementById("app");
const pages = {
  "/": ["总览", "overview", "events", overviewView],
  "/rules": ["转发规则", "rules", "rules", listView],
  "/allow": ["白名单", "shield", "allows", listView],
  "/log": ["事件记录", "log", "events", logView],
  "/settings": ["设置", "settings", "settings", settingsView],
};
const route = () => Object.hasOwn(pages, location.hash.slice(1)) ? location.hash.slice(1) : "/";
let active;
let loading;
let saving = false;

function showLogin(expired) {
  loading?.abort();
  active = null;
  clearFilters();
  document.querySelectorAll("dialog").forEach(dlg => dlg.close());
  document.getElementById("toast").replaceChildren();
  document.title = "登录 · realmctl " + buildVersion;
  const error = errorLine();
  if (expired) error.textContent = "本次登录已失效，请使用终端中的新密码。";
  const password = h("input", {
    name: "password", type: "password", required: true, placeholder: "面板密码",
    "aria-label": "面板密码", autocomplete: "current-password", autocapitalize: "none", spellcheck: "false",
  });
  const reveal = iconButton("显示密码", "eye", () => {
    const hidden = password.type === "password";
    password.type = hidden ? "text" : "password";
    reveal.title = hidden ? "隐藏密码" : "显示密码";
    reveal.setAttribute("aria-label", reveal.title);
    reveal.replaceChildren(icon(hidden ? "hidden" : "eye", 19));
  });
  const submit = h("button", { class: "btn primary enter", type: "submit" }, "进入面板", icon("arrow", 18));
  async function signIn(event) {
    event.preventDefault();
    if (submit.disabled) return;
    error.textContent = "";
    busy(submit, true);
    try {
      await login(password.value.trim());
      password.value = "";
      await load();
    } catch (e) {
      showError(error, e.message);
      password.focus();
      password.select();
    } finally {
      busy(submit, false);
    }
  }
  app.replaceChildren(h("main", { class: "login-screen" },
    h("div", { class: "login-tools glass" }, themeSwitch()),
    h("form", { class: "login glass", onsubmit: signIn },
      logo(86), h("h1", {}, "realmctl"), h("p", { class: "login-title" }, "端口转发控制台"),
      h("div", { class: "password" }, icon("lock", 19), password, reveal), error, submit,
      h("p", { class: "login-note" }, "密码显示在启动面板的终端中。", h("br"), "关闭面板后，本次密码失效。"),
      !window.isSecureContext && location.protocol === "http:" &&
        h("p", { class: "connection-note" }, "此 HTTP 连接未加密，建议通过 SSH 隧道或 HTTPS 访问。"),
      h("span", { class: "ver" }, buildVersion))));
  lens(app.querySelector(".login"));
}

// Keep the navigation surface in place across page changes.
function sidebar() {
  const nav = h("nav", { "aria-label": "主导航" });
  const links = Object.entries(pages).map(([path, [name, symbol]]) => {
    const count = h("span", { class: "count" });
    const link = h("a", { href: "#" + path }, icon(symbol, 21), h("span", {}, name), count);
    nav.append(link);
    return { path, link, count };
  });
  const version = h("span", { class: "ver", title: "面板版本 " + buildVersion });
  const host = h("span", { class: "host" });
  const status = h("small");
  const node = h("aside", { class: "side glass" },
    h("a", { class: "brand", href: "#/" }, logo(40), h("span", {}, "realmctl", version)),
    nav, h("div", { class: "side-foot" },
      h("div", { class: "machine" }, icon("monitor", 21), h("div", {}, host, status)),
      h("div", { class: "appearance" }, themeSwitch(), iconButton("退出登录", "logout", signOut))));
  function update(page, ov) {
    version.textContent = ov.version || buildVersion;
    host.textContent = ov.hostname || "本机";
    const [tone, message] = health(ov);
    status.className = tone;
    status.textContent = !ov.hostname ? "暂未连接" : ov.realm_bin_ok === false ? "未找到 realm" : "realm " + message;
    links.forEach(({ path, link, count }, i) => {
      if (page === path) {
        link.setAttribute("aria-current", "page");
        nav.style.setProperty("--index", i);
      } else link.removeAttribute("aria-current");
      const total = path === "/rules" ? ov.rule_count : path === "/allow" ? ov.allow_count : null;
      count.textContent = total ?? "";
      count.hidden = total == null;
      if (total != null) count.title = "共 " + total + " 条，含已停用";
    });
  }
  return { node, update };
}

async function signOut() {
  if (!saving && await discardChanges()) logout();
}

function health(ov) {
  if (!ov.last_sync) return ["neutral", "等待同步"];
  if (ov.realm_error || ov.firewall_error) return ["bad", "同步异常"];
  if (ov.realm_bin_ok === false) return ["bad", "缺少 realm"];
  if (ov.realm_running) return ["good", "运行中"];
  if (!ov.rule_enabled) return ["neutral", "空闲"];
  return ["bad", "未运行"];
}

function warnings({ ov, page }) {
  const notices = ov.warnings || [];
  if (!notices.length) return null;
  const text = notices.map(item => h("p", {}, item));
  const content = notices.length === 1 ? text[0] : h("details", {},
    h("summary", {}, notices[0], h("span", {}, "另有 " + (notices.length - 1) + " 条提示")), text.slice(1));
  const settings = ov.realm_bin_ok === false && page !== "/settings"
    ? h("a", { class: "notice-link", href: "#/settings" }, "设置路径", icon("next", 14)) : null;
  return h("div", { class: "notice", role: "status" }, icon("warning"), h("div", {}, content, settings));
}

function header(ctx) {
  const { page, ov } = ctx;
  const [tone, message] = health(ov);
  const tools = h("div", { class: "tools" });
  const reload = iconButton("刷新数据", "reload", () => refresh(ctx), "glass");
  tools.append(reload);
  if (page === "/" || page === "/allow") {
    const sync = button("立即同步", "sync", async () => {
      if (saving) return;
      const ok = await confirmAction("立即同步？", "重新解析来源域名，并按已保存的配置更新防火墙和 realm。转发配置有变化时，realm 会重启。", "立即同步", false);
      if (!ok || ctx !== active) return;
      busy(sync, true);
      try {
        await ctx.change("/api/sync", "POST", {}, "同步完成");
      } catch (e) { if (sync.isConnected) toast(e.message, "warning"); }
      finally { busy(sync, false); }
    }, "glass sync");
    sync.title = "重新解析域名并应用已保存的配置";
    sync.setAttribute("aria-label", "立即同步");
    tools.append(sync);
  }
  if (page === "/" || page === "/rules") {
    tools.append(button("添加转发", "plus", () => ruleEditor(ctx), "primary"));
  }
  if (page === "/allow") tools.append(button("添加来源", "plus", () => allowEditor(ctx), "primary"));
  if (page === "/settings") {
    tools.append(h("button", { class: "btn primary", type: "submit", form: "settings", id: "save", disabled: true }, "保存设置"));
  }
  return h("header", { class: "toolbar" },
    h("h1", {}, pages[page][0]),
    page === "/" && h("span", { class: "health " + tone }, message), tools);
}

async function discardChanges() {
  if (!active?.dirty?.()) return true;
  return confirmAction("放弃未保存的设置？", "离开后将恢复为上次保存的设置。", "放弃更改");
}

async function refresh(ctx) {
  if (await discardChanges()) await load({ preserve: true });
}

async function change(ctx, path, method, body, success) {
  if (saving || active !== ctx) return;
  saving = true;
  try {
    ctx.main.inert = true;
    const result = await request(path, method, body);
    if (!authenticated()) return;
    ctx.dirty = null;
    document.querySelectorAll("dialog[open]").forEach(dlg => dlg.close());
    const next = await load({ preserve: true });
    if (!next) return;
    const note = typeof success === "function" ? success(result) : success;
    if (next.failed) {
      toast("请求已提交，无法读取最新状态。请重新加载核对。", "warning");
    } else if (next.ov.realm_error || next.ov.firewall_error || result.realm_error || result.firewall_error) {
      toast((path === "/api/sync" ? "同步异常" : "已保存，但同步异常") + "，请查看页面提示。", "warning");
    } else {
      toast(note);
    }
  } finally {
    ctx.main.inert = false;
    saving = false;
  }
}

// Ignore a response if navigation, sign-out or a newer read overtook it.
async function load({ preserve = false } = {}) {
  if (!authenticated()) return showLogin();
  loading?.abort();
  loading = new AbortController();
  const { signal } = loading;
  const page = route();
  const [title, , source, render] = pages[page];
  const last = active;
  const scroll = preserve && last?.page === page ? last.main.scrollTop : 0;
  const focusId = preserve ? document.activeElement.id : "";
  const main = h("main", { class: "workspace", id: "content", tabindex: "-1" });
  const ctx = { page, main, signOut, sidebar: last?.sidebar || sidebar(), change: (...args) => change(ctx, ...args) };
  if (!last) {
    lens(null);
    app.replaceChildren(h("div", { class: "loading", role: "status" }, logo(54), "正在读取…"));
  } else {
    last.main.setAttribute("aria-busy", "true");
    last.main.inert = true;
  }
  try {
    const get = name => request("/api/" + name, "GET", undefined, signal);
    const [ov, data] = await Promise.all([get("overview"), get(source).catch(error => {
      if (page !== "/") throw error;
      return { error: error.message };
    })]);
    if (signal.aborted || !authenticated()) return;
    Object.assign(ctx, { ov, data });
    const toolbar = header(ctx);
    const view = render(ctx);
    main.append(toolbar, h("div", { class: "view" }, warnings(ctx), view));
    document.title = title + " · realmctl " + (ov.version || buildVersion);
  } catch (e) {
    if (signal.aborted || !authenticated()) return;
    ctx.failed = true;
    ctx.ov = last?.ov || {};
    main.append(h("header", { class: "toolbar" }, h("h1", {}, title)),
      empty("warning", "无法读取数据", e.message, button("重新加载", "reload", () => load(), "primary")));
  }
  active = ctx;
  ctx.sidebar.update(page, ctx.ov);
  if (last) last.main.replaceWith(main);
  else app.replaceChildren(h("div", { class: "window" }, ctx.sidebar.node, main));
  const updateEdge = () => main.classList.toggle("scrolled", main.scrollTop > 3);
  main.addEventListener("scroll", updateEdge, { passive: true });
  main.scrollTop = scroll;
  updateEdge();
  if (focusId) document.getElementById(focusId)?.focus({ preventScroll: true });
  else if (!preserve && last) main.focus({ preventScroll: true });
  return ctx;
}

window.addEventListener("signed-out", e => showLogin(e.detail.expired));
window.addEventListener("hashchange", async () => {
  if (!authenticated()) return;
  if (active?.page === route()) {
    // Rapidly navigating away and back should cancel the intermediate load.
    if (!saving && active.main.hasAttribute("aria-busy")) {
      loading?.abort();
      active.main.removeAttribute("aria-busy");
      active.main.inert = false;
    }
    return;
  }
  if (active && (saving || !(await discardChanges()))) {
    history.replaceState(null, "", "#" + active.page);
    return;
  }
  for (const dlg of document.querySelectorAll("dialog[open]")) dlg.close();
  load();
});
window.addEventListener("beforeunload", event => {
  if (!saving && !active?.dirty?.()) return;
  event.preventDefault();
  event.returnValue = "";
});
load();

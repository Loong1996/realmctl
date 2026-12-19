import { authenticated, login, logout, request } from "./api.js";
import { lens } from "./glass.js";
import { icon } from "./icons.js";
import { h, clearFilters, logo, button, iconButton, themeSwitch, errorLine, showError, busy, toast, empty, confirmAction } from "./ui.js";
import { overviewView, logView } from "./overview.js";
import { listView, ruleEditor, allowEditor } from "./lists.js";
import { openServers, serverButton } from "./peers.js";
import { targetEditor } from "./targets.js";
import { settingsView } from "./settings.js";

const app = document.getElementById("app");
const pages = {
  "/": ["总览", "overview", "events", overviewView],
  "/rules": ["转发规则", "rules", "rules", listView],
  "/allow": ["白名单", "shield", "allows", listView],
  "/log": ["事件记录", "log", "events", logView],
  "/settings": ["设置", "settings", "settings", settingsView],
};
function route() {
  const [path, query] = location.hash.slice(1).split("?");
  const params = new URLSearchParams(query);
  const server = params.has("server") ? params.get("server") || "invalid" : "";
  return { page: Object.hasOwn(pages, path) ? path : "/", server };
}

function link(page, server) {
  return "#" + page + (server ? "?server=" + encodeURIComponent(server) : "");
}

function isCurrent(ctx) {
  const { page, server } = route();
  return !!ctx && ctx.page === page && ctx.server === server;
}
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
  const picker = h("div", { class: "desktop-picker" });
  const brand = h("a", { class: "brand", href: "#/" }, logo(40), h("span", {}, "realmctl", version));
  const node = h("aside", { class: "side glass" }, brand, picker, nav,
    h("div", { class: "side-foot" },
      button("服务器管理", "network", () => active?.servers(), "servers-entry"),
      h("div", { class: "appearance" }, themeSwitch(), iconButton("退出登录", "logout", signOut))));
  function update(ctx) {
    const { page, ov } = ctx;
    version.textContent = buildVersion;
    brand.href = ctx.link("/");
    picker.replaceChildren(serverButton(ctx));
    links.forEach(({ path, link, count }, i) => {
      link.href = ctx.link(path);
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
  const settings = !ov.remote && ov.realm_bin_ok === false && page !== "/settings"
    ? h("a", { class: "notice-link", href: "#/settings" }, "设置路径", icon("next", 14)) : null;
  return h("div", { class: "notice", role: "status" }, icon("warning"), h("div", {}, content, settings));
}

function header(ctx) {
  const { page, ov } = ctx;
  const [tone, message] = health(ov);
  const tools = h("div", { class: "tools" });
  const reload = iconButton("刷新数据", "reload", () => refresh(ctx), "glass");
  tools.append(reload);
  if (!ctx.readOnly && (page === "/" || page === "/allow")) {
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
  if (!ctx.readOnly && page === "/rules" && Array.isArray(ctx.data.targets)) {
    tools.append(button("多端口配置", "layers", () => targetEditor(ctx), "glass bulk-open"));
  }
  if (!ctx.readOnly && (page === "/" || page === "/rules")) {
    tools.append(button("添加转发", "plus", () => ruleEditor(ctx), "primary"));
  }
  if (!ctx.readOnly && page === "/allow") tools.append(button("添加来源", "plus", () => allowEditor(ctx), "primary"));
  if (!ctx.readOnly && page === "/settings") {
    tools.append(h("button", { class: "btn primary", type: "submit", form: "settings", id: "save", disabled: true }, "保存设置"));
  }
  return h("header", { class: "toolbar" },
    h("div", { class: "mobile-picker" }, serverButton(ctx)),
    h("h1", {}, pages[page][0]),
    page === "/" && h("span", { class: "health " + tone }, message), tools);
}

async function discardChanges() {
  if (active?.discard) return active.discard();
  if (!active?.dirty?.()) return true;
  return confirmAction("放弃未保存的设置？", "离开后将恢复为上次保存的设置。", "放弃更改");
}

async function refresh(ctx) {
  if (await discardChanges()) await load({ preserve: true });
}

async function change(ctx, path, method, body, success, revision) {
  if (ctx.readOnly) throw new Error("当前服务器仅授予只读权限");
  if (saving || active !== ctx || !isCurrent(ctx)) return;
  saving = true;
  try {
    ctx.main.inert = true;
    const result = await request(ctx.apiPath(path), method, body, undefined, revision);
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
      toast(ctx.server ? ctx.label + " · " + note : note);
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
  const { page, server } = route();
  const [title, , source, render] = pages[page];
  const last = active;
  const scroll = preserve && last?.page === page ? last.main.scrollTop : 0;
  const focusId = preserve ? document.activeElement.id : "";
  const main = h("main", { class: "workspace", id: "content", tabindex: "-1" });
  // Each view captures a single immutable destination. A failing managed
  // server must never make reads or writes fall back to the local service.
  const apiPath = path => server ? "/api/peers/servers/" + encodeURIComponent(server) + path.slice(4) : path;
  const ctx = {
    page, server, main, signOut, apiPath, sidebar: last?.sidebar || sidebar(),
    link: path => link(path, server),
    get: path => request(apiPath(path), "GET", undefined, signal),
    change: (...args) => change(ctx, ...args),
    select: id => {
      if (saving || active !== ctx) return;
      if (id === server) refresh(ctx);
      else location.hash = link(page, id);
    },
    servers: () => { if (!saving && active === ctx) openServers(ctx); },
  };
  if (last?.server !== server) clearFilters();
  if (!last) {
    lens(null);
    app.replaceChildren(h("div", { class: "loading", role: "status" }, logo(54), "正在读取…"));
  } else {
    last.main.setAttribute("aria-busy", "true");
    last.main.inert = true;
  }
  try {
    if (server) {
      const directory = await request("/api/peers", "GET", undefined, signal);
      ctx.peer = directory.servers.find(item => item.id === server);
      if (!ctx.peer) throw new Error("本机未连接这台服务器，请从服务器列表重新选择。");
    }
    const get = name => ctx.get("/api/" + name);
    const [ov, data] = await Promise.all([get("overview"), get(source).catch(error => {
      if (page !== "/") throw error;
      return { error: error.message };
    })]);
    if (signal.aborted || !authenticated()) return;
    if (server && !ov.remote) throw new Error("未能确认远程服务器身份，请重新配对。");
    Object.assign(ctx, {
      ov, data, readOnly: !!server && ov.access_role !== "manage",
      label: ctx.peer?.name || ov.hostname || "本机", health: health(ov),
    });
    const toolbar = header(ctx);
    const view = render(ctx);
    const banner = server && h("div", { class: "remote-context" },
      icon("link", 17), h("span", {}, "正在管理 ", h("strong", {}, ctx.label), "　" + ctx.peer.address),
      h("span", { class: "permission" }, ctx.readOnly ? "只读" : "可管理"),
      button("回到本机", null, () => ctx.select(""), "link"));
    ctx.updates = h("div", { class: "notice update-notice", role: "status", hidden: true });
    main.append(toolbar, h("div", { class: "view" }, banner, ctx.updates, warnings(ctx), view));
    main.querySelectorAll('a[href^="#/"]').forEach(a => {
      a.href = ctx.link(a.getAttribute("href").slice(1));
    });
    document.title = title + " · " + ctx.label + " · realmctl " + (ov.version || buildVersion);
  } catch (e) {
    if (signal.aborted || !authenticated()) return;
    ctx.failed = true;
    ctx.ov = {};
    ctx.health = ["bad", "连接失败"];
    ctx.label = ctx.peer?.name || (server ? "远程服务器" : "本机");
    document.title = "连接失败 · " + ctx.label + " · realmctl";
    main.append(h("header", { class: "toolbar" }, h("div", { class: "mobile-picker" }, serverButton(ctx)), h("h1", {}, title)),
      empty("warning", server ? "无法读取 " + ctx.label : "无法读取数据", e.message,
        h("div", { class: "retry-actions" }, button("重新加载", "reload", () => load(), "primary"),
          server && button("回到本机", null, () => ctx.select(""), "secondary"))));
  }
  active = ctx;
  ctx.sidebar.update(ctx);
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
  if (isCurrent(active)) {
    // Rapidly navigating away and back should cancel the intermediate load.
    if (!saving && active.main.hasAttribute("aria-busy")) {
      loading?.abort();
      active.main.removeAttribute("aria-busy");
      active.main.inert = false;
    }
    return;
  }
  if (active && (saving || !(await discardChanges()))) {
    history.replaceState(null, "", active.link(active.page));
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

// A second controller can update this server at any time. Notify instead of
// replacing the form or the list under the operator's pointer.
async function checkSharedView() {
  const ctx = active;
  const idle = () => ctx && ctx === active && isCurrent(ctx) && !saving &&
    !ctx.main.inert && !document.hidden && !document.querySelector("dialog[open]");
  if (!idle() || !ctx.ov.shared || ctx.checking || ctx.failed) return;
  ctx.checking = true;
  try {
    const latest = await ctx.get("/api/overview");
    if (!idle()) return;
    const permission = ctx.server && ctx.ov.access_role !== latest.access_role;
    if (permission && !ctx.dirty?.()) return load({ preserve: true });
    if (latest.config_revision === ctx.ov.config_revision && !permission) {
      ctx.updates.hidden = true;
      return;
    }
    notify(permission ? "服务器权限已变化。" : "其他操作已更新这台服务器的配置。");
  } catch (error) {
    if (!idle()) return;
    if (ctx.server && [403, 404].includes(error.status)) return load();
    notify("暂时无法读取最新状态，当前显示上次读取的数据。");
  } finally {
    ctx.checking = false;
  }

  function notify(message) {
    if (!ctx.updates.hidden && ctx.updateText === message) return;
    ctx.updateText = message;
    ctx.updates.replaceChildren(icon("info"), h("span", {}, message),
      button("刷新核对", "reload", () => refresh(ctx), "link"));
    ctx.updates.hidden = false;
    if (ctx.main.scrollTop > 120) toast(message, "warning");
  }
}
document.addEventListener("visibilitychange", checkSharedView);
setInterval(checkSharedView, 20000);

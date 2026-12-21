import { openServices } from "./services.js";
import { workPage, clearDrafts } from "./work.js";
import { showApps } from "./integrations.js";
import { authenticated, login, logout, request } from "./api.js";
import { lens } from "./glass.js";
import { icon } from "./icons.js";
import { h, clearFilters, logo, button, iconButton, themeSwitch, errorLine, showError, busy, toast, empty, confirmAction } from "./ui.js";
import { overviewView, logView } from "./overview.js";
import { listView, ruleEditor, allowEditor, ruleReading } from "./lists.js";
import { openServers, serverButton } from "./peers.js";
import { targetEditor } from "./targets.js";
import { settingsView } from "./settings.js";

import { fleetPages, fleetHeader, fleetView } from "./fleet.js";
import { startFeed, stopFeed, visibility } from "./live.js";
import { openBatch, openHistory } from "./changes.js";
import { signalNames, healthState, reloadNote, urlFor, localLabel } from "./shared.js";
import { showTeam } from "./administration.js";

const app = document.getElementById("app");
const devicePages = {
  "/": ["总览", "overview", "events", overviewView],
  "/rules": ["转发规则", "rules", "rules", listView],
  "/allow": ["白名单", "shield", "allows", listView],
  "/log": ["事件记录", "log", "events", logView],
  "/settings": ["设置", "settings", "settings", settingsView],
};
const pages = { ...devicePages, ...fleetPages, "/work": ["线路与审批", "layers"] };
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
let pendingRule;
let loading;
let saving = false;
let requestedPage = null;

function showLogin(expired) {
  stopFeed(true);
  loading?.abort();
  clearDrafts();
  active = null;
  pendingRule = null;
  clearFilters();
  document.querySelectorAll("dialog").forEach(dlg => dlg.close());
  document.getElementById("toast").replaceChildren();
  document.title = "登录 · realmctl " + buildVersion;
  const error = errorLine();
  if (expired) error.textContent = "本次登录已失效，请重新登录。";
  const password = h("input", {
    name: "password", type: "password", required: true, placeholder: "面板密码或个人访问码",
    "aria-label": "面板密码", autocomplete: "current-password", autocapitalize: "none", spellcheck: "false",
  });
  const username = h("input", {name:"username",type:"text",placeholder:"管理员账号","aria-label":"管理员账号",autocomplete:"username",autocapitalize:"none",maxlength:48,spellcheck:"false"});
  const accountRow = h("div", {class:"password account-row",hidden:true},icon("team",19),username);
  const loginNote = h("p",{class:"login-note"},"使用本次面板口令或个人访问码登录。");
  const changeLogin = button("使用个人访问码",null,()=>setNamed(accountRow.hidden),"link login-mode");
  changeLogin.hidden = true;
  function setNamed(named) {
    accountRow.hidden = !named;
    username.required = named;
    username.disabled = !named;
    password.placeholder = named ? "管理员密码" : "个人访问码";
    changeLogin.hidden = false;
    changeLogin.textContent = named?"使用个人访问码":"使用管理员账号";
    loginNote.hidden = true;
    if (!expired) error.textContent = "";
    second.hidden = true;
    otp.required = false;
    otp.value = password.value = "";
    (named ? username : password).focus();
  }
  const otp = h("input", { type: "text", name: "otp", inputmode: "numeric", placeholder: "6 位动态验证码",
    "aria-label": "动态验证码", autocomplete: "one-time-code", maxlength: 6, pattern: "[0-9]{6}" });
  const second = h("div", { class: "password login-factor", hidden: true }, icon("shield", 19), otp);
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
      const named = !accountRow.hidden;
      if (named && !username.value.trim()) throw new Error("请输入管理员账号。");
      if (named && !window.isSecureContext && location.protocol !== "https:") throw new Error("账号登录请使用 HTTPS 或 SSH 本地转发。");
      await login(named ? password.value : password.value.trim(), otp.value || undefined, named ? username.value.trim() : undefined);
      password.value = "";
      await load();
    } catch (e) {
      showError(error, e.message);
      if (e.otp) {
        second.hidden = false;
        otp.required = true;
        otp.value = "";
        otp.focus();
      } else {
        password.focus();
        password.select();
      }
    } finally {
      busy(submit, false);
    }
  }
  app.replaceChildren(h("main", { class: "login-screen" },
    h("div", { class: "login-tools glass" }, themeSwitch()),
    h("form", { class: "login glass", onsubmit: signIn },
      logo(86), h("h1", {}, "realmctl"), h("p", { class: "login-title" }, "端口转发控制台"),
      accountRow,h("div", { class: "password" }, icon("lock", 19), password, reveal), second, error, submit, changeLogin, loginNote,
      !window.isSecureContext && location.protocol === "http:" &&
        h("p", { class: "connection-note" }, "此 HTTP 连接未加密，建议通过 SSH 隧道或 HTTPS 访问。"),
      h("span", { class: "ver" }, buildVersion))));
  lens(app.querySelector(".login"));
  request("/api/panel/mode").then(mode=>{
    if (!accountRow.isConnected || !mode.named) return;
    if (!password.value) setNamed(true);
    else {changeLogin.hidden = false; changeLogin.textContent = "使用管理员账号";}
  }).catch(()=>{});
}

// Keep the navigation surface in place across page changes.
function scopeLink(ctx) {
  if (ctx.user?.legacy) return null;
  const back = ctx.server || ctx.local ? ctx.server : ctx.data?.servers?.[0]?.id;
  return ctx.global && !back && !ctx.local
    ? button("选择服务器", "server", ctx.servers, "scope-link")
    : h("a", { class: "scope-link btn", href: ctx.global ? link("/", back) : ctx.link("/fleet") },
      icon(ctx.global ? "server" : "grid", 18), ctx.global ? "单机视图" : "全局视图");
}
function mobilePicker(ctx) { return h("div", { class: "mobile-picker" }, serverButton(ctx), scopeLink(ctx)); }

function sidebar() {
  const nav = h("nav", { "aria-label": "主导航" });
  let globalMode, links = [];
  const build = items => Object.entries(items).map(([path, [name, symbol]]) => {
    const count = h("span", { class: "count" });
    const link = h("a", { href: "#" + path }, icon(symbol, 21), h("span", {}, name), count);
    nav.append(link);
    return { path, link, count };
  });
  const version = h("span", { class: "ver", title: "面板版本 " + buildVersion });
  const picker = h("div", { class: "desktop-picker" });
  const brand = h("a", { class: "brand", href: "#/" }, logo(40), h("span", {}, "realmctl", version));
  const services = button("服务与登录", "settings", () => openServices(active), "servers-entry");
  const apps = button("应用接入", "code", () => showApps(active), "servers-entry");
  const admin = button("账号管理", "team", () => showTeam(active), "servers-entry");
  const node = h("aside", { class: "side glass" }, brand, picker, nav,
    h("div", { class: "side-foot" }, services, apps, admin,
      button("服务器管理", "network", () => active?.servers(), "servers-entry"),
      h("div", { class: "appearance" }, themeSwitch(), iconButton("退出登录", "logout", signOut))));
  function update(ctx) {
    const { page, ov } = ctx;
    const extra = ctx.global && !ctx.user?.legacy && (ctx.admin || ctx.user?.can_approve);
    const mode = extra ? "control" : ctx.global;
    if (globalMode !== mode) {
      globalMode = mode;
      nav.replaceChildren();
      links = build(extra ? { ...fleetPages, "/work": pages["/work"] } : ctx.global ? fleetPages : devicePages);
    }
    version.textContent = buildVersion;
    services.hidden = !!ctx.user?.legacy;
    services.lastChild.textContent = ctx.owner ? "服务与登录" : "登录安全";
    admin.hidden = !ctx.admin;
    apps.hidden = !!ctx.user?.legacy;
    brand.href = ctx.link("/");
    picker.replaceChildren(serverButton(ctx));
    if (!ctx.user?.legacy) picker.append(scopeLink(ctx));
    links.forEach(({ path, link, count }, i) => {
      link.href = ctx.link(path);
      if (page === path) {
        link.setAttribute("aria-current", "page");
        nav.style.setProperty("--index", i);
      } else link.removeAttribute("aria-current");
      const total = path === "/alerts" ? ctx.data?.alerts?.filter(a => !a.read).length || null : path === "/rules" ? ov.rule_count : path === "/allow" ? ov.allow_count : null;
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
  if (ov.quota_paused && ov.quota_paused === ov.rule_enabled) return ["neutral", "配额暂停"];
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
  if ((!ctx.readOnly || ctx.toggleOnly) && (page === "/" || page === "/allow")) {
    const sync = button("立即同步", "sync", async () => {
      if (saving) return;
      const ok = await confirmAction("立即同步？", "重新解析来源域名，并按已保存的配置更新防火墙和 Realm。" + reloadNote(ov), "立即同步", false);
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
    if (ctx.data.config_revision && ctx.data.rules.length) {
      const batch = button("批量操作", "batch", () => openBatch(ctx), "glass batch-open");
      batch.title = "批量操作";
      batch.setAttribute("aria-label", "批量操作");
      tools.append(batch);
    }
    tools.append(button("多端口配置", "layers", () => targetEditor(ctx), "glass bulk-open"));
  }
  if (!ctx.readOnly && (page === "/" || page === "/rules")) {
    tools.append(button("添加转发", "plus", () => ruleEditor(ctx), "primary"));
  }
  if (!ctx.readOnly && page === "/allow") tools.append(button("添加来源", "plus", () => allowEditor(ctx), "primary"));
  if (page === "/log" && ov.supports_policy) tools.append(button("配置历史", "history", () => openHistory(ctx), "glass"));
  if (!ctx.readOnly && page === "/settings") {
    tools.append(h("button", { class: "btn primary", type: "submit", form: "settings", id: "save", disabled: true }, "保存设置"));
  }
  return h("header", { class: "toolbar" },
    mobilePicker(ctx),
    h("h1", {}, pages[page][0]),
    page === "/" && h("span", { class: "health " + tone }, message), tools);
}

async function discardChanges() {
  if (active?.discard) return active.discard();
  if (!active?.dirty?.()) return true;
  return confirmAction("放弃未保存的设置？", "离开后将恢复为上次保存的设置。", "放弃更改");
}

async function refresh(ctx) {
  if (ctx !== active) return;
  if (await discardChanges()) await load({ preserve: true });
}

async function change(ctx, path, method, body, success, revision, createOn) {
  if (ctx.readOnly && !(ctx.toggleOnly && (method === "PATCH" || path === "/api/sync"))) throw new Error("当前服务器仅授予只读权限");
  if (saving || active !== ctx || !isCurrent(ctx)) return;
  saving = true;
  let saved = false;
  try {
    ctx.main.inert = true;
    const endpoint = createOn ? urlFor(createOn.id, path) : ctx.apiPath(path);
    const result = await request(endpoint, method, body, undefined, revision);
    if (!authenticated()) return;
    saved = true;
    ctx.dirty = null;
    document.querySelectorAll("dialog[open]").forEach(dlg => dlg.close());
    const moved = createOn && (ctx.global || createOn.id !== (ctx.server || "local"));
    if (moved) history.replaceState(null, "", link("/rules",createOn.id === "local" ? "" : createOn.id));
    const next = await load({ preserve: !moved });
    if (!next) return;
    const note = typeof success === "function" ? success(result) : success;
    if (next.failed) {
      toast("请求已提交，无法读取最新状态。请重新加载核对。", "warning");
    } else if (next.ov.realm_error || next.ov.firewall_error || result.realm_error || result.firewall_error) {
      toast((path === "/api/sync" ? "同步异常" : "已保存，但同步异常") + "，请查看页面提示。", "warning");
    } else {
      toast(createOn ? createOn.label + " · " + note : ctx.server ? ctx.label + " · " + note : note);
    }
  } finally {
    ctx.main.inert = false;
    saving = false;
    // Honor a navigation click made during the write only after a successful
    // save. Failed saves stay on the form with the user's input intact.
    const destination = requestedPage;
    requestedPage = null;
    if (saved && destination !== null && authenticated()) location.hash = destination;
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
    signal, global: page === "/work" || Object.hasOwn(fleetPages, page), reload: () => active === ctx && load({ preserve: true }),
    openRule: (id, rule) => { pendingRule = { server: id === "local" ? "" : id, rule }; ctx.go("/rules", id); },
    go: (where, id = server) => { if (!saving && active === ctx) location.hash = link(where, id === "local" ? "" : id); },
    link: path => link(path, server),
    get: path => request(apiPath(path), "GET", undefined, signal),
    change: (...args) => change(ctx, ...args),
    createRule: (id, label, body) => {
      if (!id || (id === "local" && !ctx.local) || ["read","operate"].includes(ctx.user.role)) {
        throw new Error("请先选择有管理权限的转发服务器。");
      }
      return change(ctx, "/api/rules", "POST", body, result => "已添加 " + result.name, undefined, {id, label});
    },
    select: id => {
      if (saving || active !== ctx) return;
      if (ctx.global) ctx.go("/", id);
      else if (id === server) refresh(ctx);
      else location.hash = link(page, id);
    },
    servers: () => { if (!saving && active === ctx) openServers(ctx); },
    apps: () => { if (!saving && active === ctx) showApps(ctx); },
    apiSettings: () => { if (!saving && active === ctx && ctx.owner) openServices(ctx,"api"); },
    addServer: () => { if (!saving && active === ctx && ctx.admin) openServers(ctx,true); },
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
    const user = await request("/api/session", "GET", undefined, signal).catch(e => {
      if (e.status === 404) return { id: "owner", name: "本机管理员", role: "admin", legacy: true };
      throw e;
    });
    if (signal.aborted || !authenticated()) return;
    ctx.user = user;
    ctx.admin = user.role === "admin";
    ctx.owner = user.id === "owner";
    ctx.local = ctx.admin || user.servers?.includes("local");
    if (!ctx.global && !server && !ctx.local) {
      history.replaceState(null, "", link("/fleet", ""));
      return load();
    }
    if (page === "/work") {
      stopFeed();
      if (!ctx.admin && !user.can_approve) throw new Error("当前账号无线路管理或审批权限。");
      const peers = await request("/api/peers", "GET", undefined, signal);
      if (signal.aborted || !authenticated()) return;
      Object.assign(ctx, { data: peers, ov: {}, label: "线路与审批", health: ["neutral", "管理端"] });
      main.classList.add("work-view");
      workPage(ctx);
      document.title = title + " · realmctl";
    } else if (ctx.global) {
      const frame = await request("/api/fleet" + (preserve ? "?refresh=1" : ""), "GET", undefined, signal);
      if (signal.aborted || !authenticated()) return;
      const online = frame.servers.filter(n => n.online).length;
      Object.assign(ctx, { data: frame, ov: {}, label: "全部服务器", health: [online === frame.servers.length ? "good" : "bad", online + " / " + frame.servers.length + " 在线"] });
      main.classList.add("fleet-view");
      main.append(fleetHeader(ctx, mobilePicker(ctx)), fleetView(ctx));
      document.title = title + " · realmctl";
    } else {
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
        ov, data, readOnly: ["read", "operate"].includes(user.role) || !!server && ov.access_role !== "manage",
        toggleOnly: user.role === "operate" && (!server || ov.access_role === "manage"),
        label: ctx.peer?.name || localLabel(ov), health: health(ov),
      });
      const toolbar = header(ctx);
      const view = render(ctx);
      const banner = server && h("div", { class: "remote-context" },
        icon("link", 17), h("span", {}, "正在管理 ", h("strong", {}, ctx.label), "　" +
          (ctx.peer.ssh ? "SSH · " + ctx.peer.ssh : ctx.peer.address)),
        h("span", { class: "permission" }, ctx.toggleOnly ? "仅启停" : ctx.readOnly ? "只读" : "可管理"),
        ctx.local && button("回到本机", null, () => ctx.select(""), "link"));
      ctx.updates = h("div", { class: "notice update-notice", role: "status", hidden: true });
      main.append(toolbar, h("div", { class: "view" }, banner, ctx.updates, warnings(ctx), view));
      main.querySelectorAll('a[href^="#/"]').forEach(a => {
        if (!a.getAttribute("href").includes("?")) a.href = ctx.link(a.getAttribute("href").slice(1));
      });
      document.title = title + " · " + ctx.label + " · realmctl " + (ov.version || buildVersion);
    }
  } catch (e) {
    if (signal.aborted || !authenticated()) return;
    ctx.failed = true;
    ctx.ov = {};
    ctx.health = ["bad", "连接失败"];
    ctx.label = ctx.peer?.name || (server ? "远程服务器" : "本机");
    document.title = "连接失败 · " + ctx.label + " · realmctl";
    main.append(h("header", { class: "toolbar" }, mobilePicker(ctx), h("h1", {}, title)),
      empty("warning", server ? "无法读取 " + ctx.label : "无法读取数据", e.message,
        h("div", { class: "retry-actions" }, button("重新加载", "reload", () => load(), "primary"),
          server && ctx.local && button("回到本机", null, () => ctx.select(""), "secondary"),
          !ctx.local && button("退出登录", "logout", signOut, "secondary"))));
  }
  active = ctx;
  if (!ctx.user?.legacy && page !== "/work") startFeed(acceptFrame, ctx.global ? "" : ctx.server || "local");
  ctx.sidebar.update(ctx);
  if (last) last.main.replaceWith(main);
  else app.replaceChildren(h("div", { class: "window" }, ctx.sidebar.node, main));
  const updateEdge = () => main.classList.toggle("scrolled", main.scrollTop > 3);
  main.addEventListener("scroll", updateEdge, { passive: true });
  main.scrollTop = scroll;
  updateEdge();
  if (pendingRule) {
    const pending = pendingRule;
    pendingRule = null;
    if (page === "/rules" && pending.server === server && !ctx.failed && !ctx.readOnly) {
      const rule = ctx.data.rules.find(r => r.id === pending.rule);
      if (rule) ruleEditor(ctx, rule);
      else toast("这条规则已被移除。", "warning");
    }
  }
  if (focusId) document.getElementById(focusId)?.focus({ preventScroll: true });
  else if (!preserve && last && !document.querySelector("dialog[open]")) main.focus({ preventScroll: true });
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
  if (active && saving) {
    requestedPage = location.hash;
    history.replaceState(null, "", active.link(active.page));
    return;
  }
  if (active && !(await discardChanges())) {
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
function acceptFrame(frame) {
  const ctx = active;
  if (!ctx || ctx.page === "/work" || !isCurrent(ctx) || saving || ctx.main.inert || ctx.failed) return;
  if (!frame) {
    ctx.feedState?.(false);
    return;
  }
  if (frame.session && (frame.session.role !== ctx.user.role || !!frame.session.can_approve !== !!ctx.user.can_approve || frame.session.name !== ctx.user.name ||
    JSON.stringify(frame.session.servers) !== JSON.stringify(ctx.user.servers))) {
    document.querySelectorAll("dialog[open]").forEach(dlg => dlg.close());
    load({ preserve: true });
    return;
  }
  if (ctx.global) {
    ctx.feedState?.(true);
    ctx.data = frame;
    ctx.accept?.(frame);
    const online = frame.servers.filter(n => n.online).length;
    const msg = online + " / " + frame.servers.length + " 在线";
    const alerts = frame.alerts.filter(a => !a.read).length;
    if (ctx.health[1] !== msg || ctx.unread !== alerts) {
      ctx.unread = alerts;
      ctx.health = [online === frame.servers.length ? "good" : "bad", msg];
      ctx.sidebar.update(ctx);
      ctx.main.querySelector(".mobile-picker .peer-identity small").textContent = msg;
    }
    return;
  }
  const item = frame.servers.find(n => n.id === (ctx.server || "local"));
  if (!item || !item.online) {
    if (ctx.server) checkSharedView();
    return;
  }
  ctx.ov.live = item.live;
  const paused = Object.values(item.live?.rules || {}).filter(r => r.paused).length;
  if (paused !== (ctx.ov.quota_paused || 0) && !ctx.dirty?.() && !document.querySelector("dialog[open]")) {
    refresh(ctx);
    return;
  }
  if (ctx.page === "/rules" && item.revision === ctx.ov.config_revision) {
    const rules = new Map(ctx.data.rules.map(r => [r.id, r]));
    ctx.main.querySelectorAll("[data-rule-health]").forEach(el => {
      const rule = rules.get(el.dataset.ruleHealth);
      if (!rule) return;
      const state = healthState(item, rule);
      el.dataset.state = state;
      el.title = signalNames[state] || "同步异常";
    });
    ctx.main.querySelectorAll("[data-rule-reading]").forEach(el => {
      const rule = rules.get(el.dataset.ruleReading);
      if (rule) el.textContent = ruleReading(item, rule);
    });
  }
  if ((ctx.server && item.role !== ctx.ov.access_role && ["admin", "manage"].includes(ctx.user.role)) || item.revision !== ctx.ov.config_revision) {
    checkSharedView();
  }
}
async function checkSharedView() {
  const ctx = active;
  const idle = () => ctx && ctx === active && isCurrent(ctx) && !saving &&
    !ctx.main.inert && !document.hidden && !document.querySelector("dialog[open]");
  if (!idle() || ctx.global || ctx.checking || ctx.failed) return;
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
document.addEventListener("visibilitychange", () => { if (authenticated() && active?.page !== "/work") { visibility(acceptFrame); checkSharedView(); } });
setInterval(() => { if (active?.ov.shared) checkSharedView(); }, 20000);

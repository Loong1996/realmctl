import { addressChoices, editLocalName } from "./server-address.js";
import { openServices } from "./services.js";
import { openUpdates } from "./updates.js";
import { openDoctor } from "./doctor.js";
import { preference } from "./api.js";
import { showTeam, openDeploy } from "./administration.js";
import { roles, localLabel } from "./shared.js";
import { openHistory } from "./changes.js";
import { icon } from "./icons.js";
import { h, busy, button, confirmAction, showError, errorLine, themeSwitch } from "./ui.js";

function row(label, control, detail) {
  return h("label", { class: "setting" },
    h("span", {}, label, detail && h("span", { class: "hint" }, detail)), control);
}

function section(symbol, title, ...rows) {
  return h("section", { class: "settings-section" }, h("h2", {}, icon(symbol, 20), title), h("div", { class: "group" }, rows));
}

function applyTint(value) {
  document.documentElement.style.setProperty("--tint", String(value / 100));
}

function tint() {
  const stored = preference("tint");
  return stored && +stored >= 0 && +stored <= 100 ? Number(stored) : 40;
}
applyTint(tint());

function appearance() {
  const slider = h("input", { type: "range", min: 0, max: 100, value: tint(), oninput: () => {
    applyTint(slider.value);
    preference("tint", slider.value);
  } });
  return section("system", "外观",
    h("div", { class: "setting theme-setting" }, "界面主题", themeSwitch()),
    row("玻璃浓度", slider, "仅在本浏览器生效。"));
}

export function settingsView(ctx) {
  const { data: cfg, ov } = ctx;
  const error = errorLine();
  const revert = button("还原更改", null, () => form.reset(), "link");
  const form = h("form", { id: "settings", autocomplete: "off" });
  function text(name, placeholder) {
    return h("input", { type: "text", name, value: cfg[name], placeholder,
      autocapitalize: "none", spellcheck: "false", required: name === "api_listen" });
  }
  function seconds(name, min) {
    return h("input", { type: "number", name, value: cfg[name], min, max: 86400, required: true, inputmode: "numeric" });
  }
  function select(name, items) {
    return h("select", { name }, items.map(([value, label]) =>
      h("option", { value, selected: cfg[name] === value }, label)));
  }
  const servers = h("input", { type: "text", name: "nameservers", spellcheck: "false", required: true,
    value: (cfg.nameservers || []).join(" "), placeholder: "119.29.29.29 223.5.5.5" });
  const fw = select("firewall", [["auto", "自动选择"], ["nft", "nftables"], ["iptables", "iptables"], ["off", "关闭管理"]]);
  const reload = select("reload_mode", [["auto", "自动选择"], ["ports", "按端口热更新"], ["single", "单进程"]]);
  reload.disabled = !!ctx.server || !ctx.owner;
  const currentMode = ov.reload?.mode === "ports" ? "按端口" : "单进程";
  const level = select("log_level", [["warn", "警告"], ["info", "信息"], ["debug", "调试"], ["error", "错误"], ["off", "关闭"]]);
  const toggle = name => h("input", { type: "checkbox", name, role: "switch", class: "switch", checked: !!cfg[name] });
  const entry = text("entry_host", "选填，如 edge.example.com");
  entry.inputMode = "url";
  const legacy = cfg.legacy_entry_hosts || [];
  const clearLegacy = h("button", { type: "submit", class: "btn link remove" }, "清除旧地址");
  if (legacy.length) entry.setAttribute("list", "previous-addresses");
  // Old servers ignore unrecognized settings. Never report a successful
  // address change when the selected peer cannot persist it.
  if (cfg.entry_host === undefined) entry.disabled = true;
  // The session API predates /api/services. An updated panel can still
  // be connected to a pre-v0.5 core, which needs the original fields.
  const oldCore = /^v?0\.[0-4](?:\.|$)/.test(ov.version || "");
  const localServices = !ctx.user.legacy && !ctx.server && !oldCore;
  const panelEditor = localServices && ctx.owner && (window.isSecureContext || location.protocol === "https:");
  const moreLabel = h("span", { class: "hint" });
  const advanced = h("details", { class: "settings-advanced group", open: !ctx.server && ov.realm_bin_ok === false },
    h("summary", {}, icon("settings", 19), "高级设置", moreLabel, icon("next", 16)),
    h("div",{ class: "settings-fields" },
      h("h3", {}, "DNS 解析"),
      row("DNS 服务器", servers, "最多 4 个，用空格或逗号分隔。"),
      row("解析间隔（秒）", seconds("dns_interval_sec", 15), "每 15 至 86400 秒刷新来源域名。"),
      h("h3", {}, "Realm 转发"),
      cfg.reload_mode && row("规则更新方式", reload,
        (ov.reload?.mode ? "当前" + currentMode + "运行，" + ov.reload.workers + " 个进程。" : "") +
        (reload.disabled ? "仅本机所有者可更改。" : "Linux 自动模式超过 64 个端口后转为单进程。")),
      row("程序路径", text("realm_bin", "与 realmctl 同目录"), "留空使用默认路径。"),
      row("日志级别", level),
      row("TCP 超时（秒）", seconds("tcp_timeout", 1)),
      row("UDP 超时（秒）", seconds("udp_timeout", 1)),
      !panelEditor && h("h3", {}, "面板访问"),
      !panelEditor && cfg.panel_https !== undefined && row("面板 HTTPS", toggle("panel_https"), "下次启动面板时生效。"),
      !panelEditor && row("面板监听地址", text("api_listen", "127.0.0.1:8686"), "下次启动面板时生效。"),
      h("p", { class: "hint" }, "修改转发参数可能中断现有连接。按端口运行时，修改单条规则的目标只会重启对应端口。")));
  form.append(
    section("network", "网络与防火墙",
      !ctx.server && ctx.admin && ov.local_name !== undefined &&
        h("div", { class: "setting local-name-setting" },
          h("span", {}, "本机名称", h("span", { class: "hint" }, localLabel(ov))),
          button("编辑本机名称", "edit", () => {
            if (ctx.dirty()) return showError(error, "请先保存或还原设置，再修改本机名称。");
            editLocalName(ov, () => ctx.reload());
          }, "link")),
      row("对外访问地址", entry, entry.disabled ? "升级这台服务器后可设置。" : "转发规则共用的 IP 或域名，端口自动带入。"),
      legacy.length > 0 && h("div", { class: "setting" },
        h("span", {}, "旧版地址", h("span", { class: "hint" },
          ctx.readOnly ? "这台服务器仍沿用各组原地址。" : "各组仍沿用原地址。可选择旧地址或填写新地址，保存后统一使用。")),
        h("datalist", { id: "previous-addresses" }, legacy.map(value => h("option", { value }))), !ctx.readOnly && clearLegacy),
      row("防火墙", fw, "关闭管理会移除 realmctl 的过滤规则。")),
    cfg.metering !== undefined && section("traffic", "流量与告警",
      row("端口流量计量", toggle("metering"), "分别统计客户端和下一跳的流量。"),
      row("后台离线监测", toggle("monitor"), "面板关闭后，仍每 30 秒检查一次服务器。"),
      h("div", { class: "setting settings-jump" }, button("网卡与流量配额", "traffic", () => ctx.go("/traffic"), "link"))),
    advanced,
    h("div", { class: "settings-actions" }, revert));
  form.addEventListener("invalid", event => {
    if (advanced.contains(event.target)) advanced.open = true;
  }, true);
  if (!ctx.readOnly && !entry.disabled) {
    const choices=addressChoices(ctx,ctx.peer,entry,ctx.signal);
    entry.closest(".setting").after(choices);
  }
  form.prepend(error);
  if (ctx.server || !ctx.admin) {
    for (const item of form.elements) {
      if (ctx.readOnly || ["realm_bin", "api_listen", "firewall", "metering", "monitor", "panel_https"].includes(item.name)) item.disabled = true;
    }
    form.prepend(h("p", { class: "hint remote-limit" }, ctx.readOnly
      ? "当前仅可查看服务器配置。外观设置仍可在本浏览器调整。"
      : "程序路径、面板、流量计量、后台监测和防火墙模式仅允许服务器本机管理员修改。"));
  }
  if (!ctx.owner && !ctx.user.legacy) {
    form.elements.realm_bin.disabled = true;
    form.elements.realm_bin.closest("label").querySelector(".hint").textContent = "仅本机所有者可以修改执行程序路径。";
  }
  const controls = [...form.elements].filter(item => item.name && !item.disabled);
  const valueOf = control => control.type === "checkbox" ? control.checked : control.value;
  const original = new Map(controls.map(control => [control, valueOf(control)]));
  const changes = () => controls.filter(control => valueOf(control) !== original.get(control));
  ctx.dirty = () => changes().length > 0;
  function reflect() {
    const pending = changes();
    const dirty = pending.length > 0;
    const count = pending.filter(control => advanced.contains(control)).length;
    moreLabel.textContent = count ? count + " 项未保存" : panelEditor ? "DNS、转发、日志和超时" : "DNS、转发、日志和面板";
    moreLabel.classList.toggle("pending", count > 0);
    const save = document.getElementById("save");
    if (save && !ctx.readOnly) save.disabled = !dirty;
    clearLegacy.hidden = dirty;
    revert.hidden = !dirty;
    error.textContent = "";
  }
  reflect();
  form.addEventListener("input", reflect);
  form.addEventListener("change", reflect);
  form.addEventListener("reset", () => queueMicrotask(reflect));
  form.addEventListener("submit", async event => {
    event.preventDefault();
    const submit = document.getElementById("save");
    const clearing = event.submitter === clearLegacy && !ctx.dirty();
    if (!submit || (!clearing && (submit.disabled || !ctx.dirty()))) return;
    const body = {};
    if (clearing) body.entry_host = "";
    for (const control of changes()) {
      const value = control.value.trim();
      if (control.name === "nameservers") body.nameservers = value.split(/[\s,，]+/).filter(Boolean);
      else if (control.type === "checkbox") body[control.name] = control.checked;
      else body[control.name] = control.type === "number" ? Number(value) : value;
    }
    if (legacy.length && body.entry_host !== undefined && !await confirmAction(
      body.entry_host ? "统一对外访问地址？" : "清除旧地址？",
      "将移除这台服务器上各组原有的访问地址。实际监听和转发不受影响。",
      body.entry_host ? "统一使用" : "清除地址", !body.entry_host)) return;
    if (body.reload_mode && ov.realm_running && !await confirmAction("切换规则更新方式？",
      "若实际运行方式发生变化，现有转发将重启，已建立的连接可能断开。", "确认切换", false)) return;
    if (body.firewall === "off" && !await confirmAction("关闭防火墙管理？",
      "realmctl 将撤掉自己的防火墙规则。来源白名单不再限制连接，请先确认其他访问限制已生效。", "关闭管理")) return;
    busy(submit, true);
    form.inert = true;
    try {
      await ctx.change("/api/settings", "PUT", body, res =>
        res.restart_listen ? "设置已保存，新监听地址下次启动面板时生效。" : "设置已保存", cfg.revision);
    } catch (e) {
      form.inert = false;
      busy(submit, false);
      reflect();
      showError(error, e.message);
    }
  });
  const exit = button("退出登录", "logout", ctx.signOut, "secondary");
  const shortcuts = localServices && h("div", { class: "settings-quick group" },
    button(ctx.owner ? "服务与登录" : "登录安全", "lock", () => openServices(ctx), "link"),
    ctx.owner && button("第三方 API", "globe", ctx.apiSettings, "link"),
    button("应用接入", "code", ctx.apps, "link"));
  return h("div", { class: "settings" }, shortcuts, form, appearance(),
    h("div", { class: "settings-links" }, button("服务器管理", "network", ctx.servers, "secondary"),
      !ctx.user.legacy && !localServices && button("应用接入", "code", ctx.apps, "secondary"),
      ctx.admin && button("账号管理", "team", () => showTeam(ctx), "secondary")),
    !ctx.user.legacy && h("div", { class: "tool-line settings-extra" },
      (ctx.admin || ctx.user.can_approve) && h("a", { href: "#/work", class: "btn secondary" }, icon("layers", 18), "线路与审批"),
      ov.supports_policy && button("历史与备份", "history", () => openHistory(ctx), "secondary"),
      !ctx.server && ctx.owner && button("系统自检", "shield", openDoctor, "secondary"),
      ctx.owner && button("SSH 批量安装", "terminal", () => openDeploy(ctx), "secondary"),
      ctx.owner && button("批量升级", "download", () => openUpdates(ctx), "secondary"),
      h("small", { class: "hint" }, ctx.user.name + " · " + roles[ctx.user.role])),
    h("div", { class: "about" }, h("div", {},
      h("strong", {}, ctx.peer?.name || localLabel(ov)), h("p", { class: "hint" },
        "面板 " + buildVersion + "　服务 " + (ov.version || "未知"),
        ov.realm_pid > 0 && "　PID " + ov.realm_pid)), exit),
    h("p", { class: "footnote" }, "退出登录不会停止转发。"));
}

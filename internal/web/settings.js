import { addressChoices } from "./server-address.js";
import { openServices } from "./services.js";
import { openUpdates } from "./updates.js";
import { openDoctor } from "./doctor.js";
import { showApps } from "./integrations.js";
import { preference } from "./api.js";
import { showTeam, openDeploy } from "./administration.js";
import { roles } from "./shared.js";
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
    row("玻璃浓度", slider, "仅在本浏览器生效，优先遵循系统辅助功能设置。"));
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
  const toggle = name => h("select", { name, "data-switch": true },
    h("option", { value: "off", selected: !cfg[name] }, "关闭"), h("option", { value: "on", selected: !!cfg[name] }, "开启"));
  const entry = text("entry_host", "选填，如 edge.example.com");
  entry.inputMode = "url";
  const legacy = cfg.legacy_entry_hosts || [];
  const clearLegacy = h("button", { type: "submit", class: "btn link remove" }, "清除旧地址");
  if (legacy.length) entry.setAttribute("list", "previous-addresses");
  // Old servers ignore unrecognized settings. Never report a successful
  // address change when the selected peer cannot persist it.
  if (cfg.entry_host === undefined) entry.disabled = true;
  form.append(
    section("network", "网络与防火墙",
      row("对外访问地址", entry, entry.disabled ? "升级这台服务器的 realmctl 后可设置。"
        : "填写客户端访问这台服务器的 IP 或域名。所有规则共用，复制时自动补上端口。"),
      legacy.length > 0 && h("div", { class: "setting" },
        h("span", {}, "旧版地址", h("span", { class: "hint" },
          ctx.readOnly ? "这台服务器仍沿用各组原地址。" : "各组仍沿用原地址。可在上方选择旧地址或填写新地址，保存后统一使用。")),
        h("datalist", { id: "previous-addresses" }, legacy.map(value => h("option", { value }))), !ctx.readOnly && clearLegacy),
      row("防火墙", fw, "关闭管理将撤掉 realmctl 的过滤规则。"),
      row("DNS 服务器", servers, "用于来源和下一跳域名，最多 4 个，用空格或逗号分隔。"),
      row("解析间隔（秒）", seconds("dns_interval_sec", 15), "每 15 至 86400 秒刷新一次来源域名。")),
    section("server", "Realm 转发",
      cfg.reload_mode && row("规则更新方式", reload,
        (ov.reload?.mode ? "当前" + currentMode + "运行，" + ov.reload.workers + " 个进程。" : "") +
        (reload.disabled ? "仅本机所有者可更改。" : "Linux 自动模式最多隔离 64 个端口，超出时会重启并转为单进程。")),
      cfg.reload_mode && h("div", { class: "setting" }, h("span", { class: "hint" },
        "按端口时，修改目标只重启对应端口。每个启用端口使用一个进程。更改全局参数或切换运行方式可能中断全部连接。")),

      row("程序路径", text("realm_bin", "使用程序目录里的 realm"), "留空时使用与 realmctl 同目录的程序。"),
      row("日志级别", level), row("TCP 超时（秒）", seconds("tcp_timeout", 1)), row("UDP 超时（秒）", seconds("udp_timeout", 1))),
    cfg.metering !== undefined && section("traffic", "流量与告警",
      row("端口流量计量", toggle("metering"), "使用 nftables 或 iptables 记录客户端侧与下一跳侧流量。"),
      row("后台离线监测", toggle("monitor"), "面板关闭后，每 30 秒检查一次已连接的服务器。"),
      h("div", { class: "setting" }, "统计与限制", button("网卡与流量配额", "traffic", () => ctx.go("/traffic"), "link"))),
    section("monitor", "面板",
      !ctx.user.legacy && !ctx.server && h("div",{class:"setting"},h("span",{},ctx.owner?"服务与登录":"登录安全",h("span",{class:"hint"},ctx.owner?"常驻面板、第三方 API、账号和验证器":"管理自己的动态验证码")),button("打开","settings",()=>openServices(ctx),"secondary")),
      cfg.panel_https !== undefined && row("HTTPS", toggle("panel_https"), "下次启动面板时生效。默认使用独立自签名证书，也可用 --cert 和 --key 指定证书。"),
      row("监听地址", text("api_listen", "127.0.0.1:8686"), "下次启动面板时生效。只允许本机访问可填 127.0.0.1:8686。")),
    h("div", { class: "settings-actions" }, revert));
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
  const original = new Map(controls.map(control => [control, control.value]));
  const changes = () => controls.filter(control => control.value !== original.get(control));
  ctx.dirty = () => changes().length > 0;
  function reflect() {
    const dirty = ctx.dirty();
    if (!ctx.readOnly) document.getElementById("save").disabled = !dirty;
    clearLegacy.hidden = dirty;
    revert.hidden = !dirty;
    error.textContent = "";
  }
  revert.hidden = true;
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
      else if (control.hasAttribute("data-switch")) body[control.name] = value === "on";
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
  return h("div", { class: "settings" }, form, appearance(),
    h("div", { class: "settings-links" }, button("服务器管理", "network", ctx.servers, "secondary"),
      !ctx.user.legacy && button("应用接入", "code", () => showApps(ctx), "secondary"),
      ctx.admin && button("账号管理", "team", () => showTeam(ctx), "secondary")),
    !ctx.user.legacy && h("div", { class: "tool-line settings-extra" },
      (ctx.admin || ctx.user.can_approve) && h("a", { href: "#/work", class: "btn secondary" }, icon("layers", 18), "线路与审批"),
      ov.supports_policy && button("历史与备份", "history", () => openHistory(ctx), "secondary"),
      !ctx.server && ctx.owner && button("系统自检", "shield", openDoctor, "secondary"),
      ctx.owner && button("SSH 批量安装", "terminal", () => openDeploy(ctx), "secondary"),
      ctx.owner && button("批量升级", "download", () => openUpdates(ctx), "secondary"),
      h("small", { class: "hint" }, ctx.user.name + " · " + roles[ctx.user.role])),
    h("div", { class: "about" }, h("div", {},
      h("strong", {}, ov.hostname || "本机"), h("p", { class: "hint" },
        "面板 " + buildVersion + "　服务 " + (ov.version || "未知"),
        ov.realm_pid > 0 && "　PID " + ov.realm_pid)), exit),
    h("p", { class: "footnote" }, "退出不会停止转发。临时面板可在终端按 Ctrl+C 关闭，常驻面板可通过服务设置管理。"));
}

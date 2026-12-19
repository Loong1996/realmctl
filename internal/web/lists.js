import { icon } from "./icons.js";
import { h, button, iconButton, busy, confirmAction, empty, errorLine, showError, filterList, formatTime, sheet, toast, endpoint, protocols } from "./ui.js";

const kinds = { ip: "IP 地址", cidr: "网段", domain: "域名" };
const portText = (host, port) => (host.includes(":") ? "[" + host + "]" : host) + ":" + port;
const listen = r => portText(r.listen_addr, r.listen_port);
const remote = r => portText(r.remote_host, r.remote_port);

function field(label, control) {
  return h("label", { class: "field" }, h("span", {}, label), control);
}

function input(name, value, placeholder, attrs) {
  return h("input", { type: "text", name, value, placeholder, autocomplete: "off",
    spellcheck: "false", autocapitalize: "none", ...attrs });
}

function port(name, value, placeholder) {
  return input(name, value, placeholder, { type: "number", inputmode: "numeric", min: 1, max: 65535, required: true });
}

function check(name, label, checked) {
  return h("label", { class: "check" }, h("input", { type: "checkbox", name, checked }), label);
}

// A pasted host:port fills both fields. Leave unbracketed IPv6 addresses intact.
function addressRow(host, number, hostLabel, portLabel) {
  host.addEventListener("paste", event => {
    const raw = event.clipboardData?.getData("text").trim();
    const match = raw?.match(/^(\[[\da-f: .]+\]|[^:\s/]+):(\d+)$/i);
    if (!match || host.selectionEnd - host.selectionStart !== host.value.length) return;
    event.preventDefault();
    host.value = match[1].replace(/^\[|\]$/g, "");
    number.value = match[2];
    host.dispatchEvent(new Event("input", { bubbles: true }));
    number.focus();
  });
  return h("div", { class: "address-row" }, field(hostLabel, host), field(portLabel, number));
}

function allSources(item) {
  return item.kind === "cidr" && /\/0+$/.test(item.value);
}

function onlySource(ctx, item) {
  if (ctx.ov.firewall_backend === "off" || !ctx.ov.rule_enabled || !item?.enabled) return false;
  const hasAddress = a => a.enabled && (a.kind !== "domain" || a.resolved?.length);
  return hasAddress(item) && ctx.data.allows?.every(a => a.id === item.id || !hasAddress(a));
}

function confirmAll(item) {
  const family = item.value.includes(":") ? "IPv6" : "IPv4";
  return confirmAction("允许所有 " + family + " 来源？",
    "前缀长度为 0 的网段覆盖整个 " + family + " 地址空间。启用后，白名单将允许该协议的所有来源访问转发端口。", "允许全部来源");
}

function editor(ctx, { resource, item, title, fields, read, validate, hint }) {
  const dlg = sheet(title, "editor");
  const error = errorLine();
  const enabled = check("enabled", "启用", item?.enabled ?? true);
  const buttonText = item ? "保存更改" : title;
  const submit = h("button", { type: "submit", class: "btn primary" }, buttonText);
  const cancel = button("取消", null, () => dlg.close(), "secondary");
  const remark = input("remark", item?.remark, "选填", { maxlength: 200 });
  async function save(event) {
    event.preventDefault();
    if (submit.disabled) return;
    error.textContent = "";
    const body = { ...read(), remark: remark.value.trim(), enabled: enabled.firstChild.checked };
    const problem = validate?.(body);
    if (problem) return showError(error, problem);
    if (resource === "allows") {
      if (body.enabled && allSources(body) && (!item?.enabled || item.value !== body.value) && !(await confirmAll(body))) return;
      if (!body.enabled && onlySource(ctx, item) && !(await confirmLast())) return;
    }
    const path = "/api/" + resource + (item ? "/" + encodeURIComponent(item.id) : "");
    dlg.setAttribute("aria-busy", "true");
    busy(submit, true);
    cancel.disabled = true;
    const group = form.querySelector("fieldset");
    group.disabled = true;
    try {
      await ctx.change(path, item ? "PUT" : "POST", body, result =>
        (item ? "已更新 " : "已添加 ") + (result.name || result.value));
    } catch (e) {
      if (dlg.open) showError(error, e.message);
    } finally {
      dlg.removeAttribute("aria-busy");
      busy(submit, false);
      cancel.disabled = false;
      group.disabled = false;
    }
  }
  const form = h("form", { onsubmit: save },
    h("fieldset", {}, fields, field("备注", remark),
      h("div", { class: "editor-options" }, enabled, item && h("span", { class: "hint" }, "ID " + item.id)),
      h("p", { class: "hint" }, hint)), error,
    h("footer", { class: "sheet-actions" }, cancel, submit));
  dlg.append(form);
  dlg.showModal();
}

export function ruleEditor(ctx, item) {
  const name = input("name", item?.name, "选填，默认使用监听端口", { maxlength: 64, autofocus: true });
  const addr = input("listen_addr", item?.listen_addr ?? "0.0.0.0", "本机 IP", { required: true });
  const lp = port("listen_port", item?.listen_port, "443");
  const host = input("remote_host", item?.remote_host, "IP 或域名", { required: true });
  const rp = port("remote_port", item?.remote_port, "8443");
  const tcp = check("tcp", "TCP", item?.tcp ?? true);
  const udp = check("udp", "UDP", item?.udp ?? true);
  editor(ctx, {
    resource: "rules", item, title: item ? "编辑转发" : "添加转发",
    fields: [
      field("名称", name),
      addressRow(addr, lp, "监听地址", "监听端口"),
      addressRow(host, rp, "下一跳主机", "下一跳端口"),
      h("div", { class: "protocol-checks" }, "协议", tcp, udp),
    ],
    read: () => ({
      name: name.value.trim(), listen_addr: addr.value.trim(), listen_port: Number(lp.value),
      remote_host: host.value.trim(), remote_port: Number(rp.value),
      tcp: tcp.firstChild.checked, udp: udp.firstChild.checked,
    }),
    validate: body => {
      if (!body.tcp && !body.udp) return "请至少选择一种协议。";
      if (ctx.data.rules?.some(r => r.id !== item?.id && r.listen_port === body.listen_port)) {
        return "监听端口 " + body.listen_port + " 已有规则，停用的规则也会占用这个端口。";
      }
    },
    hint: "每个监听端口只能有一条规则。可在地址栏粘贴「主机:端口」。更改生效中的转发配置会重启 realm。",
  });
}

export function allowEditor(ctx, item) {
  const kind = h("select", { name: "kind" }, Object.entries(kinds).map(([id, text]) =>
    h("option", { value: id, selected: id === item?.kind }, text)));
  const value = input("value", item?.value, "", { required: true, autofocus: true });
  const valueField = field("来源", value);
  const example = { ip: "203.0.113.8", cidr: "203.0.113.0/24", domain: "home.example.com" };
  function setKind() {
    valueField.firstChild.textContent = "来源" + kinds[kind.value];
    value.placeholder = example[kind.value];
  }
  setKind();
  kind.addEventListener("change", setKind);
  editor(ctx, {
    resource: "allows", item, title: item ? "编辑来源" : "添加来源",
    fields: [field("来源类型", kind), valueField],
    read: () => ({ kind: kind.value, value: value.value.trim() }),
    hint: "白名单用于所有转发端口。来源域名会定期解析，解析失败时保留上次成功的地址。",
  });
}

function confirmLast() {
  return confirmAction("停用最后一个有效来源？", "白名单将没有可用地址。防火墙规则生效后，所有转发端口都会拒绝外部新连接。", "停用来源");
}

function controls(ctx, item, isRule) {
  const label = isRule ? item.name : item.value;
  const url = (isRule ? "/api/rules/" : "/api/allows/") + encodeURIComponent(item.id);
  const edit = iconButton("编辑 " + label, "edit", () => isRule ? ruleEditor(ctx, item) : allowEditor(ctx, item));
  const remove = iconButton("删除 " + label, "trash", async () => {
    const extra = !isRule && onlySource(ctx, item) ? "这是最后一个有效来源，删除后将拒绝所有外部新连接。" : "";
    const detail = isRule ? listen(item) + " → " + remote(item) : (item.remark || item.value);
    if (!await confirmAction("删除“" + label + "”？", detail + "。此操作无法撤销。" + extra, "删除")) return;
    await run(remove, "DELETE", undefined, "已删除 " + label);
  }, "remove");
  async function run(control, method, body, note) {
    busy(control, true);
    try {
      await ctx.change(url, method, body, note);
    } catch (e) {
      if (control.isConnected) toast(e.message, "warning");
    } finally {
      busy(control, false);
    }
  }
  const action = item.enabled ? "停用" : "启用";
  const toggle = h("button", {
    id: "toggle-" + item.id, type: "button", role: "switch", class: "switch",
    "aria-checked": String(item.enabled), title: action + " " + label, "aria-label": label,
    onclick: async () => {
      if (!isRule && item.enabled && onlySource(ctx, item) && !await confirmLast()) return;
      if (!isRule && !item.enabled && allSources(item) && !await confirmAll(item)) return;
      const body = { enabled: !item.enabled };
      if (ctx.data.can_patch_enabled) {
        await run(toggle, "PATCH", body, "已" + action + " " + label);
        return;
      }
      // A newly built panel can still be proxying an older service.
      const keys = isRule ? ["name", "listen_addr", "listen_port", "remote_host", "remote_port", "tcp", "udp"] : ["kind", "value"];
      for (const key of [...keys, "remark"]) body[key] = item[key];
      await run(toggle, "PUT", body, "已" + action + " " + label);
    },
  });
  return h("div", { class: "controls" }, toggle, edit, remove);
}

function nameCell(title, remark) {
  return h("div", { class: "name" }, h("strong", {}, title), remark && h("span", {}, remark));
}

function ruleList(ctx, rows) {
  return h("div", { class: "group rules-list" },
    h("div", { class: "rule-row list-heading", "aria-hidden": "true" },
      h("span", {}, "名称"), h("span", {}, "本机监听"), h("span"), h("span", {}, "下一跳"),
      h("span", {}, "协议"), h("span", {}, "启用")),
    rows.map(r => h("div", { class: "rule-row" + (r.enabled ? "" : " disabled-row") },
      nameCell(r.name, r.remark), endpoint(listen(r), "监听"), icon("arrow", 17), endpoint(remote(r), "下一跳"),
      protocols(r), controls(ctx, r, true))));
}

function resolution(item) {
  if (item.kind !== "domain") {
    return h("span", { class: "direct" }, allSources(item) ? "全部 " + (item.value.includes(":") ? "IPv6" : "IPv4") + " 来源" : "无需解析");
  }
  const ips = item.resolved || [];
  return h("div", { class: "resolution" },
    ips.length ? ips.map(ip => endpoint(ip)) : h("span", {}, item.enabled ? "暂无地址" : "已停用"),
    item.resolve_error && h("span", { class: "dns-error" },
      ips.length ? "解析失败，保留上次地址 · " : "解析失败 · ", item.resolve_error),
    item.resolved_at && h("span", { class: "hint" }, "上次成功 ", formatTime(item.resolved_at, true)));
}

function allowList(ctx, rows) {
  return h("div", { class: "group allows-list" },
    h("div", { class: "allow-row list-heading", "aria-hidden": "true" },
      h("span", {}, "来源"), h("span", {}, "类型"), h("span", {}, "解析结果"), h("span", {}, "启用")),
    rows.map(a => h("div", { class: "allow-row" + (a.enabled ? "" : " disabled-row") },
      nameCell(endpoint(a.value), a.remark),
      h("span", { class: "kind" }, icon({ ip: "monitor", domain: "globe", cidr: "network" }[a.kind], 17), kinds[a.kind]),
      resolution(a), controls(ctx, a, false))));
}

export function listView(ctx) {
  const { page, data, ov } = ctx;
  const isRule = page === "/rules";
  const entries = (isRule ? data.rules : data.allows) || [];
  if (!entries.length) {
    return isRule
      ? empty("rules", "还没有转发规则", "添加本机监听地址和下一跳，开始配置端口转发。", button("添加转发", "plus", () => ruleEditor(ctx), "secondary"))
      : empty("shield", "白名单为空", "可添加 IP 地址、网段或来源域名。", button("添加来源", "plus", () => allowEditor(ctx), "secondary"));
  }
  const choices = [["all", "全部"], ["on", "已启用"], ["off", "已停用"]];
  const placeholder = isRule ? "搜索名称、地址或端口" : "搜索来源、解析地址或备注";
  function matches(item, state, query) {
    if (state !== "all" && item.enabled !== (state === "on")) return false;
    const terms = isRule ? [item.name, listen(item), remote(item), item.tcp && "TCP", item.udp && "UDP"] :
      [item.value, kinds[item.kind], ...(item.resolved || [])];
    return [item.remark, item.id, ...terms].filter(Boolean).join(" ").toLowerCase().includes(query);
  }
  return h("div", {}, filterList(page, entries, placeholder, choices, matches,
    rows => isRule ? ruleList(ctx, rows) : allowList(ctx, rows)),
  isRule ? h("p", { class: "footnote" }, "每个监听端口只能配置一条转发规则。点击地址即可复制。")
    : h("p", { class: "footnote" }, ov.domain_count + " 个已启用的域名　上次解析 ", formatTime(ov.last_resolve, true),
        h("br"), "白名单用于所有转发端口。域名解析失败时，保留上次成功的地址。"));
}

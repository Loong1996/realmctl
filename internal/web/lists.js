import { machines, machineName, nextHopPicker, pasteEndpoint, fill } from "./endpoints.js";
import { preference } from "./api.js";
import { policyPicker } from "./changes.js";
import { call, pick, hint, connectionCount, bytes, healthState, signalNames, reloadNote, crossesLimit } from "./shared.js";
import { address, entryHost, protocolName } from "./ports.js";
import { groupActions, targetEditor } from "./targets.js";
import { icon } from "./icons.js";
import { h, button, iconButton, busy, confirmAction, empty, errorLine, showError, filterList, segment, formatTime, sheet, toast, endpoint, protocols } from "./ui.js";

const kinds = { ip: "IP 地址", cidr: "网段", domain: "域名" };
const listen = r => address(r.listen_addr, r.listen_port);
const remote = r => address(r.remote_host, r.remote_port);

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

function addressRow(host, number, hostLabel, portLabel) {
  pasteEndpoint(host,number);
  return h("div", { class: "address-row" }, field(hostLabel, host), field(portLabel, number));
}

function allSources(item) {
  return item.kind === "cidr" && /\/0+$/.test(item.value);
}

function onlySource(ctx, item) {
  if (ctx.ov.firewall_backend === "off" || !ctx.ov.rule_enabled || !item?.enabled) return false;
  const hasAddress = a => a.enabled && (a.kind !== "domain" || a.resolved?.length);
  return !item.scoped && hasAddress(item) && ctx.data.allows?.every(a => a.scoped || a.id === item.id || !hasAddress(a));
}

function confirmAll(item) {
  const family = item.value.includes(":") ? "IPv6" : "IPv4";
  return confirmAction("允许所有 " + family + " 来源？",
    "前缀长度为 0 的网段覆盖整个 " + family + " 地址空间。启用后，采用此来源的端口将允许该地址族的所有来源。", "允许全部来源");
}

function sourceEditor(ctx, { item, title, fields, read, hint }) {
  if (ctx.readOnly) return;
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
    if (body.enabled && allSources(body) && (!item?.enabled || item.value !== body.value || item.scoped && !body.scoped) && !(await confirmAll(body))) return;
    if (!body.enabled && onlySource(ctx, item) && !(await confirmLast())) return;
    const path = "/api/allows" + (item ? "/" + encodeURIComponent(item.id) : "");
    dlg.setAttribute("aria-busy", "true");
    busy(submit, true);
    cancel.disabled = true;
    const group = form.querySelector("fieldset");
    group.disabled = true;
    try {
      await ctx.change(path, item ? "PUT" : "POST", body, result =>
        (item ? "已更新 " : "已添加 ") + (result.name || result.value), item?.revision || ctx.data.revisions?.[item?.id]);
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
    h("fieldset", {}, ctx.server && h("p", { class: "target-on" }, icon("server", 16), "操作服务器", h("strong", {}, ctx.label)),
      fields, field("备注", remark),
      h("div", { class: "editor-options" }, enabled, item && h("span", { class: "hint" }, "ID " + item.id)),
      h("p", { class: "hint" }, hint)), error,
    h("footer", { class: "sheet-actions" }, cancel, submit));
  dlg.append(form);
  dlg.showModal();
}

export function ruleEditor(ctx, item, preselect) {
  if (ctx.readOnly || ["read", "operate"].includes(ctx.user.role)) return;
  const title = item ? "编辑转发" : "添加转发";
  const dlg = sheet(title, "editor rule-sheet");
  const abort = new AbortController();
  const { signal } = abort;
  dlg.addEventListener("close", () => abort.abort(), { once: true });
  const directory = machines(ctx, signal);
  const source = pick("转发服务器", [], "");
  const name = input("name", item?.name, "选填，默认使用监听端口", { maxlength: 64 });
  const addr = input("listen_addr", item?.listen_addr ?? "0.0.0.0", "本机 IP", { required: true });
  const lp = port("listen_port", item?.listen_port, "443");
  const host = input("remote_host", item?.remote_host, "IP 或域名", { required: true });
  const rp = port("remote_port", item?.remote_port, "同监听端口");
  rp.required = !!item;
  const tcp = check("tcp", "TCP", item?.tcp ?? true);
  const udp = check("udp", "UDP", item?.udp ?? true);
  const enabled = check("enabled", "启用", item?.enabled ?? true);
  const remark = input("remark", item?.remark, "选填", { maxlength: 200 });
  const submit = h("button", { class: "btn primary", type: "submit", disabled: true }, item ? "保存更改" : title);
  const cancel = button("取消", null, () => dlg.close(), "secondary");
  const error = errorLine();
  const live = h("div", { class: "source-state", role: "status" });
  const policy = h("div", { class: "rule-sources" });
  const impact = hint();
  const preview = h("div", { class: "server-route", "aria-live": "polite" });
  const current = ctx.server || "local";
  let scope,
    sources,
    generation = 0,
    restricted = false;
  const hop = nextHopPicker({
    ctx,
    host,
    port: rp,
    directory,
    signal,
    refresh: render,
    protocol: (r) => {
      tcp.firstChild.checked = r.tcp;
      udp.firstChild.checked = r.udp;
    },
  });
  const sourceField = field("转发服务器", source);
  const bindLabel = h("summary");
  const bind = h(
    "details",
    { class: "rule-listen", open: !!item && item.listen_addr !== "0.0.0.0" },
    bindLabel,
    field("监听地址", addr),
    h(
      "div",
      { class: "listen-presets" },
      [
        ["0.0.0.0", "全部 IPv4"],
        ["::", "全部 IPv6"],
        ["127.0.0.1", "仅本机"],
      ].map(([ip, label]) => button(label, null, () => fill(addr, ip), "secondary")),
    ),
  );
  pasteEndpoint(addr, lp);
  addr.addEventListener("invalid", () => {
    bind.open = true;
  });
  source.disabled = !!item;
  const options = h("div", { class: "rule-details" }, field("名称", name), field("备注", remark));
  const fields = h(
    "fieldset",
    {},
    h("div", { class: "address-row" }, sourceField, field("监听端口", lp)),
    live,
    bind,
    hop.el,
    addressRow(host, rp, "下一跳主机", "下一跳端口"),
    h("div", { class: "editor-options" }, h("div", { class: "protocol-checks" }, "协议", tcp, udp), enabled),
    preview,
    policy,
    options,
    impact,
  );
  const form = h(
    "form",
    { onsubmit: save, oninput: render },
    h("div", { class: "rule-scroll" }, fields, error),
    h("footer", { class: "sheet-actions" }, cancel, submit),
  );
  dlg.append(form);
  dlg.showModal();

  function render() {
    const binding = addr.value.trim();
    const meaning = { "0.0.0.0": "全部 IPv4 接口", "::": "全部 IPv6 接口", "127.0.0.1": "仅本机", "::1": "仅本机" };
    bindLabel.textContent =
      "监听地址 · " +
      (Object.hasOwn(meaning, binding) ? meaning[binding] + "（" + binding + "）" : binding || "待填写");
    const entry = meaning[binding] === "仅本机" ? "" : scope?.data.entry_host || scope?.ov.entry_host;
    const from = scope ? scope.label : "选择服务器";
    const to = host.value.trim() || "目标主机";
    const listen = lp.value || "端口";
    if (!item) rp.placeholder = lp.value ? "同 " + lp.value : "同监听端口";
    preview.replaceChildren(
      h(
        "div",
        {},
        h("small", {}, entry ? "对外访问" : "监听"),
        h("strong", {}, from),
        h("bdi", {}, address(entry || addr.value.trim() || "本机", listen)),
      ),
      icon("arrow", 18),
      h("div", {}, h("small", {}, "转发到"), h("strong", {}, address(to, rp.value || listen))),
    );
  }
  async function selectMachine(node, label) {
    const ticket = ++generation;
    if (sources) restricted = sources.value().policy === "selected";
    scope = sources = null;
    submit.disabled = true;
    error.textContent = "";
    policy.replaceChildren();
    impact.textContent = "";
    hop.update(node?.id, null);
    render();
    if (!node) {
      live.replaceChildren(hint("请选择要在哪台服务器上添加这条规则。"));
      return;
    }
    live.replaceChildren(hint("正在核对权限和端口…"));
    try {
      const id = node.id;
      const here = !ctx.global && id === current;
      const [ov, data] = await Promise.all([
        here ? ctx.ov : call(id, "/api/overview", "GET", undefined, undefined, signal),
        here && Array.isArray(ctx.data.rules)
          ? ctx.data
          : call(id, "/api/rules", "GET", undefined, undefined, signal),
      ]);
      if (signal.aborted || ticket !== generation) return;
      if (id !== "local" && (!ov.remote || ov.access_role !== "manage"))
        throw new Error("这台服务器未授予管理权限。");
      if (!Array.isArray(data.rules)) throw new Error("无法读取这台服务器的规则。");
      if (restricted && !ov.supports_policy) throw new Error("这台服务器不支持指定来源，请先核对来源策略。");
      scope = { id, label, ov, data };
      sources =
        ov.supports_policy && policyPicker(data.allows || [], item || (restricted ? { policy: "selected" } : null));
      policy.replaceChildren(...(sources ? [sources.node] : []));
      hop.update(id, data);
      live.replaceChildren();
      submit.disabled = false;
      impact.textContent = reloadNote(ov, item?.enabled ? 0 : 1);
      render();
    } catch (e) {
      if (signal.aborted || ticket !== generation) return;
      scope = null;
      live.replaceChildren(
        hint(e.message),
        button("重新读取", "reload", () => selectMachine(node, label), "link"),
      );
    }
  }
  directory.then((nodes) => {
    if (signal.aborted) return;
    if (item || !ctx.global) {
      if (!nodes.some((n) => n.id === current)) {
        live.replaceChildren(hint("当前服务器已移除，请刷新后重试。"));
        return;
      }
    }
    const preferred = preselect || (!ctx.global ? current : ctx.server);
    const choices = nodes.map((n) => {
      const label = machineName(n, nodes);
      const status =
        n.online === false
          ? "离线"
          : n.role === "read" && !(n.id === current && !ctx.global && !ctx.readOnly)
            ? "只读"
            : "";
      return { node: n, label, status };
    });
    const valid = choices.filter((c) => !c.status);
    source.replaceChildren(
      h("option", { value: "", disabled: true }, "请选择服务器"),
      ...choices.map(({ node, label, status }) =>
        h("option", { value: node.id, disabled: !!status }, label + (status ? "（" + status + "）" : "")),
      ),
    );
    source.value =
      valid.find((c) => c.node.id === preferred)?.node.id ||
      (!preferred && valid.length === 1 ? valid[0].node.id : "");
    source.disabled = !!item || ctx.user.legacy || (nodes.length === 1 && !!source.value);
    source.onchange = () => {
      const choice = valid.find((c) => c.node.id === source.value);
      selectMachine(choice?.node, choice?.label);
    };
    source.onchange();
  });

  async function save(event) {
    event.preventDefault();
    if (!scope || submit.disabled || source.value !== scope.id) return;
    const selected = scope;
    error.textContent = "";
    const body = {
      name: name.value.trim(),
      listen_addr: addr.value.trim(),
      listen_port: Number(lp.value),
      remote_host: host.value.trim(),
      remote_port: Number(rp.value || lp.value),
      tcp: tcp.firstChild.checked,
      udp: udp.firstChild.checked,
      enabled: enabled.firstChild.checked,
      remark: remark.value.trim(),
      ...(sources ? sources.value() : {}),
    };
    if (!body.tcp && !body.udp) return showError(error, "请至少选择一种协议。");
    if (selected.data.rules.some((r) => r.id !== item?.id && r.listen_port === body.listen_port)) {
      return showError(
        error,
        selected.label + " 的监听端口 " + body.listen_port + " 已有规则，停用的规则也会占用这个端口。",
      );
    }
    if (
      body.enabled &&
      !item?.enabled &&
      crossesLimit(selected.ov, 1) &&
      !(await confirmAction("切换到单进程？", reloadNote(selected.ov, 1), "确认保存"))
    )
      return;
    if (!dlg.open || scope !== selected) return;
    dlg.setAttribute("aria-busy", "true");
    busy(submit, true);
    cancel.disabled = fields.disabled = true;
    try {
      if (item) {
        await ctx.change(
          "/api/rules/" + encodeURIComponent(item.id),
          "PUT",
          body,
          (result) => "已更新 " + result.name,
          item.revision || selected.data.revisions?.[item.id],
        );
      } else await ctx.createRule(selected.id, selected.label, body);
    } catch (e) {
      if (dlg.open) showError(error, e.message);
    } finally {
      dlg.removeAttribute("aria-busy");
      busy(submit, false);
      cancel.disabled = fields.disabled = false;
    }
  }
}

export function allowEditor(ctx, item) {
  const scoped = check("scoped", "仅供指定规则使用", !!item?.scoped);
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
  sourceEditor(ctx, {
    item, title: item ? "编辑来源" : "添加来源",
    fields: [field("来源类型", kind), valueField, ctx.ov.supports_policy && scoped],
    read: () => ({ kind: kind.value, value: value.value.trim(), scoped: scoped.firstChild.checked }),
    hint: "仅指定规则使用的来源不会加入全局白名单。域名会定期解析，失败时保留上次成功的地址。",
  });
}

function confirmLast() {
  return confirmAction("停用最后一个有效来源？", "全局白名单将没有可用地址。继承全局策略的端口会拒绝外部新连接。", "停用来源");
}

function controls(ctx, item, isRule) {
  if (ctx.readOnly && !(isRule && ctx.toggleOnly)) return h("span", { class: "readonly-state" + (item.enabled ? " enabled" : "") }, item.enabled ? "已启用" : "已停用");
  const label = isRule ? item.name : item.value;
  const url = (isRule ? "/api/rules/" : "/api/allows/") + encodeURIComponent(item.id);
  const edit = iconButton("编辑 " + label, "edit", () => isRule ? ruleEditor(ctx, item) : allowEditor(ctx, item));
  const remove = iconButton("删除 " + label, "trash", async () => {
    const extra = !isRule && onlySource(ctx, item) ? "这是最后一个有效来源，删除后将拒绝所有外部新连接。" : "";
    const detail = (ctx.server ? ctx.label + " · " : "") + (isRule ? listen(item) + " → " + remote(item) : (item.remark || item.value));
    if (!await confirmAction("删除“" + label + "”？", detail + "。可在配置历史中查看修改前的版本。" + extra, "删除")) return;
    await run(remove, "DELETE", undefined, "已删除 " + label);
  }, "remove");
  async function run(control, method, body, note) {
    busy(control, true);
    try {
      await ctx.change(url, method, body, note, method === "DELETE" ? ctx.data.revisions?.[item.id] : undefined);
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
      if (isRule && !item.enabled && crossesLimit(ctx.ov, 1)
        && !await confirmAction("切换到单进程？", reloadNote(ctx.ov, 1), "确认启用")) return;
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
  return h("div", { class: "controls" }, toggle, !ctx.toggleOnly && edit, !ctx.toggleOnly && remove);
}

function nameCell(title, remark) {
  return h("div", { class: "name" }, h("strong", {}, title), remark && h("span", {}, remark));
}

export function sourceCell(ctx, rule, target) {
  const host = entryHost(ctx, target);
  const bind = rule.listen || listen(rule);
  if (!host || !rule.listen_port) return endpoint(bind, "监听");
  const access = address(host, rule.listen_port);
  if (access === bind) return endpoint(bind, "访问");
  return h("div", { class: "source-addresses" }, endpoint(access, "访问"), endpoint(bind, "监听"));
}

function ruleList(ctx, rows, profiles) {
  const hasAccess = rows.some(r => entryHost(ctx, profiles.get(r.remote_host)));
  return h("div", { class: "group rules-list" },
    h("div", { class: "rule-row list-heading", "aria-hidden": "true" },
      h("span", {}, "名称"), h("span", {}, hasAccess ? "访问 / 监听" : ctx.server ? "被控端监听" : "本机监听"), h("span"), h("span", {}, "下一跳"),
      h("span", {}, "协议"), h("span", {}, "启用")),
    rows.map(r => h("div", { class: "rule-row" + (r.enabled ? "" : " disabled-row") },
      nameCell(r.name, [r.policy === "selected" && "指定来源 " + (r.source_ids?.length || 0), r.remark].filter(Boolean).join(" · ")), sourceCell(ctx, r, profiles.get(r.remote_host)), icon("arrow", 17), endpoint(remote(r), "下一跳"),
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
      nameCell(endpoint(a.value), [a.scoped && "仅指定规则", a.remark].filter(Boolean).join(" · ")),
      h("span", { class: "kind" }, icon({ ip: "monitor", domain: "globe", cidr: "network" }[a.kind], 17), kinds[a.kind]),
      resolution(a), controls(ctx, a, false))));
}

export function listView(ctx) {
  const { page, data, ov } = ctx;
  const isRule = page === "/rules";
  const entries = (isRule ? data.rules : data.allows) || [];
  if (!entries.length) {
    if (ctx.readOnly) return empty(isRule ? "rules" : "shield", isRule ? "还没有转发规则" : "白名单为空", "当前服务器授予了只读权限。");
    return isRule
      ? empty("rules", "还没有转发规则", "添加本机监听地址和下一跳，开始配置端口转发。", button("添加转发", "plus", () => ruleEditor(ctx), "secondary"))
      : empty("shield", "白名单为空", "可添加 IP 地址、网段或来源域名。", button("添加来源", "plus", () => allowEditor(ctx), "secondary"));
  }
  const choices = [["all", "全部"], ["on", "已启用"], ["off", "已停用"]];
  const grouped = isRule && Array.isArray(data.targets);
  const profiles = new Map((data.targets || []).map(t => [t.host, t]));
  const initial = preference("rule-view");
  let mode = grouped && ["groups", "list", "map"].includes(initial) ? initial : grouped ? "groups" : "list";
  const layout = grouped && (update => segment("转发视图",
    [["groups", "按机器", "server"], ["map", "路径图", "route"], ["list", "列表", "list"]], mode, id => {
      preference("rule-view", id);
      mode = id;
      update();
    }, "rule-tabs"));
  const placeholder = isRule ? "搜索机器、服务或端口" : "搜索来源、解析地址或备注";
  function matches(item, state, query) {
    if (state !== "all" && item.enabled !== (state === "on")) return false;
    const target = profiles.get(item.remote_host);
    const host = isRule && entryHost(ctx, target);
    const terms = isRule ? [target?.name, host && address(host, item.listen_port), item.name, listen(item), remote(item), item.tcp && "TCP", item.udp && "UDP"] :
      [item.value, kinds[item.kind], ...(item.resolved || [])];
    return [item.remark, item.id, ...terms].filter(Boolean).join(" ").toLowerCase().includes(query);
  }
  function draw(rows) {
    if (!isRule) return allowList(ctx, rows);
    if (mode === "list") return ruleList(ctx, rows, profiles);
    return targetGroups(ctx, rows, profiles, mode === "map");
  }
  return h("div", {}, filterList(page, entries, placeholder, choices, matches, draw, layout || undefined),
  isRule ? h("p", { class: "footnote" }, "每个监听端口只能配置一条规则。路径图展示保存的配置，展开连线可查看并复制完整地址。")
    : h("p", { class: "footnote" }, ov.domain_count + " 个已启用的域名　上次解析 ", formatTime(ov.last_resolve, true),
        h("br"), "标记为「仅指定规则」的来源只在勾选它的端口生效。域名解析失败时保留上次成功的地址。"));
}

function byHost(rules) {
  const groups = new Map();
  for (const rule of rules) {
    if (!groups.has(rule.remote_host)) groups.set(rule.remote_host, []);
    groups.get(rule.remote_host).push(rule);
  }
  return groups;
}

function targetGroups(ctx, rows, profiles, map) {
  const all = byHost(ctx.data.rules);
  const visible = byHost(rows);
  const cards = [];
  for (const [host, group] of visible) {
    const members = all.get(host);
    const target = profiles.get(host);
    const label = target.name || host;
    const n = members.filter(r => r.enabled).length;
    const status = n + " / " + members.length + " 启用";
    const commands = !ctx.readOnly && h("div", { class: "host-commands" },
      iconButton("为 " + label + " 添加端口", "plus", () => targetEditor(ctx, target, true)),
      button("配置端口", "edit", () => targetEditor(ctx, target), "secondary"),
      iconButton("管理整组 " + label, "more", () => groupActions(ctx, target, members)));
    const content = map ? routeLines(ctx, target, group) : ruleList(ctx, group, profiles);
    const expand = h("button", { type: "button", class: "host-toggle", "aria-expanded": "true",
      title: "展开或收起 " + label, onclick: () => {
        content.hidden = !content.hidden;
        expand.setAttribute("aria-expanded", String(!content.hidden));
      } }, icon("down", 15), h("span", { class: "host-icon" }, icon("server", 19)),
    h("span", { class: "host-title" }, h("strong", {}, label),
      target.name && h("span", {}, host)), h("span", { class: "host-count" }, status));
    const card = h("section", { class: "group host-card", "aria-label": "目标机器 " + label },
      h("div", { class: "host-head" }, expand, commands),
      group.length < members.length && h("p", { class: "filtered" },
        "当前匹配 " + group.length + " 条，配置端口时将展示这台机器的全部 " + members.length + " 条。"),
      content);
    cards.push(card);
  }
  if (!map) return h("div", { class: "host-groups" }, cards);
  const access = entryHost(ctx);
  return h("div", { class: "route-map" },
    h("div", { class: "route-hub" }, h("div", { class: "hub-inner" },
      h("img", { src: "relay.svg", alt: "", width: 70, height: 65 }),
      h("strong", {}, ctx.label), h("span", {}, "转发服务器"),
      access && h("div", { class: "hub-access" }, icon("globe", 14), h("bdi", { dir: "ltr" }, access)),
      h("span", {}, visible.size + " 台目标机器"))),
    h("div", { class: "route-branches" }, cards));
}

export function checkButton(ctx, rule) {
  const answer = h("span", { role: "status", class: "hint" });
  const ctl = button("检查目标", "link", async () => {
    busy(ctl, true);
    answer.textContent = "检查中…";
    try {
      const result = await call(ctx.server, "/api/check", "POST", { id: rule.id }, ctx.data.revisions?.[rule.id], ctx.signal);
      answer.textContent = result.message + (result.ms != null ? " · " + result.ms + " ms" : "");
    } catch (e) { answer.textContent = e.message; }
    finally { busy(ctl, false); }
  }, "link");
  return h("div", { class: "rule-check" }, !ctx.readOnly && rule.enabled && ctl, answer);
}

export function ruleReading(node, rule) {
  const m = node.live?.rules?.[rule.id];
  return [signalNames[healthState(node, rule)] || "异常", m && connectionCount(m),
    m?.available && ("收 " + bytes(m.total.rx) + " · 发 " + bytes(m.total.tx))].filter(Boolean).join(" · ");
}

function ruleInfo(ctx, rule) {
  const ids = new Set(rule.source_ids || []);
  const policy = rule.policy === "selected" ? "指定来源 · " +
    ((ctx.data.allows || []).filter(a => ids.has(a.id)).map(a => a.value + (a.enabled ? "" : "（停用）")).join("、") || "拒绝外部来源") : "全局白名单";
  return h("div", { class: "rule-insight" },
    h("div", { class: "hint" }, icon("shield", 14), policy),
    h("p", { class: "hint", "data-rule-reading": rule.id }, ruleReading(ctx.ov, rule)),
    checkButton(ctx, rule));
}

function routeLines(ctx, target, group) {
  const lines = h("div", { class: "route-lines" });
  const access = entryHost(ctx, target);
  const legacy = !entryHost(ctx) && access;
  const common = group.every(r => r.listen_addr === group[0].listen_addr) ? group[0].listen_addr : "";
  if (legacy || common) lines.append(h("div", { class: "route-origin" }, icon(legacy ? "globe" : "monitor", 15),
    legacy ? "对外访问" : "监听地址", h("bdi", {}, legacy || common)));
  lines.append(h("div", { class: "route-legend" },
    h("span", {}, "服务"), h("span", {}, "监听端口"), h("span", {}, "协议"), h("span", {}, "目标端口")));
  for (const rule of group) {
    const ingress = access ? address(access, rule.listen_port) : listen(rule);
    const connection = h("button", {
      type: "button", class: "route-line", "aria-expanded": "false",
      "aria-description": [ingress, protocolName(rule), remote(rule), rule.enabled ? "已启用" : "已停用"].join(" "),
      onclick: () => {
        detail.hidden = !detail.hidden;
        connection.setAttribute("aria-expanded", String(!detail.hidden));
      },
    }, h("span", { class: "ingress" }, h("strong", {}, ctx.ov.supports_policy && h("i", {
      class: "health-dot", "data-state": healthState(ctx.ov, rule), "data-rule-health": rule.id,
      title: signalNames[healthState(ctx.ov, rule)] || "同步异常",
    }), rule.name), !rule.enabled && h("small", { class: "paused" }, "停用"), ctx.ov.live?.rules?.[rule.id]?.paused && h("small", { class: "cap-label" }, "配额暂停"), !common && h("bdi", { dir: "ltr" }, rule.listen_addr)),
    h("strong", { class: "source-port" }, rule.listen_port),
    h("span", { class: "route-wire" }, h("span", {}, protocolName(rule)), icon("next", 13)),
    h("strong", { class: "destination-port" }, rule.remote_port), icon("down", 14));
    const detail = h("div", { class: "route-detail", hidden: true },
      h("div", {}, access && h("div", {}, "访问 ", endpoint(ingress, "访问")),
        h("div", {}, "监听 ", endpoint(listen(rule))), h("div", {}, "目标 ", endpoint(remote(rule))),
        rule.remark && h("p", { class: "hint" }, rule.remark), ctx.ov.supports_policy && ruleInfo(ctx, rule)), controls(ctx, rule, true));
    lines.append(h("div", { class: "map-path" + (rule.enabled ? "" : " idle") }, connection, detail));
  }
  return lines;
}

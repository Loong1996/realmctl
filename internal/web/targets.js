import { machines, nextHopPicker } from "./endpoints.js";
import { crossesLimit, reloadNote } from "./shared.js";
import { h, button, iconButton, sheet, errorLine, showError, busy, confirmAction } from "./ui.js";
import { icon } from "./icons.js";
import { policyPicker, openBatch } from "./changes.js";
import { parsePorts, address, entryHost } from "./ports.js";

function textField(name, label, value, placeholder, options = {}) {
  return h("input", { name, type: "text", "aria-label": label, value, placeholder, autocomplete: "off",
    spellcheck: "false", autocapitalize: "none", ...options });
}

function field(label, control) {
  return h("label", { class: "field" }, label, control);
}

function protocol(value = "both", label = "协议") {
  return h("select", { "aria-label": label }, [["both", "TCP + UDP"], ["tcp", "TCP"], ["udp", "UDP"]].map(
    ([id, name]) => h("option", { value: id, selected: value === id }, name)));
}

function portField(label, number, placeholder, required) {
  return textField(null, label, number, placeholder, { type: "number", inputmode: "numeric", min: 1, max: 65535, required });
}

function groupPath(target) {
  return "/api/targets" + (target ? "/" + encodeURIComponent(target.host) : "");
}

export function targetEditor(ctx, target, append = false) {
  if (ctx.readOnly) return;
  const all = ctx.data.rules || [];
  const original = target ? all.filter(r => r.remote_host === target.host) : [];
  const source = ctx.data.supports_policy && policyPicker(ctx.data.allows || [], original[0], !!original.length);
  const consistent = original.every(r => r.policy === original[0].policy &&
    JSON.stringify(r.source_ids) === JSON.stringify(original[0].source_ids));
  function policyFor(rule) {
    if (!source) return {};
    const value = source.value();
    if (value.policy || rule.id || !original.length) return value;
    return consistent ? { policy: original[0].policy || "inherit", source_ids: original[0].source_ids || [] }
      : { policy: "selected", source_ids: [] };
  }
  const policyTitle = h("summary");
  function refreshTitle() {
    if (!source) return;
    const { policy, source_ids } = source.value();
    const label = policy === "selected" ? "指定 " + source_ids.length + " 个来源" : policy === "inherit" ? "继承全局"
      : !consistent ? "各端口不同" : original[0]?.policy === "selected" ? "保留指定来源" : "继承全局";
    policyTitle.textContent = "来源策略 · " + label;
  }
  if (source) source.node.addEventListener("change", refreshTitle);
  refreshTitle();
  const used = new Map(all.filter(r => r.remote_host !== target?.host).map(r => [r.listen_port, r.remote_host]));
  const listeners = new Set(original.map(r => r.listen_addr));
  const mixed = listeners.size > 1;
  const mayDiscard = () => !ctx.dirty?.() || confirmAction("放弃未保存的端口配置？", "关闭后会丢失本次输入和导入的端口。", "放弃更改");
  const dlg = sheet(target ? "配置端口" : "多端口配置", "target-sheet", mayDiscard);
  const name = textField("target_name", "机器名称", target?.name, "选填，如文件服务器", { maxlength: 64 });
  const host = textField("host", "目标主机", target?.host, "目标 IP 或域名", { required: true, autofocus: !target });
  const listen = textField("listen_addr", "统一监听地址", mixed ? "" : (original[0]?.listen_addr || "0.0.0.0"),
    mixed ? "保留各端口原地址" : "本机 IP", { required: !mixed });
  const access = entryHost(ctx, target);
  const error = errorLine();
  const table = h("div", { class: "mapping-rows" });
  const preview = h("div", { class: "mapping-preview" });
  const submit = h("button", { type: "submit", class: "btn primary" });
  const impact = h("p", { class: "hint" });
  const previousCount = original.filter(r => r.enabled).length;
  const existing = h("p",{class:"hint",hidden:true});
  const findTarget = () => !target && ctx.data.targets?.find(t=>t.host===host.value.trim().toLowerCase().replace(/\.$/,"").replace(/^\[|\]$/g,""));
  let draftName="";
  const rows = [];
  const defaultProto = protocol("both", "默认协议");
  const importBox = h("textarea", { rows: 2, autocomplete: "off", spellcheck: "false", "aria-label": "端口清单",
    placeholder: "443:8443/tcp, 8080, 9000-9003:19000-19003/udp" });

  function update() {
    const group=findTarget();
    if (group) {
      if (!name.disabled) draftName=name.value;
      name.disabled=true;
      name.value=group.name || "";
      existing.hidden=false;
      existing.textContent="已保存此目标。新端口将加入原有分组，组名和原规则保持不变。";
    } else if (name.disabled) {
      name.disabled=false;
      name.value=draftName;
      existing.hidden=true;
    }
    const enabled = rows.filter(r => r.enabled.checked).length;
    impact.textContent = reloadNote(ctx.ov, enabled - previousCount);
    impact.className = crossesLimit(ctx.ov, enabled - previousCount) ? "caution" : "hint";
    submit.textContent = (group ? "追加 " : "保存 ") + rows.length + " 条转发";
    submit.disabled = !rows.length;
    const sample = rows.find(r => r.local.value) || rows[0];
    const localPort = sample?.local.value || "端口";
    const remotePort = sample?.remote.value || localPort;
    const source = access || listen.value.trim() || sample?.rule.listen_addr || "0.0.0.0";
    preview.replaceChildren(h("span", {}, access ? "访问 " : "监听 ", h("bdi", {}, address(source, localPort))), icon("arrow", 16),
      h("strong", {}, address(host.value.trim() || "目标机器", remotePort)),
      h("span", {}, enabled + " / " + rows.length + " 启用"));
  }

  function add(rule = {}) {
    const local = portField("监听端口", rule.listen_port, "端口", true);
    const remote = portField("目标端口", rule.remote_port, "同端口", false);
    const service = textField(null, "服务名称", rule.name, "服务名", { maxlength: 64 });
    const proto = protocol(rule.tcp == null ? defaultProto.value : rule.tcp && rule.udp ? "both" : rule.tcp ? "tcp" : "udp");
    const enabled = h("input", { type: "checkbox", checked: rule.enabled ?? true, "aria-label": "启用端口" });
    const listenHint = mixed && rule.listen_addr ? h("small", { class: "listen-hint" }, rule.listen_addr) : null;
    const row = { rule, local, remote, service, proto, enabled };
    const remove = iconButton("移除此行", "close", () => {
      const index = rows.indexOf(row);
      rows.splice(index, 1);
      row.el.remove();
      update();
      (rows[index]?.local || rows.at(-1)?.local || addButton).focus();
    }, "remove");
    row.el = h("div", { class: "mapping-row" },
      h("div", { class: "mapping-name" }, service, listenHint), local, icon("arrow", 16), remote, proto,
      h("label", { class: "map-enabled" }, enabled), remove);
    rows.push(row);
    table.append(row.el);
    return row;
  }

  const addButton = button("添加端口", "plus", () => {
    const next = add();
    update();
    next.local.focus();
  }, "link");

  const batch = h("details", { class: "port-import" }, h("summary", {}, "粘贴端口或连续范围"),
    h("div", { class: "import-content" }, importBox,
      h("p", { class: "hint" }, "单个端口默认两端相同。支持 443:8443/tcp 和 8000-8003:9000-9003/udp，用逗号或换行分隔。"),
      button("展开到表格", "layers", () => {
        error.textContent = "";
        try {
          const parsed = parsePorts(importBox.value, defaultProto.value);
          const existing = new Set(rows.map(row => Number(row.local.value)));
          for (const spec of parsed) {
            if (existing.has(spec.listen_port) || used.has(spec.listen_port)) {
              throw new Error("监听端口 " + spec.listen_port + " 已配置，清单未导入。");
            }
          }
          for (const row of [...rows]) {
            if (!row.rule.id && !row.local.value && !row.remote.value && !row.service.value) {
              row.el.remove();
              rows.splice(rows.indexOf(row), 1);
            }
          }
          parsed.forEach(add);
          update();
          importBox.value = "";
          batch.open = false;
          rows.at(-1).local.focus();
        } catch (e) { showError(error, e.message); }
      }, "secondary")));

  function read() {
    if (importBox.value.trim()) throw new Error("还有未展开的端口清单，请先展开到表格或清空。");
    const seen = new Set();
    const ids = new Set();
    const ports = rows.map(({ rule, service, local, remote, proto, enabled }, index) => {
      const port = Number(local.value);
      if (seen.has(port) || used.has(port)) {
        local.focus();
        throw new Error("第 " + (index + 1) + " 行的监听端口 " + port + (used.has(port) ? " 已被 " + used.get(port) + " 占用。" : " 重复。"));
      }
      seen.add(port);
      if (rule.id) ids.add(rule.id);
      return {
        ...policyFor(rule), id: rule.id, name: service.value.trim(), remark: rule.remark || "", enabled: enabled.checked,
        listen_addr: listen.value.trim() || rule.listen_addr || "0.0.0.0", listen_port: port,
        remote_port: Number(remote.value || port), tcp: proto.value !== "udp", udp: proto.value !== "tcp",
      };
    });
    // Keep a previous address intact when editing a server running the old API.
    const legacy = ctx.data.entry_host === undefined && target?.entry_host ? { entry_host: target.entry_host } : {};
    return { name: name.value.trim(), host: host.value.trim(), ...legacy, ports,
      remove_ids: original.filter(r => !ids.has(r.id)).map(r => r.id) };
  }

  async function save(event) {
    event.preventDefault();
    if (submit.disabled) return;
    error.textContent = "";
    try {
      const data = read();
      const current = findTarget();
      const destination = current || target;
      const removed = original.filter(r => data.remove_ids.includes(r.id)).map(r => r.listen_port);
      const changes = [];
      const extra = data.ports.filter(r => r.enabled).length - previousCount;
      if (crossesLimit(ctx.ov, extra)) changes.push(reloadNote(ctx.ov, extra));
      if (target && data.host !== target.host) changes.push("整组目标将从 " + target.host + " 改为 " + data.host + "。");
      if (removed.length) changes.push("将移除监听端口 " + removed.join("、") + "。");
      if (original.length && source && source.value().policy) changes.push("整组将统一使用新的来源策略。");
      if (ctx.ov.firewall_backend === "off" && data.ports.some(r => r.enabled)) changes.push("防火墙管理已关闭，来源白名单不生效。");
      if (current) {
        // Use the existing revisioned group operation, also on older peers.
        // Retain each prior port verbatim. A stale snapshot must fail as a unit.
        if (!current.revision) throw new Error("目标版本未知，请刷新后重新添加。");
        const preserved=all.filter(r=>r.remote_host===current.host).map(r=>({
          id:r.id, name:r.name, enabled:r.enabled, listen_addr:r.listen_addr, listen_port:r.listen_port,
          remote_port:r.remote_port, tcp:r.tcp, udp:r.udp, remark:r.remark || "",
          ...(r.policy?{policy:r.policy,source_ids:r.source_ids || []}:{})
        }));
        changes.push("在 "+current.host+" 的 "+preserved.length+" 条规则后追加 "+data.ports.length+" 条转发。原有端口和来源策略保持不变。");
        data.host=current.host;
        data.name=current.name || "";
        if (ctx.data.entry_host===undefined && current.entry_host) data.entry_host=current.entry_host;
        data.ports=[...preserved,...data.ports];
      }
      if (changes.length && !await confirmAction("确认修改 " + ctx.label + "？", changes.join(""), "保存更改")) return;
      dlg.setAttribute("aria-busy", "true");
      busy(submit, true);
      controls.disabled = true;
      cancel.disabled = true;
      await ctx.change(groupPath(destination), destination ? "PUT" : "POST", data,
        result => "已保存 " + result.host + " 的 " + result.count + " 条转发" +
          (result.reload?.mode === "ports" ? " · 保留 " + result.reload.kept + " 个进程" : ""), destination?.revision);
    } catch (e) {
      if (dlg.open) showError(error, e.message);
    } finally {
      controls.disabled = false;
      cancel.disabled = false;
      busy(submit, false);
      dlg.removeAttribute("aria-busy");
    }
  }

  const cancel = button("取消", null, async () => { if (await mayDiscard()) dlg.close(); }, "secondary");
  const applyProto = button("应用到全部", null, () => {
    for (const row of rows) row.proto.value = defaultProto.value;
  }, "link");
  const selection = new AbortController();
  dlg.addEventListener("close",()=>selection.abort(),{once:true});
  const signal=selection.signal;
  function importPorts(items) {
    // These are new mappings. Never transfer the other node's rule IDs,
    // source policies or remarks. Leave occupied listen ports for review.
    const taken = new Set([...used.keys(), ...rows.map((r) => Number(r.local.value))]);
    const blank = rows.filter((r) => !r.local.value && !r.remote.value && !r.service.value && !r.rule.id);
    let conflicts = 0;
    for (const { rule, number } of items) {
      const row = blank.shift() || add();
      if (!taken.has(number) && number !== 22) row.local.value = number;
      else conflicts++;
      taken.add(number);
      row.remote.value = number;
      row.service.value = rule.name;
      row.proto.value = rule.tcp && rule.udp ? "both" : rule.tcp ? "tcp" : "udp";
    }
    update();
    error.textContent = conflicts ? "有 " + conflicts + " 个监听端口已占用或保留，请为留空的行指定其他端口。" : "";
    table.scrollIntoView({ block: "nearest" });
  }
  const picker =
    !target && nextHopPicker({ ctx, host, signal, directory: machines(ctx, signal), refresh: update, importPorts });
  if (picker) picker.update(ctx.server || "local", {});

  const controls = h("fieldset", {},
    h("p", { class: "target-on" }, icon("server", 16), "转发服务器", h("strong", {}, ctx.label)),
    picker && picker.el,
    h("div", { class: "target-fields" }, field("目标主机", host), field("机器名称", name),
      field("统一监听地址", listen)),
    existing,
    mixed && h("p", { class: "hint" }, "现有端口使用不同监听地址。留空保留原地址，新端口默认监听 0.0.0.0。"),
    preview,
    h("div", { class: "mapping-head" }, h("h3", {}, "端口映射"), addButton),
    h("div", { class: "mapping-defaults" }, "默认协议", defaultProto, applyProto),
    batch,
    h("div", { class: "mapping-row mapping-labels", "aria-hidden": "true" },
      h("span", {}, "服务名称"), h("span", {}, "监听端口"), h("span"), h("span", {}, "目标端口"), h("span", {}, "协议"), "启用"),
    h("p", { class: "mobile-mapping-hint hint" }, "每行按监听端口 → 目标端口填写，勾选即启用。"),
    table,
    source && h("details", { class: "port-import policy-options" }, policyTitle, source.node),
    impact);
  const form = h("form", { onsubmit: save, oninput: update },
    h("div", { class: "target-scroll" }, controls), error,
    h("footer", { class: "sheet-actions" }, cancel, submit));
  original.forEach(add);
  if (!original.length || append) add();
  update();
  const snapshot = () => JSON.stringify([...controls.querySelectorAll("input,select,textarea")].map(el =>
    el.type === "checkbox" ? el.checked : el.value));
  const initial = snapshot();
  ctx.dirty = () => dlg.open && snapshot() !== initial;
  ctx.discard = mayDiscard;
  dlg.addEventListener("close", () => {
    if (ctx.discard === mayDiscard) { ctx.dirty = null; ctx.discard = null; }
  }, { once: true });
  dlg.append(form);
  dlg.showModal();
  if (append) rows.at(-1).local.focus();
}

export function groupActions(ctx, target, members) {
  const label = target.name || target.host;
  const dlg = sheet("管理 " + label, "group-actions");
  const error = errorLine();
  const on = members.filter(r => r.enabled).length;
  const summary = h("p", { class: "hint" }, ctx.label + " → " + target.host + "　" + on + " / " + members.length + " 启用");
  const actions = h("div", { class: "group-commands" });
  function command(title, symbol, enabled, disabled) {
    const deleting = enabled == null;
    const control = button(title, symbol, async () => {
      const detail = ctx.label + " 上指向 " + label + " 的全部 " + members.length + " 条规则都在操作范围内，包含筛选隐藏的端口。"
        + (deleting ? "可在配置历史中恢复。" : "") + reloadNote(ctx.ov, enabled ? members.length - on : -on);
      if (!await confirmAction(title + "？", detail, title, deleting || !enabled)) return;
      dlg.setAttribute("aria-busy", "true");
      actions.inert = true;
      try {
        await ctx.change(groupPath(target), deleting ? "DELETE" : "PATCH", deleting ? undefined : { enabled },
          deleting ? "已删除整组转发" : enabled ? "已启用整组转发" : "已停用整组转发", target.revision);
      } catch (e) {
        if (dlg.open) showError(error, e.message);
      } finally { actions.inert = false; dlg.removeAttribute("aria-busy"); }
    }, "secondary" + (deleting ? " remove" : ""));
    control.disabled = disabled;
    actions.append(control);
  }
  if (ctx.data.config_revision) actions.append(button("批量修改或迁移", "batch", () => {
    dlg.close(); openBatch(ctx, members.map(r => r.id));
  }, "secondary"));
  command("全部启用", "check", true, on === members.length);
  command("全部停用", "close", false, on === 0);
  command("删除整组", "trash", null, false);
  dlg.append(summary, actions, error);
  dlg.showModal();
}

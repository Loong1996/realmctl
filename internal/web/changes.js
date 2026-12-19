import { request } from "./api.js";
import { address, protocolName } from "./ports.js";
import { h, button, busy, confirmAction, empty, formatTime, showError, toast } from "./ui.js";
import { field, pick, check, checked, selection, workSheet, line, hint, call, serverLabel } from "./shared.js";
import { icon } from "./icons.js";

export function policyPicker(items, existing, keep = false) {
  const options = [["inherit", "继承全局白名单"], ["selected", "仅允许指定来源"]];
  if (keep) options.unshift(["keep", "保留各端口原策略"]);
  const select = pick("来源策略", options, keep ? "keep" : existing?.policy || "inherit");
  const choices = selection("指定来源", items.map(a => check(
    [a.value, a.remark, !a.enabled && "已停用", a.scoped && "仅指定规则"].filter(Boolean).join(" · "),
    a.id, existing?.source_ids?.includes(a.id))));
  const info = hint();
  function reflect() {
    choices.hidden = select.value !== "selected" || !items.length;
    const selected = new Set(checked(choices));
    const blocked = select.value === "selected" && !items.some(a => a.enabled && selected.has(a.id));
    info.textContent = select.value === "keep" ? "新端口沿用同组一致的策略。策略不同时新端口默认拒绝外部来源。"
      : select.value === "inherit" ? "使用已启用的全局来源。"
      : blocked ? "未选择启用的来源。防火墙生效时会拒绝外部新连接。" : "只使用勾选的启用来源，可在白名单中维护。";
    info.classList.toggle("caution", blocked);
  }
  select.onchange = choices.onchange = reflect;
  reflect();
  return {
    node: h("div", { class: "policy-picker" }, field("来源策略", select), choices, info),
    value: () => select.value === "keep" ? {} : { policy: select.value, source_ids: select.value === "selected" ? checked(choices) : [] },
  };
}

export function differences(items) {
  if (!items?.length) return hint("配置没有变化。");
  return h("ul", { class: "change-list group" }, items.map(d =>
    h("li", {},
      h("div", { class: "diff-name" }, h("strong", {}, d.label), h("small", {}, d.kind)),
      d.before && h("div", { class: "before" }, h("span", {}, "原"), d.before),
      d.after && h("div", { class: "after" }, h("span", {}, "新"), d.after))));
}

function confirmChanges(ctx, plan, complete) {
  const { id, name, revision, payload, move } = plan;
  const w = workSheet("确认" + plan.title, "preview-changes");
  w.loading();
  w.run(async () => {
    const preview = await call(id, "/api/changes", "POST", { ...payload, preview: true }, revision, w.signal);
    const count = preview.changes.length;
    w.body.replaceChildren(serverLabel(name),
      hint("共 " + count + " 项变化。生效中的转发变化可能重启 realm，应用后可在配置历史中恢复。"),
      payload.action === "copy" ? h("div", { class: "notice" }, icon("shield"),
        "将来源清单绑定到复制的端口。新来源只用于指定规则，域名由接收端重新解析。") : "",
      move ? hint("接收端应用成功后，还会单独确认是否删除源规则。") : "", differences(preview.changes));
    if (!count) return;
    const submit = button("应用更改", "check", () => w.run(async () => {
      const res = await call(id, "/api/changes", "POST", { ...payload, preview: false }, revision);
      let msg = name + " · 已保存 " + res.changes.length + " 项变化";
      let issue = !res.applied;
      if (issue) msg = name + " · 已保存，请核对同步状态。" + (res.realm_error || res.firewall_error || "");
      if (!w.dlg.open || ctx.signal.aborted) return;
      if (move && res.applied) {
        if (await confirmAction("从 " + ctx.label + " 删除源规则？",
          name + " 已应用转发配置。继续将删除源服务器上选中的 " + payload.ids.length + " 条规则。取消可保留两端配置。", "删除源规则")) {
          try {
            const accepted = await call(id, "/api/overview", "GET", undefined, undefined, ctx.signal);
            if (ctx.signal.aborted || !w.dlg.open) return;
            if (!res.revision || res.revision !== accepted.config_revision ||
                accepted.realm_error || accepted.firewall_error || accepted.firewall_backend === "off" ||
                (payload.document.rules.some(rule => rule.enabled) && !accepted.realm_running)) {
              throw new Error("接收端的配置或运行状态已变化，未删除源规则。");
            }
            const removal = await call(ctx.server, "/api/changes", "POST",
              { action: "delete", ids: payload.ids }, move.sourceRevision);
            issue = !removal.applied;
            msg = issue ? "复制已完成，源端删除已保存，请核对源端同步状态。" : "已完成迁移 · " + ctx.label + " → " + name;
          } catch (e) { issue = true; msg = "接收端已保存，源端删除未确认。请核对两端配置。" + e.message; }
        } else msg = "已复制到 " + name + "，源端规则保留。";
      }
      w.dlg.close();
      complete();
      await ctx.reload();
      toast(msg, issue ? "warning" : "success");
    }, submit, true), ["delete", "restore", "import"].includes(payload.action) ? "danger" : "primary");
    w.actions(submit);
  });
}

function subset(doc, selected) {
  const ids = new Set(selected);
  const rules = doc.rules.filter(r => ids.has(r.id));
  const refs = new Set(rules.flatMap(r => r.source_ids || []));
  const includeGlobal = rules.some(r => !r.policy || r.policy === "inherit");
  const allows = doc.allows.filter(a => refs.has(a.id) || includeGlobal && !a.scoped);
  const targets = Object.fromEntries(rules.filter(r => doc.targets?.[r.remote_host]?.name).map(r =>
    [r.remote_host, { name: doc.targets[r.remote_host].name }]));
  return { format: doc.format, targets, rules, allows };
}

export function openBatch(ctx, ids = []) {
  if (ctx.readOnly) return;
  const rules = ctx.data.rules;
  if (!rules.length) return toast("先添加要操作的转发规则。");
  const w = workSheet("批量操作", "batch-sheet");
  const selected = selection("选择规则", rules.map(r => check(
    r.name + " · " + r.listen_port + " → " + address(r.remote_host, r.remote_port) + " · " + protocolName(r), r.id, ids.includes(r.id))));
  const search = h("input", { type: "search", placeholder: "按名称、主机或端口筛选", "aria-label": "筛选批量规则" });
  const count = h("strong");
  const all = button("全选可见", null, () => {
    const boxes = [...selected.querySelectorAll("label:not([hidden]) input")];
    const want = boxes.some(b => !b.checked);
    boxes.forEach(b => b.checked = want);
    reflect();
  }, "link");
  const clear = button("清空", null, () => { selected.querySelectorAll("input").forEach(b => b.checked = false); reflect(); }, "link");
  function reflect() {
    const query = search.value.trim().toLowerCase();
    let visible = 0, n = 0;
    for (const label of selected.querySelectorAll("label")) {
      label.hidden = !!query && !label.textContent.toLowerCase().includes(query);
      if (!label.hidden) { visible++; if (label.firstChild.checked) n++; }
    }
    all.disabled = !visible;
    all.textContent = visible && n === visible ? "取消可见" : "全选可见";
    const total = checked(selected).length;
    count.textContent = "已选 " + total + " / " + rules.length + (total > n ? "（含隐藏 " + (total - n) + "）" : "");
    submit.disabled = !total;
  }
  const actions = [["enable", "启用"], ["disable", "停用"], ["retarget", "修改目标主机"], ["policy", "统一来源策略"],
    ["copy", "复制到其他服务器"], ["move", "迁移到其他服务器"], ["delete", "删除"]];
  const action = pick("批量操作类型", actions, "enable");
  const extra = h("div", { class: "sub-fields" });
  const host = h("input", { type: "text", autocomplete: "off", placeholder: "IP 或域名", required: true });
  const policy = policyPicker(ctx.data.allows || []);
  let dest, destinations = [];
  function choose() {
    w.error.textContent = "";
    const op = action.value;
    extra.replaceChildren();
    if (op === "retarget") extra.append(field("新目标主机", host, "保留各自的端口、协议和启用状态。"));
    if (op === "policy") extra.append(policy.node);
    if (op === "move" || op === "copy") {
      dest = null;
      extra.append(hint("正在核对接收端…"));
      w.run(async () => {
        const frame = await request("/api/fleet?refresh=1", "GET", undefined, w.signal);
        if (op !== action.value) return;
        destinations = frame.servers.filter(n => n.id !== (ctx.server || "local") && n.online && ["manage", "admin"].includes(n.role));
        dest = pick("接收服务器", destinations.map(n => [n.id, n.name + " · " + n.via]));
        extra.replaceChildren(destinations.length ? field("接收服务器", dest,
          "复制前检查端口冲突。迁移需在复制成功后再次确认删除。") : hint("没有其他在线且可管理的服务器。"));
      });
    }
  }
  const submit = button("预览更改", "eye", () => w.run(async () => {
    const chosen = checked(selected);
    const op = action.value;
    const plan = { id: ctx.server, name: ctx.label, revision: ctx.data.config_revision, title: actions.find(([v]) => v === op)[1],
      payload: { action: op, ids: chosen } };
    if (op === "retarget") {
      if (!host.value.trim()) throw new Error("请填写新目标主机。");
      plan.payload.host = host.value.trim();
    }
    if (op === "policy") Object.assign(plan.payload, policy.value());
    if (op === "copy" || op === "move") {
      const node = destinations.find(n => n.id === dest?.value);
      if (!node) throw new Error("请选择接收服务器。");
      const source = await ctx.get("/api/config");
      if (source.revision !== plan.revision) throw new Error("源端配置已变化，请刷新后重新选择。");
      if (op === "move") plan.move = { sourceRevision: source.revision };
      plan.payload = { action: "copy", ids: chosen, document: subset(source.document, chosen) };
      plan.id = node.id;
      plan.name = node.name;
      plan.revision = node.revision;
    }
    if (w.dlg.open) confirmChanges(ctx, plan, () => w.dlg.close());
  }, submit, true), "primary");
  search.oninput = selected.onchange = reflect;
  action.onchange = choose;
  w.body.replaceChildren(serverLabel(ctx.label), search, line(count, all, clear), selected, field("操作", action), extra);
  w.actions(submit);
  reflect();
}

export function openHistory(ctx) {
  const w = workSheet("配置历史与备份", "history-sheet");
  const writable = !ctx.readOnly;
  function download(doc) {
    const url = URL.createObjectURL(new Blob([JSON.stringify(doc, null, 2) + "\n"], { type: "application/json" }));
    const a = h("a", { download: "realmctl-" + ctx.label.replace(/[^\p{L}\d._-]/gu, "_") + "-" + new Date().toISOString().slice(0, 10) + ".json", href: url });
    w.dlg.append(a); a.click(); a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10000);
  }
  function propose(payload, revision, title) {
    confirmChanges(ctx, { id: ctx.server, name: ctx.label, revision, payload, title }, () => w.dlg.close());
  }
  async function detail(item, revision) {
    const record = await ctx.get("/api/history/" + item.id);
    w.body.replaceChildren(serverLabel(ctx.label), h("h3", {}, item.action),
      hint(item.by + " · " + new Date(item.at).toLocaleString("zh-CN")), differences(record.changes));
    w.actions(button("返回", null, () => w.run(list), "secondary"), ...(writable ? [
      button("恢复到修改前", "history", () => propose({ action: "restore", history_id: item.id }, revision, "恢复版本"), "primary"),
    ] : []));
  }
  async function list() {
    w.loading();
    const { history, revision } = await ctx.get("/api/history");
    const file = h("input", { type: "file", accept: ".json,application/json", hidden: true, "aria-label": "配置文件" });
    file.onchange = () => w.run(async () => {
      const input = file.files[0];
      file.value = "";
      if (!input) return;
      if (input.size > 1 << 20) throw new Error("请选择小于 1 MiB 的配置备份。");
      let document;
      try { document = JSON.parse(await input.text()); } catch { throw new Error("无法读取 JSON 备份。"); }
      if (document?.format !== "realmctl-config-v1") throw new Error("请使用导出的配置备份，不能使用服务数据文件。");
      propose({ action: "import", document }, revision, "导入配置");
    });
    const save = button("导出备份", "download", () => w.run(async () => download((await ctx.get("/api/config")).document), save), "secondary");
    w.body.replaceChildren(serverLabel(ctx.label),
      hint("保留最近 50 次变更。备份包含转发、来源、目标信息和运行参数。导入会替换这些配置，保留账号、授权、证书和系统设置。"), file,
      writable ? line(save, button("导入备份", "up", () => file.click(), "secondary")) : "",
      history.length ? h("div", { class: "group audit-list" }, history.map(item =>
        h("button", { type: "button", onclick: e => w.run(() => detail(item, revision), e.currentTarget) },
          icon("history", 18), h("div", {}, h("strong", {}, item.action + " · " + item.summary), hint(item.by)),
          formatTime(item.at, true), icon("next", 14)))) : empty("history", "还没有配置历史", "保存转发、白名单或运行参数后会记录变更。"));
    w.actions();
  }
  w.run(list);
}

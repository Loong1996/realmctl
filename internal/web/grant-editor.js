import { h, button, confirmAction } from "./ui.js";
import { call, field, hint, pick, workSheet } from "./shared.js";
import { request } from "./api.js";
import { input } from "./work-parts.js";
import { allScopes } from "./grant-scopes.js";
import { grantOptions } from "./grant-options.js";
import { ruleScope } from "./grant-rules.js";
import { changesRules, identify, oldRulePreset, presetName, ruleFilter, targetPolicies } from "./grant-presets.js";

const countLabel = (g) =>
  [g.rule_ids && g.rule_ids.length + " 条可见", g.write_ids && g.write_ids.length + " 条可操作"]
    .filter(Boolean)
    .join(" · ");
function fixedRange(g) {
  if (!g.rule_ids && !g.write_ids) delete g.listed_only;
  else if (g.scopes.includes("rules:create") || g.scopes.includes("rules:manage_own")) g.listed_only = true;
}
const limit = 128;

function serverOptions(directory, node, original, load, available, onSave) {
  const w = workSheet("单独设置", "integration-sheet server-grant-sheet");
  const range = ruleScope(node, original, load, w.signal);
  const picker = grantOptions(
    directory,
    original,
    () => {
      range.update(picker.state());
      w.error.textContent = "";
    },
    available,
  );
  range.update(picker.state());
  w.body.replaceChildren(h("strong", {}, node.name), picker.el, range.el);
  const save = button(
    "应用到此服务器",
    "check",
    () =>
      w.run(
        async () => {
          const g = picker.value();
          delete g.rule_ids;
          delete g.write_ids;
          range.apply(g);
          g.server_id = node.id;
          if (node.role === "read" && changesRules(g)) throw new Error(node.name + " 仅授予了只读权限。");
          const replaceTargets =
            original.policies &&
            JSON.stringify(original.policies.map((p) => ({ ...p, mode: g.mode }))) !== JSON.stringify(g.policies);
          const removeRange =
            (original.rule_ids && !g.rule_ids) ||
            (original.write_ids && !g.write_ids && changesRules(g)) ||
            (original.own_only && !g.own_only);
          const replaceSettings =
            picker.changed() &&
            picker.id() !== "custom" &&
            (identify(original, available) === "custom" || replaceTargets);
          if (
            (removeRange || replaceSettings) &&
            !(await confirmAction(
              "替换现有权限？",
              node.name +
                (removeRange ? " 将移除原有规则范围或归属限制。" : " 将替换自定义操作或目标条件。") +
                "请核对新的权限与范围。",
              "替换权限",
            ))
          )
            return;
          const different = (key) => JSON.stringify(original[key]) !== JSON.stringify(g[key]);
          const changed = picker.changed() || different("rule_ids") || different("write_ids");
          if (changed) fixedRange(g);
          onSave(g, picker.id(), changed);
          w.dlg.close();
        },
        save,
        true,
      ),
    "primary",
  );
  w.actions(save);
}

// Resolve only the chosen servers. Reading the directory or picking a
// monitoring preset must never start SSH sessions to the entire fleet.
function rulesFor(signal) {
  const cache = new Map();
  return (id) => {
    if (!cache.has(id))
      cache.set(
        id,
        call(id, "/api/rules", "GET", undefined, undefined, signal)
          .then((data) => data.rules || [])
          .catch((err) => {
            cache.delete(id);
            throw err;
          }),
      );
    return cache.get(id);
  };
}

export function grantEditor(directory, source, work, available = allScopes) {
  const kindOf = (g) => identify(g, available);
  const special = (g) => g.own_only || g.rule_ids || g.write_ids || g.policies || kindOf(g) === "custom";
  const { signal } = work;
  const selected = new Set(source.map((g) => g.server_id));
  if (!source.length && directory.length === 1) selected.add(directory[0].id);
  const nodes = [...directory];
  for (const g of source)
    if (!directory.some((n) => n.id === g.server_id))
      nodes.push({ id: g.server_id, name: "已移除的服务器 " + g.server_id.slice(0, 8), missing: true });
  const separate = new Map();
  const initial =
    source.length && source.every((g) => !special(g) && kindOf(g) === kindOf(source[0]) && g.mode === source[0].mode)
      ? source[0]
      : undefined;
  if (!initial) for (const g of source) separate.set(g.server_id, { grant: g, kind: kindOf(g), changed: false });
  const original = new Map(source.map((g) => [g.server_id, g]));
  const load = rulesFor(signal);
  const banner = h("p", { class: "error", role: "alert" });
  const common = grantOptions(nodes, initial, refresh, available);
  const pattern = input("批量筛选规则", "", "如 80,443,20000-20999 或目标域名", { type: "search", maxlength: 2048 });
  const restrict = pick(
    "批量限定范围",
    [
      ["visible", "仅显示匹配规则"],
      ["write", "全部可见，仅操作匹配规则"],
    ],
    "visible",
  );
  const filterLabel = h("summary");
  const filterNote = hint();
  const filter = h(
    "details",
    { class: "work-help preset-filter" },
    filterLabel,
    h("div", { class: "grant-fields" }, field("名称、目标或监听端口", pattern), field("应用范围", restrict)),
    filterNote,
  );
  const unused = hint("当前权限不使用已填的批量筛选条件。");
  pattern.oninput = () => {
    filterLabel.textContent = pattern.value.trim() ? "批量指定规则 · " + pattern.value.trim() : "批量指定规则";
  };
  pattern.oninput();
  function applyFilter(g, rules, name) {
    const query = pattern.value.trim();
    if (filter.hidden || !query) return;
    const matches = rules.filter(ruleFilter(query)).map((r) => r.id);
    if (!matches.length) throw new Error(name + " 没有匹配规则，请调整筛选条件或取消勾选。");
    if (matches.length > 256)
      throw new Error(name + " 匹配了 " + matches.length + " 条规则，每台最多指定 256 条，请缩小范围。");
    if (restrict.value === "write" && !restrict.disabled) g.write_ids = matches;
    else g.rule_ids = matches;
    fixedRange(g);
  }
  const list = h("div", { class: "grant-servers group", role: "group", "aria-label": "授权服务器" });
  const search = input("搜索授权服务器", "", "搜索服务器或分组", { type: "search" });
  const groups = [...new Set(nodes.map((n) => n.group).filter(Boolean))];
  const group = pick("筛选服务器分组", [["", "全部分组"], ...groups.map((g) => [g, g])], "");
  group.hidden = !groups.length;
  const controls = h("div", { class: "grant-fields grant-search" }, search, group);
  controls.hidden = nodes.length < 5 && !groups.length;
  const count = h("span", { class: "hint", role: "status" });
  const selectAll = button("全选", null, () => batch(true), "link");
  const clear = button("清空", null, () => batch(false), "link");
  const uniform = button(
    "同步统一预设",
    null,
    async () => {
      const overrides = [...selected].filter((id) => separate.has(id));
      if (!overrides.length) return;
      if (
        !(await confirmAction(
          "统一已选服务器的权限？",
          "将用上方预设替换 " +
            overrides.length +
            " 台服务器的单独设置，包括指定规则、审批、归属和匹配条件。未选中的服务器不受影响。",
          "统一权限",
        ))
      )
        return;
      for (const id of overrides) separate.delete(id);
      refresh();
    },
    "link",
  );
  const explanation = hint();
  const overrides = h("div", { class: "grant-overrides" }, explanation, uniform);
  const dropBlocked = button(
    "移除不适用",
    null,
    () => {
      for (const r of rows) if (r.row.classList.contains("blocked")) selected.delete(r.node.id);
      refresh();
    },
    "link",
  );
  const bulk = h("div", { class: "grant-bulk" }, h("h3", {}, "服务器与规则"), count, selectAll, clear, dropBlocked);
  const warning = hint();
  const fields = [common.el, filter, unused, overrides];
  const master =
    source.length && !initial
      ? h("details", { class: "work-help grant-replace" }, h("summary", {}, "统一设置权限或新增授权"), ...fields)
      : h("div", { class: "grant-common" }, ...fields);
  const progress = h("p", { role: "status", class: "hint", hidden: true });
  const el = h("section", { class: "grant-editor" }, master, bulk, controls, list, warning, progress, banner);
  const rows = [];
  const grantFor = (node) => {
    const override = separate.get(node.id);
    return override ? structuredClone(override.grant) : { ...common.value(), server_id: node.id };
  };
  async function configure(node) {
    banner.textContent = "";
    const grant = grantFor(node);
    if (!separate.has(node.id) && !filter.hidden && pattern.value.trim()) {
      applyFilter(grant, await load(node.id), node.name);
      if (signal.aborted || !el.isConnected || !selected.has(node.id)) return;
    }
    serverOptions(nodes, node, grant, load, available, (grant, kind, changed) => {
      separate.set(node.id, {
        grant,
        kind,
        changed:
          changed ||
          !original.has(node.id) ||
          !!separate.get(node.id)?.changed ||
          (!separate.has(node.id) && common.changed()),
      });
      refresh();
    });
  }
  for (const node of nodes) {
    const check = h("input", { type: "checkbox", "aria-label": "授权 " + node.name });
    const summary = h("small");
    const edit = button("调整", "next", () => work.run(() => configure(node), edit, true), "link");
    edit.setAttribute("aria-label", "单独设置 " + node.name);
    const row = h(
      "div",
      { class: "grant-server" },
      h("label", {}, check, h("span", {}, h("strong", {}, node.name), summary)),
      edit,
    );
    check.onchange = () => {
      if (check.checked) {
        if (selected.size >= limit) {
          check.checked = false;
          banner.textContent = "一个应用最多授权 128 台服务器。";
          return;
        }
        selected.add(node.id);
      } else selected.delete(node.id);
      refresh();
    };
    rows.push({ node, check, summary, edit, row });
    list.append(row);
  }
  const empty = hint("没有匹配的服务器。");
  list.append(empty);
  function batch(on) {
    const candidates = rows.filter((r) => !r.row.hidden && !r.check.disabled);
    if (on && selected.size + candidates.filter((r) => !r.check.checked).length > limit) {
      banner.textContent = "一个应用最多授权 128 台，请按分组或名称缩小范围。";
      return;
    }
    for (const r of candidates) on ? selected.add(r.node.id) : selected.delete(r.node.id);
    refresh();
  }
  function refresh() {
    banner.textContent = "";
    const text = search.value.trim().toLowerCase();
    const state = common.state();
    filter.hidden = !state.read || !!state.own;
    unused.hidden = !filter.hidden || !pattern.value.trim();
    filterNote.textContent =
      "按各台当前规则匹配，留空包含未来规则。单独设置的服务器除外。" +
      (state.create || state.independent ? "限定已有规则后不能新增或操作范围外的规则。" : "");
    restrict.disabled = !state.write;
    if (restrict.disabled) restrict.value = "visible";
    if ([...selected].some((id) => !separate.has(id)) && master.tagName === "DETAILS") master.open = true;
    let managed = 0,
      individual = 0,
      shown = 0;
    for (const { node, row, check, edit, summary } of rows) {
      row.hidden = !!(
        (group.value && node.group !== group.value) ||
        (text && ![node.name, node.address, node.group, node.ssh].some((v) => v?.toLowerCase().includes(text)))
      );
      if (!row.hidden) shown++;
      const on = selected.has(node.id);
      const override = separate.get(node.id);
      const writes = override ? changesRules(override.grant) : state.write || state.requiresManage;
      const read = node.role === "read";
      const blocked = node.missing || (read && writes);
      check.checked = on;
      check.disabled = !on && blocked;
      edit.hidden = !on || !!node.missing;
      row.classList.toggle("picked", on);
      row.classList.toggle("blocked", !!(blocked && on));
      if (on && override) individual++;
      if (on && writes) managed++;
      summary.textContent = [
        node.group,
        read && "仅可读",
        on &&
          (override
            ? oldRulePreset(override.grant)
              ? "自定义 · 规则管理"
              : "单独 · " + presetName(override.kind)
            : presetName(common.id())),
        on && override && countLabel(override.grant),
        on && override?.grant.mode === "request" && "需审批",
        on && blocked && "请调整或移除",
      ]
        .filter(Boolean)
        .join(" · ");
      summary.hidden = !summary.textContent;
    }
    const filtered = !!(group.value || text);
    count.textContent = "已选 " + selected.size + " / " + nodes.length + " 台";
    empty.hidden = shown > 0;
    selectAll.textContent = filtered ? "全选匹配" : "全选";
    clear.textContent = filtered ? "清除匹配" : "清空";
    selectAll.disabled = !rows.some((r) => !r.row.hidden && !r.check.disabled && !r.check.checked);
    clear.disabled = !rows.some((r) => !r.row.hidden && r.check.checked);
    dropBlocked.hidden = !rows.some((r) => r.row.classList.contains("blocked"));
    overrides.hidden = !individual;
    explanation.textContent = individual + " 台使用单独设置，上方预设不会覆盖。";
    warning.hidden = !managed;
    warning.textContent = "规则变更受服务器的高级线路设置限制。未登记时沿用现有目标及端口，也可自行限定目标。";
  }
  search.oninput = group.onchange = refresh;
  refresh();

  async function compile() {
    if (!selected.size) throw new Error("请勾选至少一台服务器。");
    const query = filter.hidden ? "" : pattern.value.trim();
    const plans = nodes
      .filter((n) => selected.has(n.id))
      .map((node) => {
        if (node.missing) throw new Error("请移除已不在清单中的服务器。");
        const grant = grantFor(node);
        const override = separate.get(node.id);
        const changed = override ? override.changed : !original.has(node.id) || common.changed() || !!query;
        if (changed && node.role === "read" && changesRules(grant))
          throw new Error(node.name + " 仅可读，请调整该服务器的权限或取消勾选。");
        const writable = changed && changesRules(grant);
        return {
          node,
          grant,
          resolve: writable && (!!grant.mode || !original.has(node.id)),
          match: !!query && !override,
        };
      });
    let catalog;
    if (plans.some((p) => p.resolve)) {
      progress.textContent = "正在核对服务器业务资料…";
      const response = await request("/api/work/profiles", "GET", undefined, signal);
      catalog = new Map((response.items || []).map((p) => [p.server_id, p]));
    }
    const pending = plans.filter((p) => p.resolve || p.match);
    const total = pending.length;
    async function prepare() {
      while (pending.length) {
        const plan = pending.shift();
        const { node, grant, resolve, match } = plan;
        progress.textContent = "正在核对 " + node.name + "（" + (total - pending.length) + " / " + total + "）…";
        const info = catalog?.get(node.id);
        if (resolve && !info) throw new Error(node.name + " 的业务资料不可用，请刷新后重试。");
        if (resolve && info.registered && !info.profile.allow_apps)
          throw new Error(node.name + " 的业务资料未允许第三方应用访问。");
        const fallback = resolve && !info.registered && !grant.policies?.length;
        if (!fallback && !match) continue;
        let rules;
        try {
          rules = await load(node.id);
        } catch {
          throw new Error("无法读取 " + node.name + " 的现有规则，未更改授权。");
        }
        if (match) applyFilter(grant, rules, node.name);
        if (fallback) {
          // A brand-new server has no endpoint from which to derive a
          // policy. An explicit mode keeps writes blocked by the daemon
          // until an allowed business profile or target is configured.
          if (
            !rules.length &&
            !grant.rule_ids &&
            !grant.write_ids &&
            grant.mode &&
            grant.scopes.length === available.length
          ) {
            plan.needsTargets = true;
            continue;
          }
          if (grant.rule_ids) rules = rules.filter((r) => grant.rule_ids.includes(r.id));
          try {
            grant.policies = targetPolicies(rules, grant.mode);
          } catch (e) {
            throw new Error(node.name + " · " + e.message, { cause: e });
          }
        }
      }
    }
    // Finish all started reads before releasing the edit guard on failure.
    const workers = await Promise.allSettled(
      Array.from({ length: Math.min(4, pending.length) }, () =>
        prepare().catch((error) => {
          pending.length = 0;
          throw error;
        }),
      ),
    );
    const failure = workers.find((w) => w.status === "rejected");
    if (failure) throw failure.reason;
    return {
      grants: plans.map((p) => p.grant),
      needsTargets: plans.filter((p) => p.needsTargets).map((p) => p.node.name),
    };
  }
  async function value() {
    progress.hidden = false;
    try {
      return await compile();
    } finally {
      progress.hidden = true;
      progress.textContent = "";
    }
  }
  return { element: el, value };
}

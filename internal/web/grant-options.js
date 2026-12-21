import { h, button } from "./ui.js";
import { field, hint, line, check } from "./shared.js";
import { policyEditor } from "./grant-policy.js";
import { identify, oldRulePreset, presets, template, writable, parseTargets, changesRules } from "./grant-presets.js";
import { allScopes, scopeLabels, editScope, requiredScopes, changesExisting, writes } from "./grant-scopes.js";

function customOptions(directory, g, available, approval, edited) {
  let selected = [...g.scopes];
  const boxes = new Map();
  const count = h("strong", { role: "status" });
  const all = button("全选", null, () => set([...available]), "link");
  const clear = button("清空", null, () => set(["servers:read"]), "link");
  all.setAttribute("aria-label", "全选权限");
  clear.setAttribute("aria-label", "清空可选权限");
  const toolbar = line(count, all, clear);
  toolbar.classList.add("scope-toolbar");
  const choices = h("div", { class: "scope-list", role: "group", "aria-label": "API 权限" });
  for (const key of available) {
    const label = check(scopeLabels[key] || key, key, selected.includes(key));
    const box = label.firstElementChild;
    box.onchange = () => set(editScope(selected, key, box.checked));
    boxes.set(key, box);
    choices.append(label);
  }
  const note = hint();
  const mode = () => (needsReview() && approval.checked ? "request" : writes(selected) ? "direct" : "read");
  const constraints = policyEditor(g, directory, mode);
  const node = h("div", { class: "grant-custom" }, toolbar, choices, note, constraints.section);
  function needsReview() {
    return changesRules({ scopes: selected });
  }
  const requiredKeys = () => requiredScopes(approval.checked && needsReview());
  // Keep automatic approval requirements separate from manual choices so
  // toggling the switch twice leaves the original scope list intact.
  function effective() {
    const required = requiredKeys();
    return available.filter((key) => selected.includes(key) || required.includes(key));
  }
  function sync() {
    const required = requiredKeys();
    const active = effective();
    for (const [key, box] of boxes) {
      box.checked = active.includes(key);
      box.disabled = required.includes(key);
    }
    count.textContent = "API 权限 " + active.length + " / " + available.length;
    all.disabled = active.length === available.length;
    clear.disabled = selected.length === 1;
    const parts = ["服务器状态为必选项。"];
    if (required.length > 1) parts.push("审批需要查看和提交申请。");
    if (
      selected.includes("rules:write") &&
      !["rules:create", "rules:update", "rules:delete"].every((k) => selected.includes(k))
    )
      parts.push("增删改规则已包含创建、修改和删除操作。");
    if (selected.includes("rules:manage_own") && !selected.includes("rules:write"))
      parts.push("管理自建规则可修改、启停和删除本应用创建的规则。");
    note.textContent = parts.join("");
  }
  function set(keys) {
    selected = available.filter((key) => keys.includes(key));
    sync();
    edited();
  }
  // Resource limits are independent from bulk changes to the API checklist.
  constraints.section.addEventListener("input", edited);
  constraints.section.addEventListener("change", edited);
  constraints.section.addEventListener("click", (e) => {
    if (e.target.closest("button")) edited();
  });
  sync();
  return {
    node,
    sync,
    needsReview,
    state: () => ({
      read: selected.includes("rules:read"),
      write: changesExisting(selected),
      requiresManage: needsReview(),
      create: selected.includes("rules:create") || selected.includes("rules:write"),
      independent: selected.includes("rules:create") || selected.includes("rules:manage_own"),
    }),
    value() {
      return constraints.apply({ scopes: effective(), mode: mode() });
    },
  };
}

// The shared editor and a per-server exception use the same controls.
// Merely viewing a saved custom grant must not rewrite its scopes or policy.
export function grantOptions(directory, seed, changed, available = allScopes) {
  let id = seed ? identify(seed, available) : "monitor";
  let custom,
    untouched = !!seed;
  const buttons = new Map();
  const modes = h("div", { class: "grant-presets", role: "group", "aria-label": "权限预设" });
  const note = hint();
  const panel = h("div", { class: "preset-description", "aria-live": "polite" }, note);
  const approval = h("input", {
    type: "checkbox",
    role: "switch",
    class: "switch",
    "aria-label": "操作需要审批",
    checked: seed?.mode === "request",
  });
  const ask = h("label", { class: "grant-approval" }, h("span", {}, "操作需要审批"), approval);
  const targets = h("input", {
    type: "text",
    "aria-label": "允许目标",
    placeholder: "api.example.org:443, 192.0.2.5:8443",
    autocapitalize: "none",
    spellcheck: "false",
  });
  const limits = h(
    "details",
    { class: "work-help preset-limits" },
    h("summary", {}, "限定转发目标"),
    field(
      "允许目标",
      targets,
      "留空沿用业务资料。未登记时限于现有目标。可粘贴多个主机:端口，指定目标支持 TCP 和 UDP。",
    ),
  );
  const inherited =
    seed?.policies && (identify(seed, available) !== "custom" || oldRulePreset(seed)) ? seed.policies : null;
  if (inherited)
    limits.lastChild.lastChild.textContent = "留空保留已有目标条件。可粘贴主机:端口替换目标，或在自定义中修改。";
  const retained = hint();
  retained.hidden = true;
  const extra = h("div", { class: "preset-custom" });
  const root = h(
    "section",
    { class: "preset-options" },
    h("h3", {}, "权限预设"),
    modes,
    panel,
    ask,
    limits,
    retained,
    extra,
  );
  function edited() {
    untouched = false;
    changed();
  }
  function sync() {
    for (const [key, b] of buttons) b.setAttribute("aria-pressed", String(id === key));
    note.textContent = presets.find(([key]) => key === id)[2];
    if (id === "custom" && untouched && oldRulePreset(seed))
      note.textContent = "当前已授权规则管理。选择完整管理可开通所有 API 权限。";
    const canAsk = writable(id) || (id === "custom" && custom.needsReview());
    if (id === "full")
      note.textContent = "全部 " + available.length + " 项 API 权限，含服务器、规则、线路、业务资料、申请和检测。";
    if (canAsk) note.textContent += approval.checked ? " 规则变更需审批。" : " 允许的变更直接执行。";
    if (id === "custom") {
      if (ask.parentNode !== custom.node) custom.node.insertBefore(ask, custom.node.lastChild);
    } else if (ask.parentNode !== root) root.insertBefore(ask, limits);
    ask.hidden = !canAsk;
    limits.hidden = !writable(id);
    extra.hidden = id !== "custom";
    retained.hidden = !inherited || id === "custom" || (!limits.hidden && !!targets.value.trim());
    if (!retained.hidden)
      retained.textContent = "保留原有 " + inherited.length + " 组目标条件，在「自定义」中可查看和调整。";
  }
  function setupCustom(g) {
    custom = customOptions(directory, g, available, approval, () => {
      edited();
      sync();
    });
    extra.replaceChildren(custom.node);
  }
  if (id === "custom") setupCustom(seed);
  for (const [key, title, , symbol] of presets) {
    const b = button(
      title,
      symbol,
      () => {
        if (key === id) return;
        if (key === "custom" && !custom) {
          const next = template(id, approval.checked, available);
          if (inherited) next.policies = inherited.map((p) => ({ ...p, mode: next.mode }));
          if (writable(id) && targets.value.trim()) {
            try {
              next.policies = parseTargets(targets.value, next.mode);
            } catch (err) {
              targets.setCustomValidity(err.message);
              limits.open = true;
              targets.reportValidity();
              return;
            }
          }
          setupCustom({ ...next, server_id: seed?.server_id || "" });
        }
        id = key;
        if (id === "custom") custom.sync();
        sync();
        edited();
      },
      "preset-item",
    );
    b.setAttribute("aria-label", title);
    buttons.set(key, b);
    modes.append(b);
  }
  approval.onchange = () => {
    if (id === "custom") custom.sync();
    sync();
    edited();
  };
  targets.oninput = () => {
    targets.setCustomValidity("");
    limits.firstChild.textContent = targets.value.trim() ? "已限定转发目标" : "限定转发目标";
    sync();
    edited();
  };
  sync();
  return {
    el: root,
    id: () => id,
    changed: () => !untouched,
    state: () =>
      id === "custom"
        ? custom.state()
        : { read: id !== "monitor", write: writable(id), own: id === "own", create: id === "full" },
    value() {
      if (untouched && seed) return structuredClone(seed);
      if (id === "custom") {
        const grant = custom.value();
        if (seed?.listed_only) grant.listed_only = true;
        return grant;
      }
      const result = template(id, approval.checked, available);
      if (inherited) result.policies = inherited.map((p) => ({ ...p, mode: result.mode }));
      if (!limits.hidden) {
        const policies = parseTargets(targets.value, result.mode);
        if (policies) result.policies = policies;
      }
      return result;
    },
  };
}

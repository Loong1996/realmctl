import { h, button } from "./ui.js";
import { field, hint, pick, check, checked } from "./shared.js";
import { policyEditor } from "./grant-policy.js";
import { identify, presets, template, writable, parseTargets } from "./grant-presets.js";

const levels = [
  ["status", "仅节点状态"],
  ["read", "只读规则"],
  ["toggle", "启停规则"],
  ["write", "编辑规则"],
];
export const roleOf = (g) => levels.filter(([key]) => key === "status" || g.scopes.includes("rules:" + key)).at(-1);

function customOptions(directory, g, changed) {
  const name = directory.find((n) => n.id === g.server_id)?.name || "统一设置";
  const level = pick(name + " 的规则权限", levels, roleOf(g)[0]);
  const target = check("目标地址", "targets:read", g.scopes.includes("targets:read"));
  const choices = h(
    "div",
    { class: "grant-checks" },
    target,
    [
      ["metrics:read", "流量"],
      ["events:read", "实时状态"],
      ["alerts:read", "告警"],
    ].map(([s, text]) => check(text, s, g.scopes.includes(s))),
  );
  const advanced = policyEditor(g, name, directory, level, target, render);
  const node = h(
    "div",
    { class: "grant-custom" },
    h("div", { class: "grant-fields" }, advanced.select, field("规则权限", level)),
    choices,
    advanced.section,
  );
  function render() {
    target.hidden = level.value === "status";
    target.firstChild.disabled = level.value === "write" || advanced.needsTargets();
    if (target.firstChild.disabled) target.firstChild.checked = true;
  }
  level.onchange = render;
  node.addEventListener("change", changed);
  node.addEventListener("input", () => changed());
  node.addEventListener("click", (event) => {
    if (event.target.closest("button")) changed();
  });
  render();
  return {
    node,
    state: () => ({
      read: level.value !== "status",
      requiresManage: advanced.needsTargets(),
      write: ["toggle", "write"].includes(level.value) || advanced.controlsExisting(),
    }),
    value() {
      const hasRules = level.value !== "status";
      const scopes = ["servers:read", ...checked(choices).filter((k) => hasRules || k !== "targets:read")];
      if (hasRules) scopes.push("rules:read");
      if (["toggle", "write"].includes(level.value)) scopes.push("rules:toggle");
      if (level.value === "write") scopes.push("rules:write");
      return advanced.apply({ scopes });
    },
  };
}

// The shared editor and a per-server exception use the same controls.
// Merely viewing a saved custom grant must not rewrite its scopes or policy.
export function grantOptions(directory, seed, changed) {
  let id = seed ? identify(seed) : "monitor";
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
  const inherited = seed?.policies && identify(seed) !== "custom" ? seed.policies : null;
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
    if (writable(id)) note.textContent += approval.checked ? " 变更需提交申请，批准后执行。" : " 允许的变更直接执行。";
    ask.hidden = !writable(id);
    limits.hidden = !writable(id);
    extra.hidden = id !== "custom";
    retained.hidden = !inherited || id === "custom" || (!limits.hidden && !!targets.value.trim());
    if (!retained.hidden)
      retained.textContent = "保留原有 " + inherited.length + " 组目标条件，在「自定义」中可查看和调整。";
  }
  function setupCustom(g) {
    custom = customOptions(directory, g, edited);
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
          const next = template(id, approval.checked);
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
      if (id === "custom") return custom.value();
      const result = template(id, approval.checked);
      if (inherited) result.policies = inherited.map((p) => ({ ...p, mode: result.mode }));
      if (!limits.hidden) {
        const policies = parseTargets(targets.value, result.mode);
        if (policies) result.policies = policies;
      }
      return result;
    },
  };
}

import { h, button } from "./ui.js";
import { field, hint, pick } from "./shared.js";
import { input } from "./work-parts.js";
import { ruleFilter } from "./grant-presets.js";

// A filtered selection always saves explicit IDs. Empty selections cannot
// fall back to unrestricted grants, even after a reload or a failed read.
export function ruleScope(node, original, load, signal) {
  const visible = pick(
    "可见规则",
    [
      ["all", "全部规则"],
      ["some", "指定规则"],
    ],
    original.rule_ids ? "some" : "all",
  );
  const writable = pick(
    "可操作范围",
    [
      ["all", "全部可见规则"],
      ["some", "指定规则"],
    ],
    original.write_ids ? "some" : "all",
  );
  const viewField = field("可见范围", visible),
    writeField = field("可操作范围", writable);
  const search = input("筛选规则", "", "名称、目标 IP 或监听端口段", { type: "search", maxlength: 2048 });
  const viewed = new Set(original.rule_ids),
    edited = new Set(original.write_ids);
  const toolbar = h("div", { class: "rule-bulk-actions" }),
    list = h("div", { class: "grant-rules" });
  const count = hint();
  count.setAttribute("role", "status");
  const controls = h("div", { class: "rule-selection" }, search, count, toolbar, list);
  const note = hint();
  const el = h(
    "section",
    { class: "grant-range" },
    h("h3", {}, "规则范围"),
    h("div", { class: "grant-fields" }, viewField, writeField),
    controls,
    note,
  );
  let rules, pending, canRead, canWrite;

  function selection() {
    const view = canRead && visible.value === "some",
      edit = canWrite && writable.value === "some";
    return { view, edit };
  }
  function draw() {
    const { view, edit } = selection();
    controls.hidden = !view && !edit;
    if (controls.hidden) return;
    toolbar.replaceChildren();
    list.replaceChildren();
    count.textContent = "";
    search.hidden = !rules?.length;
    if (!rules) {
      list.append(hint("正在读取 " + node.name + " 的规则…"));
      if (!pending)
        pending = load(node.id)
          .then((result) => {
            if (signal.aborted) return;
            rules = result;
            draw();
          })
          .catch(() => {
            pending = null;
            if (!signal.aborted)
              list.replaceChildren(hint("无法读取此服务器的规则。"), button("重新读取", "reload", draw, "link"));
          });
      return;
    }
    const matches = rules.filter(ruleFilter(search.value));
    const isVisible = (id) => !view || viewed.has(id);
    function summary() {
      count.textContent = [
        "匹配 " + matches.length + " / " + rules.length + " 条",
        view && "可见 " + viewed.size + " 条",
        edit && "可操作 " + edited.size + " 条",
      ]
        .filter(Boolean)
        .join(" · ");
    }
    const stale = new Set([...(view ? viewed : []), ...(edit ? edited : [])]);
    for (const r of rules) stale.delete(r.id);
    if (stale.size)
      toolbar.append(
        button(
          "移除 " + stale.size + " 条失效规则",
          null,
          () => {
            for (const id of stale) {
              viewed.delete(id);
              edited.delete(id);
            }
            draw();
          },
          "link remove",
        ),
      );
    function bulk(label, changes) {
      const control = button(
        label,
        null,
        () => {
          for (const r of matches) changes(r.id);
          draw();
        },
        "link",
      );
      control.disabled = matches.length === 0;
      toolbar.append(control);
    }
    if (view) bulk("全部匹配可见", (id) => viewed.add(id));
    if (edit)
      bulk("全部匹配可操作", (id) => {
        if (view) viewed.add(id);
        edited.add(id);
      });
    if (edit && view) bulk("清除匹配操作", (id) => edited.delete(id));
    bulk("清除匹配", (id) => {
      if (view) viewed.delete(id);
      if (view || edit) edited.delete(id);
    });
    summary();
    if (!matches.length) {
      list.append(hint(rules.length ? "没有匹配的规则。" : "这台服务器还没有规则。"));
      return;
    }
    list.append(
      h(
        "div",
        { class: "grant-rule hint" },
        h("span", {}, "规则与监听端口"),
        view && h("small", {}, "可见"),
        edit && h("small", {}, "可操作"),
      ),
    );
    for (const r of matches) {
      const label = r.name + " · " + r.listen_port;
      const show = h("input", { type: "checkbox", "aria-label": "可见 " + label, checked: viewed.has(r.id) });
      const allow = h("input", {
        type: "checkbox",
        "aria-label": "可操作 " + label,
        checked: edited.has(r.id),
        disabled: !isVisible(r.id),
      });
      show.onchange = () => {
        if (show.checked) viewed.add(r.id);
        else {
          viewed.delete(r.id);
          edited.delete(r.id);
          allow.checked = false;
        }
        allow.disabled = !show.checked;
        summary();
      };
      allow.onchange = () => {
        if (allow.checked) edited.add(r.id);
        else edited.delete(r.id);
        summary();
      };
      list.append(
        h(
          "div",
          { class: "grant-rule" },
          h("span", {}, label, h("small", {}, r.remote_host + " · " + r.remote_port)),
          view && h("label", {}, show),
          edit && h("label", {}, allow),
        ),
      );
    }
  }

  function sync({ read, write, own, create, independent }) {
    canRead = read && !own;
    canWrite = canRead && write;
    el.hidden = !canRead;
    writeField.hidden = !canWrite;
    const { view, edit } = selection();
    note.textContent =
      view || edit
        ? "支持粘贴 80,443,20000-20999。批量操作只改匹配项，最多指定 256 条。" +
          (view && edit ? "批量设为可操作时也会设为可见。" : "") +
          (create || independent ? "限定已有规则后不能新增或操作范围外的规则。" : "")
        : "范围包含以后新增的规则，仍受业务资料和匹配条件限制。";
    draw();
  }
  function checkIDs(ids, title) {
    if (!rules) throw new Error("请先读取 " + node.name + " 的规则。");
    if (!ids.size || ids.size > 256) throw new Error(title + "请选择 1 到 256 条规则。");
    const saved = rules.filter((r) => ids.has(r.id)).map((r) => r.id);
    if (saved.length !== ids.size) throw new Error("有规则已失效，请核对并移除后再保存。");
    return saved;
  }
  function apply(g) {
    const { view, edit } = selection();
    if (view) g.rule_ids = checkIDs(viewed, "可见范围");
    if (edit) {
      g.write_ids = checkIDs(edited, "可操作范围");
      if (view && g.write_ids.some((id) => !viewed.has(id))) throw new Error("可操作的规则也必须可见，请核对选择。");
    }
    return g;
  }
  let last;
  visible.onchange = writable.onchange = () => sync(last);
  search.oninput = draw;
  return {
    el,
    apply,
    update(state) {
      last = state;
      sync(state);
    },
  };
}

// Read a server's saved forwarding address only when it is actually selected.
// No SSH login, administrative port or panel hostname is a route destination.
import { h, button, iconButton } from "./ui.js";
import { field, line, pick, hint, call } from "./shared.js";
import { grid, input, numeric } from "./work-parts.js";
import { request } from "./api.js";
import { address } from "./ports.js";
import { usable, mappedPort } from "./endpoints.js";
import { editEntry } from "./server-address.js";
import { editProfile } from "./work-inventory.js";

const defaultID = "@server";
const kinds = { public: "公网", private: "内网", client: "客户端" };

export function routeHops(work, w, directory, modified) {
  const { ctx } = work;
  const machines = new Map(work.names.map((n) => [n.id, n]));
  const canDefault = ctx.owner && directory.server_defaults;
  const rows = [];
  const cache = new Map();
  const el = h("div", { class: "route-hops" });
  const settings = h("div", { class: "hop-settings" });
  const addButton = button(
    "添加中转",
    "plus",
    () => {
      add({});
      modified();
      rows.at(-1).server.focus();
    },
    "link",
  );
  const noNext = hint();
  const insert = h("div", { class: "route-add" }, addButton, noNext);
  const machinesByID = new Map(directory.items.map((item) => [item.server_id, item]));
  const info = (row) => machinesByID.get(row.server.value);
  const portAt = (i) =>
    +rows[i].port.value || (!info(rows[i])?.profile.ports?.length && i > 0 ? +rows[0].port.value : 0);
  const links = () =>
    rows.map((row, i) => ({
      server_id: row.server.value,
      listen_addr: row.addr.value.trim(),
      listen_port: portAt(i),
      address_id: row.address.value || undefined,
      rule_id: row.rule.value.trim() || undefined,
    }));
  const permitted = (n, i) => {
    const id = n.server_id;
    if (!machines.has(id) || machines.get(id).role === "read" || (!n.registered && !canDefault)) return false;
    if (rows.some((row, j) => j !== i && row.server.value === id)) return false;
    const prev = i > 0 && info(rows[i - 1]);
    return !prev?.registered || (n.registered && prev.profile.next_servers?.includes(id));
  };

  function showEndpoint(row, i) {
    const selected = row.endpoints.find((a) => a.id === row.address.value);
    if (!selected) return;
    const port = portAt(i);
    const dest = mappedPort(selected, port);
    row.result.textContent = port ? address(selected.host, dest) : selected.host;
    row.result.title = dest !== port ? "监听端口 " + port + " 映射到 " + dest : "";
  }
  function updatePorts() {
    for (const [i, row] of rows.entries()) {
      const pool = !!info(row)?.profile.ports?.length;
      const inherit = i > 0 && !pool && +rows[0].port.value > 0;
      row.port.required = !pool && !inherit;
      row.port.min = pool ? 0 : 1;
      row.port.placeholder = pool ? "自动分配" : inherit ? "同入口" : "如 20001";
      showEndpoint(row, i);
    }
  }
  function refreshOne(row) {
    const id = row.server.value;
    cache.delete(id);
    row.initial = "";
    row.address.replaceChildren();
    w.run(async () => {
      const fresh = await request("/api/work/profiles", "GET", undefined, w.signal);
      if (w.signal.aborted) return;
      machinesByID.clear();
      for (const item of fresh.items) machinesByID.set(item.server_id, item);
      render();
      modified();
    });
  }
  function configure(row) {
    const item = info(row);
    const id = item.server_id;
    if (item.registered) {
      editProfile({ reload: () => refreshOne(row) }, item, [...machinesByID.values()]);
    } else {
      editEntry(ctx, id === "local" ? null : machines.get(id), item.name, () => refreshOne(row));
    }
  }
  function endpoints(row, i) {
    const item = info(row);
    const id = item.server_id;
    const current = row.address.value || row.initial;
    const version = ++row.version;
    row.address.replaceChildren();
    row.endpoints = [];
    row.result.textContent = "";
    row.more.hidden = true;
    if (!permitted(item, i)) {
      row.result.textContent =
        machines.get(id)?.role === "read" ? "仅可读，请更换服务器" : "请更换服务器或调整上一跳的允许范围";
      return;
    }
    function fill(options, reason) {
      if (w.signal.aborted || version !== row.version || !rows.includes(row)) return;
      row.endpoints = options;
      row.address.replaceChildren(
        ...options.map((a, k) =>
          h(
            "option",
            { value: a.id, selected: a.id === current },
            a.host +
              " · " +
              (kinds[a.kind] || "对外地址") +
              (options.filter((b) => b.host === a.host && b.kind === a.kind).length > 1 ? " " + (k + 1) : ""),
          ),
        ),
      );
      row.more.hidden = options.length < 2;
      row.result.textContent = "未设置可用地址";
      if (options.length) {
        row.initial = row.address.value;
        showEndpoint(row, i);
      } else if (ctx.owner) {
        row.result.replaceChildren(button(reason || "设置地址", null, () => configure(row), "link"));
      }
    }
    if (item.registered) {
      fill(
        (item.profile.addresses || []).filter((a) => (i ? a.kind !== "client" : a.kind !== "private")),
        "补充线路地址",
      );
      return;
    }
    row.result.textContent = "正在读取地址…";
    if (!cache.has(id))
      cache.set(
        id,
        call(id, "/api/settings", "GET", undefined, undefined, w.signal).then((cfg) => cfg.entry_host),
      );
    const pending = cache.get(id);
    pending
      .then((host) => fill(usable(host) ? [{ id: defaultID, host, kind: "entry" }] : []))
      .catch(() => {
        if (cache.get(id) === pending) cache.delete(id);
        if (w.signal.aborted || version !== row.version || !rows.includes(row)) return;
        row.result.replaceChildren(button("读取失败，重试", null, () => endpoints(row, i), "link"));
      });
  }
  function render() {
    for (const [i, row] of rows.entries()) {
      const number = i + 1,
        lead = i === 0;
      const heading = lead ? "入口" : "中转 " + i;
      for (const [ctl, label] of [
        [row.server, "服务器"],
        [row.addr, "监听 IP"],
        [row.port, "监听端口"],
        [row.address, "访问地址"],
        [row.rule, "规则 ID"],
      ])
        ctl.setAttribute("aria-label", "第 " + number + " 跳" + label);
      for (const option of row.server.options) {
        const n = machinesByID.get(option.value);
        option.disabled = !n || !permitted(n, i);
      }
      const item = info(row);
      row.more = field(lead ? "客户端访问地址" : "上一跳访问地址", row.address);
      row.wrapper.replaceChildren(
        line(
          h("strong", {}, heading),
          row.result,
          ctx.owner && item && iconButton("设置第 " + number + " 跳地址", "globe", () => configure(row)),
          !lead &&
            iconButton("上移第 " + number + " 跳", "up", () => {
              rows.splice(i, 1);
              rows.splice(i - 1, 0, row);
              render();
              modified();
            }),
          rows.length > 1 &&
            iconButton("删除第 " + number + " 跳", "close", () => {
              rows.splice(i, 1);
              render();
              modified();
            }),
        ),
        h("div", { class: "route-choose" }, field("服务器", row.server), field("监听端口", row.port)),
        row.more,
      );
      row.advanced.replaceChildren(
        h("strong", {}, heading + " · " + (item?.name || "已移除")),
        grid(field("监听 IP", row.addr), field("复用规则 ID", row.rule)),
      );
      if (item) endpoints(row, i);
      else {
        row.more.hidden = true;
        row.result.textContent = "已移除，请重新选择";
      }
    }
    settings.replaceChildren(...rows.map((row) => row.advanced));
    el.replaceChildren(...rows.map((row) => row.wrapper));
    const canAdd = [...machinesByID.values()].some((n) => permitted(n, rows.length));
    addButton.disabled = !canAdd || rows.length >= 8;
    const unused = [...machinesByID.values()].some(
      (n) =>
        machines.has(n.server_id) &&
        machines.get(n.server_id).role !== "read" &&
        !rows.some((row) => row.server.value === n.server_id),
    );
    insert.hidden = !unused || rows.length === 8;
    noNext.hidden = canAdd || rows.length === 8 || !info(rows.at(-1))?.registered;
    noNext.textContent = "需要更多中转时，请在高级线路设置中允许下一跳。";
    updatePorts();
  }
  function add(link) {
    const candidates = [...machinesByID.values()];
    const id = link.server_id || candidates.find((n) => permitted(n, rows.length))?.server_id;
    const options = candidates.map((n) => [
      n.server_id,
      n.name + (machines.get(n.server_id)?.role === "read" ? "（只读）" : ""),
    ]);
    if (id && !machinesByID.has(id)) options.unshift([id, "已移除的服务器"]);
    const row = {
      server: pick("服务器", options, id),
      port: numeric("监听端口", link.listen_port || ""),
      addr: input("监听 IP", link.listen_addr || "0.0.0.0", "", { required: true }),
      rule: input("规则 ID", link.rule_id || "", "可选，默认自动匹配"),
      address: pick("访问地址", [], ""),
      initial: link.address_id || "",
      endpoints: [],
      version: 0,
      wrapper: h("section", { class: "route-hop" }),
      result: h("span", { class: "route-value" }),
      advanced: h("div", { class: "route-advanced-row" }),
    };
    row.server.onchange = () => {
      row.initial = "";
      row.address.replaceChildren();
      row.rule.value = "";
      render();
      modified();
    };
    row.port.oninput = updatePorts;
    row.address.onchange = updatePorts;
    rows.push(row);
    render();
  }
  function validate() {
    for (const [i, row] of rows.entries()) {
      const item = info(row);
      if (!item || !permitted(item, i))
        throw new Error("第 " + (i + 1) + " 跳不可用，请选择没有重复、已允许的可管理服务器。");
      if (!row.address.value) throw new Error(item.name + " 缺少可用地址，请点这一跳的地球图标设置。");
      if (!portAt(i) && !item.profile.ports?.length) throw new Error("请填写 " + item.name + " 的监听端口。");
    }
  }
  return { el, settings, insert, add, links, validate, rows, info };
}

import { openDoctor } from "./doctor.js";
import { icon } from "./icons.js";
import { h, button, confirmAction, toast } from "./ui.js";
import { bytes, call, check, checked, field, hint, pick, selection, serverLabel, workSheet } from "./shared.js";

const sideNames = { host: "整机网卡", client: "客户端侧", upstream: "下一跳侧", combined: "双侧合计" };
const dirNames = { both: "收发合计", rx: "仅接收", tx: "仅发送" };
const quotaKey = q => [q.scope, q.ref || "", q.side, q.direction].join("/");
const targetName = (node, ref) => node.targets?.[ref]?.name || ref;
export const directionNames = side => ({
  client: ["客户端上传", "客户端下载"], upstream: ["从目标接收", "向目标发送"],
  combined: ["双侧接收", "双侧发送"], host: ["网卡接收", "网卡发送"],
})[side];
export const sides = server => Object.entries(sideNames).filter(([id]) => id !== "host" || server);

export function quotaName(node, q) {
  if (q.scope === "port") return "端口 " + q.ref;
  if (q.scope === "target") return targetName(node, q.ref);
  return "整台服务器";
}
export function quotaRow(node, q, onEdit) {
  const pct = q.bytes ? q.used / q.bytes * 100 : 0;
  const label = q.paused ? "已暂停" : q.status === "exceeded" ? "已超额" : q.status === "warning" ? "已预警" : "";
  const reset = q.next_reset?.slice(5, 10).replace("-", "/");
  const meter = h("span", { class: "quota-ring", "aria-hidden": "true" },
    h("b", {}, pct >= 1000 ? "999+" : (pct < 100 ? Math.floor(pct) : Math.round(pct)) + "%"));
  meter.style.setProperty("--usage", Math.min(pct, 100) + "%");
  const meta = [sideNames[q.side], q.direction === "both" ? "" : dirNames[q.direction], reset && reset + " 重置"].filter(Boolean).join(" · ");
  return h(onEdit ? "button" : "div", { class: "quota-row " + q.status, type: onEdit && "button", onclick: onEdit && (() => onEdit(q)), title: q.ref },
    meter, h("span", { class: "quota-text" }, h("span", {}, h("strong", {}, quotaName(node, q)), label && h("b", {}, label)),
      h("span", { class: "sr-only" }, "已用 " + Math.floor(pct) + "%"),
      h("span", { class: "quota-volume" }, bytes(q.used), " / ", bytes(q.bytes)), h("small", {}, meta),
      q.action === "pause" && !q.paused && h("small", {}, "超额自动暂停"),
      q.incomplete && h("small", { class: "caution" }, "本周期计量不完整")), onEdit && icon("next", 15));
}

function editor(node, title, kind, done, draw) {
  const w = workSheet(title, kind + "-sheet");
  async function load() {
    w.loading();
    w.actions();
    const cfg = await call(node.id, "/api/traffic", "GET", undefined, undefined, w.signal);
    if (!cfg?.policy?.quotas || !cfg.revision) throw new Error("请升级这台服务器的 realmctl 后再编辑。");
    const save = async (policy, metering = cfg.metering) => {
      try {
        const saved = await call(node.id, "/api/traffic", "PUT", { policy, metering }, cfg.revision, w.signal);
        if (!w.dlg.open) return;
        w.dlg.close();
        done(node.id, saved);
        toast(node.name + " · 已保存" + (kind === "quota" ? "配额设置" : "计量设置"));
      } catch (e) {
        if (e.status === 412) {
          w.actions(button("重新读取", "reload", () => w.run(load), "primary"));
          w.body.inert = true;
        }
        throw e;
      }
    };
    w.body.replaceChildren(serverLabel(node.name));
    w.body.inert = false;
    draw(w, cfg, save);
  }
  w.run(load);
}

export function meterSettings(node, owner, done) {
  editor(node, "计量设置", "meter", done, (w, cfg, save) => {
    const { backend, interfaces = [], exclude_virtual: physical, quotas } = cfg.policy;
    const enabled = check("开启端口流量计量", "metering", cfg.metering);
    const driver = pick("计量后端", [["auto", "自动选择"], ["nft", "nftables"], ["iptables", "iptables"]], backend);
    const mode = pick("网卡范围", [["all", "全部非回环网卡"], ["physical", "排除虚拟网卡"], ["manual", "手动选择"]], interfaces.length ? "manual" : physical ? "physical" : "all");
    const entries = [...(cfg.interfaces || [])];
    for (const name of interfaces) if (!entries.some(n => n.name === name)) entries.push({ name, absent: true });
    const cards = selection("计量网卡", entries.map(n => check(n.name + " · " +
      (n.absent ? "未找到" : [n.virtual ? "虚拟网卡" : "网络接口", n.up ? "已连接" : "未连接"].join(" · ")), n.name, n.selected || n.absent)));
    const detail = hint();
    const update = () => {
      const manual = mode.value === "manual";
      cards.querySelectorAll("input").forEach((input, index) => {
        input.disabled = !manual;
        if (!manual) input.checked = !entries[index].absent && (mode.value === "all" || !entries[index].virtual);
      });
      const n = checked(cards).length;
      detail.classList.toggle("caution", !n);
      detail.textContent = n ? "已选 " + n + " 个接口。只统计公网时，请手动选择公网网卡。更改范围仅影响之后的整机流量。"
        : "没有选中网卡。云主机的公网接口也可能是虚拟网卡。";
      driver.disabled = !enabled.firstChild.checked;
    };
    mode.onchange = enabled.onchange = cards.onchange = update;
    update();
    w.body.append(h("div", { class: "meter-backend" }, enabled, field("计量后端", driver)),
      hint("同时记录客户端侧和下一跳侧。自动选择优先使用 nftables，缺少支持时尝试 iptables。"),
      field("整机网卡范围", mode), cards, detail);
    if (owner) w.body.append(button("系统自检", "shield", openDoctor, "link check-system"));
    const submit = button("保存设置", null, () => w.run(async () => {
      const on = enabled.firstChild.checked;
      if (!on && quotas.some(q => q.side !== "host")) throw new Error("已有转发配额，请先移除这些配额再关闭端口计量。");
      const names = mode.value === "manual" ? checked(cards) : [];
      if (mode.value === "manual" && !names.length) throw new Error("请至少选择一个网卡。");
      if (!checked(cards).length && !await confirmAction("没有可计量的网卡", "整机流量将不可用，依赖网卡统计的配额也会受到影响。", "仍然保存")) return;
      await save({ ...cfg.policy, backend: driver.value, interfaces: names, exclude_virtual: mode.value === "physical" }, on);
    }, submit, true), "primary");
    w.actions(submit);
  });
}

const units = { GiB: 2 ** 30, TiB: 2 ** 40, MiB: 2 ** 20, GB: 1e9, TB: 1e12, MB: 1e6, KiB: 1024, B: 1 };
function parseBytes(raw, unit) {
  if (!/^\d{1,16}(?:\.\d{1,12})?$/.test(raw)) throw new Error("请填写有效的流量上限。");
  const [whole, frac = ""] = raw.split(".");
  const numerator = BigInt(whole + frac) * BigInt(units[unit]);
  const scale = 10n ** BigInt(frac.length);
  if (numerator % scale !== 0n) throw new Error("该上限含不足 1 字节的部分，请调整数值或单位。");
  const n = Number(numerator / scale);
  if (n <= 0 || !Number.isSafeInteger(n)) throw new Error("上限必须大于零且小于 8 PiB。");
  return n;
}

export function editQuota(node, current, defaults, canEnable, done) {
  editor(node, current ? "编辑配额" : "添加配额", "quota", done, (w, cfg, save) => {
    const { quotas } = cfg.policy;
    const index = current ? quotas.findIndex(q => quotaKey(q) === quotaKey(current)) : -1;
    if (current && index < 0) throw new Error("这条配额已被其他管理者移除，请刷新。");
    const initial = quotas[index] || defaults;
    const options = [["server", "整台服务器"], ["target", "目标主机"], ["port", "监听端口"]];
    const scope = pick("配额范围", options, initial.scope);
    const destination = h("div");
    const side = pick("计量口径", []), direction = pick("统计方向", []);
    const defaultUnit = initial.bytes ? ["TiB", "TB", "GiB", "GB", "MiB", "MB", "KiB", "B"].find(k =>
      initial.bytes >= units[k] && BigInt(initial.bytes) * 1000n % BigInt(units[k]) === 0n) : "GiB";
    const unit = pick("上限单位", Object.keys(units).map(k => [k, k]), defaultUnit);
    const amount = h("input", { type: "text", inputmode: "decimal", placeholder: "例如 100", name: "amount",
      value: initial.bytes && String(initial.bytes / units[defaultUnit]), maxlength: 29, required: true });
    const number = (name, value, max) => h("input", { type: "number", name, min: 1, max, value, required: true, inputmode: "numeric" });
    const day = number("reset_day", initial.reset_day || 1, 31);
    const warn = number("warn_percent", initial.warn_percent || 80, 100);
    const action = pick("达到上限时", [["warn", "只告警"], ["pause", "暂停相关转发"]], initial.action || "warn");
    const enable = check("同时在本机开启端口计量", "metering");
    const detail = h("div", { class: "quota-preview" });
    const message = hint();
    let ref;
    const selected = () => ({ scope: scope.value, ref: ref?.value || "", side: side.value, direction: direction.value });
    function describe() {
      const q = selected(), needs = !cfg.metering && q.side !== "host";
      enable.hidden = !(needs && canEnable);
      const match = (node.rules || []).filter(r => q.scope === "server" || (q.scope === "target" ? r.remote_host === q.ref : String(r.listen_port) === q.ref));
      const count = match.filter(r => r.enabled).length;
      const text = q.side === "host" ? "包含所选网卡上的全部流量。" : q.side === "client" ? "按客户端与本机之间的流量计算。"
        : q.side === "upstream" ? "按目标地址和端口计量，可能包含其他进程的访问。" : "将两侧收发分别相加，同一次中转会在两侧各统计一次。";
      const shared = q.scope === "port" && q.side !== "client" && match.some(r => node.live?.rules?.[r.id]?.upstream_shared);
      const active = cfg.live?.quotas?.find(v => quotaKey(v) === quotaKey(q));
      const extra = shared ? "多条规则共用该下一跳，建议按目标主机或客户端侧设置。" :
        needs && !canEnable ? "请先由被控端本机管理员开启端口计量。" : "";
      message.textContent = text + extra;
      message.classList.toggle("caution", !!extra);
      const refLabel = q.scope === "target" && q.ref ? q.ref + " · " : q.scope === "port" && q.ref ? "端口 " + q.ref + " · " : "";
      detail.replaceChildren(h("strong", {}, refLabel, count + " 条已启用的规则", active && Number(day.value) === active.reset_day ? " · 当前周期已用 " + bytes(active.used) : ""),
        hint(action.value === "pause" ? "采样达到上限后暂停，重置时恢复仍为启用且未被其他配额限制的规则。" : "预警和超额时发送告警，转发保持运行。"));
    }
    function changeSide(first) {
      const prev = first ? initial.direction : direction.value;
      const [rx, tx] = directionNames(side.value);
      direction.replaceChildren(...[["both", "收发合计"], ["rx", rx], ["tx", tx]].map(([v, label]) =>
        h("option", { value: v, selected: v === prev }, label)));
      describe();
    }
    function changeScope(first) {
      const server = scope.value === "server", target = scope.value === "target";
      const previous = first ? initial.side : side.value;
      side.replaceChildren(...sides(server).map(([v, label]) => h("option", { value: v, selected: v === previous }, label)));
      ref = null;
      destination.replaceChildren();
      destination.hidden = server;
      if (!server) {
        const choices = new Map();
        for (const r of node.rules) {
          const key = target ? r.remote_host : String(r.listen_port);
          const name = target ? targetName(node, key) : r.name;
          choices.set(key, name === key ? name : name + " · " + key);
        }
        if (initial.scope === scope.value && initial.ref && !choices.has(initial.ref)) choices.set(initial.ref, initial.ref + " · 当前无规则");
        const label = target ? "目标主机" : "监听端口";
        ref = pick(label, [...choices], initial.scope === scope.value ? initial.ref : "");
        ref.onchange = describe;
        destination.append(field(label, ref));
      }
      changeSide(first);
    }
    scope.onchange = () => changeScope(false);
    side.onchange = () => changeSide(false);
    day.oninput = action.onchange = describe;
    changeScope(true);
    const form = h("form", { class: "quota-form", autocomplete: "off" },
      h("div", { class: "meter-pair" }, field("配额范围", scope), destination),
      h("div", { class: "meter-pair" }, field("计量口径", side), field("统计方向", direction)),
      message, enable,
      h("div", { class: "limit-input" }, field("流量上限", amount), field("单位", unit)),
      h("div", { class: "meter-pair" }, field("每月重置日", day), field("预警比例（%）", warn)),
      hint("按服务器本地时间零点重置。短月没有该日时取当月最后一天。"),
      field("达到上限时", action), detail);
    w.body.append(form);
    const submit = button("保存配额", null, () => form.requestSubmit(), "primary");
    form.onsubmit = event => {
      event.preventDefault();
      w.run(async () => {
        const q = { ...selected(), bytes: parseBytes(amount.value.trim(), unit.value),
          warn_percent: warn.valueAsNumber, reset_day: day.valueAsNumber, action: action.value };
        if (ref && !q.ref) throw new Error("当前没有可选规则，请先在该服务器添加转发。");
        if (quotas.some((v, i) => i !== index && quotaKey(q) === quotaKey(v))) throw new Error("同一范围、口径和方向已有配额，请直接编辑。");
        const on = cfg.metering || (!enable.hidden && enable.firstChild.checked);
        if (q.side !== "host" && !on) throw new Error(canEnable ? "请勾选同时开启端口计量。" : "请先由本机管理员开启端口计量。");
        if (q.action === "pause" && !await confirmAction("允许达到上限后暂停？",
          node.name + " · " + quotaName(node, q) + "，上限 " + bytes(q.bytes) + "。本周期已记录的流量会计入配额，保存后可能立即暂停。", "确认并保存")) return;
        const next = [...quotas];
        next[index < 0 ? next.length : index] = q;
        await save({ ...cfg.policy, quotas: next }, on);
      }, submit, true);
    };
    const remove = index >= 0 && button("移除配额", null, () => w.run(async () => {
      if (!await confirmAction("移除这条配额？", node.name + " · " + quotaName(node, initial) + "。历史流量会保留。仅受此配额限制的规则将恢复转发。", "移除配额")) return;
      await save({ ...cfg.policy, quotas: quotas.filter((_, i) => i !== index) });
    }, remove, true), "link remove");
    w.actions(remove, submit);
  });
}

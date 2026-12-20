import { request } from "./api.js";
import { icon } from "./icons.js";
import { button, confirmAction, formatTime, h, segment } from "./ui.js";
import { check, checked, field, hint, line, pick, selection, workSheet } from "./shared.js";

const url = "/api/ssh/updates";
const nameOf = action => action === "rollback" ? "回滚" : "升级";
const stateOf = row => row.error ? (["unknown", "skipped", "rolled_back"].includes(row.outcome) ? "attention" : "failure")
  : ["succeeded", "ready", "unchanged"].includes(row.outcome) ? "ready" : "waiting";
const symbols = { ready: "check", failure: "warning", attention: "info", waiting: "clock" };

function results(job) {
  const changed = job.items.filter(r => r.outcome !== "unchanged");
  const rows = job.items.map(row => {
    const state = stateOf(row);
    const pilot = row === changed[0] && row.from && changed.length > 1 && (!job.preview || job.can_apply);
    return h("li", { class: "update-item", "data-result": state },
      h("span", { class: "update-icon" }, icon(symbols[state], 17)),
      h("div", { class: "update-host" }, h("strong", {}, row.host), pilot && h("small", {}, "首台"),
        row.from && h("span", { class: "hint" }, row.from, row.from !== row.to ? " → " + row.to : row.outcome !== "unchanged" ? " · 不同构建" : "",
          " · ", row.arch, " · ", h("code", { title: "目标 SHA-256 前 12 位" }, row.digest))),
      h("span", { class: "update-stage" }, row.stage),
      row.error && h("p", { class: "hint" }, row.error));
  });
  return h("ul", { class: "group update-items" }, rows);
}

export function openUpdates(ctx) {
  if (!ctx.owner) return;
  const w = workSheet("批量升级", "updates-sheet");
  const { body, actions, run, dlg, signal } = w;
  const status = h("div", { class: "update-status", role: "status", "aria-atomic": "true" });
  body.tabIndex = 0;
  body.setAttribute("role", "region");
  body.setAttribute("aria-label", "SSH 更新任务");
  let revision, hosts = [], selected = [], action = "upgrade", version = "current", tag = "", parallel = "1", pilot = "";
  let timer, expires, latest, lastCheck;
  const stop = () => { clearTimeout(timer); clearTimeout(expires); };
  dlg.addEventListener("close", stop, { once: true });

  function configure() {
    stop();
    w.error.textContent = "";
    const mode = segment("操作类型", [["upgrade", "升级", "download"], ["rollback", "回滚", "history"]], action, value => {
      action = value;
      adjust();
    });
    const versions = pick("目标版本", [["current", "与管理端相同"], ["latest", "GitHub 最新稳定版"], ["custom", "指定正式版"]], version);
    const custom = h("input", { type: "text", "aria-label": "指定版本号", placeholder: "例如 v0.2.0",
      spellcheck: "false", autocapitalize: "none", value: tag, maxlength: 32, oninput: e => { tag = e.target.value.trim(); w.error.textContent = ""; } });
    const versionFields = h("div", { class: "update-versions" }, field("目标版本", versions), field("版本号", custom));
    const help = hint();
    const list = selection("更新目标", hosts.map(host => check(host, host, selected.includes(host))));
    const count = h("strong");
    const all = button("全选", null, () => {
      const want = checked(list).length !== hosts.length;
      list.querySelectorAll("input").forEach(el => { el.checked = want; });
      adjust();
    }, "link");
    const first = pick("首台验证", [], "");
    const limit = pick("后续每批", [1, 2, 3].map(n => [String(n), n + " 台"]), parallel);
    const policy = h("div", { class: "stat-pickers" }, field("首台验证", first), field("后续每批", limit));
    const preview = button("检查并预览", "check", () => run(async () => {
      if (action === "upgrade" && version === "custom" && !/^v\d{1,9}\.\d{1,9}\.\d{1,9}$/.test(tag)) {
        throw new Error("请输入正式版本号，如 v0.2.0。");
      }
      const ordered = [pilot, ...selected.filter(host => host !== pilot)];
      const v = action === "rollback" ? "current" : version === "custom" ? tag : version;
      const job = await request(url, "POST", { action, version: v, parallel: Number(parallel), hosts: ordered, revision }, signal);
      show(job);
    }, null, true), "primary");
    function adjust() {
      w.error.textContent = "";
      version = versions.value;
      versionFields.hidden = action === "rollback";
      custom.closest("label").hidden = version !== "custom";
      selected = checked(list);
      count.textContent = "已选 " + selected.length + " / " + hosts.length + " 台";
      all.textContent = selected.length === hosts.length ? "取消全选" : "全选";
      preview.disabled = !selected.length || selected.length > 64;
      policy.hidden = selected.length < 2;
      if (!selected.includes(pilot)) pilot = selected[0] || "";
      first.replaceChildren(...selected.map(host => h("option", { value: host, selected: host === pilot }, host)));
      help.textContent = selected.length > 64 ? "每次最多选择 64 台。" : action === "rollback"
        ? "恢复上一次成功升级前的 realmctl 程序。保留当前配置、证书和流量历史。"
        : "仅更新 SSH 托管的 realmctl。保留 Realm、配置、证书和流量历史。";
    }
    versions.addEventListener("change", adjust);
    list.addEventListener("change", adjust);
    first.addEventListener("change", () => { pilot = first.value; });
    limit.addEventListener("change", () => { parallel = limit.value; });
    const recent = lastCheck && button("查看上次预检", "check", () => show(lastCheck), "link update-history");
    const history = latest && button("最近一次" + nameOf(latest.action) + " · " + latest.items.length + " 台", "history",
      () => show(latest), "link update-history");
    body.replaceChildren(...[(history || recent) && line(history, recent), ...(!hosts.length ? [
      hint("SSH 清单为空。请先在管理端授权目标主机，再通过「SSH 安装」部署。"),
      h("pre", { class: "update-example" }, "sudo ./realmctl ssh allow ops@edge-b:2222"),
    ] : [mode, help, versionFields, line(count, all), list, policy,
      hint("首次只更新一台。自检通过后继续，任何一台失败都会暂停后续批次。")])].filter(Boolean));
    body.scrollTop = 0;
    actions(hosts.length ? preview : button("刷新清单", "reload", load, "primary"));
    adjust();
  }

  function show(job) {
    stop();
    if (!dlg.open) return;
    if (!job.preview) { latest = job; lastCheck = null; }
    else if (job.done) lastCheck = job;
    const { items, done, preview } = job;
    const op = nameOf(job.action);
    const issues = items.filter(row => row.error).length;
    const changed = items.filter(row => row.outcome === "ready");
    const updated = items.filter(row => row.outcome === "succeeded").length;
    const same = items.filter(row => row.outcome === "unchanged").length;
    const unknown = items.some(row => row.outcome === "unknown");
    const canApply = preview && done && job.can_apply && changed.length > 0;
    const summary = !done ? (preview ? "正在检查" : "正在" + op) + " · " + items.length + " 台"
      : preview ? (issues ? issues + " 台未通过，未执行" : changed.length ? "待" + op + " " + changed.length + " 台" : "全部已是相同构建")
        : op + "成功 " + updated + " 台" + (issues ? " · 需关注 " + issues + " 台" : "");
    status.textContent = summary + (same ? " · 无需更新 " + same + " 台" : "");
    const details = [status, results(job)];
    if (job.warning) details.push(h("p", { class: "caution" }, job.warning));
    if (canApply) {
      details.push(hint("版本和执行顺序已锁定。", formatTime(job.expires, true), " 前可确认。",
        changed.length > 1 ? "首台自检通过后，每批最多 " + job.parallel + " 台。" : ""),
      h("p", { class: "caution" }, "服务将重启，现有连接可能断开。自检未通过时会尝试还原该机原程序。"));
    } else if (!done) {
      details.push(hint("关闭窗口后任务继续，可重新打开查看结果。"));
    } else if (!preview) {
      details.push(hint("最后更新 ", formatTime(job.updated), unknown ? "。查询回执只查看原任务，不会重复执行。" : "。"));
    } else if (changed.length && !issues) {
      details.push(hint("此次预览已过期，请重新检查。"));
    }
    body.replaceChildren(...details);
    const back = button("重新选择", null, configure, "secondary");
    const apply = button("确认" + op, job.action === "rollback" ? "history" : "download", () => run(async () => {
      if (!await confirmAction(op + " " + changed.length + " 台服务器？",
        "先" + op + " " + changed[0].host + " 至 " + changed[0].to +
        "。服务会重启，配置和流量数据保留。请确认已有备份。", "开始" + op, true)) return;
      show(await request(url + "/" + job.id, "POST", { confirm: true }, signal));
    }, null, true), "primary");
    const refresh = button("查询回执", "reload", () => run(async () => {
      show(await request(url + "/" + job.id + "/refresh", "POST", {}, signal));
    }, null, true), "primary");
    actions(done && back, canApply && apply, done && unknown && refresh);
    if (canApply) expires = setTimeout(() => show({ ...job, can_apply: false }),
      Math.min(15 * 60 * 1000, Math.max(0, Date.parse(job.expires) - Date.now())));
    if (!done) timer = setTimeout(() => run(async () => {
      try { show(await request("/api/ssh/jobs/" + job.id, "GET", undefined, signal)); }
      catch (err) {
        if (dlg.open) actions(button("重新读取", "reload", load, "primary"));
        throw err;
      }
    }), 1200);
  }

  function load() {
    return run(async () => {
      stop();
      w.loading();
      const data = await request("/api/ssh", "GET", undefined, signal);
      if (!data.supports_updates) {
        body.replaceChildren(hint("请先更新本机的 realmctl 服务，启用批量升级。"));
        return;
      }
      hosts = data.hosts || [];
      revision = data.revision;
      const job = data.job;
      if (job && !job.done && !job.action) {
        body.replaceChildren(hint("已有 SSH 安装或检查任务在运行，请稍后重试。"));
        actions(button("刷新", "reload", load, "secondary"));
        return;
      }
      latest = (await request(url, "GET", undefined, signal)).job;
      if (job?.action && !job.done) { show(job); return; }
      lastCheck = job?.preview ? job : null;
      if (job?.preview && job.can_apply) {
        selected = job.items.map(row => row.host);
        pilot = selected[0];
        parallel = String(job.parallel);
        action = job.action;
        version = job.version.startsWith("v") ? "custom" : job.version;
        tag = version === "custom" ? job.version : "";
        show(job);
        return;
      }
      if (ctx.peer?.ssh && hosts.includes(ctx.peer.ssh)) selected = [ctx.peer.ssh];
      configure();
    });
  }
  load();
}

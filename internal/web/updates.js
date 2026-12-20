import { readInventory } from "./ssh-hosts.js";
import { request } from "./api.js";
import { icon } from "./icons.js";
import { button, confirmAction, formatTime, h, segment } from "./ui.js";
import { check, checked, sshMode, field, hint, line, pick, selection, workSheet } from "./shared.js";

const url = "/api/ssh/updates";
const nameOf = action => ({upgrade:"升级",adopt:"接管",rollback:"回滚"})[action] || "更新";
const pairNames = {keep:"仅接管，保留授权",read:"只读",manage:"可管理"};

function serviceDetails(row, job) {
  if (!row.directory) return null;
  const field = (name, value) => h("div",{},h("dt",{},name),h("dd",{},value));
  const pairing = row.pair
    ? (row.listen || "127.0.0.1:8688") + " · " + pairNames[row.pair]
    : row.linked ? "沿用已有配对" : "保留原授权";
  return h("dl",{class:"installation-details"},
    field("程序目录",h("bdi",{},row.directory)),
    field("数据目录",h("bdi",{},row.data_dir)),
    field("原有规则",(row.rules || 0) + " 条"),
    job.action==="adopt" && field("SSH 管理",pairing),
    row.ssh_mode && field("连接方式", sshMode(row.ssh_mode)),
    job.action==="adopt" && field("服务变更", row.same_build ? "相同构建，无需重启"
      : row.outcome === "succeeded" ? "已备份并原地升级" : "备份后原地升级并重启"));
}

const stateOf = row => row.error ? (["unknown", "skipped", "rolled_back", "pair_failed"].includes(row.outcome) ? "attention" : "failure")
  : ["succeeded", "ready", "unchanged"].includes(row.outcome) ? "ready" : "waiting";
const symbols = { ready: "check", failure: "warning", attention: "info", waiting: "clock" };

function results(job, openServer) {
  const changed = job.items.filter(r => r.outcome !== "unchanged");
  const rows = job.items.map(row => {
    const state = stateOf(row);
    const pilot = row === changed[0] && row.from && changed.length > 1 && (!job.preview || job.can_apply);
    return h("li", { class: "update-item", "data-result": state },
      h("span", { class: "update-icon" }, icon(symbols[state], 17)),
      h("div", { class: "update-host" }, h("strong", {}, row.host), pilot && h("small", {}, "首台"),
        row.from && h("span", { class: "hint" }, row.from, row.from !== row.to ? " → " + row.to : !row.same_build && row.outcome !== "unchanged" ? " · 不同构建" : "",
          " · ", row.arch, " · ", h("code", { title: "目标 SHA-256 前 12 位" }, row.digest))),
      h("span", { class: "update-stage" }, row.stage),
      serviceDetails(row,job),
      row.error && h("p", { class: "hint" }, row.error),
      !job.preview && job.done && row.linked && row.server && row.outcome === "succeeded" &&
        button("打开服务器", "next", () => openServer(row.server), "link open-adopted"));
  });
  return h("ul", { class: "group update-items" }, rows);
}

export function openUpdates(ctx, entry = null) {
  if (!ctx.owner) return;
  const w = workSheet(entry?.reviewRevision ? "接入已有服务器" : "批量升级", "updates-sheet");
  const { body, actions, run, dlg, signal } = w;
  const status = h("div", { class: "update-status", role: "status", "aria-atomic": "true" });
  body.tabIndex = 0;
  body.setAttribute("role", "region");
  body.setAttribute("aria-label", "SSH 更新任务");
  let revision, hosts = [], selected = [], action = "upgrade", version = "current", tag = "", parallel = "1", pilot = "";
  let timer, expires, latest, lastCheck, adoption = false, session = false;
  let pair = entry?.pair || "read";
  let requested = entry?.hosts;
  let watching = "";
  const openServer = id => {
    dlg.close();
    document.querySelector("dialog.server-sheet[open]")?.close();
    ctx.select(id);
  };
  function selectAction(kind, targets) {
    selected = targets.filter(name => hosts.includes(name));
    action = kind;
    pilot = selected[0] || "";
    version = "current";
    configure();
  }
  function retryPair(job, rows) {
    pair = job.pair === "manage" ? "manage" : "read";
    selectAction("adopt", rows.map(row => row.host));
  }
  const stop = () => { clearTimeout(timer); clearTimeout(expires); };
  dlg.addEventListener("close", stop, { once: true });

  function configure() {
    stop();
    w.error.textContent = "";
    const options = [["upgrade","升级","download"],["rollback","回滚","history"]];
    if (adoption) options.splice(1,0,["adopt","接管","link"]);
    const mode = segment("操作类型", options, action, value => {
      action = value;
      adjust();
    });
    const versions = pick("目标版本", [["current", "与管理端相同"], ["latest", "GitHub 最新稳定版"], ["custom", "指定正式版"]], version);
    const custom = h("input", { type: "text", "aria-label": "指定版本号", placeholder: "例如 v0.2.0",
      spellcheck: "false", autocapitalize: "none", value: tag, maxlength: 32, oninput: e => { tag = e.target.value.trim(); w.error.textContent = ""; } });
    const versionFields = h("div", { class: "update-versions" }, field("目标版本", versions), field("版本号", custom));
    const help = hint();
    const permission=pick("接管后配对",[
      ["read","自动配对 · 只读"],
      ["manage","自动配对 · 可管理"],
      ["keep",pairNames.keep]
    ],pair);
    permission.onchange=()=>{ pair=permission.value; };
    const pairing=h("div",{class:"adopt-form group"},
      field("接管后配对",permission),
      hint("要修改远端规则请选择「可管理」。已配对的服务器保留原授权。"),
      session && hint("目标机禁用端口转发时，自动使用 realmctl 专用 SSH 会话。无需修改 sshd 或开放管理端口。"));

    // A failed v0.6.0 enrollment is persisted across a manager upgrade.
    // Resume only the failed hosts still in inventory, always via a new preview.
    const pending = adoption && latest?.done && latest.action === "adopt"
      ? latest.items.filter(row => row.outcome === "pair_failed" && !row.linked && hosts.includes(row.host)) : [];
    const resume = pending.length ? h("section", { class: "group resume-pair" },
      h("span", { class: "resume-icon" }, icon("link", 18)),
      h("div", {}, h("strong", {}, pending.length === 1 ? pending[0].host + " 待配对" : pending.length + " 台服务器待配对"),
        hint("沿用 SSH 登录信息，确认版本和权限后再更新配对。")),
      button("继续配对", null, () => retryPair(latest, pending), "primary")) : null;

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
      const v = action !== "upgrade" ? "current" : version === "custom" ? tag : version;
      const job = await request(url, "POST", { action, version: v, parallel: Number(parallel), hosts: ordered, revision,
        ...(action === "adopt" ? {pair} : {}) }, signal);
      show(job);
    }, null, true), "primary");
    function adjust() {
      w.error.textContent = "";
      version = versions.value;
      versionFields.hidden = action !== "upgrade";
      pairing.hidden = action !== "adopt";
      if (resume) resume.hidden = action === "adopt";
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
        : action === "adopt"
          ? "识别已运行的 realmctl.service。预检会临时传送检查工具，不改配置。确认后在原目录更新至管理端版本。"
          : adoption ? "适用于 SSH 安装或已接管的服务器。要更新手动安装的旧版本，请先选择「接管」。" : "仅更新 SSH 托管的 realmctl。保留 Realm、配置、证书和流量历史。";
    }
    versions.addEventListener("change", adjust);
    list.addEventListener("change", adjust);
    first.addEventListener("change", () => { pilot = first.value; });
    limit.addEventListener("change", () => { parallel = limit.value; });
    const recent = lastCheck && button("查看上次预检", "check", () => show(lastCheck), "link update-history");
    const history = latest && button("最近一次" + nameOf(latest.action) + " · " + latest.items.length + " 台", "history",
      () => show(latest), "link update-history");
    body.replaceChildren(...[resume, (history || recent) && line(history, recent), ...(!hosts.length ? [
      hint("SSH 清单为空。请先在管理端授权目标主机，再通过「SSH 安装」部署。"),
      h("pre", { class: "update-example" }, "sudo ./realmctl ssh allow ops@edge-b:2222"),
    ] : [mode, help, versionFields, pairing, line(count, all), list, policy,
      hosts.length > 1 && hint("首次只更新一台。自检通过后继续，任何一台失败都会暂停后续批次。")])].filter(Boolean));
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
    const pairPending = items.filter(row => row.outcome === "pair_failed").length;
    const same = items.filter(row => row.outcome === "unchanged").length;
    const unknown = items.some(row => row.outcome === "unknown");
    const canApply = preview && done && job.can_apply && changed.length > 0;
    const summary = !done ? (preview ? "正在检查" : "正在" + op) + " · " + items.length + " 台"
      : preview ? (issues ? issues + " 台未通过，未执行" : changed.length ? "待" + op + " " + changed.length + " 台" : "全部已是相同构建")
        : op + "成功 " + (updated + pairPending) + " 台" +
        (pairPending ? " · " + pairPending + " 台待配对" : "") +
        (issues > pairPending ? " · 需关注 " + (issues - pairPending) + " 台" : "");
    status.textContent = summary + (same ? " · 无需更新 " + same + " 台" : "");
    const details = [status, results(job, openServer)];
    const claiming = job.action === "adopt";
    const unchanged = claiming && changed.every(row=>row.same_build);
    const recovery = items.filter(row=>row.needs_adoption || row.outcome==="pair_failed");
    if (claiming && done && !preview && watching===job.id) {
      watching="";
      if (items.some(row=>row.linked && row.outcome==="succeeded")) entry?.onDone?.();
    }
    if (claiming && done && !preview && (updated || pairPending)) {
      const eligible=items.filter(row=>["succeeded","pair_failed"].includes(row.outcome) && !row.same_build);
      if (eligible.length) details.push(button("预览回滚","history",()=>selectAction("rollback",eligible.map(row=>row.host)),"link update-history"));
    }
    if (job.warning) details.push(h("p", { class: "caution" }, job.warning));
    if (canApply) {
      details.push(hint("版本和执行顺序已锁定。", formatTime(job.expires, true), " 前可确认。",
        changed.length > 1 ? "首台自检通过后，每批最多 " + job.parallel + " 台。" : ""),
      h("p", { class: "caution" }, unchanged ? "现有转发继续运行，确认后按所选权限处理配对。"
        : claiming ? "程序切换时连接可能中断。目标机先备份旧程序、配置和服务单元，自检失败会尝试恢复旧程序。"
        : "服务将重启，现有连接可能断开。自检未通过时会尝试还原该机原程序。"));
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
      const pending=changed.filter(row=>row.pair);
      const permission=pending.length ? "为 " + pending.length + " 台新服务器授予「"+pairNames[job.pair]+"」权限。" : "保留原有授权。";
      const summary = claiming
        ? changed[0].host + (changed.length > 1 ? " 等 " + changed.length + " 台服务器" : "") + " 将纳入升级管理。" +
          (unchanged ? "程序版本相同，不重启。" : "先备份，再原地升级至 " + changed[0].to + "，服务重启会中断已有连接。") + permission
        : "先" + op + " " + changed[0].host + " 至 " + changed[0].to + "。服务会重启，配置和流量数据保留。请确认已有备份。";
      if (!await confirmAction(op + " " + changed.length + " 台服务器？", summary, "开始" + op, true)) return;
      const data=await request(url + "/" + job.id, "POST", { confirm: true, ...(claiming?{adopt:true,pair:job.pair}:{}) }, signal);
      watching=data.id;
      show(data);
    }, null, true), "primary");
    const refresh = button("查询回执", "reload", () => run(async () => {
      show(await request(url + "/" + job.id + "/refresh", "POST", {}, signal));
    }, null, true), "primary");
    const claim = done && recovery.length && adoption && button(
      recovery.some(row=>row.needs_adoption) ? "接管已有安装" : "重新检查配对","link",
      () => recovery.some(row => row.outcome === "pair_failed")
        ? retryPair(job, recovery) : selectAction("adopt",recovery.map(row=>row.host)), "primary");
    actions(done && back, canApply && apply, done && unknown && refresh, claim);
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
      const data = await readInventory(w, load);
      adoption = !!data.supports_adoption;
      session = !!data.supports_ssh_session;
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
      if (entry?.reviewRevision && requested) {
        const target = requested[0];
        if (!adoption || revision !== entry.reviewRevision || !hosts.includes(target) || requested.length !== 1) {
          body.replaceChildren(hint("管理端版本或 SSH 清单已变化，请返回「添加服务器」重新检查目标机。"));
          return;
        }
        selected=[target];
        action="adopt";
        pilot=target;
        body.replaceChildren(hint("正在核对 "+target+" 的原版本、配置和规则…"));
        try {
          const plan=await request(url,"POST",{action,version:"current",hosts:selected,parallel:1,pair,revision},signal);
          requested=null;
          show(plan);
        } catch(e) {
          body.replaceChildren(hint("暂时无法预览，尚未确认接管。"));
          actions(button("重新读取","reload",load,"secondary"));
          throw e;
        }
        return;
      }
      if (adoption && requested) {
        const targets=requested;
        requested=null;
        selectAction("adopt",targets);
        return;
      }
      if (job?.preview && job.can_apply) {
        pair=job.pair||pair;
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

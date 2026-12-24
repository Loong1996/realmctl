import { request } from "./api.js";
import { h, button, confirmAction, empty, formatTime, toast } from "./ui.js";
import { check, checked, field, hint, line, pick, workSheet } from "./shared.js";
import { diffView, grid, input, labels, lookup, meaning, pager, secondary, status, timeText } from "./work-parts.js";

const url = "/api/work/requests";
const open = ["approved", "executing", "rolling_back"];
const abnormal = ["partial", "outcome_unknown", "rollback_failed"];
const sources = { service: "应用密钥", oauth: "OAuth", connector: "出站连接器", panel: "本机面板" };
const scope = (row, names) => (row.servers || row.server_ids).map((id) => lookup(names, id)).join("、");
function impact(rows) {
  const sum = (field) => rows.reduce((total, row) => total + row[field], 0);
  const servers = new Set(rows.flatMap((row) => row.server_ids));
  return (
    rows.length +
    " 份申请，" +
    servers.size +
    " 台服务器，" +
    sum("path_count") +
    " 条线路，" +
    sum("actions") +
    " 个规则动作"
  );
}

export function openRequests(work) {
  const { names, view, signal, run } = work;
  let revision = 0,
    timer,
    current = 0;
  const search = input("搜索记录编号", "", "搜索记录编号", { type: "search", maxlength: 32 });
  const states = [
    ["pending", "待审批"],
    ["running", "执行中"],
    ["attention", "待核对"],
    ["history", "历史记录"],
    ["", "全部状态"],
  ];
  const state = pick(
    "处理状态",
    states.concat(
      Object.keys(labels)
        .slice(1, 14)
        .map((k) => [k, labels[k]]),
    ),
    work.reviewing ? "pending" : "",
  );
  const app = pick("来源应用", [["", "全部应用"]], "");
  const server = pick("涉及服务器", [["", "全部服务器"], ...names.map((n) => [n.id, n.name])], "");
  const from = input("提交起始日", "", "", { type: "date" });
  const to = input("提交截止日", "", "", { type: "date" });
  const count = h("strong", { "aria-live": "polite" });
  const rows = h("div", { class: "work-requests" });
  const batch = secondary("批量审阅", () => inspect(work, checked(rows)), "batch");
  const all = check("本页待审批", "current");
  const foot = line();
  const columns = grid(app, server, field("起始日（UTC）", from), field("截止日（UTC）", to));
  columns.classList.add("work-filters");
  function update() {
    const n = checked(rows).length;
    const size = rows.querySelectorAll("input").length;
    batch.disabled = !n;
    batch.textContent = n ? "审阅所选 " + n + " 份" : "批量审阅";
    all.hidden = batch.hidden = !size;
    all.firstChild.checked = n > 0 && n === size;
    all.firstChild.indeterminate = n > 0 && n < size;
  }
  all.onchange = () => {
    for (const el of rows.querySelectorAll("input")) el.checked = all.firstChild.checked;
    update();
  };
  rows.onchange = update;
  const load = (offset) =>
    run(async () => {
      const token = ++revision;
      const q = new URLSearchParams({
        status: state.value,
        app_id: app.value,
        server_id: server.value,
        search: search.value.trim(),
        from: from.value,
        to: to.value,
        offset,
        limit: 25,
      });
      const data = await request(url + "?" + q, "GET", undefined, signal);
      if (token !== revision || signal.aborted) return;
      current = offset;
      work.refreshRequests = () => !signal.aborted && load(current);
      work.updateApproval(data);
      state.querySelector('[value="pending"]').hidden = !work.reviewing;
      if (!work.reviewing && state.value === "pending") {
        state.value = "";
        return load(0);
      }
      count.textContent = work.reviewing ? "待审批 " + data.pending : "";
      count.hidden = !work.reviewing;
      const selected = app.value;
      if (selected && !data.apps[selected]) data.apps[selected] = selected;
      app.replaceChildren(
        h("option", { value: "" }, "全部应用"),
        ...Object.entries(data.apps).map(([id, name]) => h("option", { value: id, selected: selected === id }, name)),
      );
      rows.classList.toggle("group", !!data.items.length);
      rows.replaceChildren(
        ...data.items.map((row) =>
          h(
            "div",
            { class: "work-request" },
            row.status === "pending" &&
              h(
                "label",
                { class: "check" },
                h("input", { type: "checkbox", value: row.id, "aria-label": "选择申请 " + row.id }),
              ),
            h(
              "button",
              { class: "work-request-open", type: "button", onclick: () => work.inspect(row.id) },
              h(
                "span",
                {},
                h("strong", {}, data.apps[row.app_id] || row.app_id),
                hint(sources[row.source], " · ", timeText(row.created_at)),
              ),
              h("span", {}, h("bdi", {}, row.id), hint(scope(row, names))),
              h(
                "span",
                {},
                row.path_count + " 条线路 · " + row.actions + " 个动作",
                row.status === "pending"
                  ? hint("截止 ", timeText(row.expires_at))
                  : hint(row.code ? meaning(row.code) : timeText(row.updated_at)),
              ),
              status(row.status),
            ),
          ),
        ),
      );
      if (!data.items.length) rows.append(empty("batch", "没有匹配的记录", "可更改状态或筛选条件查看其他记录。"));
      update();
      pager(foot, data, load);
    });
  search.oninput = () => {
    clearTimeout(timer);
    timer = setTimeout(() => load(0), 250);
  };
  for (const control of [state, server, app, from, to]) control.onchange = () => load(0);
  signal.addEventListener("abort", () => clearTimeout(timer), { once: true });
  view.replaceChildren(
    h("div", { class: "work-search" }, search, state),
    h("details", { class: "work-help" }, h("summary", {}, "按应用、服务器和日期筛选"), columns),
    line(count, all, batch),
    rows,
    foot,
  );
  update();
  load(0);
}

export function inspect(work, ids) {
  if (!ids.length) return;
  const w = workSheet(ids.length === 1 ? "变更详情" : "批量审阅", "work-plan");
  const reason = input("处理意见", "", "拒绝或人工归档时必填", { maxlength: 240 });
  let timer,
    rounds = 0,
    changed = false;
  w.dlg.addEventListener(
    "close",
    () => {
      clearTimeout(timer);
      if (work.signal.aborted) return;
      if (changed) work.refreshRequests?.();
      if (changed && !work.refreshRequests) work.reload();
    },
    { once: true },
  );
  function refresh() {
    clearTimeout(timer);
    w.run(async () => {
      w.loading();
      // Bound simultaneous device checks even for a full page of requests.
      const jobs = [];
      for (let i = 0; i < ids.length; i += 2) {
        jobs.push(
          ...(await Promise.all(
            ids.slice(i, i + 2).map((id) => request(url + "/" + id + "?verify=1", "GET", undefined, w.signal)),
          )),
        );
      }
      if (!w.dlg.open) return;
      draw(jobs);
    });
  }
  function draw(jobs) {
    const total = impact(jobs);
    const first = jobs[0];
    const reviewing = jobs.every((j) => j.can_reject);
    const approve = jobs.every((j) => j.can_review);
    const recovery = work.ctx.owner && jobs.length === 1 && abnormal.includes(first.status);
    const running = jobs.some((j) => open.includes(j.status));
    const cards = jobs.map((j) =>
      h(
        "section",
        { class: "work-job" },
        line(h("strong", {}, sources[j.source] || j.source, " · ", j.app_id), status(j.status)),
        hint("申请 ", j.id, " · 租户 ", j.tenant, " · 发起身份 ", j.subject),
        hint("提交 ", formatTime(j.created_at), " · ", scope(j, work.names)),
        j.status === "pending" &&
          hint(
            "截止 ",
            formatTime(j.expires_at),
            j.reserved_until && " · 端口预留至 ",
            j.reserved_until && timeText(j.reserved_until),
          ),
        j.reviewer && hint("审批人 ", j.reviewer, " · ", timeText(j.decided_at)),
        j.review_note && hint("处理意见 ", j.review_note),
        !j.authorized && j.status === "pending" && h("p", { class: "work-danger" }, "原授权失效，不能批准"),
        !j.can_reject && j.status === "pending" && hint("请由其他具备权限的审批人处理。"),
        (j.code || j.conflict) &&
          h("p", { class: "caution" }, meaning(j.conflict || j.code), " · ", j.conflict || j.code),
        diffView(j, work.names),
      ),
    );
    w.body.replaceChildren(h("h3", {}, total), ...cards);
    if (reviewing || recovery) w.body.append(field("处理意见", reason, "请勿填写密码、密钥或其他敏感信息。"));
    if (reviewing) {
      const review = (decision, label) => {
        const allow = decision === "approve";
        const control = button(
          label,
          null,
          () =>
            w.run(
              async () => {
                if (!allow && !reason.value.trim()) throw new Error("请填写拒绝原因。");
                const risky = jobs.some((j) =>
                  j.steps.some((s) => s.changes.some((c) => ["delete", "disable"].includes(c.action))),
                );
                if (
                  !(await confirmAction(
                    label + "所选申请？",
                    total + "。" + (allow ? "再次校验每份申请，通过后将开始执行。" : "这些申请将终止。"),
                    label,
                    !allow || risky,
                  ))
                )
                  return;
                const result = await request("/api/work/review", "POST", {
                  items: jobs.map((j) => ({ id: j.id, revision: j.revision })),
                  decision,
                  reason: reason.value.trim(),
                  confirm: true,
                  actions: jobs.reduce((n, j) => n + j.actions, 0),
                  path_count: jobs.reduce((n, j) => n + j.path_count, 0),
                });
                const failures = result.items.filter((j) => j.error || j.status === "conflict");
                changed = true;
                toast(
                  failures.length
                    ? failures.length + " 份未通过，请查看原因。"
                    : (allow ? "已批准" : "已拒绝") + " " + result.items.length + " 份申请",
                  failures.length ? "warning" : "success",
                );
                rounds = 0;
                reason.value = "";
                w.actions();
                timer = setTimeout(refresh, 100);
              },
              control,
              true,
            ),
          allow ? "primary" : "secondary",
        );
        return control;
      };
      w.actions(review("reject", "拒绝"), approve && review("approve", "批准"));
    } else if (recovery) {
      const actions = [
        ["verify", "重新核对", "仅查询原步骤的回执和配置，不重发未知操作。"],
        ["continue", "继续执行", "重新校验授权和已完成步骤，然后继续执行尚未发送的变更。"],
        ["rollback", "补偿回滚", "只还原仍与本次执行结果一致且可以撤销的步骤。"],
        ["archive", "人工归档", "请先逐台核对配置并填写结果。归档将释放保护，不会改变实际转发。"],
      ];
      const controls = actions.map(([action, title, help]) => {
        const b = button(
          title,
          null,
          () =>
            w.run(
              async () => {
                if (action === "archive" && !reason.value.trim()) throw new Error("请填写人工核对的结果。");
                if (!(await confirmAction(title + "？", help, title, action !== "verify"))) return;
                await request(
                  url + "/" + first.id + "/recover",
                  "POST",
                  { action, confirm: true, reason: reason.value.trim() },
                  undefined,
                  first.revision,
                );
                changed = true;
                rounds = 0;
                timer = setTimeout(refresh, 100);
              },
              b,
              true,
            ),
          action === "archive" ? "link remove" : "secondary",
        );
        return b;
      });
      w.body.append(hint("先核对设备回执。结果未知的步骤不会自动重发。"), line(...controls));
      w.actions();
    } else {
      w.actions(secondary("重新读取", refresh, "reload"));
      if (running) {
        changed = true;
        if (++rounds <= 8) timer = setTimeout(refresh, Math.min(12000, rounds * 1600));
      }
    }
  }
  refresh();
}

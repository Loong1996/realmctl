import { request } from "./api.js";
import { icon } from "./icons.js";
import { h, button, confirmAction, iconButton, empty, segment, errorLine, showError, toast } from "./ui.js";
import { check, hint, line, workSheet, markedLocal } from "./shared.js";
import { address } from "./ports.js";
import { input, status, lookup, pager, timeText, meaning, ribbon, protocol, secondary } from "./work-parts.js";
import { openPath, bulkPaths, preview, clearDrafts } from "./work-editor.js";
import { openRequests, inspect } from "./work-review.js";
import { resources } from "./work-resources.js";
import { showApps } from "./integrations.js";

export { clearDrafts };

function healthStatus(check) {
  if (
    check.status === "unknown" &&
    ["not_checked", "listener_unverified", "sync_pending", "sample_expired", "probe_unavailable"].includes(check.code)
  )
    return status(check.code);
  return status(check.status);
}

export function workPage(ctx) {
  const tabs = [
    ...(ctx.admin ? [["paths", "线路列表", "route"]] : []),
    ["review", ctx.admin ? "执行记录" : "变更审批", "batch"],
    ...(ctx.owner ? [["capacity", "高级设置", "settings"]] : []),
  ];
  const toolbar = h("div", { class: "tools" }),
    view = h("section", { class: "work-content" });
  const failure = errorLine();
  const names = [{ id: "local", name: markedLocal(ctx.data.local_name) }, ...(ctx.data.servers || [])];
  const work = {
    ctx,
    names,
    view,
    toolbar,
    reviewing: !ctx.admin,
    inspect: (id) => inspect(work, [id]),
    showApps: () => showApps(ctx),
  };
  let current = tabs[0][0],
    session;
  function select(key) {
    current = key;
    session?.abort();
    session = new AbortController();
    work.signal = session.signal;
    work.refreshRequests = null;
    const signal = work.signal;
    const draw = { paths, review: openRequests, capacity: resources }[key];
    toolbar.replaceChildren(iconButton("刷新当前页面", "reload", () => select(key), "glass"));
    failure.textContent = "";
    view.replaceChildren(hint("正在读取…"));
    work.run = async (fn) => {
      if (signal.aborted) return;
      failure.textContent = "";
      try {
        await fn(signal);
      } catch (e) {
        if (!signal.aborted) showError(failure, meaning(e.message));
      }
    };
    work.reload = () => select(current);
    work.run(() => draw(work));
    if (key !== "review") refreshApproval();
  }
  const choices = segment("管理功能", tabs, current, select, "work-tabs");
  // A change log remains available for recovery even when there are no
  // approvals. Only ask for the local queue, never for fleet snapshots.
  let statusVersion = 0;
  work.updateApproval = (data) => {
    if (ctx.signal.aborted || !ctx.admin) return;
    ++statusVersion;
    work.reviewing = data.review_enabled !== false || data.pending > 0;
    const item = choices.querySelector('[value="review"]');
    const text = work.reviewing ? "变更审批" : "执行记录";
    item.title = text;
    item.setAttribute("aria-label", text);
    item.querySelector("span").textContent = data.pending ? text + " (" + data.pending + ")" : text;
  };
  async function refreshApproval() {
    if (!ctx.admin || ctx.signal.aborted) return;
    const version = ++statusVersion;
    try {
      const data = await request("/api/work/requests?status=pending&limit=1", "GET", undefined, ctx.signal);
      if (version === statusVersion) work.updateApproval(data);
    } catch {
      /* Execution history remains available on a temporary read failure. */
    }
  }
  ctx.onAppsClosed = () => {
    if (ctx.signal.aborted) return;
    if (current === "review") select("review");
    else refreshApproval();
  };
  window.addEventListener("focus", refreshApproval, { signal: ctx.signal });
  ctx.signal.addEventListener("abort", () => session?.abort(), { once: true });
  ctx.main.append(
    h(
      "header",
      { class: "toolbar" },
      h("a", { href: "#/fleet", class: "work-back icon-btn glass", "aria-label": "返回全局总览" }, icon("next", 20)),
      h("h1", {}, "线路管理"),
      toolbar,
    ),
    h(
      "div",
      { class: "view" },
      tabs.length > 1 && choices,
      failure,
      view,
      h(
        "footer",
        { class: "fleet-foot" },
        h("a", { href: "#/fleet" }, "返回全局总览"),
        ctx.owner && button("应用接入", "code", work.showApps, "link"),
        button("退出登录", "logout", ctx.signOut, "link"),
      ),
    ),
  );
  select(current);
}

function paths(work) {
  const { names, view, toolbar, run, signal, ctx } = work;
  const search = input("搜索线路", "", "线路、分组、入口或 ID", { type: "search" });
  const rows = h("div", { class: "group work-paths" });
  const foot = line(),
    related = line(),
    controls = line();
  const all = check("当前页可编辑线路", "all");
  const picked = new Set();
  let relation,
    choosing = false;
  const startPicking = button(
    "选择线路",
    "batch",
    () => {
      choosing = true;
      draw();
    },
    "link",
  );
  const leave = secondary("取消选择", () => {
    choosing = false;
    picked.clear();
    draw();
  });
  const apply = button(
    "批量修改",
    null,
    () =>
      bulkPaths(
        work,
        visible.filter((p) => picked.has(p.id)),
      ),
    "primary",
  );
  function syncSelection() {
    const size = visible.filter((p) => p.app_id === "local-management").length;
    startPicking.hidden = !size;
    apply.disabled = !picked.size;
    apply.textContent = picked.size ? "修改所选 " + picked.size + " 条" : "批量修改";
    all.firstChild.checked = !!picked.size && picked.size === size;
    all.firstChild.indeterminate = !!picked.size && picked.size < size;
  }
  all.onchange = () => {
    picked.clear();
    if (all.firstChild.checked) for (const p of visible) if (p.app_id === "local-management") picked.add(p.id);
    draw();
  };
  work.related = (ref) => {
    relation = ref;
    search.value = "";
    if (ref)
      related.replaceChildren(
        hint("引用 ", lookup(names, ref.server_id), " 规则 ", ref.rule_id, " 的线路"),
        button("清除筛选", null, () => work.related(null), "link"),
      );
    else related.replaceChildren();
    load(0);
  };
  let revision = 0,
    timer,
    offset = 0,
    visible = [];
  const edit = (path) => openPath(work, path);
  const scan = button(
    "检测本页",
    "sync",
    () =>
      run(async () => {
        scan.disabled = true;
        try {
          await request("/api/work/health", "POST", { path_ids: visible.map((row) => row.id) }, signal);
          toast("已提交 " + visible.length + " 条线路，稍后自动刷新检测结果。");
          clearTimeout(timer);
          timer = setTimeout(() => load(offset), 3500);
        } finally {
          scan.disabled = !visible.length;
        }
      }),
    "secondary",
  );
  const load = (start) =>
    run(async () => {
      const rev = ++revision;
      const query = new URLSearchParams({ search: search.value.trim(), limit: 25, offset: start });
      if (relation) {
        query.set("server_id", relation.server_id);
        query.set("rule_id", relation.rule_id);
      }
      const page = await request("/api/work/paths?" + query, "GET", undefined, signal);
      if (signal.aborted || rev !== revision) return;
      offset = start;
      visible = page.items;
      scan.disabled = !visible.length;
      choosing = false;
      picked.clear();
      pager(foot, page, load);
      draw();
    });
  function draw() {
    controls.replaceChildren(...(choosing ? [all, apply, leave] : [startPicking]));
    syncSelection();
    scan.hidden = !visible.length;
    rows.classList.toggle("group", !!visible.length);
    rows.replaceChildren(
      ...visible.map((p) => {
        const check = p.health;
        const selectable = choosing && p.app_id === "local-management";
        const mark =
          selectable && h("span", { class: "work-tick", "aria-hidden": true }, picked.has(p.id) && icon("check", 15));
        const click = !choosing
          ? () => details(work, p, () => load(offset))
          : (e) => {
              if (picked.has(p.id)) picked.delete(p.id);
              else picked.add(p.id);
              e.currentTarget.setAttribute("aria-pressed", String(picked.has(p.id)));
              mark.replaceChildren(...(picked.has(p.id) ? [icon("check", 15)] : []));
              syncSelection();
            };
        return h(
          "button",
          {
            type: "button",
            class: "work-line",
            onclick: click,
            disabled: choosing && !selectable,
            "aria-pressed": selectable ? String(picked.has(p.id)) : undefined,
          },
          h(
            "span",
            { class: "work-name" },
            h("strong", {}, p.name),
            h("bdi", {}, address(p.client_host, p.client_port)),
            hint([p.group, p.priority !== 10 && "优先级 " + p.priority, protocol(p)].filter(Boolean).join(" · ")),
          ),
          ribbon(p, names, ["down", "drift", "degraded"].includes(check.status) && check.failed_hop),
          h(
            "span",
            { class: "work-state" },
            healthStatus(check),
            check.code !== "not_checked" &&
              hint(check.latency_ms > 0 ? check.latency_ms + " ms" : timeText(check.checked_at)),
          ),
          choosing ? mark : icon("next", 16),
        );
      }),
    );
    if (!visible.length)
      rows.append(
        empty(
          "route",
          search.value ? "没有匹配的线路" : "还没有线路",
          search.value ? "试试其他名称或入口。" : "选择入口服务器，按需添加中转，再填写落地地址和端口。",
          !search.value && secondary("创建第一条线路", () => edit(null), "plus"),
        ),
      );
  }
  search.oninput = () => {
    clearTimeout(timer);
    timer = setTimeout(() => load(0), 250);
  };
  signal.addEventListener("abort", () => clearTimeout(timer), { once: true });
  toolbar.append(button("新建线路", "plus", () => edit(null), "primary"));
  view.replaceChildren(
    h("div", { class: "work-search" }, search, scan, ctx.owner && secondary("服务器管理", ctx.servers, "server")),
    related,
    rows,
    h("div", { class: "work-list-footer" }, foot, controls),
  );
  load(0);
}

function details(work, path, refresh) {
  const w = workSheet(path.name, "work-path-detail");
  const info = h("section", { class: "work-samples" });
  let timer,
    filtering = false;
  const load = async () => {
    const data = await request("/api/work/health?id=" + path.id, "GET", undefined, w.signal);
    const v = data.current;
    data.history ||= [];
    info.replaceChildren(
      line(h("h3", {}, "线路健康"), healthStatus(v)),
      v.code === "not_checked"
        ? hint("点立即检测可核对监听状态和已允许的 TCP 连接。")
        : hint(v.failed_hop ? "第 " + v.failed_hop + " 跳 · " : "", meaning(v.code), " · ", timeText(v.checked_at)),
      h(
        "div",
        { class: "group work-reading" },
        line(h("strong", {}, "入口 TCP"), meaning(v.entry_tcp || "unverified")),
        line(h("strong", {}, "端到端 HTTPS"), meaning(v.end_to_end || "unverified")),
        line(h("strong", {}, "UDP"), meaning(v.udp)),
        line(h("strong", {}, "连续成功 / 失败"), v.consecutive_successes + " / " + v.consecutive_failures),
        line(h("strong", {}, "最近成功"), timeText(v.last_success)),
      ),
      ...(v.hops || []).map((hop) =>
        line(
          h("strong", {}, "第 " + hop.hop + " 跳"),
          hint(meaning(hop.listen), " · 下一跳 ", meaning(hop.target)),
          hop.latency_ms + " ms",
        ),
      ),
      h(
        "details",
        { class: "work-help" },
        h("summary", {}, "最近检测 " + data.history.length + " 次"),
        data.history.map((x) => line(timeText(x.checked_at), status(x.status), hint(meaning(x.code)))),
      ),
    );
  };
  const check = button(
    "立即检测",
    "sync",
    () =>
      w.run(
        async () => {
          await request("/api/work/health", "POST", { path_ids: [path.id] });
          toast("检测已加入队列");
          clearTimeout(timer);
          timer = setTimeout(() => w.run(load), 2500);
        },
        check,
        true,
      ),
    "secondary",
  );
  const remove = (action) =>
    preview(work, { paths: [{ id: path.id, action }] }, () => {
      w.dlg.close();
      refresh();
    });
  const refs = h(
    "section",
    { class: "group work-reading" },
    path.references.map((ref, i) =>
      h(
        "div",
        {},
        line(h("strong", {}, lookup(work.names, ref.server_id)), hint(ref.managed ? "线路托管" : "复用规则")),
        hint(
          "监听 ",
          address(path.hops[i].listen_addr, path.hops[i].listen_port),
          " → ",
          address(path.hops[i].remote_host, path.hops[i].remote_port),
        ),
        hint("规则 ", ref.rule_id, " · ", ref.count, " 条线路引用"),
        ref.count > 1 &&
          line(
            hint(ref.names.join("、"), ref.count > ref.names.length && "…"),
            button(
              "查看引用线路",
              null,
              () => {
                filtering = true;
                w.dlg.close();
                work.related(ref);
              },
              "link",
            ),
          ),
      ),
    ),
  );
  const mayEdit = path.app_id === "local-management";
  const release = button(
    "解除失效绑定",
    "disconnect",
    () =>
      w.run(
        async () => {
          if (
            !(await confirmAction(
              "解除已撤销应用的线路绑定？",
              "保留全部实际转发和原规则归属，只移除「" + path.name + "」及关联测试点。此操作无法撤销。",
              "解除绑定",
            ))
          )
            return;
          await request(
            "/api/work/paths/" + path.id + "/detach",
            "POST",
            { app_id: path.app_id, confirm: true },
            undefined,
            path.revision,
          );
          toast("已解除绑定，保留实际转发");
          w.dlg.close();
        },
        release,
        true,
      ),
    "link remove",
  );
  w.body.replaceChildren(
    ribbon(path, work.names),
    hint("客户端 ", address(path.client_host, path.client_port), " · ", protocol(path)),
    hint(
      "线路 ID ",
      path.id,
      " · 归属 ",
      path.app_name || path.app_id,
      path.external_id && " · 外部 ID " + path.external_id,
    ),
    refs,
    info,
    mayEdit
      ? line(
          button("解除绑定", null, () => remove("detach"), "link"),
          button("删除线路", "trash", () => remove("delete"), "link remove"),
        )
      : path.revoked && work.ctx.owner
        ? line(hint("原应用已撤销，真实转发仍由设备维护。"), release)
        : hint("应用创建的线路请在来源应用中编辑，避免绕过该应用的授权与审批。"),
  );
  w.actions(
    check,
    mayEdit &&
      button(
        "编辑线路",
        "edit",
        () => {
          w.dlg.close();
          openPath(work, path);
        },
        "primary",
      ),
  );
  w.dlg.addEventListener(
    "close",
    () => {
      clearTimeout(timer);
      if (!filtering) refresh();
    },
    { once: true },
  );
  w.run(load);
}

import { request } from "./api.js";
import { h, button, confirmAction, toast } from "./ui.js";
import { bytes, check, field, hint, line, workSheet } from "./shared.js";
import { grid, input, lookup, meaning, numeric, pager, secondary, timeText } from "./work-parts.js";
import { points } from "./work-points.js";

const sections = [
  [
    "未完成申请",
    [
      ["pending_per_app", "单应用", 1, 512],
      ["pending_per_tenant", "单租户", 1, 1024],
      ["pending", "全局", 1, 2048],
      ["active_bytes", "未完成总量（B）", 1024, 128 << 20],
      ["pending_seconds", "申请有效期（秒）", 60, 604800],
      ["recovery", "异常保护名额", 1, 128],
    ],
  ],
  [
    "单份申请",
    [
      ["paths_per_request", "线路数", 1, 50],
      ["actions_per_request", "动作数", 1, 128],
      ["servers_per_request", "设备数", 1, 32],
      ["body_bytes", "请求体（B）", 1024, 262144],
    ],
  ],
  [
    "历史保留",
    [
      ["history_per_app", "单应用条数", 1, 5000],
      ["history", "全局条数", 1, 10000],
      ["history_days", "天数", 1, 365],
      ["history_bytes", "容量（B）", 1024, 256 << 20],
    ],
  ],
  [
    "端口预留",
    [
      ["reservation_seconds", "时长（秒，0 关闭）", 0, 3600],
      ["reservations_per_app", "单应用预留", 1, 1024],
      ["reservations_per_server", "单设备", 1, 4096],
      ["reservations", "全局预留", 1, 8192],
    ],
  ],
  [
    "提交频率",
    [
      ["submissions_per_minute", "单应用每分钟权重", 1, 360],
      ["burst", "突发权重", 1, 60],
      ["new_per_hour", "每小时新增", 1, 1000],
      ["app_concurrency", "单应用并发", 1, 12],
      ["global_writers", "全局并发", 1, 32],
    ],
  ],
  [
    "线路检测",
    [
      ["check_seconds", "间隔（秒）", 30, 86400],
      ["timeout_ms", "超时（毫秒）", 200, 10000],
      ["check_concurrency", "检测并发", 1, 12],
      ["check_queue", "检测队列", 1, 512],
      ["failure_threshold", "连续失败阈值", 1, 10],
      ["recovery_threshold", "连续恢复阈值", 1, 10],
      ["samples_per_path", "每条线路的历史样本", 1, 100],
    ],
  ],
];
function editLimits(work, data) {
  const w = workSheet("容量与检测设置", "work-settings");
  const vals = {};
  const auto = check("后台自动检测线路", "on", data.limits.auto_health);
  const form = h(
    "form",
    { class: "work-form", onsubmit: (e) => e.preventDefault() },
    auto,
    hint("自动检测在没有浏览器访问时仍会运行，只探测资料中明确授权的目标。"),
    sections.map(([title, items]) =>
      h(
        "section",
        {},
        h("h3", {}, title),
        grid(
          ...items.map(([key, label, min, max]) => {
            vals[key] = numeric(label, data.limits[key], min, max);
            return field(label, vals[key], min + "–" + max);
          }),
        ),
      ),
    ),
  );
  w.body.replaceChildren(form);
  const save = button(
    "更新设置",
    "check",
    () =>
      w.run(
        async () => {
          if (!form.reportValidity()) return;
          const values = { ...data.limits, auto_health: auto.firstChild.checked };
          for (const [key, control] of Object.entries(vals)) values[key] = +control.value;
          const changed = Object.keys(values).filter((key) => data.limits[key] !== values[key]);
          if (!changed.length) {
            w.dlg.close();
            return;
          }
          if (
            !(await confirmAction(
              "应用 " + changed.length + " 项设置？",
              "降低保留期限或容量可能永久清除较早的已结束记录。未完成和待核对的任务受保护。",
              "应用设置",
            ))
          )
            return;
          await request("/api/work/limits", "PUT", values, undefined, data.revision);
          w.dlg.close();
          toast("已更新容量与检测设置");
          work.reload();
        },
        save,
        true,
      ),
    "primary",
  );
  w.actions(save);
}

function meter(title, value, max, format = String) {
  return h(
    "div",
    { class: "work-meter" },
    line(h("strong", {}, title), h("span", {}, format(value), " / ", format(max))),
    h("meter", {
      min: 0,
      max,
      value: Math.min(value, max),
      low: 0.65 * max,
      high: 0.9 * max,
      optimum: 0,
      "aria-label": title,
    }),
  );
}
const record = (label, value) => line(h("strong", {}, label), h("span", {}, value));
export async function resources(work) {
  const { signal, view, toolbar, run } = work;
  const data = await request("/api/work/resources", "GET", undefined, signal);
  if (signal.aborted) return;
  const { limits: l, usage: u, storage: s, calls, health: c } = data;
  const warn = [
    !data.store_ok && "线路存储异常，已限制写入。",
    c.storage_error && "检测结果未能持久化。",
    s.warning,
    s.traffic_oversize && "流量记录超限，需备份并核对原文件。",
    s.incomplete && "部分数据无法统计。",
    u.cleanup.failed && "上次清理失败，请检查可用空间和目录权限。",
  ].filter(Boolean);
  const exportData = secondary(
    "导出历史",
    () =>
      run(async () => {
        exportData.disabled = true;
        try {
          const file = await request("/api/work/export", "GET", undefined, signal, undefined, { file: true });
          const url = URL.createObjectURL(file);
          const a = h("a", { href: url, download: "realmctl-history.jsonl", hidden: true });
          view.append(a);
          a.click();
          a.remove();
          setTimeout(() => URL.revokeObjectURL(url), 10000);
          toast("已导出已结束记录，请妥善保管业务信息。");
        } finally {
          exportData.disabled = false;
        }
      }),
    "download",
  );
  const clean = (history) => {
    const action = history ? "清空历史" : "清理过期数据";
    const b = button(
      action,
      null,
      () =>
        run(async () => {
          b.disabled = true;
          try {
            if (
              !(await confirmAction(
                action + "？",
                (history ? "将永久清除所有已结束申请的详情，建议先导出。" : "将处理过期申请和超限历史。") +
                  "不会删除真实规则、执行中任务、待核对任务或有效的幂等保护。",
                action,
                history,
              ))
            )
              return;
            const result = await request("/api/work/cleanup", "POST", { history, confirm: true });
            toast("清理 " + result.removed + " 条，释放 " + bytes(result.freed_bytes));
            work.reload();
          } finally {
            b.disabled = false;
          }
        }),
      history ? "link remove" : "secondary",
    );
    return b;
  };
  const apps = [...new Set([...Object.keys(calls), ...Object.keys(u.pending_by_app)])].sort();
  const dashboard = h(
    "div",
    { class: "work-capacity" },
    warn.length > 0 && h("p", { class: "caution" }, warn.join(" ")),
    h(
      "div",
      { class: "work-pair" },
      h(
        "section",
        {},
        h("h2", {}, "任务与队列"),
        h(
          "div",
          { class: "group work-reading" },
          meter("未完成", u.pending, l.pending),
          meter("含回执预留", u.projected_bytes, l.active_bytes, (v) => bytes(v)),
          record("未完成实际占用", bytes(u.pending_bytes)),
          meter("异常待核对", u.unresolved, l.recovery),
          meter("预留端口", u.reservations, l.reservations),
          record("待审批 / 正在执行", u.waiting + " / " + u.executing),
          record("提交并发", data.submitting + " / " + l.global_writers),
          record("过期 / 重复", u.expired + " / " + u.duplicates),
          record("已保护的幂等键", u.protected_keys),
          record("精简回执", bytes(u.receipt_bytes)),
        ),
        hint("过期与重复按本次管理进程累计。"),
      ),
      h(
        "section",
        {},
        h("h2", {}, "磁盘与记录"),
        h(
          "div",
          { class: "group work-reading" },
          meter("历史申请", u.history, l.history),
          meter("申请历史用量", u.history_bytes, l.history_bytes, (v) => bytes(v)),
          meter("运行日志", s.log_bytes, s.log_limit, (v) => bytes(v)),
          meter("配置快照", s.history_bytes, s.history_limit, (v) => bytes(v)),
          meter("流量记录", s.traffic_bytes, s.traffic_limit, (v) => bytes(v)),
          record("应用审计", bytes(s.audit_bytes)),
          record("缓存 / 旧日志", bytes(s.cache_bytes) + " / " + bytes(s.legacy_bytes)),
          record("线路资料 / 检测", bytes(s.catalog_bytes) + " / " + bytes(s.health_bytes)),
          record("磁盘剩余", bytes(s.free_bytes)),
        ),
        hint("统计范围为服务数据目录中的已知文件。"),
      ),
    ),
    h(
      "section",
      {},
      line(
        h("h2", {}, "单机回执"),
        secondary("核对回执", () => receipts(work), "history"),
      ),
      hint(
        "原单机接口尚有 ",
        data.direct_unresolved,
        " 份操作需要核对。线路任务请在" + (work.reviewing ? "「变更审批」" : "「执行记录」") + "查看。",
      ),
    ),
    h(
      "section",
      {},
      line(h("h2", {}, "应用使用情况"), secondary("管理授权", work.showApps, "shield")),
      hint("按应用 ID 列出未完成申请，以及本次进程记录的调用、限流与拒绝。"),
      h(
        "div",
        { class: "group work-reading" },
        apps.length
          ? apps.map((id) => {
              const n = calls[id] || {};
              return h(
                "div",
                { class: "work-calls" },
                h("bdi", {}, id),
                hint("未完成 ", u.pending_by_app[id] || 0, " / ", l.pending_per_app),
                hint("调用 ", n.calls || 0, " · 限流 ", n.limited || 0, " · 拒绝 ", n.denied || 0),
              );
            })
          : hint("暂无应用活动"),
      ),
    ),
    h(
      "section",
      {},
      line(h("h2", {}, "检测任务"), secondary("测试点", points, "globe")),
      h(
        "div",
        { class: "group work-reading" },
        record("自动检测", l.auto_health ? "每 " + l.check_seconds + " 秒" : "关闭"),
        record("检测并发", c.running + " / " + l.check_concurrency),
        record("检测队列", c.queued + " / " + l.check_queue),
        record("已采样 / 登记线路", c.paths + " / " + data.paths),
      ),
    ),
    h(
      "section",
      {},
      h("h2", {}, "历史维护"),
      hint("最近清理 ", timeText(u.cleanup.at), " · 释放 ", bytes(u.cleanup.freed_bytes)),
      line(exportData, clean(false), clean(true)),
    ),
  );
  toolbar.append(secondary("调整设置", () => editLimits(work, data), "settings"));
  view.replaceChildren(dashboard);
}

function receipts(work) {
  const w = workSheet("核对单机回执");
  const url = "/api/work/receipts";
  const load = (offset) =>
    w.run(async () => {
      w.loading();
      const page = await request(url + "?offset=" + offset, "GET", undefined, w.signal);
      const foot = line();
      const items = page.items.map((row) => {
        const action = (mode, label) =>
          button(
            label,
            null,
            (e) =>
              w.run(
                async () => {
                  const archive = mode === "archive";
                  if (archive && !reason.value.trim()) throw new Error("请先填写人工核对结果。");
                  if (
                    !(await confirmAction(
                      label + "？",
                      archive
                        ? "归档仅记录人工结论并解除保护，不会撤销实际配置。"
                        : "仅查原设备回执和当前配置，不会再次下发规则。",
                      label,
                      archive,
                    ))
                  )
                    return;
                  await request(
                    url + "/" + row.operation_id,
                    "POST",
                    { action: mode, confirm: true, reason: reason.value.trim() },
                    undefined,
                    row.receipt_version,
                  );
                  toast("已处理单机回执");
                  w.dlg.close();
                  work.reload();
                },
                e.currentTarget,
                true,
              ),
            mode === "archive" ? "link remove" : "secondary",
          );
        const reason = input("核对意见 " + row.operation_id, "", "人工归档时必填", { maxlength: 240 });
        return h(
          "section",
          { class: "work-hop group" },
          line(h("strong", {}, lookup(work.names, row.server_id)), meaning(row.action), hint(timeText(row.created_at))),
          hint("应用 ", row.app_id),
          hint("操作 ", row.operation_id),
          row.rule_ids?.length > 0 && hint("规则 ", row.rule_ids.join("、")),
          field("核对意见", reason),
          line(action("verify", "查原始回执"), action("archive", "人工归档")),
        );
      });
      w.body.replaceChildren(
        hint(
          page.total
            ? "旧单机接口的结果未知或长时间未确认的回执。优先查原始回执，再与设备的实际配置核对。"
            : "没有需要核对的单机回执。",
        ),
        ...items,
        foot,
      );
      pager(foot, page, load);
    });
  load(0);
}

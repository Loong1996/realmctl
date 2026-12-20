import { request } from "./api.js";
import { icon } from "./icons.js";
import { button, confirmAction, h } from "./ui.js";
import { bytes, hint, workSheet } from "./shared.js";

function storageReport(disk) {
  if (!disk) return null;
  const entries = [
    ["运行日志", bytes(disk.log_bytes) + " / " + bytes(disk.log_limit)],
    ["流量记录", bytes(disk.traffic_bytes) + (disk.traffic_limit ? " / " + bytes(disk.traffic_limit) : "")],
    ["配置历史 · " + disk.history_count + " 份", bytes(disk.history_bytes)],
    ["应用审计", bytes(disk.audit_bytes) + " / 约 " + bytes(2 * (disk.audit_rotation_bytes || 2097152))],
    ["配置与告警", bytes(disk.state_bytes)],
    ...(disk.workflow_bytes === undefined ? [] : [["线路资料", bytes(disk.catalog_bytes)], ["申请与操作回执", bytes(disk.workflow_bytes)],
      ["健康历史", bytes(disk.health_bytes)], ["暂存文件", bytes(disk.cache_bytes)]]),
  ];
  return h("section", { class: "group disk-report" },
    h("div", { class: "disk-title" }, h("h3", {}, "本机存储"), h("span", {}, "可用 ", bytes(disk.free_bytes))),
    disk.warning && h("p", { class: "caution" }, disk.warning),
    h("dl", {}, entries.flatMap(([label, size]) => [h("dt", {}, label), h("dd", {}, size)])),
    disk.legacy_bytes > 0 && h("p", { class: "caution" }, "另有旧版大日志 " + bytes(disk.legacy_bytes) + "，请检查数据目录并自行归档。"),
    disk.legacy_conflict && h("p", { class: "caution" }, "同名 .legacy 归档已存在，相关日志暂停写入。请先将旧档移到安全位置。"),
    disk.incomplete && hint("部分文件状态不可读，统计可能不完整。"),
    hint("运行日志共用 64 MiB。标准输出和错误输出各保留 4 份，每份 8 MiB。"),
    hint("流量记录保留最近 ", disk.traffic_days || 93, " 个记录日、", disk.traffic_months || 24, " 个记录月和累计值。", disk.traffic_oversize ? "原文件超过安全读取上限，请先备份核对。" : disk.traffic_limit ? "达到容量上限时优先保留配额周期和累计值。" : "此版本按记录周期保留。"));
}

export function openDoctor() {
  const w = workSheet("系统自检", "doctor-sheet");
  w.body.tabIndex = 0;
  w.body.setAttribute("aria-label", "检查结果");
  w.body.setAttribute("role", "region");
  let timer;
  const poll = () => {
    clearTimeout(timer);
    timer = setTimeout(() => w.run(async () => {
      const job = await request("/api/doctor/job", "GET", undefined, w.signal);
      if (!job.running) await load();
      else if (w.dlg.open) poll();
    }), 1600);
  };
  async function load() {
    w.loading();
    w.actions();
    const { system: sys, job, storage } = await request("/api/doctor", "GET", undefined, w.signal);
    const ready = sys.backend === "nft" ? "nftables" : sys.backend;
    const info = h("div", { class: "doctor-title" }, icon("system", 26), h("div", {},
      h("strong", {}, sys.release, " · ", sys.arch), hint([sys.kernel, ready ? "可用计量后端 " + ready : "未检测到可用的计量后端"].filter(Boolean).join(" · "))));
    const list = h("ul", { class: "group doctor-list" }, sys.checks.map(row => h("li", {},
      icon(row.ok ? "check" : "info", 18), h("div", {}, h("strong", {}, row.label), hint(row.detail)))));
    const status = h("div", { class: "doctor-status", role: "status" });
    if (job.running) status.append("正在安装系统依赖。关闭窗口后任务会继续。");
    else if (job.error) status.append(h("p", { class: "caution" }, job.error));
    else if (job.at) status.append("上次依赖安装已完成。");
    const pkg = sys.packages.join("、");
    const plan = pkg && h("div", { class: "package-plan" }, h("strong", {}, "建议补齐"), h("p", {}, pkg),
      hint(sys.can_install ? "将使用 " + sys.manager + " 和本机软件源。" : sys.manager
        ? "请在服务器上执行 sudo realmctl doctor --install" : "请通过系统包管理器手动安装。"));
    w.body.replaceChildren(...[info, hint("nftables 和 iptables 任选一种即可。systemd 用于开机启动与远程安装。"), plan, status, storageReport(storage), list].filter(Boolean));
    const install = button("安装缺少的依赖", "download", () => w.run(async () => {
      if (!await confirmAction("安装本机系统依赖？", "将通过 " + sys.manager + " 安装 " + pkg + " 及其依赖。请确认本机软件源可用。", "确认安装", false)) return;
      await request("/api/doctor/install", "POST", { confirm: true, plan: sys.plan }, w.signal);
      w.actions();
      status.textContent = "正在安装系统依赖。关闭窗口后任务会继续。";
      poll();
    }, install, true), "primary");
    const retry = button("重新检测", "reload", () => w.run(load, retry), "secondary");
    w.actions(!job.running && retry, !job.running && sys.can_install && install);
    if (job.running) poll();
  }
  w.signal.addEventListener("abort", () => clearTimeout(timer), { once: true });
  w.run(load);
}

import { editHost, readInventory } from "./ssh-hosts.js";
import { openUpdates } from "./updates.js";
import { request } from "./api.js";
import { icon } from "./icons.js";
import { h, button, confirmAction } from "./ui.js";
import { check, field, hint, pick, roles, sshMode, workSheet } from "./shared.js";

// Only the local owner can select an SSH identity. A new identity and a
// previously saved one converge at the same read-only inspection.
export function addBySSH(ctx, directory, onDone, open, initialHost = "") {
  if (!ctx.owner) return;
  const w = workSheet("通过 SSH 添加", "ssh-editor add-ssh");
  const { dlg, body, signal, actions, run } = w;
  const linked = new Map(directory.servers.filter((s) => s.ssh).map((s) => [s.ssh, s]));
  const role = pick(
    "管理权限",
    [
      ["read", "只读"],
      ["manage", "可管理"],
    ],
    "read",
  );
  const metering = check("同时开启端口流量计量", "metering");
  const dependencies = check("从目标机软件源补齐缺少的依赖", "deps");
  let timer, revision, target;
  dlg.addEventListener("close", () => clearTimeout(timer), { once: true });
  const step = (index) =>
    h(
      "ol",
      { class: "join-steps", "aria-label": "添加进度" },
      ["SSH 登录", "核对服务器", "完成"].map((label, i) =>
        h(
          "li",
          { "aria-current": i === index ? "step" : null },
          h("span", {}, i < index ? icon("check", 14) : String(i + 1)),
          label,
        ),
      ),
    );
  const again = button("重新选择", null, () => load(target), "secondary");
  function load(preferred) {
    run(async () => {
      w.loading();
      actions();
      const inventory = await readInventory(w, () => load(preferred));
      if (signal.aborted) return;
      if (!window.isSecureContext && location.protocol !== "https:") {
        body.replaceChildren(hint("请通过 HTTPS 或 SSH 本地转发登录面板后再添加服务器。"));
        return;
      }
      if (inventory.job && !inventory.job.done) {
        body.replaceChildren(hint("已有 SSH 任务进行中，请在「批量维护」查看结果，完成后再添加。"));
        actions(button("刷新", "reload", () => load(preferred), "primary"));
        return;
      }
      const saved = pick(
        "SSH 登录信息",
        [
          ["", "新建 SSH 登录"],
          ...inventory.hosts.map((name) => [name, name + (linked.has(name) ? "（已连接）" : "")]),
        ],
        preferred || "",
      );
      const header = step(0);
      const login = editHost(inventory, null, inspect, "", w);
      const imported = field("SSH 登录信息", saved);
      function choose() {
        const name = saved.value;
        if (name !== target) {
          role.value = "read";
          metering.firstChild.checked = dependencies.firstChild.checked = false;
        }
        w.error.textContent = "";
        body.replaceChildren(header);
        if (inventory.hosts.length) body.append(imported);
        if (!name) {
          body.append(login.form, hint("可以粘贴 用户@主机:端口。登录后只检查环境，安装或更新前会再请你确认。"));
          actions(login.testButton);
          return;
        }
        login.forget();
        const peer = linked.get(name);
        if (peer) {
          body.append(hint("已连接 " + peer.name + "，可以直接打开，无需重复配对。"));
          actions(
            button(
              "打开服务器",
              "next",
              () => {
                dlg.close();
                open(peer.id);
              },
              "primary",
            ),
          );
          return;
        }
        const p = Object.hasOwn(inventory.profiles || {}, name) && inventory.profiles[name];
        body.append(
          h(
            "div",
            { class: "group host-check" },
            h("strong", {}, name),
            hint(p ? p.user + " · " + p.host + " · SSH " + p.port : "沿用管理端的 OpenSSH 配置"),
          ),
          hint("使用已保存的 SSH 登录信息检查系统和现有服务。检查不会安装程序或重启服务。"),
        );
        function editSaved() {
          const editor = editHost(inventory, p, inspect, "", w);
          body.prepend(header);
          const back = button(
            "返回",
            null,
            () => {
              editor.forget();
              choose();
            },
            "secondary",
          );
          actions(back, editor.testButton);
        }
        actions(
          p && button("编辑登录信息", "edit", editSaved, "secondary"),
          button("检查服务器", "check", () => run(() => inspect(name, inventory), null, true), "primary"),
        );
      }
      saved.onchange = choose;
      choose();
    });
  }
  function inspect(name, inventory) {
    target = name;
    revision = inventory.revision;
    if (!revision || !inventory.hosts.includes(name)) throw new Error("SSH 清单已变更，请重新选择。");
    return start(false);
  }
  async function start(install) {
    if (signal.aborted) return;
    if (
      install &&
      !(await confirmAction(
        "添加 " + target + "？",
        "将在目标机安装或启动 realmctl 并授予本机「" +
          roles[role.value] +
          "」权限。已有托管安装保留规则并重新配对。" +
          (metering.firstChild.checked ? "同时开启端口计量。" : "") +
          (dependencies.firstChild.checked ? "将通过系统软件源补齐依赖。" : ""),
        "确认添加",
        false,
      ))
    )
      return;
    if (signal.aborted) return;
    const payload = { hosts: [target], revision, install, role: install ? role.value : "read" };
    if (install && dependencies.firstChild.checked) payload.deps = true;
    if (install && metering.firstChild.checked) payload.metering = true;
    try {
      const job = await request("/api/ssh/jobs", "POST", payload, signal);
      render(job);
    } catch (e) {
      if (!signal.aborted) {
        body.replaceChildren(step(1), hint("未能取得任务结果，请先核对「批量维护」中的最新状态。"));
        actions(again);
        throw e;
      }
    }
  }
  function render(job) {
    if (signal.aborted) return;
    const row = job.items?.[0];
    if (job.items?.length !== 1 || !row || row.host !== target)
      throw new Error("检查结果与所选主机不一致，请重新检查。");
    const stage = h("div", { class: "group host-check", role: "status" }, h("strong", {}, target));
    body.replaceChildren(step(job.done && row.server ? 2 : 1), stage);
    if (!job.done) {
      stage.append(hint(row.stage || "正在检查…"));
      actions();
      timer = setTimeout(
        () =>
          run(async () => {
            try {
              const result = await request("/api/ssh/jobs/" + encodeURIComponent(job.id), "GET", undefined, signal);
              if (result.id !== job.id) throw new Error("任务状态已改变，请重新读取。");
              render(result);
            } catch (e) {
              if (!signal.aborted) {
                actions(again);
                throw e;
              }
            }
          }),
        900,
      );
      return;
    }
    if (row.server) {
      stage.append(hint("已添加 · " + sshMode(row.ssh_mode) + " · " + roles[role.value]));
      onDone();
      actions(
        button(
          "打开服务器",
          "next",
          () => {
            dlg.close();
            open(row.server);
          },
          "primary",
        ),
      );
      return;
    }
    if (row.needs_adoption) {
      stage.append(hint("发现已有服务或安装目录。接下来核对原目录、版本和转发规则，确认前不会覆盖配置。"));
    } else if (row.error || job.install) {
      stage.append(h("p", { class: "error" }, row.error || "尚未配对，请先确认服务器状态。"));
      actions(again);
      return;
    } else {
      stage.append(hint(row.existing ? "已安装 realmctl，可保留规则重新配对。" : row.stage));
    }
    body.append(field("管理权限", role, "要在这台服务器上添加或修改转发，请选「可管理」。"));
    if (row.needs_adoption) {
      actions(
        again,
        button(
          "预览接管",
          "next",
          () => {
            dlg.close();
            openUpdates(ctx, { hosts: [target], pair: role.value, onDone, reviewRevision: revision });
          },
          "primary",
        ),
      );
    } else {
      body.append(
        h("details", { class: "work-help" }, h("summary", {}, "安装选项"), metering, dependencies),
        hint("需要 Linux、systemd 和 root 或免交互 sudo。配对不会公开管理端口，也不会修改 sshd。"),
      );
      actions(
        again,
        button(
          row.existing ? "重新配对" : "添加服务器",
          "plus",
          () => run(() => start(true), null, true),
          "primary",
        ),
      );
    }
  }
  load(initialHost);
}

import { openUpdates } from "./updates.js";
import { readInventory, sshList } from "./ssh-hosts.js";
import { jumpSettings } from "./ssh-jumps.js";
import { request } from "./api.js";
import { h, button, iconButton, copyText, confirmAction, empty, toast } from "./ui.js";
import { icon } from "./icons.js";
import { roles, sshMode, localLabel, markedLocal, field, pick, check, checked, selection, hint, workSheet } from "./shared.js";

const text = (value, placeholder) => h("input", { type: "text", value, placeholder, autocomplete: "off", maxlength: 64, spellcheck: "false" });
const level = () => pick("授权范围", [["read", "只读"], ["manage", "可管理"]], "read");

function codeBox(code, title) {
  const box = h("textarea", { "aria-label": title, rows: 3, readonly: true, spellcheck: "false", onclick: e => e.currentTarget.select() }, code);
  const copy = button("复制", "copy", () => copyText(code, copy), "secondary");
  return h("div", { class: "pair-code" }, box, copy);
}

export function showTeam(ctx) {
  if (!ctx.admin) return;
  const work = workSheet("账号管理", "users-sheet");
  const { body, signal, actions, run } = work;
  let directory;
  async function list() {
    work.loading();
    const [result, peers] = await Promise.all(["/api/users", "/api/peers"].map(path => request(path, "GET", undefined, signal)));
    directory = [{ id: "local", name: markedLocal(localLabel(peers)) }, ...peers.servers];
    const rows = result.users.map(user => {
      const own = user.id === ctx.user.id;
      const access = user.role === "admin" ? "全部服务器" : (user.servers || []).map(id =>
        directory.find(n => n.id === id)?.name || "已移除的服务器").join("、");
      return h("li", { class: "actor-row" }, icon("team"),
        h("div", {}, h("strong", {}, user.name, own && "（当前）"), hint(roles[user.role] + (user.can_approve ? " · 可审批" : "") + " · " + access)),
        !own && iconButton("编辑账号 " + user.name, "edit", () => edit(user)),
        !own && iconButton("撤销账号 " + user.name, "trash", e => {
          const control = e.currentTarget;
          run(async () => {
            if (!await confirmAction("撤销账号？", user.name + " 的个人访问码将立即失效。", "撤销账号")) return;
            await request("/api/users/" + user.id, "DELETE");
            await list();
          }, control, true);
        }, "remove"));
    });
    body.replaceChildren(hint("个人访问码用于成员登录。第三方服务请使用「应用接入」签发独立凭据。"),
      rows.length ? h("ul", { class: "group actor-list" }, rows) : empty("team", "还没有个人账号", "可为其他管理员或只读成员创建独立的访问码。"));
    actions(button("新增账号", "plus", () => edit(), "primary"));
  }
  function showKey(result) {
    body.replaceChildren(h("h3", {}, result.user.name + " · " + roles[result.user.role]), codeBox(result.key, "个人访问码"),
      hint("访问码只显示这一次。请通过可信渠道交给本人，登录时填在密码栏。如有遗失，请重置访问码。"));
    actions(button("返回账号列表", null, () => run(list), "primary"));
  }
  function edit(user) {
    const name = text(user?.name, "例如 运维值班");
    name.maxLength = 40;
    name.required = true;
    const role = pick("账号权限", [["read", "只读"], ["operate", "启停转发与同步"], ["manage", "管理规则和来源"], ["admin", "管理员"]], user?.role || "read");
    const scope = selection("可用服务器", directory.map(n => check(n.name, n.id, user?.servers?.includes(n.id))));
    const approve = check("允许审批所选服务器的变更申请", "review", user?.can_approve);
    const note = hint();
    const reflect = () => {
      scope.hidden = role.value === "admin";
      approve.hidden = role.value !== "manage";
      note.textContent = ({
        admin: "管理所有服务器、授权和账号。SSH 部署、系统安装、执行程序路径与控制令牌仅限本机所有者。",
        read: "可查看状态和配置，无法修改。",
        operate: "可启停单条转发、立即同步，无法编辑规则内容。",
        manage: "可管理转发、白名单、备份和运行参数，受各服务器授权限制。",
      })[role.value];
    };
    role.onchange = reflect;
    reflect();
    const save = button(user ? "保存账号" : "创建访问码", null, () => run(async () => {
      if (!name.reportValidity()) return;
      if (role.value === "admin" && user?.role !== "admin" &&
        !await confirmAction("授予管理员权限？", "此账号可以管理其他账号、系统设置和服务器授权。", "授予权限")) return;
      const result = await request("/api/users" + (user ? "/" + user.id : ""), user ? "PUT" : "POST",
        { name: name.value.trim(), role: role.value, servers: checked(scope), can_approve: role.value === "manage" && approve.firstChild.checked });
      if (result.key) showKey(result); else await list();
    }, save, true), "primary");
    const rotate = user && button("重置访问码", "sync", () => run(async () => {
      if (await confirmAction("重置访问码？", "旧访问码会立即失效，其他成员不受影响。", "重置")) {
        showKey(await request("/api/users/" + user.id + "/rotate", "POST", {}));
      }
    }, rotate, true), "link");
    body.replaceChildren(field("账号名称", name), field("权限", role), note, scope, approve);
    actions(rotate || "", button("返回", null, () => run(list), "secondary"), save);
    name.focus();
  }
  run(list);
}

export function openDeploy(ctx, onDone) {
  if (!ctx.owner) return;
  const w = workSheet("SSH 批量安装", "deploy-sheet");
  const { body, actions, run, dlg, signal } = w;
  const report = h("div", { class: "report", role: "status" });
  const group = text("", "选填，如亚太");
  const meter = check("同时开启端口流量计量", "metering");
  const deps = check("从目标机系统软件源安装缺少的依赖", "deps");
  let poll, selected, permissions, runInstall, inspect, revision;
  function adopt(hosts) {
    const pair = permissions?.value || "read";
    dlg.close();
    openUpdates(ctx, { hosts, pair, onDone });
  }
  const update = job => {
    if (!dlg.open) return;
    const pending = !job.done;
    const complete = job.items.filter(row => row.server).length;
    report.replaceChildren(h("h3", {}, pending ? "正在处理…" : job.install ? "已配对 " + complete + " / " + job.items.length : "检查结果"),
      h("ul", { class: "group" }, job.items.map(row => h("li", { class: "job-row" },
        h("strong", {}, row.host), h("span", { class: row.error ? "error" : "hint" }, row.error || (row.ssh_mode ? row.stage + " · " + sshMode(row.ssh_mode) : row.stage)),
        row.server && button("打开", "next", () => { dlg.close(); ctx.select(row.server); }, "link")))));
    const existing = job.items.filter(row => row.needs_adoption);
    const entry = body.querySelector(".ssh-existing");
    if (entry) {
      entry.hidden = false;
      entry.querySelector("button").disabled = pending;
    }
    if (!pending && existing.length) {
      body.querySelector(".ssh-existing")?.setAttribute("hidden","");
      report.append(button("接管已有安装", "link", () => adopt(existing.map(row => row.host)), "primary"));
    }
    selected.disabled = group.disabled = meter.firstChild.disabled = deps.firstChild.disabled = permissions.disabled = inspect.disabled = runInstall.disabled = pending;
    if (pending) {
      clearTimeout(poll);
      poll = setTimeout(async () => {
        try { update(await request("/api/ssh/jobs/" + job.id, "GET", undefined, signal)); }
        catch (e) { if (dlg.open) w.error.textContent = e.message + " 请重新打开安装窗口核对。"; }
      }, 1100);
    } else if (job.install && complete) onDone?.();
    if (report.isConnected) report.scrollIntoView({ block: "nearest" });
  };
  async function start(install) {
    const hosts = checked(selected);
    if (!hosts.length) throw new Error("请先勾选清单中的目标机。");
    if (install && !await confirmAction("安装并配对 " + hosts.length + " 台服务器？",
      "将在 " + hosts.join("、") + " 上安装 realmctl 和 realm，启用 systemd 服务并授予本机" + roles[permissions.value] +
      "权限。已有的托管安装将保留规则并重新授权。" + (deps.firstChild.checked ? "将使用各目标机的软件源补齐缺少的系统工具。" : ""), "安装并配对", false)) return;
    const job = await request("/api/ssh/jobs", "POST", { hosts, revision, role: permissions.value, install, group: group.value.trim(), metering: meter.firstChild.checked, deps: install && deps.firstChild.checked });
    update(job);
  }
  function load(added, testRevision) {
    if (!dlg.open) return;
    const picked = selected ? checked(selected) : [];
    if (typeof added === "string") picked.push(added);
    return run(async () => {
      w.loading();
      clearTimeout(poll);
      const inventory = await readInventory(w, load);
      const { hosts, job } = inventory;
      revision = inventory.revision;
      const controls = sshList(w, inventory, load, picked);
      permissions ??= level();
      selected = controls.boxes;
      inspect = button("检查环境", "check", () => run(() => start(false), null, true), "secondary");
      runInstall = button("安装并配对", "terminal", () => run(() => start(true), null, true), "primary");
      actions(...(hosts.length ? [inspect, runInstall] : [button("刷新清单", "reload", () => load(), "secondary")]));
      report.replaceChildren();
      const parts = [controls.top];
      if (hosts.length && inventory.supports_adoption) {
        const take = button("接管已有安装", "link", () => adopt(checked(selected)), "link");
        take.disabled = !!job && !job.done;
        parts.push(h("div", { class:"ssh-existing" }, hint("目标机已装过 realmctl？"), take));
      }
      if (hosts.length) parts.push(jumpSettings(inventory, () => load()),
        h("div", { class: "stat-pickers" }, field("配对后权限", permissions), field("分组", group)), meter, deps,
        hint("目标机需要 Linux、systemd 和 root 或免交互 sudo。补齐依赖还需要可用的软件源。"),
        hint(inventory.supports_ssh_session
          ? "检查环境不会安装软件。配对时若目标机禁用端口转发，将自动使用 realmctl 专用 SSH 会话，无需修改 sshd。"
          : "检查环境不会安装软件。安装会启动目标机核心服务并通过 SSH 配对，不开放公网管理端口。"), report);
      body.replaceChildren(...parts);
      if (job && !job.action && hosts.length && (!job.done || !added)) update(job);
      if (job?.action && !job.done) {
        inspect.disabled = runInstall.disabled = true;
        report.replaceChildren(hint("升级或回滚任务正在进行。完成后请重新打开安装窗口。"));
      }
      if (testRevision && typeof added === "string") {
        const result = controls.top.querySelector(".ssh-report");
        result.replaceChildren(hint("主机已保存，正在测试 ",added,"…"));
        try {
          await request("/api/ssh/test","POST",{target:added,revision:testRevision},signal);
          result.replaceChildren(h("p",{class:"host-tested"},icon("check",17),added+" 登录成功，可继续检查环境。"));
        } catch(e) {
          result.replaceChildren(h("p",{class:"host-failed"},"主机已保存。"+e.message));
        }
      }
    });
  }
  dlg.addEventListener("close", () => clearTimeout(poll), { once: true });
  load();
}

export function reverseConnect(done) {
  const w = workSheet("主动连接管理端");
  const name = text("", "对方看到的本机名称，可留空");
  const code = h("textarea", { required: true, rows: 3, placeholder: "粘贴管理端生成的接收码", spellcheck: "false", autocomplete: "off" });
  const role = level();
  const submit = button("授权并连接", "link", () => w.run(async () => {
    if (!code.reportValidity()) return;
    if (!await confirmAction("允许对方管理本机？", "本机将持续主动联系该管理端，授予" + roles[role.value] + "权限，重启后自动恢复。可在「谁能管理本机」中撤销。", "确认授权", false)) return;
    await request("/api/peers/reverse", "POST", { name: name.value.trim(), role: role.value, code: code.value.trim() });
    code.value = "";
    w.dlg.close();
    done();
    toast("已建立主动连接");
  }, submit, true), "primary");
  w.body.replaceChildren(hint("适合本机没有可用入站管理端口的网络。请核实接收码确实来自要授权的管理员。"),
    field("接收码", code), field("本机名称", name), field("授予对方", role));
  w.actions(submit);
}
export function receiveServer(listen, done) {
  const w = workSheet("接收主动连入");
  const address = text(listen, "本机可达地址和端口");
  const out = h("div");
  const create = button("生成接收码", "link", () => w.run(async () => {
    const inv = await request("/api/peers/receive", "POST", { address: address.value.trim() });
    out.replaceChildren(codeBox(inv.code, "接收码"), hint("一次有效，" + new Date(inv.expires).toLocaleTimeString("zh-CN") + " 过期。在被控端「谁能管理本机」选择「主动连接管理端」。"));
    create.hidden = true;
    done();
  }, create, true), "primary");
  w.body.replaceChildren(hint("由对方主动连接本机，并决定授予本机的权限。接收码不会授予对方管理本机的权限。"),
    field("对方连接本机的地址", address), out);
  w.actions(create);
}

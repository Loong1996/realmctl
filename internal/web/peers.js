import { editEntry, editLocalName } from "./server-address.js";
import { openInventory } from "./work-inventory.js";
import { addBySSH } from "./add-server.js";
import { openUpdates } from "./updates.js";
import { request } from "./api.js";
import { openDeploy, receiveServer, reverseConnect } from "./administration.js";
import { line, pick, roles, sshMode, localLabel } from "./shared.js";
import { icon } from "./icons.js";
import { h, button, iconButton, segment, sheet, errorLine, showError, busy, confirmAction, copyText, empty } from "./ui.js";

const roleName = role => roles[role] || "只读";
const shortID = id => id.slice(0, 12);
const identity = (name, extra) => h("span", { class: "peer-identity" }, h("strong", {}, name), h("small", {}, extra));
const peerIcon = name => h("span", { class: "peer-icon" }, icon(name, 20));

export function serverButton(ctx) {
  const [tone, message] = ctx.health;
  const status = ctx.global ? message : ctx.failed ? message : ctx.server
    ? "远程 · " + (ctx.toggleOnly ? "仅启停" : ctx.readOnly ? "只读" : roleName(ctx.ov.access_role)) : "本机 · " + message;
  return h("button", {
    type: "button", class: "server-picker " + tone, title: "切换或管理服务器", "aria-haspopup": "dialog",
    "aria-label": "服务器管理 " + ctx.label + " " + status, onclick: ctx.servers,
  }, peerIcon(ctx.global ? "grid" : ctx.server ? "server" : "monitor"), identity(ctx.label, status), icon("unfold", 16));
}

function field(label, input, hint) {
  return h("label", { class: "field" }, label, input, hint && h("small", { class: "hint" }, hint));
}

function addressInput(value) {
  return h("input", { type: "text", value, required: true, placeholder: "10.0.0.2:8688",
    spellcheck: "false", autocomplete: "off", autocapitalize: "none" });
}

// Pairing and grants always belong to the host serving the local panel. These
// calls intentionally do not use the selected remote server's API prefix.
export function openServers(ctx, startAdding = false) {
  const dlg = sheet("服务器管理", "server-sheet");
  const error = errorLine();
  const body = h("div", { class: "peer-body" });
  const owner = h("p", { class: "peer-owner" });
  const tasks = new AbortController();
  const checks = new WeakMap();
  let directory;
  let directoryChanged = false;
  dlg.addEventListener("close",()=>{
    if (directoryChanged && !ctx.dirty?.() && (!location.hash || location.hash===ctx.link(ctx.page))) ctx.reload();
  },{once:true});
  let tab = "servers";
  const tabs = segment("管理方向", [["servers", "服务器列表"], ["graph", "管理关系图"], ["access", "谁能管理本机"]], tab, id => {
    if (!directory) return;
    tab = id;
    render();
  }, "peer-tabs");
  const reloadButton = iconButton("刷新服务器列表", "reload", reload);
  dlg.querySelector(".sheet-head").insertBefore(reloadButton, dlg.querySelector(".sheet-head .icon-btn"));
  dlg.append(h("div", { class: "peer-content" }, owner, tabs, body, error));
  dlg.addEventListener("close", () => tasks.abort(), { once: true });
  tabs.hidden = !ctx.admin;
  tabs.inert = true;
  dlg.showModal();

  async function action(control, fn) {
    if (dlg.getAttribute("aria-busy") === "true") return;
    error.textContent = "";
    dlg.setAttribute("aria-busy", "true");
    body.inert = true;
    tabs.inert = true;
    reloadButton.disabled = true;
    if (control) busy(control, true);
    try {
      await fn();
    } catch (e) {
      if (dlg.open) showError(error, e.message);
    } finally {
      dlg.removeAttribute("aria-busy");
      body.inert = false;
      tabs.inert = false;
      reloadButton.disabled = false;
      if (control) busy(control, false);
    }
  }

  function select(id) {
    if (dlg.getAttribute("aria-busy") === "true") return;
    dlg.close();
    ctx.select(id);
  }

  function title(text) {
    dlg.querySelector(".sheet-head h2").textContent=text;
    dlg.setAttribute("aria-label",text);
    dlg.querySelector(".peer-content").scrollTop=0;
  }

  function render() {
    title("服务器管理");
    tabs.hidden = !ctx.admin;
    owner.hidden = false;
    error.textContent = "";
    owner.replaceChildren(icon("monitor", 16), "当前管理端", h("strong", {}, localLabel(directory)));
    reloadButton.hidden = false;
    dlg.classList.toggle("graph-open", tab === "graph");
    body.replaceChildren(tab === "servers" ? serverList() : tab === "graph" ? relationGraph() : accessList());
  }

  async function reload() {
    tabs.inert = true;
    busy(reloadButton, true);
    body.replaceChildren(h("p", { class: "hint" }, "正在读取服务器…"));
    try {
      directory = await request("/api/peers", "GET", undefined, tasks.signal);
      tabs.inert = false;
      if (!dlg.open) return;
      if (startAdding && ctx.admin) {
        startAdding = false;
        addMethods();
      } else render();
    } catch (e) {
      if (dlg.open) body.replaceChildren(empty("warning", "无法读取服务器列表", e.message + " 请确认本机服务已升级。",
        button("重试", "reload", reload, "secondary")));
    } finally { busy(reloadButton, false); }
  }

  // Both views use the same live check, even when the user switches tabs
  // before a slow server answers. The saved role may have been revoked.
  function overview(server) {
    const key = server || directory;
    if (!checks.has(key)) {
      const url = server ? "/api/peers/servers/" + server.id + "/overview" : "/api/overview";
      checks.set(key, request(url, "GET", undefined, tasks.signal));
    }
    return checks.get(key);
  }

  function permission(server) {
    const badge = h("span", { class: "permission" }, server ? "核对中" : "本机");
    if (server) overview(server).then(ov => {
      badge.textContent = roleName(ctx.user.role === "read" ? "read" : ctx.user.role === "operate" && ov.access_role === "manage" ? "operate" : ov.access_role);
    }).catch(e => {
      badge.textContent = e.status === 403 ? "未授权" : "未连接";
      badge.title = e.message;
    });
    return badge;
  }

  function serverRow(server) {
    const local = !server;
    const id = server?.id || "";
    const name = server?.name || directory.local_name || "本机";
    const detail = h("small", { class: "peer-status" }, "正在连接…");
    const current = !ctx.global && id === ctx.server;
    const access = h("small",{class:"peer-business"});
    const addressButton = iconButton("设置对外地址 "+name,"globe",()=>{
      editEntry(ctx,server,name,()=>{directoryChanged=true;reload();});
    });
    addressButton.hidden=true;
    const choose = h("button", {
      type: "button", class: "choose-peer", onclick: () => select(id),
      title: local ? "管理本机" : server.address + " · " + shortID(id),
    }, h("span", { class: "sr-only" }, "切换到 "), peerIcon(local ? "monitor" : "server"),
    h("span", { class: "peer-identity" },
      h("strong", {}, name, current && icon("check", 15)),
      !local && h("small", {}, [server.group, server.ssh ? sshMode(server.ssh_mode) : server.reverse ? "主动连接" : "直连"].filter(Boolean).join(" · ")), access, detail), permission(server), icon("next", 15));
    const edit = ctx.admin && (local
      ? directory.local_name !== undefined && iconButton("编辑本机名称", "edit", () => editLocalName(directory, result => {
        directoryChanged = true;
        directory = result;
        render();
      }))
      : iconButton("编辑连接 " + name, "more", () => editServerForm(server)));
    overview(server).then(ov => {
      const state = ov.realm_error || ov.firewall_error ? "同步异常" :
        ov.realm_running ? "转发运行中" : ov.rule_enabled ? "转发未运行" : "在线";
      const canEdit = ["admin","manage"].includes(ctx.user.role) && (local || (ov.remote && ov.access_role==="manage"));
      addressButton.hidden = !canEdit || ov.entry_host === undefined;
      access.textContent=ov.entry_host || (canEdit && ov.entry_host!==undefined ? "未设置对外地址" : "");
      detail.textContent = state + " · " + ov.rule_enabled + " 条启用";
      detail.classList.add(ov.realm_error || ov.firewall_error ? "issue" : "online");
    }).catch(e => {
      detail.textContent = e.message;
      detail.classList.add("issue");
    });
    return h("li", { class: "peer-row" + (current ? " current" : "") }, choose, addressButton, edit);
  }

  function addMethods() {
    title("添加服务器");
    tabs.hidden = owner.hidden = reloadButton.hidden = true;
    dlg.classList.remove("graph-open");
    error.textContent = "";
    const method = (symbol, label, detail, fn) =>
      h(
        "button",
        { class: "server-method", type: "button", "aria-label": label, onclick: fn },
        peerIcon(symbol),
        h("span", {}, h("strong", {}, label), h("small", {}, detail)),
        icon("next", 16),
      );
    const ssh =
      ctx.owner &&
      !ctx.user.legacy &&
      method("terminal", "通过 SSH 添加", "用账号密码、密钥或已保存的登录信息。自动识别新机和已有服务。", () =>
        addBySSH(ctx, directory, reload, select),
      );
    const code = method("link", "使用配对码", "目标机已运行 realmctl，且你有它生成的一次性配对码。", connectForm);
    const reverse =
      !ctx.user.legacy &&
      method("network", "让对方主动连接", "目标机在内网，只有它能连接这台管理端。", () => {
        if (directory.running) receiveServer(directory.listen, reload);
        else {
          tabs.lastChild.click();
          showError(error, "请先开启本机管理监听，再生成接收码。");
        }
      });
    body.replaceChildren(
      h("p", { class: "hint add-intro" }, "选择登录方式，完成配对后即可在此面板管理。"),
      h("div", { class: "group server-methods" }, ssh, code, reverse),
      button("返回服务器列表", null, render, "link back-to-servers"),
    );
    (ssh || code).focus({ preventScroll: true });
  }

  // A saved SSH credential alone gives no peer access. Jump-only logins
  // are useful on their own and must not be reported as failed enrollments.
  function unpairedLogins() {
    if (!ctx.owner || ctx.user.legacy || !(window.isSecureContext || location.protocol === "https:")) return null;
    const section = h("section", { class: "pending-ssh", hidden: true });
    const linked = new Set(directory.servers.map((s) => s.ssh));
    request("/api/ssh", "GET", undefined, tasks.signal)
      .then((inventory) => {
        if (!section.isConnected || !dlg.open) return;
        const jumps = new Set(Object.values(inventory.jumps || {}));
        const names = inventory.hosts.filter((name) => !linked.has(name) && !jumps.has(name));
        if (!names.length) return;
        const rows = h("ul", { class: "group pending-ssh-list" });
        for (const name of names) {
          const recent = inventory.job?.items.find((r) => r.host === name);
          const status = recent?.adopted && !recent.linked ? "已接管，待配对" : "已保存 SSH 登录";
          const next = button("继续添加", null, () => addBySSH(ctx, directory, reload, select, name), "link");
          next.setAttribute("aria-label", "继续添加 " + name);
          rows.append(
            h("li", {}, peerIcon("terminal"), h("div", {}, h("strong", {}, name), h("small", {}, status)), next),
          );
        }
        section.replaceChildren(h("h3", {}, "未关联的 SSH 主机 · " + names.length), rows);
        section.hidden = false;
      })
      .catch(() => {}); // The paired directory is usable even without SSH inventory.
    return section;
  }

  function serverList() {
    const pair = ctx.admin && button("添加服务器", "plus", addMethods, "primary");
    return h(
      "div",
      {},
      h(
        "div",
        { class: "peer-heading" },
        h("h3", {}, "服务器 · " + (directory.servers.length + Number(ctx.local))),
        pair,
      ),
      h("ul", { class: "group peer-list" }, ctx.local && serverRow(), directory.servers.map(serverRow)),
      unpairedLogins(),
      ctx.owner &&
        !ctx.user.legacy &&
        h(
          "details",
          { class: "peer-maintenance" },
          h("summary", {}, "批量维护"),
          line(
            button("服务器线路设置", "route", () => openInventory(()=>{directoryChanged=true;}), "secondary"),
            button("SSH 清单与批量安装", "terminal", () => openDeploy(ctx, reload), "secondary"),
            button("批量升级", "download", () => openUpdates(ctx, { onDone: reload }), "secondary"),
          ),
        ),
      h("p", { class: "hint" }, "点服务器名称切换机器。点地球图标设置对外地址和线路健康检测。"),
    );
  }

  function relationGraph() {
    const { controllers, servers } = directory;
    const node = (item, incoming) => h("button", {
      class: "relation-node group", type: "button",
      onclick: () => incoming ? tabs.lastChild.click() : select(item.id),
      title: incoming ? "查看本机授权" : "切换到 " + item.name,
    }, peerIcon(incoming ? "monitor" : "server"),
    identity(item.name, incoming ? shortID(item.id) : item.address),
    incoming ? h("small", { class: "permission" }, roleName(item.role)) : permission(item));
    const side = (items, incoming) => h("div", { class: "relation-column" },
      h("h3", {}, incoming ? "能管理本机" : "本机能管理", h("small", {}, items.length)),
      items.length ? items.map(item => node(item, incoming)) :
        button(incoming ? "授权管理端" : "添加服务器", "plus", () => {
          if (incoming) tabs.lastChild.click();
          else { tabs.firstChild.click(); addMethods(); }
        }, "secondary"));
    const arrow = () => h("span", { class: "relation-arrow" }, icon("arrow", 21));
    return h("section", { class: "relation-graph" },
      h("div", { class: "relations" },
        side(controllers, true), arrow(),
        h("button", { class: "relation-self", type: "button", onclick: () => select("") },
          h("img", { src: "relay.svg", alt: "", width: 72, height: 68 }), h("strong", {}, localLabel(directory)), h("small", {}, "当前管理端")),
        arrow(), side(servers, false)),
      h("p", { class: "hint" }, "箭头从管理端指向被控端，只展示本机的直接关系。授权不会传递。点击被控服务器可切换操作对象。"),
      !directory.running && controllers.some(c => !c.reverse) && h("p", { class: "hint" }, "本机监听已关闭，直接连入的管理端暂时无法连接。"));
  }

  function editServerForm(server) {
    reloadButton.hidden = true;
    const path = "/api/peers/servers/" + server.id;
    const name = h("input", { type: "text", value: server.name, required: true, maxlength: 64 });
    const address = addressInput(server.address);
    address.disabled = !!server.reverse;
    const group = h("input", { value: server.group, placeholder: "选填，如华东机房", maxlength: 64, list: "peer-groups" });
    const groups = h("datalist", { id: "peer-groups" },
      [...new Set(directory.servers.map(s => s.group).filter(Boolean))].map(value => h("option", { value })));
    const submit = h("button", { type: "submit", class: "btn primary" }, "保存连接");
    const remove = button("移除连接", "disconnect", async () => {
      if (!await confirmAction("移除“" + server.name + "”？", "仅移除本机保存的连接，不会删除转发。要撤销本机的访问权限，请在对端的「谁能管理本机」中撤销授权。", "移除")) return;
      await action(remove, async () => {
        directory = await request(path, "DELETE");
        if (ctx.server === server.id) {
          dlg.close();
          ctx.select("");
        } else render();
      });
    }, "link remove");
    body.replaceChildren(h("form", { class: "peer-form", onsubmit: event => {
      event.preventDefault();
      action(submit, async () => {
        directory = await request(path, "PUT", { name: name.value.trim(), address: address.value.trim() });
        if (group.value.trim() !== (server.group || "")) {
          directory = await request(path + "/group", "PUT", { group: group.value.trim() });
        }
        if (!dlg.open) return;
        if (ctx.server === server.id) {
          dlg.close();
          ctx.select(server.id);
        } else render();
      });
    } }, h("h3", {}, "编辑连接"), field("服务器名称", name), !ctx.user.legacy && field("服务器分组", group), groups,
    ctx.owner && server.role!=="read" && button("地址与线路设置","globe",()=>editEntry(ctx,server,server.name,()=>{directoryChanged=true;}),"secondary"),
    field(server.ssh ? "SSH 回环地址" : "连接地址", address, server.ssh && "SSH 主机 " + server.ssh),
    h("p", { class: "hint" }, "服务器身份 " + shortID(server.id) + "。更改地址时会先核对原服务器证书与授权，验证失败则保留现有连接。"),
    h("div", { class: "peer-actions" }, remove, button("取消", null, render, "secondary"), submit)));
    name.focus();
  }

  function connectForm() {
    title("使用配对码");
    reloadButton.hidden = true;
    const route = pick("连接方式", [["", "直连 · 双向 TLS"]], "");
    if (ctx.owner) request("/api/ssh", "GET", undefined, tasks.signal).then(result => {
      for (const value of result.hosts) route.append(h("option", { value }, "SSH · " + value));
    }).catch(() => {});
    const name = h("input", { type: "text", placeholder: "可填中文，留空使用对端名称", maxlength: 64, autocomplete: "off" });
    const code = h("textarea", { name: "pair_code", required: true, rows: 4, maxlength: 8192, autocomplete: "off", spellcheck: "false",
      placeholder: "realmctl-v1.…", autocapitalize: "none" });
    const submit = h("button", { type: "submit", class: "btn primary" }, "配对并切换");
    error.textContent = "";
    body.replaceChildren(h("form", { class: "peer-form", onsubmit: event => {
      event.preventDefault();
      action(submit, async () => {
        const server = await request("/api/peers/servers", "POST", { name: name.value.trim(), code: code.value.trim(), ssh: route.value });
        code.value = "";
        if (!dlg.open) return;
        dlg.close();
        ctx.select(server.id);
      });
    } },
    h("p", { class: "hint" }, "在被控端的「谁能管理本机」中生成配对码，或在被控端终端执行 realmctl peer invite。只使用来自可信管理员的配对码。"),
    ctx.owner && !ctx.user.legacy && field("连接方式", route,
      "手动配对码使用 SSH 隧道。目标机禁用端口转发时，请选择「通过 SSH 添加」自动配对。"),
    field("服务器名称", name), field("一次性配对码", code),
    h("div", { class: "peer-actions" }, button("返回", null, addMethods, "secondary"), submit)));
    code.focus();
  }

  function grantRow(grant) {
    const manage = grant.role === "manage";
    const title = grant.name + " · " + shortID(grant.id);
    const path = "/api/peers/controllers/" + grant.id;
    const edit = button(manage ? "改为只读" : "允许管理", null, async () => {
      if (!await confirmAction("更改权限？", title + (manage ? " 将只能查看本机配置。" : " 将可以修改本机的转发、白名单、对外访问地址和运行参数。"), "更改权限", false)) return;
      await action(edit, async () => {
        directory = await request(path, "PUT", { role: manage ? "read" : "manage" });
        render();
      });
    }, "link");
    const revoke = button("撤销", null, async () => {
      if (!await confirmAction("撤销授权？", title + " 将无法再访问本机。其他管理端和现有转发不受影响。", "撤销授权")) return;
      await action(revoke, async () => {
        directory = await request(path, "DELETE");
        render();
      });
    }, "link remove");
    return h("li", { class: "peer-row grant" }, peerIcon("monitor"),
      identity(grant.name, shortID(grant.id) + " · " + roleName(grant.role) + (grant.reverse ? " · 主动连接" : "")), edit, revoke);
  }

  function accessList() {
    const { listen, running, controllers, addresses } = directory;
    const addr = addresses.find(ip => /^(10\.|172\.(1[6-9]|2\d|3[01])\.|192\.168\.)/.test(ip)) ||
      addresses.find(ip => /^f[cd]/i.test(ip)) || addresses.find(ip => !ip.includes(":")) || addresses[0];
    const input = addressInput(listen || (addr ? (addr.includes(":") ? "[" + addr + "]" : addr) + ":8688" : ""));
    input.setAttribute("aria-label", "管理监听地址");
    input.setAttribute("list", "local-addresses");
    const suggestions = h("datalist", { id: "local-addresses" }, addresses.map(ip =>
      h("option", { value: (ip.includes(":") ? "[" + ip + "]" : ip) + ":8688" })));
    const start = button("开启监听", "plus", () => action(start, async () => {
      if (!input.reportValidity()) return;
      directory = await request("/api/peers/listen", "PUT", { listen: input.value.trim() });
      render();
    }), "primary");
    const stop = button("关闭监听", null, async () => {
      if (!await confirmAction("关闭远程管理？", "所有直接连入的管理端将暂时无法操作 " + localLabel(directory) + "，未使用的配对码随即失效。主动连出的授权、转发和已保存的配对保留。", "关闭监听")) return;
      await action(stop, async () => {
        directory = await request("/api/peers/listen", "PUT", { listen: "" });
        render();
      });
    }, "secondary");
    return h("div", {},
      h("div", { class: "peer-heading" }, h("h3", {}, "本机管理监听"), listen && stop),
      running
        ? h("p", { class: "listener-online" }, icon("lock", 16), listen, " · 双向 TLS")
        : h("div", { class: "listen-form" }, input, suggestions, start),
      h("p", { class: "hint" }, running
        ? "只向受信任的管理端开放这个 TCP 端口。转发白名单不管理此端口。"
        : "建议使用管理端可达的内网 IP。开启后随 serve 常驻，未配对的服务器无权读取或修改配置。"),
      directory.error && h("p", { class: "error" }, directory.error),
      running && invitationForm(),
      !ctx.user.legacy && line(button("主动连接管理端", "link", () => reverseConnect(reload), "secondary"),
        running && button("生成接收码", "terminal", () => receiveServer(listen, reload), "link")),
      h("div", { class: "peer-heading" }, h("h3", {}, "已授权的管理端（" + controllers.length + "）")),
      controllers.length ? h("ul", { class: "group peer-list" }, controllers.map(grantRow)) :
        h("p", { class: "hint" }, "暂无授权。每个管理端使用自己的配对码，权限互相独立。"));
  }

  function invitationForm() {
    const address = addressInput(/^(\[::\]|0\.0\.0\.0):/.test(directory.listen) ? "" : directory.listen);
    const role = h("select", { name: "role" }, h("option", { value: "read" }, "只读"), h("option", { value: "manage" }, "可管理"));
    const output = h("div", { class: "invitation" });
    const cancel = button("取消未使用的配对码", null, () => action(cancel, async () => {
      directory = await request("/api/peers/invites", "DELETE");
      render();
    }), "link remove");
    cancel.hidden = !directory.invitations;
    const generate = button("生成配对码", "link", async () => {
      if (!address.reportValidity()) return;
      if (role.value === "manage" && !await confirmAction("授予管理权限？", "使用此码的服务器可以编辑 " + localLabel(directory) + " 的转发、白名单、对外访问地址、DNS 和超时等参数，可随时单独撤销。", "生成管理配对码", false)) return;
      const selectedRole = role.value;
      await action(generate, async () => {
        const inv = await request("/api/peers/invites", "POST", { address: address.value.trim(), role: selectedRole });
        const copy = button("复制", "copy", () => copyText(inv.code, copy), "secondary");
        const code = h("textarea", { rows: 2, readonly: true, "aria-label": "新配对码", spellcheck: "false", onclick: e => e.target.select() }, inv.code);
        output.replaceChildren(h("div", { class: "pair-code" }, code, copy),
          h("p", { class: "hint" }, "此码" + roleName(selectedRole) + "，仅用一次，" +
            new Date(inv.expires).toLocaleTimeString("zh-CN") + " 过期。请通过可信渠道传递。"));
        directory.invitations++;
        cancel.hidden = false;
        code.select();
      });
    }, "primary");
    return h("section", { class: "invite-form" },
      h("div", { class: "peer-heading" }, h("h3", {}, "授权新管理端")),
      !window.isSecureContext && h("p", { class: "hint" }, "面板连接未加密，建议在被控端通过终端或 SSH 隧道生成配对码。"),
      h("div", { class: "invite-inputs" }, field("对方连接本机的地址", address), field("权限", role), generate),
      output, cancel);
  }
  reload();
}

import { scopes, workEvents, maySubscribe, policyEditor, describeGrant } from "./grant-policy.js";
import { request } from "./api.js";
import { h, button, iconButton, confirmAction, copyText, empty, formatTime, segment, toast } from "./ui.js";
import { icon } from "./icons.js";
import { call, check, checked, field, hint, line, pick, selection, workSheet } from "./shared.js";

const kinds = { service: "服务密钥", oauth: "OAuth 2.0", connector: "出站连接器" };
const glyph = { service: "code", oauth: "shield", connector: "route" };
const labels = { ...scopes,
  "servers:read": "节点状态", "rules:read": "查看规则", "rules:toggle": "启停规则",
  "rules:write": "增删改规则", "targets:read": "查看目标地址",
  "metrics:read": "流量", "alerts:read": "告警", "events:read": "实时状态",
};
const events = { ...workEvents,
  "server.online": "上线", "server.offline": "离线", "server.status": "进程变化",
  "rules.changed": "规则变化", "alert.raised": "发生告警", "alert.resolved": "告警恢复",
};
const permissions = [["status", "仅节点状态"], ["read", "只读规则"], ["toggle", "启停规则"], ["write", "编辑规则"]];
const roleOf = g => permissions.filter(([key]) => key === "status" || g.scopes.includes("rules:" + key)).at(-1);
const roleSummary = g => g.scopes.includes("rules:write") ? "编辑规则"
  : g.scopes.some(k => ["rules:create","rules:update","rules:delete","rules:manage_own","paths:write"].includes(k)) ? "按操作授权" : roleOf(g)[1];
const expires = row => !row.permanent && !(Date.parse(row.expires_at) > Date.now());
const input = (label, value, other = {}) => h("input", { type: "text", "aria-label": label, value, autocomplete: "off", spellcheck: "false", ...other });
const copy = value => button("复制", "copy", e => copyText(value, e.currentTarget), "secondary");
const address = (name, value) => h("div", { class: "integration-address" },
  h("div", {}, hint(name), h("code", {}, value)), copy(value));
const secondary = (name, action, symbol) => button(name, symbol, action, "secondary");

function grantEditor(directory, source, signal) {
  const rows = new Map();
  const list = h("div", { class: "grant-list" });
  const add = pick("选择要授权的服务器", [], "");
  const more = secondary("加入授权范围", () => insert({ server_id: add.value, scopes: ["servers:read", "rules:read"] }), "plus");
  const nodeNames = new Map(directory.map(n => [n.id, n.name]));
  function refresh() {
    add.replaceChildren(...directory.filter(n => !rows.has(n.id)).map(n => h("option", { value: n.id }, n.name)));
    more.disabled = add.disabled = !add.options.length;
  }
  function insert(g) {
    const id = g.server_id;
    if (!id || rows.has(id)) return;
    const name = nodeNames.get(id) || "已移除的服务器";
    const level = pick(name + " 的规则权限", permissions, roleOf(g)[0]);
    const target = check("目标地址", "targets:read", g.scopes.includes("targets:read"));
    const choices = h("div", { class: "grant-checks" }, target,
      ["metrics:read", "events:read", "alerts:read"].map(k => check(labels[k], k, g.scopes.includes(k))));
    const visible = pick("可见规则", [["all", "全部规则"], ["some", "指定规则"]], g.rule_ids ? "some" : "all");
    const writable = pick("可操作范围", [["all", "全部可见规则"], ["some", "指定规则"]], g.write_ids ? "some" : "all");
    const viewField = field("可见范围", visible), writeField = field("可操作范围", writable);
    const ruleList = h("div", { class: "grant-rules" });
    const note = hint();
    const selected = new Set(g.rule_ids || []), editable = new Set(g.write_ids || []);
    let rules, pending;
    const advanced = policyEditor(g, name, directory, level, target, render);
    const canToggle = () => ["toggle", "write"].includes(level.value);
    const canWrite = () => canToggle() || advanced.controlsExisting();
    function drawRules() {
      ruleList.replaceChildren();
      if (ruleList.hidden) return;
      if (!rules) {
        ruleList.append(hint("正在读取此服务器的规则…"));
        if (!pending) pending = call(id, "/api/rules", "GET", undefined, undefined, signal).then(result => {
          rules = result.rules || [];
          drawRules();
        }).catch(() => {
          pending = null;
          ruleList.replaceChildren(hint("无法读取规则，请检查连接。"), secondary("重新读取", drawRules, "reload"));
        });
        return;
      }
      if (!rules.length) { ruleList.append(hint("这台服务器还没有规则。")); return; }
      const view = visible.value === "some";
      const edit = canWrite() && writable.value === "some";
      ruleList.append(h("div", { class: "grant-rule hint" }, h("span", {}, "规则与监听端口"), view && "可见", edit && "可操作"));
      for (const rule of rules) {
        const label = rule.name + " · " + rule.listen_port;
        const show = h("input", { type: "checkbox", "aria-label": "可见 " + label, checked: selected.has(rule.id) });
        const allow = h("input", { type: "checkbox", "aria-label": "可操作 " + label, checked: editable.has(rule.id), disabled: view && !show.checked });
        show.onchange = () => {
          if (show.checked) selected.add(rule.id);
          else { selected.delete(rule.id); editable.delete(rule.id); allow.checked = false; }
          allow.disabled = !show.checked;
        };
        allow.onchange = () => allow.checked ? editable.add(rule.id) : editable.delete(rule.id);
        ruleList.append(h("div", { class: "grant-rule" }, h("span", {}, label),
          view && h("label", {}, show), edit && h("label", {}, allow)));
      }
    }
    function render() {
      const hasRules = level.value !== "status";
      viewField.hidden = !hasRules;
      writeField.hidden = !canWrite();
      target.hidden = !hasRules;
      const box = target.querySelector("input");
      box.disabled = level.value === "write" || advanced.needsTargets();
      if (box.disabled) box.checked = true;
      ruleList.hidden = !hasRules || (visible.value === "all" && (!canWrite() || writable.value === "all"));
      note.textContent = level.value === "write" ? ruleList.hidden
        ? "可新增、修改和删除规则。包含未来新增的规则，请只授予可信应用。"
        : "限定范围后，只能修改或删除指定规则，不能新增。"
        : level.value === "toggle" ? "仅允许改变启用状态，不能修改地址、端口或来源。" : "";
      note.hidden = !note.textContent;
      drawRules();
    }
    const box = h("div", { class: "grant-box group" },
      h("div", { class: "grant-head" }, icon("server", 19), h("strong", {}, name),
        iconButton("移除授权 " + name, "close", () => { rows.delete(id); box.remove(); refresh(); })),
      h("div", { class: "grant-fields" }, advanced.select, field("规则权限", level)), choices, h("div", { class: "grant-fields" }, viewField, writeField), ruleList, note, advanced.section);
    for (const item of [level, visible, writable]) item.onchange = render;
    rows.set(id, () => {
      const hasRules = level.value !== "status";
      const scopes = ["servers:read", ...checked(choices).filter(k => hasRules || k !== "targets:read")];
      if (hasRules) scopes.push("rules:read");
      if (canToggle()) scopes.push("rules:toggle");
      if (level.value === "write") scopes.push("rules:write");
      const grant = { server_id: id, scopes };
      if (!ruleList.hidden) {
        if (!rules) throw new Error("请先读取 " + name + " 的规则。");
        const allowed = rules.map(r => r.id);
        if (visible.value === "some") {
          grant.rule_ids = allowed.filter(k => selected.has(k));
          if (!grant.rule_ids.length) throw new Error("请为 " + name + " 选择可见规则。");
        }
        if (canWrite() && writable.value === "some") {
          grant.write_ids = (grant.rule_ids || allowed).filter(k => editable.has(k));
          if (!grant.write_ids.length) throw new Error("请为 " + name + " 选择可操作规则。");
        }
      }
      return advanced.apply(grant);
    });
    list.append(box); refresh(); render();
  }
  for (const row of source) insert(row);
  refresh();
  return {
    element: h("section", { class: "grant-editor" }, h("h3", {}, "服务器与权限"), list,
      h("div", { class: "grant-add" }, add, more)),
    value() {
      if (!rows.size) throw new Error("请至少授权一台服务器。");
      return [...rows.values()].map(read => read());
    },
  };
}

export function showApps(ctx) {
  const work = workSheet("应用接入", "integration-sheet");
  const { dlg, body, run, actions, signal } = work;
  const load = path => request(path, "GET", undefined, signal);
  const change = (label, symbol, fn, style = "primary") => button(label, symbol, e => run(fn, e.currentTarget, true), style);
  const back = () => secondary("返回列表", () => run(home));
  let directory = [], users = [], registry;
  const nodeName = id => directory.find(n => n.id === id)?.name || (id === "local" ? "本机" : id.slice(0, 12));
  const root = app => "/api/apps/" + app.id;
  const page = (heading, ...children) => {
    work.error.textContent = "";
    dlg.querySelector("h2").textContent = heading;
    body.replaceChildren(...children.filter(child => child != null && child !== false));
    body.scrollTop = 0;
  };
  function navigation(selected) {
    return segment("接入功能", [["apps", "应用"], ["access", "我的授权"], ["audit", "审计"]], selected,
      value => run({ apps: home, access, audit }[value]), "integration-tabs");
  }
  const title = app => h("div", { class: "integration-title" }, h("span", { class: "app-glyph integration-" + app.kind }, icon(glyph[app.kind], 23)),
    h("div", {}, h("strong", {}, app.name), hint(kinds[app.kind], " · ", app.tenant)));
  function ruleDetails(g) {
    const ids = g.rule_ids || g.write_ids;
    if (!ids?.length) return null;
    const content = h("div", { class: "integration-rule-details" });
    const panel = h("details", {}, h("summary", {}, "核对指定规则"), content);
    panel.addEventListener("toggle", async () => {
      if (!panel.open) return;
      content.replaceChildren(hint("正在读取当前规则…"));
      try {
        const result = await call(g.server_id, "/api/rules", "GET", undefined, undefined, signal);
        const rules = new Map(result.rules.map(r => [r.id, r]));
        content.replaceChildren(...ids.map(id => {
          const rule = rules.get(id);
          const editable = g.scopes.includes("rules:toggle") && (!g.write_ids || g.write_ids.includes(id));
          return line(h("span", {}, rule ? rule.name + " · " + rule.listen_port : "已移除的规则", " · ", id),
            hint(editable ? roleOf(g)[1] : "只读"));
        }), hint("显示当前配置。实际操作还需通过被控端的授权和规则身份校验。"));
      } catch {
        content.replaceChildren(hint("节点当前不可读，请稍后核对。"));
      }
    });
    return panel;
  }
  const summary = grants => h("ul", { class: "group integration-grants" }, grants.map(g => h("li", {},
    h("strong", {}, nodeName(g.server_id)), h("span", {}, roleSummary(g)),
    hint(g.rule_ids ? "可见 " + g.rule_ids.length + " 条" : g.scopes.includes("rules:read") ? g.own_only ? "自建规则" : g.policies || g.path_ids ? "按范围可见" : "全部规则" : "节点状态",
      g.write_ids ? " · 可操作 " + g.write_ids.length + " 条" : "",
      ...g.scopes.filter(k => !["rules:read","rules:toggle","rules:write","servers:read"].includes(k)).map(k => " · " + labels[k])), describeGrant(g,nodeName), ruleDetails(g))));
  function downloadSpec(event) {
    event.preventDefault();
    const link = event.currentTarget;
    run(async () => {
      // Keep the same-origin fetch in this tab. A browser download manager
      // may start a separate TLS session that lacks the tab's certificate trust.
      const response = await fetch(link.href, { signal, redirect: "error", cache: "no-store" });
      if (!response.ok || !response.headers.get("Content-Type")?.startsWith("application/yaml")) {
        throw new Error("接口文档不可用，请核对程序版本。");
      }
      const url = URL.createObjectURL(await response.blob());
      const anchor = h("a", { href: url, download: link.download, hidden: true });
      dlg.append(anchor);
      anchor.click();
      anchor.remove();
      setTimeout(() => URL.revokeObjectURL(url), 10000);
    });
  }
  async function home() {
    work.loading();
    const [apps, peers, team] = await Promise.all(["/api/apps", "/api/peers", "/api/users"].map(load));
    registry = apps;
    users = team.users || [];
    directory = [{ id: "local", name: (peers.hostname || "管理端") + "（本机）" }, ...peers.servers];
    const intro = h("div", { class: "integration-connection" },
      address("第三方接口", apps.origin + "/api/v1"),
      h("a", { href: "openapi.yaml", download: "realmctl-v1.yaml", onclick: downloadSpec, class: "btn secondary" }, icon("download", 17), "OpenAPI"));
    const rows = apps.items.map(app => {
      const live = app.kind === "connector" && app.connector?.connected;
      const status = app.paused ? "已暂停" : expires(app) ? "已过期" : app.webhook_failed ? "投递失败" :
        app.kind === "connector" ? live ? "已连接" : "等待连接" : app.kind === "oauth" ? app.oauth_sessions + " 个会话" : "有效";
      return h("button", { type: "button", class: "integration-row", onclick: () => detail(app) },
        title(app), h("div", { class: "app-state" }, h("span", { class: app.paused || expires(app) || app.webhook_failed ? "warn" : (app.kind === "connector" && !live || app.kind === "oauth" && !app.oauth_sessions) ? "waiting" : "" }, status),
          hint(app.grants.length + " 台服务器" + (app.permanent ? " · 永久有效" : ""))), icon("next", 16));
    });
    const local = apps.origin.startsWith("http://");
    const fromAPI = !!document.querySelector("dialog.services-sheet[open]");
    const guidance = h("section",{class:"connection-guide group"},
      h("div",{},h("strong",{},"应用可以做什么"),
        hint("给每个脚本、机器人或其他面板单独授权。例如，只让监控机器人读取指定服务器的流量。")),
      h("div",{},h("strong",{},local ? "API 仅供本机调用" : "已配置外部 API 地址"),
        hint(local ? "本机脚本和出站连接器无需开启独立 API。外部系统要主动连接时，再配置 HTTPS 入口。" : "请为调用方创建应用，按需选择服务器和操作权限。"),
        button(fromAPI?"返回 API 设置":"配置 API 入口","settings",()=>{
          dlg.close();
          if(!fromAPI) ctx.apiSettings();
        },"link")));
    page("应用接入", navigation("apps"), guidance, intro,
      rows.length ? h("div", { class: "group" }, rows) : empty("code", "还没有接入应用", "为运维平台或机器人签发独立密钥，无需分享管理员密码。"));
    actions(secondary("刷新", () => run(home), "reload"), button("新增应用", "plus", () => edit(), "primary"));
  }
  function showKey(app, key, webhook = false) {
    const label = webhook ? "Webhook 签名密钥" : app.kind === "oauth" ? "客户端密钥" : app.kind === "connector" ? "连接器签名密钥" : "应用密钥";
    const secret = h("textarea", { readonly: true, "aria-label": label, rows: 3, autocomplete: "off", spellcheck: "false", onclick: e => e.currentTarget.select() }, key);
    page("请保存密钥", title(app), address(app.kind === "oauth" ? "Client ID" : "应用 ID", app.id),
      h("div", { class: "integration-secret" }, line(h("strong", {}, label), copy(key)), secret),
      hint("密钥仅在这里展示一次。请交给可信服务端保管，勿放进前端代码、URL 或日志。"),
      app.kind === "service" && !webhook && address("调用地址", registry.origin + "/api/v1"),
      app.kind === "oauth" && address("OAuth 元数据", registry.origin + "/.well-known/oauth-authorization-server"));
    actions(button("已保存，返回列表", "check", () => run(home), "primary"));
  }
  function edit(app) {
    const name = input("应用名称", app?.name, { placeholder: "例如 值班机器人", maxlength: 40, required: true });
    const kind = pick("接入方式", Object.entries(kinds), app?.kind || "service");
    const tenant = input("租户标识", app?.tenant || "default", { maxlength: 64 });
    const callback = input("回调地址", app?.redirect_uri, { type: "url", placeholder: "https://example.org/callback" });
    const receiver = input("接收端地址", app?.connector_url, { type: "url", placeholder: "https://example.org/poll" });
    const subject = pick("确认授权的用户", [["owner", "本机管理员"], ...users.map(u => [u.id, u.name])], app?.subject || "owner");
    for (const control of [kind, tenant, subject, callback, receiver]) control.disabled = !!app;
    const keep = app && !app.permanent && !expires(app);
    const duration = pick("有效期", [...keep ? [["keep", "保留原到期时间"]] : [],
      ["1", "1 天"], ["7", "7 天"], ["30", "30 天"], ["90", "90 天"], ["365", "365 天"], ["permanent", "永久有效"]], app?.permanent ? "permanent" : keep ? "keep" : "30");
    const lifetime = hint();
    function describeLifetime() {
      lifetime.hidden = duration.value !== "permanent";
      lifetime.textContent = kind.value === "oauth" ? "客户端长期有效，用户授权和访问令牌仍按期过期。"
        : "密钥不会自动到期。建议仅授予必要权限，可随时暂停、轮换或撤销。";
    }
    duration.onchange = describeLifetime;
    const oauth = h("div", { class: "grant-fields" }, field("回调地址", callback), field("确认授权的用户", subject));
    const connector = field("接收端地址", receiver, "连接器将主动连接此 HTTPS 地址。接收端只应由你信任的服务运营。");
    const desc = hint();
    const explain = () => {
      describeLifetime();
      oauth.hidden = kind.value !== "oauth";
      connector.hidden = kind.value !== "connector";
      desc.textContent = {
        service: "服务端持有独立密钥。适合同机脚本、机器人和自托管面板。",
        oauth: "用户核对授权码后，第三方服务通过 PKCE 换取短期令牌。",
        connector: "本机主动连接第三方服务，无需为管理端新增入站端口。",
      }[kind.value];
    };
    kind.onchange = explain; explain();
    const grant = grantEditor(directory, app?.grants || [], signal);
    const extra = h("details", { class: "work-help", open: tenant.value !== "default" },
      h("summary", {}, "高级设置 · 租户"), field("租户标识", tenant, "同一应用需要区分多个租户时使用。"));
    page(app ? "编辑权限" : "新增应用", field("应用名称", name),
      h("div", { class: "grant-fields" }, field("接入方式", kind), field("有效期", duration)),
      desc, lifetime, oauth, connector, grant.element, extra,
      app && hint("修改授权会清空该应用旧的待发事件，并使已有 OAuth 会话失效。"));
    name.focus();
    actions(back(), change(app ? "保存权限" : "创建应用", "check", async () => {
      const payload = {
        name: name.value.trim(), kind: kind.value, tenant: tenant.value.trim(),
        ...(duration.value === "permanent" ? {permanent:true} : {
          expires_at: duration.value === "keep" ? app.expires_at : new Date(Date.now() + Number(duration.value) * 86400000).toISOString(),
        }),
        grants: grant.value(),
      };
      if (!payload.name) throw new Error("请输入应用名称。");
      if (kind.value === "oauth") {
        payload.redirect_uri = callback.value.trim();
        payload.subject = app?.subject || subject.value;
      }
      if (kind.value === "connector") payload.connector_url = receiver.value.trim();
      const message = summary(payload.grants);
      if (payload.grants.some(g => g.scopes.some(s => ["rules:write","rules:create","rules:update","rules:delete","rules:manage_own","paths:write","health:check"].includes(s))) &&
        !await confirmAction("授予规则编辑权限？", h("div", {}, "请核对可操作范围、审批要求和应用权限。", message), "确认授权", false)) return;
      const result = await request(app ? root(app) : "/api/apps", app ? "PUT" : "POST", payload);
      if (result.key) showKey(result.app, result.key);
      else { await home(); toast("应用权限已更新"); }
    }));
  }
  function detail(app) {
    const post = async (action, message) => {
      await request(root(app) + "/" + action, "POST");
      await home();
      toast(message);
    };
    page("应用详情", title(app), address("应用 ID", app.id), line(hint(app.permanent ? "永久有效" : "到期时间 " + formatTime(app.expires_at)),
      expires(app) && h("strong", { class: "warn" }, "已过期")),
      app.kind === "oauth" && address("回调地址", app.redirect_uri),
      app.kind === "connector" && h("div", {}, address("接收端地址", app.connector_url),
        hint(app.connector?.connected ? "已连接" : "等待连接", " · 最近检查 ", formatTime(app.connector?.checked_at),
          app.connector?.problem && " · " + app.connector.problem)),
      summary(app.grants),
      app.kind === "service" && h("section", { class: "integration-hook group" },
        line(h("strong", {}, "Webhook"), secondary(app.webhook_url ? "编辑订阅" : "添加订阅", () => hook(app), "bell")),
        app.webhook_url ? hint(app.webhook_url) : hint("节点离线、恢复或规则变化时，将通知投递到指定服务。"),
        app.webhook_url && hint(app.webhook_events.map(k => events[k]).join("、"), " · 等待 ", app.webhook_pending, " · 失败 ", app.webhook_failed),
        app.webhook_url && line(change("发送测试", "arrow", () => post("test", "测试已加入队列"), "link"),
          app.webhook_failed > 0 && change("重试失败事件", "reload", () => post("retry", "已重新排队"), "link"),
          change("取消订阅", "disconnect", async () => {
            if (!await confirmAction("取消订阅？", "将停止投递并清除此订阅的队列。", "取消订阅")) return;
            await request(root(app) + "/webhook", "DELETE"); await home();
          }, "link remove"))),
      line(secondary("编辑权限", () => edit(app), "edit"),
        change(app.paused ? "恢复应用" : "暂停应用", "lock", async () => {
          if (!await confirmAction(app.paused ? "恢复应用？" : "暂停应用？",
            app.paused ? "有效服务密钥可继续使用。恢复前请确认应用仍然可信。" : "此应用的请求和令牌将停止生效，已配置的转发保持运行。",
            app.paused ? "恢复" : "暂停", !app.paused)) return;
          await post(app.paused ? "resume" : "pause", app.paused ? "已恢复" : "已暂停");
        }, "secondary"),
        change("轮换密钥", "sync", async () => {
          if (!await confirmAction("轮换密钥？", "原密钥和已签发的 OAuth 令牌立即失效。请及时更新接入服务。", "轮换密钥")) return;
          const result = await request(root(app) + "/rotate", "POST");
          showKey(result.app, result.key);
        }, "secondary"),
        app.kind === "oauth" && app.oauth_sessions > 0 && change("断开全部会话", "disconnect", async () => {
          if (await confirmAction("断开全部会话？", "此应用需要用户重新授权。", "断开")) await post("disconnect", "已断开");
        }, "secondary"),
        secondary("查看审计", () => run(() => audit(app.id)), "log")));
    actions(back(), change("撤销应用", "trash", async () => {
      if (!await confirmAction("撤销应用？", "将删除「" + app.name + "」的授权和待发事件。未核对的回执和已保存的规则会保留。", "撤销应用")) return;
      await request(root(app), "DELETE"); await home(); toast("应用已撤销");
    }, "danger"));
  }
  function hook(app) {
    const endpoint = input("Webhook 地址", app.webhook_url, { type: "url", placeholder: "https://example.org/events" });
    const options = Object.entries(events).filter(([k]) => app.grants.some(g => maySubscribe(g, k)));
    const subscriptions = selection("订阅事件", options.map(([k, name]) => check(name, k, app.webhook_events?.includes(k))));
    page("订阅 Webhook", title(app), field("Webhook 地址", endpoint, "请使用公网 HTTPS 地址，不含查询参数和密钥。"),
      options.length ? subscriptions : hint("请先为应用开启「实时状态」权限。"),
      hint("只发送已获授权的状态摘要。保存会生成新的签名密钥，并清除原订阅队列。"));
    actions(secondary("返回详情", () => detail(app)), options.length > 0 && change("保存订阅", "check", async () => {
      if (!checked(subscriptions).length) throw new Error("请选择至少一种事件。");
      const updated = await request(root(app) + "/webhook", "PUT", { url: endpoint.value.trim(), events: checked(subscriptions) });
      showKey(updated.app, updated.webhook_secret, true);
    }));
  }
  async function access() {
    work.loading();
    const [data, servers] = await Promise.all([load("/api/authorizations"), load("/api/peers")]);
    directory = [{ id: "local", name: "本机" }, ...(servers.servers || [])];
    const pending = data.pending.map(item => {
      const code = input("授权码", "", { maxlength: 11, placeholder: "XXXXX-XXXXX", autocapitalize: "characters" });
      const decide = approve => async () => {
        const entered = code.value.trim().toUpperCase();
        if (!/^[A-F0-9]{5}-?[A-F0-9]{5}$/.test(entered) || !entered.endsWith(item.code_suffix)) throw new Error("请填写此次申请对应的完整授权码。");
        if (approve && !await confirmAction("允许「" + item.name + "」接入？", "请确认这是你发起的请求，且已核对服务器和操作权限。", "允许接入", false)) return;
        await request("/api/authorizations/" + (approve ? "approve" : "deny"), "POST", { code: entered, app_id: item.app_id });
        await access(); toast(approve ? "已授权，请返回第三方应用" : "已拒绝");
      };
      const filtered = item.grants.map(g => ({ ...g, scopes: g.scopes.filter(k => item.scopes.includes(k)),
        rule_ids: item.scopes.includes("rules:read") ? g.rule_ids : undefined,
        write_ids: item.scopes.includes("rules:toggle") ? g.write_ids : undefined }));
      return h("section", { class: "integration-approval group" }, h("h3", {}, item.name), hint("租户 ", item.tenant, " · 授权码末四位 ", item.code_suffix),
        hint(item.device ? "设备授权" : item.redirect_uri, " · ", formatTime(item.expires_at), " 到期"),
        summary(filtered), field("输入对方显示的授权码", code),
        line(change("拒绝", null, decide(false), "secondary"), change("允许接入", "check", decide(true))));
    });
    const sessions = data.active.map(item => h("li", { class: "actor-row" },
      h("div", {}, h("strong", {}, item.name), hint(item.tenant + " · " + item.scopes.map(k => labels[k]).join("、")), hint(formatTime(item.expires_at), " 到期")),
      change("断开", "disconnect", async () => {
        if (!await confirmAction("断开此授权？", "该会话的访问令牌和刷新令牌都会失效。", "断开")) return;
        await request("/api/authorizations/disconnect", "POST", { session_id: item.session_id }); await access();
      }, "link remove")));
    page("应用接入", ctx.owner && navigation("access"),
      hint("在这里核对第三方应用的授权申请，或断开已授权的会话。普通面板操作无需授权。"),
      pending.length > 0 && hint("请核对申请来源，只批准你刚刚发起的请求。"), ...pending,
      sessions.length > 0 && h("h3", {}, "已授权会话"), sessions.length > 0 && h("ul", { class: "group" }, sessions),
      !pending.length && !sessions.length && empty("shield", "暂无授权", "从第三方服务发起授权后，回到这里刷新并核对授权码。"));
    actions(secondary("刷新", () => run(access), "reload"));
  }
  async function audit(id) {
    work.loading();
    const { items } = await load("/api/apps/audit" + (id ? "?app_id=" + id : ""));
    const names = new Map(registry.items.map(a => [a.id, a.name]));
    page("应用接入", navigation("audit"), hint(id ? "当前应用最近的请求与授权变更" : "最近的请求与授权变更"),
      items.length ? h("div", { class: "group integration-log" }, items.map(row => h("details", {},
        h("summary", {}, h("span", {}, h("strong", {}, names.get(row.app_id) || row.app_id.slice(0, 10)), hint(row.action)),
          h("span", { class: row.status >= 400 || !row.status ? "warn" : "" }, row.status || "失败"), hint(formatTime(row.at, true))),
        hint("节点 ", row.server_id ? nodeName(row.server_id) : "—", " · 耗时 ", row.duration_ms || 0, " ms"),
        row.result && hint(row.result), row.request_id && hint("请求 ID ", row.request_id),
        row.operation_id && hint("操作 ID ", row.operation_id)))) : empty("log", "暂无请求记录", "应用首次调用后会显示在这里。"));
    actions(id && secondary("全部记录", () => run(() => audit())), secondary("刷新", () => run(() => audit(id)), "reload"));
  }
  run(ctx.owner ? home : access);
}

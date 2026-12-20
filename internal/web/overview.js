import { preference } from "./api.js";
import { icon } from "./icons.js";
import { h, button, iconButton, busy, toast, empty, segment, formatTime, sheet, copyText, filterList, endpoint, protocols } from "./ui.js";
import { ruleEditor, allowEditor, sourceCell } from "./lists.js";
import { entryHost } from "./ports.js";

function heading(title, label, url) {
  return h("div", { class: "section-head" }, h("h2", {}, title),
    h("a", { href: "#" + url }, label, icon("next", 14)));
}

function diagram(ov) {
  const targets = new Set((ov.paths || []).map(path => path.remote));
  function node(id, title, subtitle, href) {
    return h("a", { class: "node", href },
      h("img", { src: id + ".svg", alt: "", width: 86, height: 80 }),
      h("strong", {}, title), h("span", {}, subtitle));
  }
  const link = () => h("span", { class: "connector", "aria-hidden": "true" }, icon("next", 16));
  return h("div", { class: "flow", "aria-label": "转发路径", role: "group" },
    node("sources", "来源白名单", ov.source_count + " 个地址", "#/allow"),
    link(),
    node("relay", ov.remote ? "被控端监听" : "本机监听", ov.port_count + " 个端口", "#/rules"),
    link(),
    node("destination", "目标机器", (ov.target_count ?? targets.size) + " 台", "#/rules"));
}

function preview(ctx) {
  const dlg = sheet("配置预览", "preview");
  const body = h("div", { class: "preview-body" });
  const pre = h("pre", { tabindex: "0" });
  const copy = button("复制", "copy", () => copyText(pre.textContent, copy), "secondary");
  const options = h("div", { class: "preview-options" });
  async function read() {
    body.replaceChildren(h("p", {}, "正在读取配置…"));
    try {
      const data = await ctx.get("/api/preview");
      const script = { nft: data.nft, iptables: data.iptables }[data.backend];
      const tabs = segment("配置类型", [["toml", "realm.toml"], ["firewall", "防火墙"]], "toml", id => {
        if (id === "toml") pre.textContent = data.toml;
        else pre.textContent = script || (data.backend === "off" ? "防火墙管理已关闭。" : "没有可用的防火墙后端。");
        copy.disabled = id !== "toml" && !script;
        pre.scrollTop = pre.scrollLeft = 0;
      });
      pre.textContent = data.toml;
      options.replaceChildren(tabs, copy);
      body.replaceChildren(options, pre, h("p", { class: "hint" }, "按已保存的规则和当前配额暂停状态生成。实际应用结果请查看同步状态。"));
    } catch (e) {
      body.replaceChildren(empty("warning", "无法读取配置", e.message, button("重试", "reload", read, "secondary")));
    }
  }
  dlg.append(body);
  dlg.showModal();
  read();
}

function statusLine(ctx) {
  const { ov } = ctx;
  const backend = { nft: "nftables", iptables: "iptables", off: "已关闭" }[ov.firewall_backend] || "未检测到";
  return h("div", { class: "status-line" },
    h("span", { title: ov.firewall_error || "防火墙" }, icon("shield", 17), backend),
    h("span", { title: "上次同步" }, icon("sync", 16), "上次同步 ", formatTime(ov.last_sync, true)),
    ov.reload?.mode && h("span", { title: "上次同步保留 " + ov.reload.kept + " 个进程" },
      icon("route", 16), ov.reload.mode === "ports" ? "按端口 · " + ov.reload.workers + " 个进程" : "单进程"),
    button("配置预览", "code", () => preview(ctx), "link"));
}

function setup(ctx) {
  const { ov } = ctx;
  if (ctx.readOnly) return empty("rules", "还没有转发规则", "当前服务器授予了只读权限。");
  const needsSource = !ov.source_count && ov.firewall_backend !== "off";
  const step = (symbol, title, hint, action) => h("li", {}, icon(symbol, 22),
    h("div", {}, h("h3", {}, title), h("p", { class: "hint" }, hint)), action);
  return h("section", {}, h("div", { class: "section-head" }, h("h2", {}, "开始配置")),
    h("ul", { class: "group setup" },
      ov.firewall_backend !== "off" && (needsSource
        ? step("shield", "设置允许访问的来源", "添加来源 IP、网段或域名。名单为空时将拒绝外部新连接。",
          button("添加来源", "plus", () => allowEditor(ctx), "secondary"))
        : step("check", "已配置来源白名单", "当前包含 " + ov.source_count + " 个来源地址或网段。",
          h("a", { class: "btn secondary", href: "#/allow" }, "查看来源"))),
      step("rules", "还没有转发规则", "将本机监听端口指向下一跳的主机和端口。",
        button("添加转发", "plus", () => ruleEditor(ctx), "secondary"))));
}

function paths(ctx) {
  const { ov } = ctx;
  const entries = ov.paths || [];
  if (!entries.length) {
    return empty("rules", "转发规则均已停用", "启用一条规则后，就能在这里看到转发路径。",
      h("a", { class: "btn secondary", href: "#/rules" }, "查看规则"));
  }
  async function edit(target, control) {
    busy(control, true);
    try {
      const { rules, revisions } = await ctx.get("/api/rules");
      if (!control.isConnected) return;
      const rule = rules.find(r => r.id === target.id);
      if (rule) ruleEditor(ctx, { ...rule, revision: revisions?.[rule.id] });
      else toast("这条规则已变更，请刷新数据。", "warning");
    } catch (e) {
      if (control.isConnected) toast(e.message, "warning");
    } finally {
      busy(control, false);
    }
  }
  const hasAccess = entries.some(p => entryHost(ctx, p.target));
  return h("div", { class: "group path-list" },
    h("div", { class: "path-row list-heading", "aria-hidden": "true" },
      h("span", {}, "名称"), h("span", {}, hasAccess ? "访问 / 监听" : ov.remote ? "被控端监听" : "本机监听"), h("span"), h("span", {}, "下一跳"), h("span", {}, "协议")),
    entries.map(p => h("div", { class: "path-row" },
      h("strong", { class: "name" }, p.name, ov.live?.rules?.[p.id]?.paused && h("small", { class: "cap-label" }, "配额暂停")), sourceCell(ctx, p, p.target), icon("arrow", 17),
      endpoint(p.remote, "下一跳"), protocols(p), !ctx.readOnly && p.id && iconButton("编辑 " + p.name, "edit", e => edit(p, e.currentTarget)))));
}

const levels = { info: "信息", warn: "警告", error: "错误", debug: "调试" };

function events(entries) {
  return h("ul", { class: "group events" }, entries.map(ev => h("li", {},
    formatTime(ev.time), h("span", { class: "level " + (Object.hasOwn(levels, ev.level) ? ev.level : "") },
      levels[ev.level] || ev.level), h("span", { class: "event-message" }, ev.msg))));
}

function pathHeading(ov) {
  const head = heading("已启用的转发", "管理规则", "/rules");
  if (ov.can_manage_targets && ov.rule_enabled) {
    const showMap = h("a", { href: "#/rules", class: "map-link", onclick: () => preference("rule-view", "map") },
      icon("route", 17), "查看路径图");
    head.insertBefore(showMap, head.lastChild);
  }
  return head;
}

export function overviewView(ctx) {
  const { ov, data } = ctx;
  const firstRun = !ov.rule_count && !ov.rule_enabled;
  return h("div", { class: "overview" },
    h("section", { class: "group summary" }, diagram(ov), statusLine(ctx)),
    !!ov.quota_paused && h("div", { class: "notice" }, icon("traffic", 17), h("span", {}, ov.quota_paused + " 条转发因配额暂停，周期重置后自动恢复。"),
      button("查看配额", null, () => ctx.go("/traffic"), "link")),
    firstRun ? setup(ctx) : h("section", {}, pathHeading(ov), paths(ctx)),
    (!firstRun || data.events?.length > 0 || data.error) && h("section", {}, heading("最近事件", "查看全部", "/log"),
      data.events?.length ? events(data.events.slice(0, 3)) : h("p", { class: "no-events" }, data.error || "暂无事件记录")));
}

export function logView({ page, data }) {
  const entries = data.events || [];
  if (!entries.length) return empty("log", "暂无事件记录", "域名解析变化、转发重启和防火墙异常会显示在这里。");
  return h("div", {}, filterList(page, entries, "搜索事件内容",
    [["all", "全部"], ["info", "信息"], ["warn", "警告"], ["error", "错误"]],
    (ev, level, query) => (level === "all" || level === ev.level) && ev.msg.toLowerCase().includes(query), events),
  h("p", { class: "footnote" }, "最多显示最近 200 条事件，时间为浏览器本地时间。"));
}

import { certificateEditor, certificateDetails, pendingCertificate } from "./api-certificates.js";
import { accessMode, accessDefaults, publicAddress, accessEndpoints, isLoopback, splitListen } from "./api-access.js";
import { address } from "./ports.js";
import { pasteEndpoint, usable } from "./endpoints.js";
import { request, logout } from "./api.js";
import { icon } from "./icons.js";
import { h, button, segment, confirmAction, toast, copyText } from "./ui.js";
import { badge, field, hint, line, pick, validateInputs, workSheet } from "./shared.js";
import { input, grid, numeric, secondary } from "./work-parts.js";

function revealInvalid(form) {
  form.addEventListener(
    "invalid",
    (event) => {
      const closed = event.target.closest("details");
      if (closed) closed.open = true;
    },
    true,
  );
}

function advanced(title, ...children) {
  return h(
    "details",
    { class: "service-more" },
    h("summary", {}, icon("next", 16), title, h("small")),
    h("div", { class: "work-form" }, children),
  );
}

function addressRow() {
  const label = h("span", { class: "hint" });
  const value = h("bdi", { dir: "ltr" });
  const copy = button("复制", "copy", () => copyText(value.textContent, copy), "link");
  return {
    el: h("div", { class: "service-address" }, label, copy, value),
    show(title, url, placeholder = "输入域名或 IP 后自动生成") {
      label.textContent = title;
      value.textContent = url || placeholder;
      copy.hidden = !url;
      copy.setAttribute("aria-label", "复制" + title);
    },
  };
}

const text = (name, value, placeholder) =>
  input(name, value || "", placeholder, { autocapitalize: "none", maxlength: 4096 });
const group = (...children) => h("section", { class: "group service-block" }, children);
const instructions = (...parts) => h("p", { class: "service-note" }, icon("shield", 17), h("span", {}, parts));
const status = (active, yes, no) => badge(active ? "ready" : "unknown", active ? yes : no);
const secret = (label, autocomplete) =>
  input(label, "", "", { type: "password", required: true, autocomplete, maxlength: 1024 });
const unitNames = {
  active: "运行中",
  inactive: "未运行",
  failed: "启动失败",
  activating: "启动中",
  deactivating: "停止中",
  unavailable: "无 systemd",
  unknown: "待核对",
};
const verbs = {
  install: "安装并启动",
  start: "启动面板",
  stop: "停止面板",
  restart: "重启面板",
  enable: "开启自启",
  disable: "关闭自启",
  uninstall: "卸载面板服务",
};
const serviceURL = (p) => (p.https ? "https://" : "http://") + p.listen;

function certificateFields(config) {
  const cert = text("证书文件", config.cert, "/etc/realmctl/fullchain.pem");
  const key = text("私钥文件", config.key, "/etc/realmctl/privkey.pem");
  return {
    el: grid(field("证书文件", cert), field("私钥文件", key)),
    fill(source) {
      cert.value = source.cert;
      key.value = source.key;
    },
    get() {
      if (!cert.value.trim().startsWith("/") || !key.value.trim().startsWith("/"))
        throw new Error("请填写管理机上的证书和私钥文件路径，均以 / 开头。");
      return { cert: cert.value.trim(), key: key.value.trim() };
    },
  };
}

export function openServices(ctx, initial = "status") {
  const w = workSheet(ctx.owner ? "服务与登录" : "登录安全", "services-sheet");
  const { body, actions, run, signal, dlg } = w;
  if (!window.isSecureContext && location.protocol !== "https:") {
    body.append(instructions("服务与凭据只能通过 HTTPS 或 SSH 本地转发维护。"));
    return;
  }
  let view,
    security,
    current = ctx.owner ? initial : "account";
  const host = h("div", { class: "service-pane work-form" });
  const tabs = segment(
    "服务设置",
    [
      ["status", "状态"],
      ["web", "面板"],
      ["api", "第三方 API"],
      ["account", "登录"],
    ],
    current,
    (id) => draw(id),
    "service-tabs",
  );
  const go = (id) => tabs.querySelector('button[value="' + id + '"]').click();
  function draw(id) {
    current = id;
    w.error.textContent = "";
    actions();
    host.replaceChildren();
    body.scrollTop = 0;
    ({ status: overview, web: webform, api: apiform, account: accountForm })[current]();
  }
  async function refresh() {
    const [account, services] = await Promise.all([
      request("/api/panel/security", "GET", undefined, signal),
      ctx.owner ? request("/api/services", "GET", undefined, signal) : null,
    ]);
    if (signal.aborted) return;
    view = services;
    security = account;
    body.replaceChildren(...(ctx.owner ? [tabs, host] : [host]));
    draw(current);
  }
  function overview() {
    const { api, core, panel, web, control } = view;
    const entry = (symbol, name, detail, mark, to) =>
      h(
        to ? "button" : "div",
        { class: "service-cell", ...(to ? { type: "button", onclick: () => go(to) } : {}) },
        h("span", { class: "service-icon" }, icon(symbol, 21)),
        h("span", {}, h("strong", {}, name), h("small", {}, detail)),
        mark,
        to && icon("next", 16),
      );
    const label = security.managed ? "常驻面板" : "临时面板";
    host.append(
      line(h("strong", {}, "本机服务"), h("bdi", {}, view.version)),
      h(
        "div",
        { class: "group service-table" },
        entry(
          "server",
          "核心服务",
          control + " · " + (core.installed ? (core.enabled ? "已开启自启" : "未开启自启") : "前台运行"),
          status(view.core_online, "运行中", "离线"),
        ),
        entry("monitor", label, location.origin, status(true, "已连接", ""), "web"),
        entry(
          "code",
          "第三方 API",
          api.pending?.origin || (api.active ? api.config.origin : "仅本机调用"),
          api.pending
            ? badge("unknown", "申请中")
            : api.problem || api.tls_problem
              ? badge("failure", "待处理")
              : status(api.active, "运行中", "未启用"),
          "api",
        ),
      ),
      h(
        "div",
        { class: "group service-table" },
        entry(
          "lock",
          "登录安全",
          security.account.enabled ? security.account.username : "临时口令",
          status(security.mfa, "双重验证", "单因素"),
          "account",
        ),
      ),
      instructions("本机控制接口只供本机使用。跨机应用请单独启用第三方 API，避免公开 " + control + "。"),
    );
    if (view.problem) host.append(hint(view.problem));
    if (api.problem) host.append(hint(api.problem));
    if (view.pending) host.append(hint("正在" + verbs[view.pending] + "，请稍后刷新。"));
    if (!security.managed && panel.active)
      host.append(hint("当前使用临时面板。常驻面板也在运行，配置地址为 " + serviceURL(web) + "。"));
    actions(secondary("刷新状态", () => run(refresh, null, true), "reload"));
  }
  function manage(verb) {
    const name = verbs[verb];
    const changing = ["start", "stop", "restart", "uninstall", "install"].includes(verb);
    const control = button(
      name,
      null,
      () =>
        run(
          async () => {
            let detail = "不会中断已有的 Realm 转发。";
            if (changing) {
              detail += ["uninstall", "stop"].includes(verb)
                ? " 当前常驻面板将下线，重新启动请从终端操作。"
                : " 访问地址为 " + serviceURL(view.web) + "，变更后需重新登录。";
              if (!security.account.enabled && !["uninstall", "stop"].includes(verb))
                detail += " 新口令请从管理机终端运行 realmctl panel password 查看。";
            }
            if (!(await confirmAction(name + "？", detail, name, ["stop", "uninstall", "restart"].includes(verb))))
              return;
            await request("/api/services/panel/" + verb, "POST", { confirm: true, revision: view.web_revision });
            if (changing && (security.managed || ["install", "start", "restart"].includes(verb))) {
              dlg.close();
              logout();
              toast("已提交" + name + "请求，请等待服务切换后再登录。");
              return;
            }
            toast("已提交" + name + "请求");
            await new Promise((resolve) => setTimeout(resolve, 1600));
            if (!signal.aborted) await refresh();
          },
          control,
          true,
        ),
      verb === "install" ? "primary" : ["stop", "uninstall"].includes(verb) ? "link remove" : "secondary",
    );
    control.disabled = !!view.pending;
    return control;
  }
  function webform() {
    const { web, panel, core } = view;
    const bind = splitListen(web.listen);
    const ip = text("面板监听 IP", bind.ip, "127.0.0.1");
    const port = numeric("面板端口", bind.port, 1);
    ip.required = true;
    pasteEndpoint(ip, port);
    const tls = pick(
      "面板连接方式",
      [
        ["local", "仅本机 · HTTP"],
        ["self", "HTTPS · 自签名"],
        ["files", "HTTPS · 指定证书"],
      ],
      web.https ? (web.cert ? "files" : "self") : "local",
    );
    const files = certificateFields(web);
    const name = text("证书名称", web.tls_name, "可选，访问域名或 IP");
    const nameField = field("自签名证书名称", name, "更改名称后，重启常驻面板会重新签发证书，请核对指纹。");
    const more = advanced(
      "监听范围",
      field("监听 IP", ip),
      nameField,
      hint("127.0.0.1 仅本机可访问。允许远程访问时，可选择 HTTPS 并填写指定网卡 IP 或 0.0.0.0。"),
    );
    const form = h(
      "form",
      { class: "work-form", onsubmit: (e) => e.preventDefault() },
      h("div", { class: "host-and-port" }, field("面板连接方式", tls), field("面板端口", port)),
      files.el,
      more,
    );
    revealInvalid(form);
    const showBind = () => {
      const value = ip.value.trim();
      more.querySelector("small").textContent = isLoopback(value)
        ? "仅本机"
        : value === "0.0.0.0" || value === "::"
          ? "所有网卡"
          : value;
    };
    let previous = tls.value;
    let tlsIP;
    ip.oninput = showBind;
    tls.onchange = () => {
      if (tls.value === "local" && previous !== "local") {
        tlsIP = ip.value;
        if (!isLoopback(tlsIP)) ip.value = "127.0.0.1";
      } else if (previous === "local" && tlsIP !== undefined) {
        ip.value = tlsIP;
        tlsIP = undefined;
      }
      previous = tls.value;
      files.el.hidden = tls.value !== "files";
      nameField.hidden = tls.value !== "self";
      showBind();
    };
    more.open = !web.https && !isLoopback(ip.value);
    tls.onchange();
    const state = panel.active
      ? badge("ready", "运行中")
      : badge(
          panel.state === "failed" ? "failure" : "unknown",
          panel.installed ? unitNames[panel.state] || "未运行" : "未安装",
        );
    const block = group(line(h("strong", {}, "常驻面板"), state));
    if (!view.can_control)
      block.append(hint("管理常驻服务需要以 root 启动 Linux systemd 核心服务。当前仍可修改面板设置。"));
    else if (!core.active) block.append(hint("请先在终端执行 sudo ./realmctl service install，启用核心服务。"));
    else if (!panel.installed)
      block.append(hint("安装后将开启自启并启动面板，临时面板会交出当前端口。"), line(manage("install")));
    else if (!panel.managed) block.append(hint("已有其他方式维护的同名服务。请在管理端核对，不会覆盖。"));
    else {
      block.append(
        line(hint(panel.enabled ? "开机自动启动" : "开机不自动启动"), manage(panel.enabled ? "disable" : "enable")),
        line(panel.active && manage("restart"), manage(panel.active ? "stop" : "start")),
        h(
          "details",
          { class: "work-help" },
          h("summary", {}, "卸载常驻面板"),
          hint("保留核心服务、账号和所有转发数据。"),
          manage("uninstall"),
        ),
      );
    }
    host.append(block, line(h("strong", {}, "访问设置")), form, instructions("保存后重启面板生效，不影响现有转发。"));
    if (view.problem) host.append(hint(view.problem));
    const save = button(
      "保存面板设置",
      "check",
      () =>
        run(
          async () => {
            if (!validateInputs(form)) return;
            if (tls.value === "local" && !isLoopback(ip.value)) {
              more.open = true;
              throw new Error("面板使用 HTTP 时请监听 127.0.0.1 或 ::1。要直接远程访问，请选择 HTTPS。");
            }
            const config = {
              listen: address(ip.value.trim(), port.value),
              https: tls.value !== "local",
              ...(tls.value === "files" ? files.get() : tls.value === "self" ? { tls_name: name.value.trim() } : {}),
            };
            if (
              !(await confirmAction(
                "保存面板访问设置？",
                "下次启动使用 " + serviceURL(config) + "。请确认防火墙、证书和访问方式。",
                "保存设置",
                false,
              ))
            )
              return;
            const next = await request("/api/services/web", "PUT", {
              config,
              revision: view.web_revision,
              confirm: true,
            });
            Object.assign(view, next);
            draw(current);
            toast("已保存，重启面板后生效");
          },
          save,
          true,
        ),
      "primary",
    );
    actions(save);
  }
  function apiform() {
    const { config, active, problem, from_flags } = view.api;
    const details = certificateDetails(view.api);
    if (view.api.pending) {
      pendingCertificate(w, host, view.api, (next) => {
        view.api = next;
        draw(current);
      });
      if (details) host.append(details);
      return;
    }
    const drafts = accessDefaults(config);
    let mode;
    const modes = segment(
      "API 访问方式",
      [
        ["direct", "直接对外访问"],
        ["proxy", "反向代理"],
        ["local", "仅本机"],
      ],
      accessMode(config),
      selectMode,
      "access-modes",
    );
    const actual = problem
      ? badge("failure", "入口异常")
      : status(active, accessMode(config) === "direct" ? "当前直接对外访问" : "当前通过反向代理", "当前仅本机");
    const domain = text("API 域名或 IP", drafts.host, "api.example.com");
    domain.required = true;
    domain.inputMode = "url";
    const port = numeric("API 对外端口", "", 1);
    const ip = text("API 监听 IP", "", "");
    ip.required = true;
    const bindPort = numeric("API 监听端口", "", 1);
    pasteEndpoint(ip, bindPort);
    const files = certificateFields(config);
    const paths = h("fieldset", { class: "work-form" }, files.el);
    const web = view.web;
    if (web.cert && web.key) {
      const reuse = button(
        "使用面板证书路径",
        "copy",
        () => {
          files.fill(web);
          w.error.textContent = "";
        },
        "link",
      );
      paths.append(line(reuse));
    }
    const certEditor = certificateEditor(view.api, files, paths, preview);
    const custom = advanced(
      "高级设置",
      h("div", { class: "host-and-port" }, field("监听 IP", ip), field("监听端口", bindPort)),
    );
    const guidance = hint();
    custom.append(guidance);
    const online = h(
      "fieldset",
      { class: "work-form" },
      h("div", { class: "host-and-port" }, field("域名或 IP", domain), field("对外端口", port)),
      certEditor.el,
      custom,
    );
    const localHost = ctx.global
      ? ctx.data.servers?.find((s) => s.id === "local")?.entry_host
      : !ctx.server && ctx.ov?.entry_host;
    const suggested = [location.hostname, localHost].find(usable);
    if (suggested && !config.origin) {
      const use = button(
        "使用 " + suggested,
        "globe",
        () => {
          domain.value = suggested;
          preview();
        },
        "link",
      );
      const row = line(use);
      row.classList.add("api-suggestion");
      online.firstChild.after(row);
      const toggle = () => (row.hidden = !!domain.value);
      domain.addEventListener("input", toggle);
      use.addEventListener("click", toggle);
    }
    const url = addressRow(),
      upstream = addressRow();
    const note = instructions("");
    const form = h(
      "form",
      { class: "work-form access-editor", onsubmit: (e) => e.preventDefault() },
      h("div", { class: "access-status" }, actual, button("管理应用授权", "code", ctx.apps, "link")),
      h("fieldset", { class: "work-form", disabled: from_flags }, modes, online),
      group(url.el, upstream.el),
      note,
    );
    revealInvalid(form);
    host.append(form);

    function normalize() {
      try {
        const parsed = publicAddress(domain.value);
        domain.value = parsed.host;
        if (parsed.port) port.value = parsed.port;
      } catch {
        // Leave unfinished input in place. Validate before confirmation.
      }
    }
    function fields() {
      return { host: domain.value, port: port.value, ip: ip.value, listenPort: bindPort.value };
    }
    function preview() {
      const direct = mode === "direct",
        local = mode === "local";
      const listen = address(ip.value.trim(), bindPort.value || (direct ? port.value : ""));
      custom.querySelector("small").textContent =
        direct && ip.value === "0.0.0.0" && !bindPort.value ? "监听所有网卡" : "监听 " + listen;
      upstream.el.hidden = mode !== "proxy";
      if (!upstream.el.hidden) {
        const valid = isLoopback(ip.value) && bindPort.validity.valid;
        upstream.show("反向代理上游", valid && "http://" + listen, "请填写本机回环 IP 和监听端口");
      }
      if (local) {
        url.show("本机调用地址", "http://" + view.control + "/api/v1");
        note.lastChild.textContent = "只供管理机上的应用使用，请勿将本机控制端口转发到公网。";
        return;
      }
      let proposed;
      try {
        proposed = accessEndpoints(fields(), config.origin);
      } catch {
        // Only a complete, valid address can be copied.
      }
      const live =
        active &&
        proposed &&
        proposed.origin === config.origin &&
        proposed.listen === config.listen &&
        mode === accessMode(config);
      url.show(live ? "调用地址" : "调用地址预览", proposed && proposed.origin.replace(/\/$/, "") + "/api/v1");
      note.lastChild.textContent = direct
        ? certEditor.note()
        : "由反向代理提供 HTTPS，转发到本机上游。无需在这里填写证书。";
    }
    function selectMode(next) {
      if (drafts[mode]) drafts[mode] = fields();
      mode = next;
      const local = mode === "local";
      online.hidden = online.disabled = local;
      certEditor.el.hidden = certEditor.el.disabled = mode !== "direct";
      if (!local) {
        const draft = drafts[mode];
        ip.value = draft.ip;
        port.value = draft.port;
        bindPort.required = mode === "proxy";
        bindPort.placeholder = mode === "direct" ? "同对外端口" : "9443";
        bindPort.value = draft.listenPort;
        guidance.textContent =
          mode === "direct"
            ? "留空监听端口时跟随对外端口。端口映射或绑定指定网卡时才需修改。"
            : "上游只允许本机回环 IP，例如 127.0.0.1 或 ::1。";
      }
      save.lastChild.textContent = local ? "切换为仅本机" : active ? "应用 API 设置" : "启用第三方 API";
      save.hidden = local && !active && !problem;
      save.disabled = from_flags || save.hidden;
      w.error.textContent = "";
      preview();
    }
    const save = button(
      "应用 API 设置",
      "check",
      () =>
        run(
          async () => {
            const local = mode === "local";
            if (!local) normalize();
            if (!validateInputs(form)) return;
            if (mode === "proxy" && !isLoopback(ip.value)) {
              custom.open = true;
              throw new Error("反向代理上游只允许本机回环 IP，例如 127.0.0.1 或 ::1。");
            }
            const next = local
              ? { disabled: true }
              : {
                  ...accessEndpoints(fields(), config.origin),
                  ...(mode === "direct" ? certEditor.value() : {}),
                };
            const message = local
              ? "关闭独立入口，断开外部应用连接。保留应用授权、上次配置和现有转发。"
              : (mode === "direct" ? "直接提供 HTTPS 服务，监听 " : "本机 HTTP 上游监听 ") +
                next.listen +
                "。对外地址为 " +
                next.origin +
                "。" +
                (next.tls_mode === "acme" ? "将向 Let’s Encrypt 提交此地址，临时监听 TCP 80 完成验证。" : "") +
                (next.tls_mode === "auto" ? "调用方需信任管理机签发的 CA。" : "") +
                (active ? "切换时现有 API 连接将断开。" : "") +
                (active && config.origin !== next.origin ? "OAuth 客户端需要重新授权。" : "");
            if (
              !(await confirmAction(
                local ? "切换为仅本机？" : "应用第三方 API 设置？",
                message,
                local ? "关闭接口" : "确认应用",
                local,
              ))
            )
              return;
            view.api = await request("/api/services/api", "PUT", {
              config: next,
              revision: view.api.revision,
              confirm: true,
            });
            draw(current);
            toast(view.api.pending ? "已开始申请可信证书" : local ? "已切换为仅本机" : "第三方 API 设置已生效");
          },
          save,
          true,
        ),
      "primary",
    );
    form.addEventListener("input", () => {
      w.error.textContent = "";
      preview();
    });
    domain.addEventListener("change", () => {
      normalize();
      preview();
    });
    selectMode(accessMode(config));
    if (view.api.tls_problem)
      host.prepend(
        h("p", { class: "host-failed", role: "alert" }, view.api.tls_problem, view.api.retry_at ? " 将自动重试。" : ""),
      );
    if (details) host.append(details);
    if (from_flags) host.append(hint("当前由 serve 参数指定，请移除命令行覆盖并重启核心服务后再从这里管理。"));
    if (problem) host.append(h("p", { class: "host-failed" }, problem));
    actions(!from_flags && save);
  }
  function accountForm() {
    const { account, mfa } = security;
    if (ctx.owner) {
      const name = text("管理员账号", account.username, "用于登录，不影响其他个人账号");
      name.autocomplete = "username";
      name.maxLength = 48;
      name.required = true;
      const before = secret("当前密码", "current-password");
      const pw = secret("新密码", "new-password");
      const twice = secret("确认新密码", "new-password");
      const form = h(
        "form",
        { class: "work-form", onsubmit: (e) => e.preventDefault() },
        field("管理员账号", name),
        account.enabled && field("当前密码", before),
        grid(field("新密码", pw), field("确认新密码", twice)),
        hint("至少 12 个字符。保存后旧口令和本机所有者的旧会话会失效，请重新登录。"),
      );
      const edit = account.enabled && advanced("修改账号或密码", form);
      if (edit) {
        host.append(group(line(h("strong", {}, account.username), badge("ready", "本机所有者")), edit));
      } else {
        host.append(line(h("strong", {}, "本机所有者"), badge("unknown", "临时口令")), form);
      }
      const save = button(
        account.enabled ? "更新登录凭据" : "设置固定账号",
        "check",
        () =>
          run(
            async () => {
              if (!validateInputs(form)) return;
              if ([...pw.value].length < 12 || pw.value !== twice.value)
                throw new Error("请填写至少 12 个字符的密码，并确认两次输入一致。");
              if (
                !(await confirmAction(
                  "更改本机所有者登录方式？",
                  "请记住新凭据。丢失密码时可在本机终端执行 realmctl panel account set 账号 重置。",
                  "保存并重新登录",
                  false,
                ))
              )
                return;
              await request("/api/panel/account", "PUT", {
                username: name.value.trim(),
                password: pw.value,
                current_password: before.value,
                revision: account.revision,
                confirm: true,
              });
              pw.value = twice.value = before.value = "";
              dlg.close();
              logout();
              toast("账号已保存，请重新登录");
            },
            save,
            true,
          ),
        "primary",
      );
      if (edit) {
        edit.ontoggle = () => {
          actions(edit.open && save);
          if (!edit.open) {
            form.reset();
            w.error.textContent = "";
          }
        };
      } else actions(save);
    }
    if (ctx.owner && account.enabled) {
      const revert = button("切回临时口令", null, () => resetLogin(account, security.managed), "link remove");
      host.append(
        h(
          "details",
          { class: "work-help" },
          h("summary", {}, "移除固定账号"),
          hint("移除后用本次面板生成的随机口令登录。重启面板时，口令会再次改变。动态验证码设置保留。"),
          revert,
        ),
      );
    }
    const setup = button(
      mfa ? "停用验证器" : "绑定验证器",
      "shield",
      () => configureFactor(mfa),
      mfa ? "link remove" : "secondary",
    );
    host.append(
      group(
        line(h("strong", {}, "动态验证码"), status(mfa, "已启用", "未启用")),
        hint("仅影响当前账号。使用验证器生成 6 位一次性验证码。"),
        line(setup),
      ),
    );
  }
  w.loading();
  run(refresh);
}

function resetLogin(account, managed) {
  const w = workSheet("切回临时口令", "factor-sheet");
  const current = secret("核对当前密码", "current-password");
  const remove = button(
    "移除并退出",
    null,
    () =>
      w.run(
        async () => {
          if (!validateInputs(current)) return;
          if (
            !(await confirmAction(
              "移除固定账号？",
              "所有管理员会话立即失效。请妥善保存接下来显示的临时口令。",
              "确认移除",
            ))
          )
            return;
          const result = await request("/api/panel/account", "DELETE", {
            current_password: current.value,
            confirm: true,
            revision: account.revision,
          });
          current.value = "";
          logout();
          const next = workSheet("本次面板临时口令", "factor-sheet bootstrap-password");
          const copy = button("复制口令", "copy", () => copyText(result.temporary, copy), "secondary");
          next.body.replaceChildren(
            group(
              h("bdi", {}, result.temporary),
              hint(
                "仅在本次面板运行期间有效，请妥善保管。" +
                  (managed
                    ? "在管理机上也可运行 realmctl panel password 查看。"
                    : "若遗失，重新启动面板可生成新口令。"),
              ),
            ),
          );
          next.actions(
            copy,
            button("已保存，去登录", null, () => next.dlg.close(), "primary"),
          );
        },
        remove,
        true,
      ),
    "danger",
  );
  w.body.replaceChildren(
    hint("请验证 " + account.username + " 的当前密码。此操作保留双重验证设置。"),
    field("当前密码", current),
  );
  w.actions(remove);
  current.focus();
}

function configureFactor(active) {
  const w = workSheet(active ? "停用动态验证码" : "绑定验证器", "factor-sheet");
  const otp = input("新的动态验证码", "", "6 位验证码", {
    type: "text",
    required: true,
    inputmode: "numeric",
    pattern: "[0-9]{6}",
    maxlength: 6,
    autocomplete: "one-time-code",
  });
  w.run(async () => {
    w.loading();
    const fields = [
      hint(
        active
          ? "输入当前未使用过的验证码。停用后仅需登录凭据。"
          : "在验证器中添加基于时间的密钥，选择 SHA-1、6 位和 30 秒。请在 5 分钟内完成验证。",
      ),
    ];
    if (!active) {
      const { secret } = await request("/api/panel/mfa/start", "POST", { confirm: true }, w.signal);
      const copy = button("复制密钥", "copy", () => copyText(secret, copy), "link");
      fields.push(group(h("bdi", {}, secret), line(copy), hint("密钥仅用于绑定，请勿转发。")));
    }
    const save = button(
      active ? "停用并重新登录" : "启用并重新登录",
      "check",
      () =>
        w.run(
          async () => {
            if (!validateInputs(otp)) return;
            await request("/api/panel/mfa/" + (active ? "disable" : "enable"), "POST", {
              confirm: true,
              code: otp.value,
            });
            w.dlg.close();
            logout();
            toast(active ? "验证器已停用" : "已绑定，请使用下一枚验证码登录");
          },
          save,
          true,
        ),
      active ? "danger" : "primary",
    );
    w.body.replaceChildren(...fields, field("动态验证码", otp));
    w.actions(save);
    otp.focus();
  });
}

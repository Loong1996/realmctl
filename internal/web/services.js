import { pasteEndpoint } from "./endpoints.js";
import { request, logout } from "./api.js";
import { icon } from "./icons.js";
import { h, button, segment, confirmAction, toast, copyText } from "./ui.js";
import { badge, field, hint, line, pick, check, validateInputs, workSheet } from "./shared.js";
import { input, grid, numeric, secondary } from "./work-parts.js";

const address = (title, current) => {
  const pos = current.lastIndexOf(":");
  const host = input(title + "监听 IP", current.slice(0, pos).replace(/^\[|\]$/g, ""), "127.0.0.1", {
    required: true,
    autocapitalize: "none",
  });
  const port = numeric(title + "端口", +current.slice(pos + 1), 1);
  pasteEndpoint(host,port);
  return {
    el: h("div", { class: "host-and-port" }, field("监听 IP", host), field("端口", port)),
    value() {
      const addr = host.value.trim().replace(/^\[|\]$/g, "");
      return (addr.includes(":") ? "[" + addr + "]" : addr) + ":" + port.value;
    },
  };
};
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
    get() {
      if (!cert.value.trim() || !key.value.trim()) throw new Error("请同时填写服务端证书和私钥的绝对路径。");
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
          api.config.listen || "仅保留本机接口",
          api.problem ? badge("failure", "待处理") : status(api.active, "运行中", "未启用"),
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
    const listen = address("面板", web.listen);
    const tls = pick(
      "面板连接方式",
      [
        ["local", "HTTP · 仅本机"],
        ["self", "HTTPS · 自签名"],
        ["files", "HTTPS · 指定证书"],
      ],
      web.https ? (web.cert ? "files" : "self") : "local",
    );
    const files = certificateFields(web);
    const name = text("证书名称", web.tls_name, "可选，访问域名或 IP");
    const nameField = field(
      "证书名称",
      name,
      "常驻面板在证书过期或名称不匹配时会在重启时重新签发，请重新核对指纹。",
    );
    const form = h(
      "form",
      { class: "work-form", onsubmit: (e) => e.preventDefault() },
      listen.el,
      field("面板连接方式", tls),
      files.el,
      nameField,
    );
    tls.onchange = () => {
      files.el.hidden = tls.value !== "files";
      nameField.hidden = tls.value !== "self";
    };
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
    host.append(
      block,
      line(h("strong", {}, "访问设置")),
      form,
      instructions("保存后重启面板生效。未保存的表单不会用于服务操作。核心服务不会随之重启。"),
    );
    if (view.problem) host.append(hint(view.problem));
    const save = button(
      "保存面板设置",
      "check",
      () =>
        run(
          async () => {
            if (!validateInputs(form)) return;
            const config = {
              listen: listen.value(),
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
    const enabled = check("启用独立的第三方 API", "enable", active || (!config.disabled && !!config.listen));
    const listen = address("API", config.listen || "127.0.0.1:9443");
    const origin = text("对外 HTTPS 地址", config.origin, "https://api.example.org:9443");
    const tls = pick(
      "API 证书方式",
      [
        ["proxy", "回环 HTTP · 由反向代理提供 HTTPS"],
        ["files", "HTTPS · 指定证书"],
      ],
      config.cert ? "files" : "proxy",
    );
    const files = certificateFields(config);
    const inputs = h(
      "fieldset",
      { class: "work-form" },
      listen.el,
      field("对外 HTTPS 地址", origin, "仅含协议、域名和可选端口。变更后 OAuth 客户端需要重新授权。"),
      field("证书方式", tls),
      files.el,
    );
    const form = h(
      "form",
      { class: "work-form", onsubmit: (e) => e.preventDefault() },
      group(
        line(enabled, status(active, "运行中", "未启用")),
        hint("决定外部系统从哪里连接 realmctl。仅使用自带面板、SSH 管理或本机脚本时，可以保持关闭。"),
      ),
      inputs,
    );
    host.append(form);
    const save = button(
      "应用 API 设置",
      "check",
      () =>
        run(
          async () => {
            if (!validateInputs(form)) return;
            const on = enabled.firstChild.checked;
            const next = on
              ? {
                  listen: listen.value(),
                  origin: origin.value.trim(),
                  ...(tls.value === "files" ? files.get() : {}),
                }
              : { disabled: true };
            if (
              !(await confirmAction(
                on ? "应用第三方 API 设置？" : "关闭第三方 API？",
                on
                  ? next.origin + " 将使用 " + next.listen + "。切换会断开已有 API 连接，请让客户端重连。"
                  : "现有跨机应用连接将断开，已生效的转发不受影响。",
                on ? "确认应用" : "关闭接口",
                !on,
              ))
            )
              return;
            view.api = await request("/api/services/api", "PUT", {
              config: next,
              revision: view.api.revision,
              confirm: true,
            });
            draw(current);
            toast(on ? "第三方 API 设置已生效" : "独立 API 已关闭");
          },
          save,
          true,
        ),
      "primary",
    );
    function sync() {
      const on = enabled.firstChild.checked;
      inputs.hidden = !on;
      inputs.disabled = !on || from_flags;
      files.el.hidden = tls.value !== "files";
      enabled.firstChild.disabled = from_flags;
      save.disabled = from_flags || (!on && !active && !problem);
    }
    tls.onchange = enabled.onchange = sync;
    sync();
    if (from_flags) host.append(hint("当前监听由 serve 参数指定，请移除命令行覆盖并重启核心服务后再从这里管理。"));
    if (problem) host.append(h("p", { class: "host-failed" }, problem));
    inputs.append(instructions("仅回环监听可省略证书。公网接入请限制来源，使用有效的 HTTPS 证书。"));
    host.append(h("section",{class:"connection-guide group"},
      h("div",{},h("strong",{},"应用接入"),hint("在这里为其他面板、脚本或机器人创建独立密钥，选择可访问的服务器和操作权限。开启 API 不会自动授予权限。"),
        button("管理应用授权","code",ctx.apps,"link"))));
    actions(save);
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
      host.append(line(h("strong", {}, "本机所有者"), status(account.enabled, "已设置账号", "临时口令")), form);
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
      actions(save);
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

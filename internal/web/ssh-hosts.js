import { pasteEndpoint } from "./endpoints.js";
import { request } from "./api.js";
import { icon } from "./icons.js";
import { h, button, iconButton, confirmAction, toast } from "./ui.js";
import { pick, field, hint, line, check, selection, validateInputs, workSheet } from "./shared.js";
import { input, grid, numeric } from "./work-parts.js";

const labels = { password: "账号密码", key: "独立私钥", system: "系统 OpenSSH" };
const address = (p) =>
  (p.user ? p.user + "@" : "") + (p.host.includes(":") ? "[" + p.host + "]" : p.host) + ":" + p.port;
const secure = () => window.isSecureContext || location.protocol === "https:";

export function sshList(work, data, reload, select) {
  const { hosts, profiles = {}, revision } = data;
  const selected = new Set(select);
  const locked = !!data.job && !data.job.done;
  const report = h("div", { class: "ssh-report", role: "status" });
  const search = input("搜索 SSH 主机", "", "按别名、地址或账号查找", { type: "search" });
  const rows = hosts.map((name) => {
    const profile = Object.hasOwn(profiles, name) ? profiles[name] : null;
    const endpoint = profile ? address(profile) : name;
    const label = check(
      h("span", {}, h("strong", {}, name), h("small", {}, profile ? endpoint : "本机 OpenSSH 配置")),
      name,
      selected.has(name),
    );
    label.firstChild.setAttribute("aria-label", "选择 " + name);
    const test = button(
      "测试",
      null,
      () =>
        work.run(
          async () => {
            report.replaceChildren(hint("正在连接 ", name, "…"));
            try {
              await request("/api/ssh/test", "POST", { target: name, revision }, work.signal);
              report.replaceChildren(h("p", { class: "host-tested" }, icon("check", 17), name + " 登录成功"));
            } catch (e) {
              report.replaceChildren();
              throw e;
            }
          },
          test,
          true,
        ),
      "link",
    );
    test.setAttribute("aria-label", "测试登录 " + name);
    const edit = profile
      ? iconButton("编辑 " + name, "edit", () => editHost(data, profile, reload))
      : iconButton("另存为别名 " + name, "plus", () => editHost(data, null, reload, name));
    edit.disabled = !secure();
    const remove = iconButton(
      "移除 " + name,
      "trash",
      () =>
        work.run(
          async () => {
            const dependent = Object.keys(data.jumps || {}).filter((id) => data.jumps[id] === name);
            if (
              !(await confirmAction(
                "从 SSH 清单移除？",
                name +
                  " 的管理通道将停用，已生效的转发继续运行。" +
                  (dependent.length ? "依赖它的 " + dependent.join("、") + " 也会失去管理连接。" : "") +
                  (profile?.auth === "key" || profile?.auth === "password" ? "保存的登录凭据会一并删除。" : ""),
                "移除主机",
              ))
            )
              return;
            await request("/api/ssh/hosts", "DELETE", { target: name, revision, confirm: true });
            toast("已移除 " + name);
            // Defer until the writing guard has been released.
            setTimeout(() => reload(), 0);
          },
          remove,
          true,
        ),
      "remove",
    );
    const item = h(
      "div",
      { class: "ssh-list-row" },
      label,
      h("span", { class: "ssh-method" }, labels[profile?.auth || "system"]),
      h("div", { class: "ssh-row-actions" }, test, edit, remove),
    );
    item.dataset.filter = (name + " " + endpoint).toLowerCase();
    return item;
  });
  const boxes = selection("SSH 安装目标", rows);
  boxes.classList.add("ssh-hosts");
  const all = button(
    "全选",
    null,
    () => {
      const shown = rows.filter((r) => !r.hidden).map((r) => r.querySelector("input"));
      const on = shown.some((el) => !el.checked);
      shown.forEach((el) => (el.checked = on));
      reflect();
    },
    "link",
  );
  const count = h("strong", {});
  function reflect() {
    const visible = rows.filter((row) => !row.hidden);
    const picked = rows.filter((row) => row.querySelector("input").checked).length;
    all.disabled = !visible.length || locked;
    all.textContent =
      visible.length && visible.every((row) => row.querySelector("input").checked) ? "取消全选" : "全选";
    count.textContent = picked ? "已选择 " + picked + " 台" : "已授权主机 · " + hosts.length;
  }
  boxes.onchange = reflect;
  search.oninput = () => {
    for (const row of rows) row.hidden = !row.dataset.filter.includes(search.value.trim().toLowerCase());
    reflect();
  };
  const add = button("添加主机", "plus", () => editHost(data, null, reload), hosts.length ? "secondary" : "primary");
  add.disabled = locked || !secure();
  const top = h(
    "div",
    { class: "ssh-host-section" },
    !secure() && hint("请改用 HTTPS 或 SSH 本地转发后维护主机凭据。"),
    line(count, hosts.length > 0 && all, add),
    hosts.length > 6 && search,
    boxes,
    report,
  );
  if (!hosts.length) {
    boxes.hidden = true;
    top.append(
      h(
        "div",
        { class: "ssh-first group" },
        icon("terminal", 26),
        h(
          "div",
          {},
          h("strong", {}, "SSH 清单为空"),
          hint("填入目标机的 SSH 地址、端口和登录方式。保存后可以先测试登录，再安装并配对。"),
        ),
      ),
    );
  }
  boxes.disabled = locked;
  reflect();
  return { boxes, top };
}

export function editHost(data, base, reload, legacy = "", joining = null) {
  const match = /^(?:([^@]+)@)?(\[[^\]]+\]|[^:]+)(?::(\d+))?$/.exec(legacy);
  const w = joining || workSheet(base ? "编辑 SSH 主机" : "添加 SSH 主机", "ssh-editor");
  const alias = input("主机别名", base?.name, joining ? "选填，例如 香港入口" : "例如 香港入口", {
    required: !joining,
    maxlength: 64,
    disabled: !!base,
  });
  const host = input("SSH 地址", base?.host ?? match?.[2]?.replace(/^\[|\]$/g, ""), "域名、IP 或 用户@主机:端口", {
    required: true,
    maxlength: 253,
    autocapitalize: "none",
  });
  const port = numeric("SSH 端口", base?.port || +match?.[3] || 22, 1);
  const user = input("登录账号", base?.user ?? match?.[1] ?? (legacy ? "" : "root"), "例如 root", {
    maxlength: 64,
    autocapitalize: "none",
  });
  pasteEndpoint(host,port,user);
  const auth = pick("登录方式", Object.entries(labels), base?.auth || (legacy ? "system" : "password"));
  const via = pick(
    "SSH 跳板",
    [["", "直接连接"], ...data.hosts.filter((n) => n !== base?.name && !data.jumps?.[n]).map((n) => [n, n])],
    base?.via || data.jumps?.[legacy] || "",
  );
  if (base?.via && !data.hosts.includes(base.via))
    via.append(h("option", { value: base.via, selected: true }, base.via + "（已移除）"));
  const secret = (title, placeholder) =>
    input(title, "", placeholder, { type: "password", autocomplete: "new-password", maxlength: 1024 });
  const password = secret("SSH 密码", "输入目标机登录密码");
  const passphrase = secret("私钥口令", "私钥未加密时可留空");
  const key = h("textarea", {
    "aria-label": "SSH 私钥",
    rows: 4,
    placeholder: "粘贴 OpenSSH 或 PEM 私钥，最多 24 KiB",
    autocomplete: "off",
    spellcheck: "false",
    maxlength: 24576,
  });
  const file = input("从文件读取私钥", "", "", { type: "file" });
  file.onchange = () =>
    w.run(async () => {
      const item = file.files[0];
      if (!item) return;
      if (!item.size || item.size > 24576) throw new Error("请选择不超过 24 KiB 的私钥文件。");
      key.value = await item.text();
    });
  const credentials = h("div", { class: "work-form" });
  const confirm = check("我已从目标机控制台核对指纹", "verified");
  const badge = h("div", { class: "ssh-trust", role: "status" });
  const box = h("section", { class: "group ssh-verify" });
  let pin = base?.fingerprint || "",
    algorithm = "",
    original = !!pin;
  const normalized = () => host.value.trim().replace(/^\[([^\]]+)\]$/, "$1");
  const suggestedName = () => {
    const suffix = +port.value === 22 ? "" : "-"+port.value;
    return "node-"+normalized().replace(/[^a-zA-Z0-9_.-]+/g,"-").slice(0,59-suffix.length)+suffix;
  };
  const identity = () => JSON.stringify([normalized(), +port.value, via.value]);
  const inspect = button(
    "获取主机指纹",
    "shield",
    () =>
      w.run(
        async () => {
          if (!validateInputs(host, port)) return;
          const before = identity();
          const result = await request(
            "/api/ssh/fingerprint",
            "POST",
            { host: normalized(), port: +port.value, via: via.value, revision: data.revision },
            w.signal,
          );
          if (before !== identity()) return;
          pin = result.fingerprint;
          algorithm = result.algorithm;
          original = pin === base?.fingerprint && base?.host === normalized() && base?.port === +port.value;
          confirm.firstChild.checked = false;
          render();
          badge.scrollIntoView({ block: "nearest" });
        },
        inspect,
        true,
      ),
    "secondary",
  );
  box.append(
    line(h("strong", {}, icon("shield", 18), "主机身份"), inspect),
    badge,
    confirm,
    hint("首次连接只获取公钥。请与目标机控制台提供的 SHA256 指纹比对，确认后再提交凭据。"),
  );
  const form = h(
    "form",
    { class: "work-form", autocomplete: "off", onsubmit: (e) => e.preventDefault() },
    legacy && hint("从 " + legacy + " 创建别名。请检查实际账号和端口，原条目及配对保留。"),
    joining && h("div", { class: "host-and-port" }, field("SSH 地址", host), field("SSH 端口", port)),
    grid(field("主机别名", alias, base ? "" : "支持中文，例如 香港入口 01"), data.hosts.length || via.value || !joining ? field("管理跳板", via) : null),
    !joining && h("div", { class: "host-and-port" }, field("SSH 地址", host), field("SSH 端口", port)),
    grid(field("登录账号", user), field("登录方式", auth)),
    box,
    credentials,
  );
  const forget = () => {
    password.value = "";
    passphrase.value = "";
    key.value = "";
    file.value = "";
  };
  w.dlg.addEventListener("close", forget, { once: true });
  const reusable = () =>
    !!base &&
    original &&
    base.auth === auth.value &&
    base.user === user.value.trim() &&
    base.host === normalized() &&
    base.port === +port.value;
  function render() {
    const native = auth.value !== "system";
    user.required = native;
    for (const option of via.options) {
      const route = data.profiles?.[option.value];
      option.disabled = !native && ["password", "key"].includes(route?.auth);
    }
    if (via.selectedOptions[0]?.disabled) via.value = "";
    box.hidden = !native;
    confirm.hidden = !pin || original;
    inspect.lastChild.textContent = pin ? "重新获取" : "获取主机指纹";
    badge.replaceChildren(
      ...(pin
        ? [hint(original ? "已固定的指纹" : algorithm || "SHA256"), h("bdi", {}, pin)]
        : [hint("尚未核对指纹")]),
    );
    const keep = reusable();
    password.placeholder = keep ? "留空保留当前密码" : "输入目标机登录密码";
    password.required = !keep;
    const detail = hint(
      keep
        ? "留空可沿用已保存的凭据。更改地址、账号或指纹后需要重新输入。"
        : "凭据在管理端加密保存。后续安装、更新和管理使用同一份授权。",
    );
    if (auth.value === "password") credentials.replaceChildren(field("SSH 密码", password), detail);
    else if (auth.value === "key")
      credentials.replaceChildren(
        field("私钥文件", file),
        field("SSH 私钥", key),
        field("私钥口令", passphrase),
        detail,
      );
    else
      credentials.replaceChildren(
        hint(
          "使用运行核心服务的系统账号和本机 OpenSSH 配置。请先配置密钥并核对 known_hosts，不能在此模式提交密码。",
        ),
      );
  }
  function changedHost() {
    if (joining) alias.placeholder=normalized() ? suggestedName() : "选填，留空按地址生成";
    pin = "";
    algorithm = "";
    original = false;
    confirm.firstChild.checked = false;
    forget();
    render();
  }
  for (const el of [host, port]) el.oninput = changedHost;
  via.onchange = changedHost;
  user.oninput = () => {
    forget();
    render();
  };
  auth.onchange = () => {
    forget();
    render();
  };
  function submit(test) {
    const ctl = test ? testButton : save;
    w.run(
      async () => {
        if (!validateInputs(form)) return;
        const native = auth.value !== "system";
        if (native && (!pin || (!original && !confirm.firstChild.checked)))
          throw new Error("请先获取并核对目标机指纹。");
        if (auth.value === "key" && !key.value.trim() && !reusable())
          throw new Error("请选择或粘贴目标机的登录私钥。");
        const profile = {
          name: alias.value.trim() || (joining ? suggestedName() : ""),
          host: normalized(),
          port: +port.value,
          user: user.value.trim(),
          auth: auth.value,
          via: via.value,
          fingerprint: native ? pin : "",
        };
        if (
          !(await confirmAction(
            base ? "更新 SSH 主机？" : "授权这台主机？",
            profile.name +
              "  " +
              address(profile) +
              (profile.via ? "，经 " + profile.via : "") +
              "。管理端可使用此身份执行安装、配对和日常管理。保存后旧升级预览会失效。" +
              (base && base.auth !== "system" && base.auth !== auth.value
                ? "更换登录方式会删除原先保存的凭据。"
                : ""),
            joining ? "保存并检查" : test ? "保存并测试" : "保存主机",
            false,
          ))
        )
          return;
        const credential =
          auth.value === "password"
            ? { password: password.value }
            : auth.value === "key"
              ? { private_key: key.value, passphrase: passphrase.value }
              : {};
        const saved = await request("/api/ssh/hosts", "PUT", {
          profile,
          credential,
          confirm: true,
          replace: !!base,
          revision: data.revision,
        });
        forget();
        if (joining) {
          await reload(profile.name, saved);
          return;
        }
        w.dlg.close();
        await reload(profile.name, test ? saved.revision : "");
        if (!test) toast("主机已保存");
      },
      ctl,
      true,
    );
  }
  const save = button("保存主机", null, () => submit(false), "secondary");
  const testButton = button(joining ? "保存并检查" : "保存并测试", "check", () => submit(true), "primary");
  w.body.replaceChildren(form);
  w.actions(!joining && save, testButton);
  render();
  (base || joining ? host : alias).focus();
  return {form, testButton, forget};
}

// Replace the loading placeholder even if a cleartext panel rejects the
// request before the owner can see the SSH controls.
export async function readInventory(w, retry) {
  try {
    return await request("/api/ssh", "GET", undefined, w.signal);
  } catch (err) {
    if (!w.signal.aborted) {
      const needsTLS = err.status === 403 && !secure();
      w.body.replaceChildren(
        h(
          "section",
          { class: "group ssh-first" },
          icon(needsTLS ? "lock" : "warning", 23),
          h("div", {}, h("strong", {}, needsTLS ? "请先保护面板连接" : "未能读取 SSH 清单"),
            hint(needsTLS
              ? "请通过 HTTPS 打开管理面板，或从电脑建立到管理端的 SSH 本地转发，再用 127.0.0.1 访问。尚未连接目标机。"
              : "请核对管理端的版本、服务和登录权限，然后重新读取。")),
        ),
      );
      w.actions(button("重新读取", "reload", () => retry(), "primary"));
    }
    throw err;
  }
}

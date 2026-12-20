import { h, button, confirmAction, toast } from "./ui.js";
import { call, field, hint, line, workSheet } from "./shared.js";
import { fill, profiles, sshHostShortcut, usable } from "./endpoints.js";

// Offer the same saved hosts in Settings and Server Management. Copying is
// deliberate: changing a display address must never grant an app access.
export function addressChoices(ctx, server, input, signal, legacy = []) {
  const actions = line();
  actions.classList.add("address-choices");
  const seen = new Set();
  const add = (value, label) => {
    if (!usable(value) || seen.has(value)) return;
    seen.add(value);
    actions.append(button(label + " " + value, null, () => fill(input, value), "secondary"));
  };
  for (const value of legacy) add(value, "旧地址");
  if (!server) add(location.hostname.replace(/^\[|\]$/g, ""), "面板域名");
  else {
    const ssh = sshHostShortcut(ctx, server, input, signal);
    if (ssh) actions.append(ssh);
  }
  profiles(ctx, signal).then((rows) => {
    if (signal.aborted) return;
    const profile = rows.find((n) => n.server_id === (server?.id || "local"))?.profile;
    for (const a of profile?.addresses || []) if (a.kind !== "private") add(a.host, "业务地址");
  });
  return actions;
}

export function editEntry(ctx, server, name, done) {
  const w = workSheet("对外访问地址", "entry-sheet");
  const id = server?.id || "local";
  const load = () =>
    w.run(async () => {
      w.loading();
      if (ctx.dirty?.() && (ctx.server || "local") === id) {
        w.body.replaceChildren(hint("请先保存或放弃当前页面的修改，再编辑这台服务器的对外地址。"));
        return;
      }
      const cfg = await call(id, "/api/settings", "GET", undefined, undefined, w.signal);
      if (w.signal.aborted) return;
      if (cfg.entry_host === undefined || !cfg.revision) {
        w.body.replaceChildren(hint("请先升级这台服务器的 realmctl，再设置对外地址。"));
        return;
      }
      const legacy = cfg.legacy_entry_hosts || [];
      const host = h("input", {
        type: "text",
        value: cfg.entry_host,
        placeholder: "域名或 IP，不含端口",
        autocapitalize: "none",
        autocomplete: "off",
        spellcheck: "false",
      });
      const save = button(
        "保存地址",
        "check",
        () =>
          w.run(
            async () => {
              const address = host.value.trim();
              if (
                legacy.length &&
                !(await confirmAction("统一对外访问地址？", "会清除各组的旧地址，保留监听和转发配置。", "确认保存"))
              )
                return;
              await call(id, "/api/settings", "PUT", { entry_host: address }, cfg.revision, w.signal);
              if (!w.dlg.open) return;
              w.dlg.close();
              toast(name + " 的对外访问地址已更新");
              done();
            },
            save,
            true,
          ),
        "primary",
      );
      host.oninput = () => {
        save.disabled = host.value.trim() === cfg.entry_host;
      };
      host.oninput();
      w.body.replaceChildren(
        h("strong", {}, name),
        field("对外访问地址", host),
        hint("填一次，复制访问地址和选择下一跳时就能复用。端口来自具体规则。更改这里不会修改监听或已保存的转发。"),
        addressChoices(ctx, server, host, w.signal, legacy),
      );
      w.actions(save);
      host.focus();
    });
  load();
}

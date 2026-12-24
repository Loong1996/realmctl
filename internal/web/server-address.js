import { request } from "./api.js";
import { editProfile, inspectPorts, probeControl } from "./work-inventory.js";
import { h, button, confirmAction, toast } from "./ui.js";
import { call, field, hint, line, workSheet } from "./shared.js";
import { fill, profiles, sshHostShortcut, usable } from "./endpoints.js";

// This always addresses the panel host, even while viewing a remote node.
export function editLocalName(record, done) {
  const w = workSheet("编辑本机名称", "entry-sheet local-name-sheet");
  const name = h("input", {
    type: "text",
    value: record.local_name,
    placeholder: record.hostname || "本机",
    autocomplete: "off",
    autocapitalize: "none",
    spellcheck: "false",
    "aria-label": "本机名称",
  });
  const count = h("span", { class: "hint" });
  const reset = button(
    "恢复系统主机名",
    null,
    () => {
      name.value = "";
      reflect();
      name.focus();
    },
    "link",
  );
  const save = button(
    "保存名称",
    "check",
    () =>
      w.run(
        async () => {
          const value = name.value.trim();
          const result = await request(
            "/api/peers/name",
            "PUT",
            { name: value, previous: record.local_name },
            w.signal,
          );
          if (!w.dlg.open) return;
          w.dlg.close();
          toast(value ? "本机名称已保存" : "已恢复系统主机名");
          done(result);
        },
        save,
        true,
      ),
    "primary",
  );
  function reflect() {
    const length = [...name.value.trim()].length;
    count.textContent = length + " / 64";
    reset.disabled = !name.value;
    save.disabled = length > 64 || name.value.trim() === record.local_name;
    w.error.textContent = length > 64 ? "本机名称最多 64 个字符。" : "";
  }
  name.oninput = reflect;
  name.onkeydown = (e) => {
    if (e.key === "Enter" && !e.isComposing) {
      e.preventDefault();
      save.click();
    }
  };
  w.body.replaceChildren(
    field("本机名称", name),
    line(reset, count),
    hint(
      "系统主机名为 ",
      h("bdi", {}, record.hostname || "本机"),
      "。别名会显示在面板、授权应用和新配对中。已配对的服务器保留各自的备注。",
    ),
  );
  w.actions(save);
  reflect();
  name.focus();
  name.select();
}

// Offer the same saved hosts in Settings and Server Management. Copying is
// deliberate: changing a display address must never grant an app access.
export function addressChoices(ctx, server, input, signal, legacy = [], known) {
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
  (known ? Promise.resolve(known) : profiles(ctx, signal)).then((rows) => {
    if (signal.aborted) return;
    const profile = rows.find((n) => n.server_id === (server?.id || "local"))?.profile;
    for (const a of profile?.addresses || []) if (a.kind !== "private") add(a.host, "业务地址");
  });
  return actions;
}

export function editEntry(ctx, server, name, done) {
  const w = workSheet("服务器地址与线路", "entry-sheet server-lines");
  const id = server?.id || "local";
  const load = () =>
    w.run(async () => {
      w.loading();
      if (ctx.dirty?.() && (ctx.server || "local") === id) {
        w.body.replaceChildren(hint("请先保存或放弃当前页面的修改，再编辑这台服务器的对外地址。"));
        return;
      }
      const [cfg, directory] = await Promise.all([
        call(id, "/api/settings", "GET", undefined, undefined, w.signal),
        ctx.owner && !ctx.user.legacy
          ? request("/api/work/profiles", "GET", undefined, w.signal).catch(() => null)
          : null,
      ]);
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
      const row = directory?.items.find((n) => n.server_id === id);
      let options;
      if (row) {
        const probe = probeControl(row.profile);
        probe.input.onchange = () => {
          const enabled = probe.input.checked;
          const before = row.profile;
          w.run(
            async () => {
              try {
                const result = await request(
                  "/api/work/profiles/" + id + "/checks",
                  "PUT",
                  { enabled },
                  w.signal,
                  row.revision,
                );
                row.revision = result.revision;
                probe.set(enabled, enabled);
                row.profile = { ...before, ...probe.read() };
                toast(enabled ? "已允许线路健康检测" : "已关闭线路健康检测");
              } catch (err) {
                probe.set(!!before.probe_entry, !!before.probe_targets);
                throw err;
              }
            },
            null,
            true,
          );
        };
        const advanced = button(
          "高级线路设置",
          "settings",
          () => {
            if (host.value.trim() !== cfg.entry_host) {
              w.error.textContent = "请先保存对外地址，或还原输入后再打开高级设置。";
              return;
            }
            editProfile(
              {
                reload: () => {
                  w.dlg.close();
                  done();
                },
              },
              row,
              directory.items,
            );
          },
          "link",
        );
        const restricted = row.registered && row.profile.addresses?.map((a) => a.host).join("、");
        options = h(
          "div",
          { class: "line-options" },
          directory.server_defaults && probe.element,
          line(
            advanced,
            button("查询端口", "search", () => inspectPorts(row), "link"),
          ),
          hint(
            row.registered
              ? "已单独限定线路地址与落地范围。" + (restricted ? "线路地址：" + restricted : "")
              : "多地址、NAT 映射、端口池和应用授权按需设置。",
          ),
        );
      } else if (ctx.owner && !ctx.user.legacy) {
        options = line(hint("线路设置暂不可用。"), button("重新读取", "reload", load, "link"));
      }
      w.body.replaceChildren(
        h("strong", {}, name),
        field("对外访问地址", host),
        hint(
          row?.registered
            ? "普通转发使用此地址。单独登记的线路地址请在高级线路设置中修改。"
            : "新线路和普通转发默认复用此地址。更新地址不会改写正在运行的规则。",
        ),
        addressChoices(ctx, server, host, w.signal, legacy, directory?.items || []),
        options,
      );
      w.actions(save);
      host.focus();
    });
  load();
}

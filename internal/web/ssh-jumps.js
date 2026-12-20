import { request } from "./api.js";
import { icon } from "./icons.js";
import { h, button, confirmAction, toast } from "./ui.js";
import { field, hint, pick, line, workSheet } from "./shared.js";

const link = (via, target) =>
  h(
    "div",
    { class: "ssh-route" },
    h("span", {}, icon("monitor", 17), "管理端"),
    icon("next", 14),
    via && h("span", {}, icon("route", 17), via),
    via && icon("next", 14),
    h("span", {}, icon("server", 17), target),
  );

export function jumpSettings(data, refresh) {
  const native = (id) => ["password", "key"].includes(data.profiles?.[id]?.auth);
  const direct = (id) => (native(id) ? "直接连接" : "沿用 OpenSSH 配置");
  const { hosts, jumps, revision } = data;
  if (!revision || !jumps) return hint("当前管理端沿用本机 OpenSSH 配置。");
  const targets = [...new Set([...hosts, ...Object.keys(jumps)])];
  const choices = targets.map((id) => [id, id]);
  const routes = Object.entries(jumps);
  function edit(id) {
    const w = workSheet("管理 SSH 跳板", "jump-sheet");
    const destination = pick("SSH 目标", choices, id || hosts[0]);
    const via = pick("授权跳板", [], "");
    const path = h("div", { class: "group jump-note", "aria-live": "polite" });
    const save = button(
      "保存管理路径",
      "check",
      () =>
        w.run(
          async () => {
            const host = destination.value;
            const next = via.value;
            if (
              !(await confirmAction(
                "切换 SSH 管理路径？",
                (next ? "管理端 → " + next + " → " + host : host + " 将" + direct(host) + "。") +
                  " 已生成的升级预览会失效，现有业务转发不变。",
                "切换路径",
                false,
              ))
            )
              return;
            await request("/api/ssh/jump", "PUT", { target: host, via: next, revision, confirm: true });
            w.dlg.close();
            toast("已保存管理路径，请检查环境。");
            refresh();
          },
          save,
          true,
        ),
      "primary",
    );
    const display = () => {
      const target = destination.value,
        selected = via.value;
      save.disabled = (jumps[target] || "") === selected || (selected && !hosts.includes(selected));
      path.replaceChildren(
        link(selected, target),
        hint(
          selected
            ? "两端均须已核对主机密钥，前置机须允许转发到目标 SSH 端口。"
            : native(target)
              ? "直接连接目标机，继续核对已保存的指纹。"
              : "不指定额外跳板。已有 OpenSSH 配置中的 ProxyJump 仍然生效。",
        ),
      );
    };
    const reload = () => {
      const current = destination.value,
        active = jumps[current];
      const options =
        hosts.includes(current) && !Object.values(jumps).includes(current)
          ? hosts.filter(
              (v) => v !== current && !jumps[v] && (native(current) || !native(v)) && v.toLowerCase() !== "none",
            )
          : [];
      if (active && !options.includes(active)) options.push(active);
      via.replaceChildren(
        h("option", { value: "" }, direct(current)),
        ...options.map((n) =>
          h("option", { value: n, selected: n === active }, n + (hosts.includes(n) ? "" : "（已移除）")),
        ),
      );
      display();
    };
    destination.onchange = reload;
    via.onchange = display;
    w.body.replaceChildren(
      hint("只可选择本机 SSH 授权清单中的主机。每个目标可指定一台前置机。"),
      field("目标服务器", destination),
      field("前置跳板", via),
      path,
      hint("安装、配对、升级、回滚和后续 SSH 管理连接都会使用此路径。托管密码或私钥的跳板需要目标机也采用托管凭据。"),
    );
    w.actions(save);
    reload();
  }
  const choose = button("管理跳板", "route", () => edit(), "link");
  choose.disabled = !targets.length || (data.job && !data.job.done);
  return h(
    "section",
    { class: "jump-summary" },
    line(h("strong", {}, "SSH 管理路径"), choose),
    routes.length
      ? h(
          "div",
          { class: "jump-routes group" },
          routes.map(([target, via]) =>
            h(
              "button",
              { type: "button", disabled: choose.disabled, onclick: () => edit(target) },
              link(via, target),
              (!hosts.includes(via) || !hosts.includes(target)) && hint("清单已撤销，连接已阻止"),
            ),
          ),
        )
      : hint("内网 IX 可指定前置机作为跳板，管理路径与业务转发相互独立。"),
  );
}

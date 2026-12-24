import { pasteEndpoint } from "./endpoints.js";
import { routeHops } from "./route-hops.js";
import { address } from "./ports.js";
import { request } from "./api.js";
import { h, button, confirmAction, toast } from "./ui.js";
import { check, field, hint, line, pick, workSheet } from "./shared.js";
import { grid, input, numeric, rangeText, meaning, diffView } from "./work-parts.js";

const drafts = new Map();
export function clearDrafts() {
  drafts.clear();
}
const message = (e) => new Error(meaning(e.message));

export function preview(work, intent, finish) {
  const w = workSheet("核对线路变更", "work-plan");
  const key = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, "0")).join("");
  w.run(async () => {
    w.loading();
    let plan;
    try {
      plan = await request("/api/work/preview", "POST", intent, w.signal);
    } catch (e) {
      w.body.replaceChildren(hint("暂未更改任何规则。请返回调整配置。"));
      throw message(e);
    }
    const total = plan.path_count + " 条线路，" + plan.actions + " 个规则动作，" + plan.server_ids.length + " 台服务器";
    const remove = intent.paths.some((p) => ["delete", "detach"].includes(p.action));
    const simple = intent.paths.length === 1 && intent.paths[0].action === "create" && !plan.affected_paths?.length;
    const warning = plan.affected_paths?.length ? "将同时修改共享规则及所有关联线路。" : "";
    const alert = remove
      ? "解除绑定会保留规则。删除线路只清理不再被引用的托管规则。"
      : "按落地方向优先执行，变更已有端口可能中断该端口连接。";
    w.body.replaceChildren(h("h3", {}, total), hint(alert), diffView(plan, work.names));
    const send = button(
      "确认执行",
      "check",
      () =>
        w.run(
          async () => {
            if (
              !simple &&
              !(await confirmAction("执行这份计划？", total + "。" + warning + alert, "开始执行", remove || !!warning))
            )
              return;
            let job;
            try {
              job = await request("/api/work/execute", "POST", intent, undefined, plan.preview_id, {
                key,
                preview: plan.preview_id,
              });
            } catch (e) {
              throw message(e);
            }
            w.dlg.close();
            finish();
            toast("已提交 " + job.actions + " 个规则动作");
            work.inspect(job.id);
          },
          send,
          true,
        ),
      remove ? "danger" : "primary",
    );
    w.actions(send);
  });
}

export function openPath(work, path) {
  const w = workSheet(path ? "编辑线路" : "新建线路", "route-editor");
  const key = path?.id || "new";
  w.run(async () => {
    w.loading();
    const directory = await request("/api/work/profiles", "GET", undefined, w.signal);
    if (!directory.items.some((n) => n.registered || (work.ctx.owner && directory.server_defaults))) {
      w.body.replaceChildren(hint("请让本机所有者设置服务器线路地址，或将管理端核心升级到 v0.11.0。"));
      return;
    }
    const previous = drafts.get(key);
    const source = previous || path;
    const name = input("线路名称", source?.name, "留空自动命名", { maxlength: 64 });
    const group = input("线路分组", source?.group, "例如 香港落地 01");
    const priority = numeric("线路优先级", source?.priority ?? 10);
    const external = input("外部关联 ID", source?.external_id, "可选", { disabled: !!path, maxlength: 128 });
    const proto = pick(
      "转发协议",
      [
        ["both", "TCP + UDP"],
        ["tcp", "TCP"],
        ["udp", "UDP"],
      ],
      source ? (source.tcp && source.udp ? "both" : source.tcp ? "tcp" : "udp") : "both",
    );
    const enabled = check("启用这条线路", "on", source?.enabled ?? true);
    const route = routeHops(work, w, directory, changed);
    const { rows } = route;
    const host = input("落地地址", previous?.target_host || path?.hops.at(-1).remote_host, "IP 或域名", {
      required: true,
    });
    const port = numeric("落地端口", previous?.target_port || path?.hops.at(-1).remote_port || 443, 1);
    pasteEndpoint(host, port);
    const savedTarget = pick("已登记落地目标", [], "");
    const targetsField = field("已登记落地目标", savedTarget);
    let sourceID;
    function updateTargets() {
      const last = route.info(rows.at(-1));
      if (sourceID === last) return;
      sourceID = last;
      const targets = last?.profile.targets || [];
      targetsField.hidden = !targets.length;
      savedTarget.replaceChildren(
        h("option", { value: "" }, "手动填写地址和端口"),
        ...targets.map((t, i) => h("option", { value: String(i) }, t.host + " · " + rangeText(t.ports))),
      );
      savedTarget.onchange = () => {
        if (!savedTarget.value) return;
        const target = targets[Number(savedTarget.value)];
        host.value = target.host;
        const ranges = target.ports || [];
        const first = ranges[0];
        if (ranges.length === 1 && (!first.end || first.end === first.start)) port.value = first.start;
        else if (
          !ranges.some(
            (r) =>
              +port.value >= r.start &&
              +port.value <= (r.end || r.start) &&
              (+port.value - r.start) % (r.step || 1) === 0,
          )
        )
          port.value = "";
        if (target.protocols?.length === 1) proto.value = target.protocols[0];
        changed();
      };
    }
    host.addEventListener("input", () => (savedTarget.value = ""));

    const count = numeric("生成线路数", previous?.count || 1, 1, 50);
    const step = numeric("端口步长", previous?.step || 1, 1, 65535);
    function read() {
      return {
        name: name.value.trim(),
        group: group.value.trim(),
        priority: +priority.value,
        external_id: external.value.trim(),
        tcp: proto.value !== "udp",
        udp: proto.value !== "tcp",
        enabled: enabled.firstChild.checked,
        hops: route.links(),
        target_host: host.value.trim(),
        target_port: +port.value,
        count: +count.value,
        step: +step.value,
      };
    }
    function changed() {
      updateTargets();
      if (drafts.size > 16) drafts.delete(drafts.keys().next().value);
      const draft = read();
      for (const [i, row] of rows.entries()) draft.hops[i].listen_port = +row.port.value;
      drafts.set(key, draft);
    }
    for (const [i, hop] of (source?.hops || [{}]).entries()) {
      route.add({
        ...hop,
        address_id: hop.address_id || (!i && path?.client_address_id),
        rule_id: previous ? hop.rule_id : undefined,
      });
    }
    updateTargets();
    const draft =
      previous &&
      line(
        hint("已恢复本次登录期间的草稿。"),
        button(
          "丢弃草稿",
          null,
          () => {
            drafts.delete(key);
            w.dlg.close();
            openPath(work, path);
          },
          "link",
        ),
      );
    const form = h(
      "form",
      { class: "work-form", oninput: changed, onchange: changed, onsubmit: (e) => e.preventDefault() },
      draft,
      h(
        "div",
        { class: "route-chain", role: "group", "aria-label": "转发路径" },
        route.el,
        route.insert,
        h(
          "section",
          { class: "route-hop destination" },
          line(h("strong", {}, "落地服务")),
          targetsField,
          h("div", { class: "route-choose" }, field("目标地址", host), field("目标端口", port)),
        ),
      ),
      h("div", { class: "route-meta" }, field("线路名称", name), field("转发协议", proto)),
      h(
        "details",
        { class: "work-help route-extra", open: +count.value > 1 },
        h("summary", {}, "高级设置"),
        h(
          "div",
          { class: "work-form" },
          line(enabled),
          grid(field("线路分组", group), field("优先级", priority, "供接入方选择线路")),
          route.settings,
          field("外部关联 ID", external),
          !path &&
            h(
              "details",
              { class: "work-help", open: +count.value > 1 },
              h("summary", {}, "批量生成"),
              grid(field("生成线路数", count), field("端口步长", step)),
              hint("入口按步长递增，中转保留相同端口。名称和外部 ID 自动追加序号。"),
            ),
        ),
      ),
    );
    form.addEventListener(
      "invalid",
      (event) => {
        for (let parent = event.target.closest("details"); parent; parent = parent.parentElement.closest("details"))
          parent.open = true;
      },
      true,
    );
    w.body.replaceChildren(form);
    const save = button(
      "预览线路",
      "route",
      () =>
        w.run(async () => {
          if (!form.reportValidity()) return;
          const { count, step, ...data } = read();
          route.validate();
          if (!data.name) {
            const label = route.info(rows[0]).name + " → " + address(data.target_host, data.target_port);
            data.name = Array.from(label)
              .slice(0, count > 1 ? 60 : 64)
              .join("");
          }
          if (count > 1 && (data.hops[0].rule_id || !data.hops[0].listen_port))
            throw new Error("批量生成请指定起始监听端口，入口不能固定复用规则。");
          const paths = Array.from({ length: count }, (_, i) => {
            const value = { ...data, hops: data.hops.map((h) => ({ ...h })) };
            value.client_address_id = value.hops[0].address_id;
            delete value.hops[0].address_id;
            if (count > 1) {
              value.name += " " + (i + 1);
              if (value.external_id) value.external_id += "-" + (i + 1);
              value.hops[0].listen_port += i * step;
            }
            return { action: path ? "update" : "create", id: path?.id, path: value };
          });
          preview(work, { paths }, () => {
            drafts.delete(key);
            w.dlg.close();
            work.reload();
          });
        }),
      "primary",
    );
    w.actions(save);
    rows[0].server.focus();
  });
}

// Keep all unedited endpoints, NAT bindings and external references intact.
export function bulkPaths(work, items) {
  if (!items.length || !items.every((p) => p.app_id === "local-management")) return;
  const w = workSheet("批量修改线路", "work-bulk");
  const action = pick(
    "批量操作",
    [
      ["migrate", "迁移落地目标"],
      ["group", "调整分组和优先级"],
      ["enable", "启用"],
      ["disable", "停用"],
      ["detach", "解除绑定并保留规则"],
      ["delete", "删除线路"],
    ],
    "migrate",
  );
  const host = input("新落地地址", "", "已登记的目标主机", { required: true });
  const port = numeric("新落地端口", 443, 1);
  const group = input("新线路分组", "", "留空移出分组", { maxlength: 64 });
  const priority = numeric("新优先级", items[0].priority);
  const destination = grid(field("新落地地址", host), field("新落地端口", port));
  const grouping = grid(field("新线路分组", group), field("新优先级", priority));
  const message = hint();
  function update() {
    destination.hidden = action.value !== "migrate";
    grouping.hidden = action.value !== "group";
    message.textContent = {
      migrate: "入口和中转端口保持不变。如共用中转规则，须同时选择所有受影响的线路。",
      group: "分组与优先级供接入方选择线路，不会触发主备切换。",
      enable: "启用所有选中线路。",
      disable: "选中线路可能中断业务。",
      delete: "只清理无其他引用的托管规则，手工建立的规则将保留。",
      detach: "只移除线路绑定，保留原有转发规则。",
    }[action.value];
  }
  action.onchange = update;
  update();
  w.body.replaceChildren(
    h("h3", {}, "已选 " + items.length + " 条线路"),
    hint(items.map((p) => p.name).join("、")),
    field("操作", action),
    destination,
    grouping,
    message,
  );
  const submit = button(
    "预览变更",
    "route",
    () => {
      if (
        (action.value === "migrate" && (!host.reportValidity() || !port.reportValidity())) ||
        (action.value === "group" && !priority.reportValidity())
      )
        return;
      const paths = items.map((p) => {
        if (["delete", "detach"].includes(action.value)) return { action: action.value, id: p.id };
        const { name, group: g, priority: rank, client_address_id, external_id, tcp, udp, enabled } = p;
        const last = p.hops.at(-1);
        const spec = {
          name,
          group: g,
          priority: rank,
          client_address_id,
          external_id,
          tcp,
          udp,
          enabled,
          hops: p.hops.map(({ server_id, listen_addr, listen_port, address_id }) => ({
            server_id,
            listen_addr,
            listen_port,
            address_id,
          })),
          target_host: last.remote_host,
          target_port: last.remote_port,
        };
        if (action.value === "migrate")
          Object.assign(spec, { target_host: host.value.trim(), target_port: +port.value });
        else if (action.value === "group")
          Object.assign(spec, { group: group.value.trim(), priority: +priority.value });
        else spec.enabled = action.value === "enable";
        return { action: "update", id: p.id, path: spec };
      });
      preview(work, { paths }, () => {
        w.dlg.close();
        work.reload();
      });
    },
    "primary",
  );
  w.actions(submit);
}

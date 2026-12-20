import { pasteEndpoint } from "./endpoints.js";
import { request } from "./api.js";
import { h, button, iconButton, confirmAction, toast } from "./ui.js";
import { icon } from "./icons.js";
import { check, field, hint, line, pick, workSheet } from "./shared.js";
import { grid, input, numeric, rangeText, meaning, diffView, secondary } from "./work-parts.js";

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
    const total =
      plan.path_count + " 条线路，" + plan.actions + " 个规则动作，" + plan.server_ids.length + " 台服务器";
    const remove = intent.paths.some((p) => ["delete", "detach"].includes(p.action));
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
              !(await confirmAction(
                "执行这份计划？",
                total + "。" + warning + alert,
                "开始执行",
                remove || !!warning,
              ))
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
    const { items } = await request("/api/work/profiles", "GET", undefined, w.signal);
    const servers = items.filter((n) => n.registered);
    if (!servers.length) {
      w.body.replaceChildren(hint("需要先登记入口和下一跳的业务资料。"));
      w.actions(
        work.ctx.owner &&
          button(
            "登记业务资料",
            "server",
            () => {
              w.dlg.close();
              work.go("inventory");
            },
            "primary",
          ),
      );
      return;
    }
    const previous = drafts.get(key);
    const source = previous || path;
    const name = input("线路名称", source?.name, "例如 香港直连", { required: true, maxlength: 64 });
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
    const rows = [];
    const chain = h("div", { class: "work-hops" });
    const host = input("落地地址", previous?.target_host || path?.hops.at(-1).remote_host, "已登记的 IP 或域名", {
      required: true,
    });
    const port = numeric("落地端口", previous?.target_port || path?.hops.at(-1).remote_port || 443, 1);
    pasteEndpoint(host,port);
    const savedTarget = pick("已登记落地目标", [], "");
    const targetsField = field("已登记落地目标", savedTarget);
    let sourceID;
    function updateTargets() {
      const last = rows.at(-1).server.value;
      if (sourceID === last) return;
      sourceID = last;
      const targets = servers.find((n) => n.server_id === last)?.profile.targets || [];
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
    const addHop = secondary(
      "添加中转",
      () => {
        add({});
        changed();
      },
      "plus",
    );
    const newRow = (row) => ({
      server_id: row.server.value,
      listen_addr: row.addr.value.trim(),
      listen_port: +row.port.value,
      address_id: row.address.value || undefined,
      rule_id: row.rule.value.trim() || undefined,
    });
    function read() {
      return {
        name: name.value.trim(),
        group: group.value.trim(),
        priority: +priority.value,
        external_id: external.value.trim(),
        tcp: proto.value !== "udp",
        udp: proto.value !== "tcp",
        enabled: enabled.firstChild.checked,
        hops: rows.map(newRow),
        target_host: host.value.trim(),
        target_port: +port.value,
        count: +count.value,
        step: +step.value,
      };
    }
    function changed() {
      if (drafts.size > 16) drafts.delete(drafts.keys().next().value);
      drafts.set(key, read());
    }
    function render() {
      for (const [i, row] of rows.entries()) {
        const first = !i;
        const selected = row.address.value || row.addressID;
        const data = servers.find((n) => n.server_id === row.server.value);
        const addresses = (data?.profile.addresses || []).filter((a) =>
          first ? a.kind !== "private" : a.kind !== "client",
        );
        row.address.replaceChildren(
          ...addresses.map((a) =>
            h(
              "option",
              { value: a.id, selected: a.id === selected },
              addresses.some((b) => b.id !== a.id && b.host === a.host) ? a.host + " · " + a.id : a.host,
            ),
          ),
        );
        if (!addresses.length) row.address.append(h("option", { value: "" }, "该机缺少可用地址"));
        row.addressID = row.address.value;
        row.wrapper.replaceChildren(
          line(
            h("strong", {}, icon(first ? "server" : "route", 17), first ? "入口" : "中转 " + i),
            i > 0 &&
              iconButton(
                "上移第 " + (i + 1) + " 跳",
                "up",
                () => {
                  rows.splice(i, 1);
                  rows.splice(i - 1, 0, row);
                  render();
                  changed();
                },
                "filled",
              ),
            rows.length > 1 &&
              iconButton(
                "删除第 " + (i + 1) + " 跳",
                "close",
                () => {
                  rows.splice(i, 1);
                  render();
                  changed();
                },
                "filled",
              ),
          ),
          grid(field("服务器", row.server), field(first ? "客户端访问地址" : "上游访问地址", row.address)),
          grid(field("监听 IP", row.addr), field("监听端口", row.port, "填 0 自动分配")),
          h(
            "details",
            { class: "work-help" },
            h("summary", {}, "指定复用规则"),
            field("规则 ID", row.rule, "留空自动核对完全匹配的规则。"),
          ),
        );
      }
      chain.replaceChildren(...rows.map((r) => r.wrapper));
      updateTargets();
      addHop.disabled = rows.length >= 8;
    }
    function add(link) {
      const n = rows.length + 1;
      const options = servers.map((s) => [s.server_id, s.name]);
      const selected = link.server_id || options.find(([id]) => !rows.some((row) => row.server.value === id))?.[0];
      const row = {
        wrapper: h("section", { class: "work-hop group" }),
        server: pick("第 " + n + " 跳服务器", options, selected),
        address: pick("第 " + n + " 跳访问地址", [], ""),
        addressID: link.address_id || (n === 1 && path?.client_address_id),
        addr: input("第 " + n + " 跳监听 IP", link.listen_addr || "0.0.0.0", "", { required: true }),
        port: numeric("第 " + n + " 跳监听端口", link.listen_port ?? 0),
        rule: input("第 " + n + " 跳规则 ID", previous ? link.rule_id : "", "可选"),
      };
      rows.push(row);
      row.server.onchange = () => {
        row.addressID = "";
        row.address.replaceChildren();
        render();
        changed();
      };
      render();
    }
    for (const hop of source?.hops || [{}]) add(hop);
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
      grid(field("线路名称", name), field("线路分组", group)),
      grid(field("优先级", priority, "数值由接入方用于选择线路"), field("转发协议", proto)),
      chain,
      line(addHop, enabled),
      targetsField,
      grid(field("落地地址", host), field("落地端口", port)),
      field("外部关联 ID", external),
      !path &&
        h(
          "details",
          { class: "work-help" },
          h("summary", {}, "批量生成"),
          grid(field("生成线路数", count), field("端口步长", step)),
          hint("入口按步长递增，中转保留相同端口以便共用。名称和外部 ID 自动追加序号。"),
        ),
    );
    w.body.replaceChildren(form);
    const save = button(
      "预览线路",
      "route",
      () =>
        w.run(async () => {
          if (!form.reportValidity()) return;
          const { count, step, ...data } = read();
          if (!rows.every((row) => row.address.value)) throw new Error("请先登记每台服务器的可用业务地址。");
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
    name.focus();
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

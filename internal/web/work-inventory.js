import { fill, usable } from "./endpoints.js";
import { request } from "./api.js";
import { h, button, iconButton, empty, confirmAction, toast } from "./ui.js";
import { call, check, checked, field, hint, line, pick, selection, workSheet } from "./shared.js";
import { comma, grid, input, numeric, pager, ranges, rangeText, secondary, meaning, status } from "./work-parts.js";

const base = "/api/work/profiles";
const protocols = [
  ["both", "TCP + UDP"],
  ["tcp", "TCP"],
  ["udp", "UDP"],
];
const optionalRanges = (value) => (value.trim() ? ranges(value) : undefined);
const chosen = (list) => (list?.length === 1 ? list[0] : "both");
const readProtocol = (select) => (select.value === "both" ? ["tcp", "udp"] : [select.value]);

export async function inventory(work) {
  const { view, signal } = work;
  const result = await request(base, "GET", undefined, signal);
  if (signal.aborted) return;
  const rows = h("div", { class: "work-inventory" });
  const foot = line(),
    search = input("搜索服务器", "", "搜索服务器、角色、标签或地区", { type: "search" });
  const filter = pick(
    "业务登记状态",
    [
      ["", "全部服务器"],
      ["registered", "已登记"],
      ["new", "待登记"],
      ["allowed", "允许应用"],
    ],
    "",
  );
  function load(offset) {
    const all = result.items.filter((n) => {
      if (
        (filter.value === "allowed" && !n.profile.allow_apps) ||
        (filter.value === "registered" && !n.registered) ||
        (filter.value === "new" && n.registered)
      )
        return false;
      const p = n.profile;
      return [
        n.name,
        n.server_id,
        p.roles,
        p.tags,
        p.group,
        p.region,
        p.isp,
        p.city,
        p.facility,
        p.country,
        p.network,
        p.addresses?.map((a) => a.host),
      ]
        .join(" ")
        .toLowerCase()
        .includes(search.value.trim().toLowerCase());
    });
    const items = all.slice(offset, offset + 25);
    rows.classList.toggle("group", !!items.length);
    rows.replaceChildren(
      ...items.map((n) => {
        const p = n.profile;
        return h(
          "article",
          { class: "work-machine" },
          h(
            "div",
            {},
            h("strong", {}, n.name),
            hint([p.group, p.city || p.region, p.isp].filter(Boolean).join(" · ") || n.server_id.slice(0, 12)),
          ),
          h(
            "div",
            {},
            p.roles?.join(" · ") || (n.registered ? "未指定角色" : "待登记"),
            hint(n.registered ? (p.allow_apps ? "可授权给应用" : "仅面板") : "沿用已有授权"),
          ),
          h(
            "div",
            {},
            h("bdi", {}, p.addresses?.map((a) => a.host).join("、") || "未登记业务地址"),
            hint(p.ports?.length ? "端口池 " + rangeText(p.ports) : "未设端口池"),
          ),
          line(
            secondary("端口", () => inspectPorts(n)),
            button(n.registered ? "编辑" : "登记", null, () => editProfile(work, n, result.items), "link"),
          ),
        );
      }),
    );
    if (!items.length) rows.append(empty("server", "没有匹配的服务器", "试试其他搜索条件。"));
    pager(foot, { offset, items, limit: 25, total: all.length, has_more: offset + 25 < all.length }, load);
  }
  search.oninput = filter.onchange = () => load(0);
  view.replaceChildren(
    h("div", { class: "work-search" }, search, filter),
    hint("业务地址用于提供入口和编排转发。SSH 登录与设备配对在服务器管理中维护。"),
    rows,
    foot,
  );
  load(0);
}

// Dynamic rows retain their inputs and IDs on reordering or deletion.
function collection(title, verb, initial, max, create) {
  const rows = new Map();
  const group = h("div", { class: "work-hops" });
  const add = secondary(verb, () => insert({}), "plus");
  function insert(value) {
    if (rows.size >= max) return;
    const part = create(value);
    const box = h(
      "div",
      { class: "work-hop group" },
      line(
        h("strong", {}, title),
        iconButton(
          "移除" + title,
          "close",
          () => {
            box.remove();
            rows.delete(box);
            add.disabled = false;
          },
          "filled",
        ),
      ),
      part.fields,
    );
    rows.set(box, part.read);
    group.append(box);
    add.disabled = rows.size >= max;
  }
  for (const item of initial) insert(item);
  return {
    element: h("section", { class: "work-collection" }, group, add),
    read: () => [...rows.values()].map((fn) => fn()),
  };
}

function addressRow(a, common, signal) {
  const kind = pick(
    "地址用途",
    [
      ["public", "公网业务"],
      ["client", "仅客户端"],
      ["private", "内网业务"],
    ],
    a.kind || "public",
  );
  const id = input("地址标识", a.id || "addr-" + crypto.getRandomValues(new Uint32Array(1))[0].toString(16), "", {
    maxlength: 64,
    pattern: "[A-Za-z0-9_\\-]+",
    required: true,
    readonly: !!a.id,
  });
  const host = input("业务主机", a.host, "edge.example.com", { required: true });
  const reuse = h("div",{class:"address-reuse"});
  if (!a.id) {
    let typed = false;
    host.addEventListener("input",()=>{typed=true;});
    common().then(value=>{
      if (signal.aborted || !usable(value)) return;
      if (!typed && !host.value && kind.value === "public") {
        host.value=value;
        reuse.append(hint("已带入这台服务器的对外地址。请核对用途，保存后加入线路资料。"));
        host.addEventListener("input",()=>reuse.replaceChildren(),{once:true});
      } else {
        reuse.append(button("使用对外地址 "+value,null,()=>fill(host,value),"link"));
      }
    });
  }
  const nat = input(
    "NAT 端口映射",
    a.mappings?.map((m) => m.listen_port + "=" + m.client_port).join(", "),
    "20001=443,20002=8443",
  );
  return {
    fields: [
      grid(field("地址用途", kind), field("稳定标识", id)),
      field("域名或 IP", host),reuse,
      field("NAT 映射", nat, "监听端口=对外端口。未列出的端口保持不变。"),
    ],
    read() {
      const mappings = comma(nat.value).map((k) => {
        const m = /^(\d+)=(\d+)$/.exec(k);
        if (!m) throw new Error("NAT 端口请按 20001=443 填写。");
        return { listen_port: +m[1], client_port: +m[2] };
      });
      return { id: id.value.trim(), host: host.value.trim(), kind: kind.value, mappings };
    },
  };
}
function targetRow(t) {
  const host = input("允许的落地地址", t.host, "origin.example.com", { required: true });
  const ports = input("允许的目标端口", rangeText(t.ports), "443,8000-8099", { required: true });
  const protocol = pick("目标协议", protocols, chosen(t.protocols));
  return {
    fields: [field("落地地址", host), grid(field("目标端口", ports), field("目标协议", protocol))],
    read: () => ({ host: host.value.trim(), ports: ranges(ports.value), protocols: readProtocol(protocol) }),
  };
}
function editProfile(work, n, list) {
  const p = n.profile;
  const w = workSheet("业务资料 · " + n.name, "work-profile");
  const info = [
    ["group", "服务器分组"],
    ["roles", "角色", "前置机, IX"],
    ["tags", "标签", "多个值用逗号分隔"],
    ["region", "地区"],
    ["country", "国家或区域"],
    ["city", "城市"],
    ["isp", "运营商"],
    ["facility", "机房"],
    ["network", "网络类型"],
  ];
  const inputs = {};
  const fields = info.map(([key, name, example]) => {
    const value = Array.isArray(p[key]) ? p[key].join(", ") : p[key];
    inputs[key] = input(name, value, example);
    return field(name, inputs[key]);
  });
  const allow = check("允许已获授权的第三方应用使用", "allow", p.allow_apps);
  const entry = check("允许从管理端检测客户端 TCP 入口", "entry", p.probe_entry);
  const targets = check("允许从转发机检测已登记的下一跳", "targets", p.probe_targets);
  let current;
  const common = () => current ??= call(n.server_id,"/api/rules","GET",undefined,undefined,w.signal)
    .then(data=>data.entry_host).catch(()=>"");
  const addresses = collection("业务地址", "添加业务地址", p.addresses || (n.registered ? [] : [{}]), 32,
    a=>addressRow(a,common,w.signal));
  const origins = collection("落地目标", "添加落地目标", p.targets || [], 128, targetRow);
  const listen = input("允许的监听 IP", p.listen_addresses?.join(", "), "0.0.0.0, ::");
  const proto = pick("允许的协议", protocols, chosen(p.protocols));
  const pool = input("可用端口范围", rangeText(p.ports), "20000-29999");
  const reserved = input("保留端口", rangeText(p.reserved), "22, 2222");
  const excluded = input("排除端口", rangeText(p.excluded), "20443, 20600-20610");
  const next = list.filter((v) => v.server_id !== n.server_id);
  const links = selection(
    "允许的下一跳",
    next.map((v) => check(v.name, v.server_id, p.next_servers?.includes(v.server_id))),
  );
  const form = h(
    "form",
    { class: "work-form", onsubmit: (e) => e.preventDefault() },
    allow,
    hint("关闭后，原授权中的这台服务器也将对第三方不可见。已有转发继续运行。"),
    grid(...fields.slice(0, 2)),
    h("details", { class: "work-help" }, h("summary", {}, "标签、地区和运营商"), grid(...fields.slice(2))),
    h("h3", {}, "业务地址"),
    hint("客户端可使用公网业务或仅客户端地址。中转可使用公网或内网业务地址。"),
    addresses.element,
    h("h3", {}, "监听与端口池"),
    grid(field("允许的监听 IP", listen), field("允许的协议", proto)),
    field("可用端口范围", pool, "支持单个端口、范围和步长，例如 20000-20998/2。留空不额外限制手动端口。"),
    grid(field("保留端口", reserved), field("排除端口", excluded)),
    h("h3", {}, "允许的下一跳和落地"),
    next.length ? links : hint("没有其他已配对设备。"),
    origins.element,
    h("h3", {}, "检测授权"),
    entry,
    targets,
  );
  w.body.replaceChildren(form);
  const save = button(
    "保存资料",
    "check",
    () =>
      w.run(
        async () => {
          if (!form.reportValidity()) return;
          const value = {
            allow_apps: allow.firstChild.checked,
            probe_entry: entry.firstChild.checked,
            probe_targets: targets.firstChild.checked,
            addresses: addresses.read(),
            targets: origins.read(),
            next_servers: checked(links),
            listen_addresses: comma(listen.value),
            protocols: readProtocol(proto),
            ports: optionalRanges(pool.value),
            reserved: optionalRanges(reserved.value),
            excluded: optionalRanges(excluded.value),
          };
          for (const [key] of info)
            value[key] = ["roles", "tags"].includes(key) ? comma(inputs[key].value) : inputs[key].value.trim();
          if (
            !(await confirmAction(
              "保存 " + n.name + " 的业务资料？",
              "已有转发保持原样，待处理申请将重新校验。" +
                (value.allow_apps ? "已获授权的应用可按新范围使用这台服务器。" : "第三方应用将无法使用这台服务器。"),
              "确认保存",
              false,
            ))
          )
            return;
          await request(base + "/" + n.server_id, "PUT", value, undefined, n.revision);
          toast("已保存业务资料");
          w.dlg.close();
          work.reload();
        },
        save,
        true,
      ),
    "primary",
  );
  w.actions(save);
}

function inspectPorts(n) {
  const w = workSheet("端口资源 · " + n.name, "work-port");
  const url = base + "/" + n.server_id + "/ports";
  w.run(async () => {
    w.loading();
    let result;
    try {
      result = await request(url, "GET", undefined, w.signal);
    } catch (err) {
      w.body.replaceChildren(hint("当前无法核对端口。"));
      throw new Error(meaning(err.message));
    }
    const first = (result.pools || [])[0]?.start || 0;
    const ip = input("检测监听 IP", n.profile.listen_addresses?.[0] || "0.0.0.0");
    const proto = pick("检测协议", protocols, chosen(n.profile.protocols));
    const ports = input("检查指定端口", "", "20001,20002,20003");
    const start = numeric("起始端口", first);
    const count = numeric("连续数量", 5, 1, 128);
    const step = numeric("分配步长", 1, 1);
    const output = h("div", { class: "work-port-results", "aria-live": "polite" });
    const used = result.used || [];
    const check = button(
      "查询可用端口",
      "search",
      () =>
        w.run(async () => {
          const data = { listen_addr: ip.value.trim(), tcp: proto.value !== "udp", udp: proto.value !== "tcp" };
          if (ports.value.trim()) {
            data.ports = comma(ports.value).map(Number);
            if (data.ports.length > 128 || data.ports.some((n) => !Number.isInteger(n) || n < 1 || n > 65535))
              throw new Error("请填写 1–128 个有效端口，用逗号分隔。");
          } else Object.assign(data, { start: +start.value, count: +count.value, step: +step.value });
          output.replaceChildren();
          try {
            const response = await request(url, "POST", data, w.signal);
            output.replaceChildren(
              ...response.items.map((v) =>
                line(h("bdi", {}, v.port), v.available ? status("up") : hint(meaning(v.reason))),
              ),
            );
            output.scrollIntoView({ block: "nearest" });
          } catch (e) {
            throw new Error(meaning(e.message));
          }
        }, check),
      "primary",
    );
    w.body.replaceChildren(
      hint(
        "端口池 ",
        rangeText(result.pools) || "未设置",
        " · 保留 ",
        rangeText(result.reserved) || "无",
        " · 排除 ",
        rangeText(result.excluded) || "无",
      ),
      h(
        "details",
        { class: "work-help" },
        h("summary", {}, "已占用 " + used.length + " 个端口"),
        hint(used.join("、") || "暂未使用"),
      ),
      grid(field("监听 IP", ip), field("协议", proto)),
      field("检查指定端口", ports, "留空按下方参数寻找一段空闲端口。"),
      grid(field("起始端口", start), field("连续数量", count), field("分配步长", step)),
      hint("查询不会预留端口。每台服务器上的一个端口号只能由一条规则管理。"),
      output,
    );
    w.actions(check);
  });
}

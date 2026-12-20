import { request } from "./api.js";
import { h, button, empty, confirmAction, toast } from "./ui.js";
import { check, field, hint, line, pick, workSheet } from "./shared.js";
import { input, grid, numeric, secondary, pager } from "./work-parts.js";

const base = "/api/work/test-points";
export function points() {
  const w = workSheet("HTTPS 测试点", "work-points");
  let items, revision;
  const back = secondary("返回列表", () => w.run(load));
  async function load() {
    w.loading();
    const result = await request(base, "GET", undefined, w.signal);
    items = result.items;
    revision = result.revision;
    const search = input("搜索测试点", "", "搜索名称、地区或线路 ID", { type: "search" });
    const rows = h("div", { class: "group work-reading" }),
      foot = line();
    const draw = (offset) => {
      const all = items.filter((p) =>
        [p.name, p.path_id, p.region, p.isp, p.url]
          .join(" ")
          .toLowerCase()
          .includes(search.value.trim().toLowerCase()),
      );
      const page = all.slice(offset, offset + 25);
      rows.replaceChildren(
        ...page.map((p) =>
          h(
            "div",
            {},
            line(
              h("strong", {}, p.name),
              hint(p.public ? "允许提供给用户" : p.allow_apps ? "仅限应用" : "管理端可见"),
              secondary("编辑", () => edit(p)),
            ),
            h("bdi", {}, p.url),
            hint("线路 ", p.path_id, " · ", p.region || "未设置地区"),
          ),
        ),
      );
      if (!all.length) rows.append(empty("globe", "还没有匹配的测试点", "可关联已登记的逻辑线路。"));
      pager(foot, { offset, items: page, limit: 25, total: all.length, has_more: offset + 25 < all.length }, draw);
    };
    search.oninput = () => draw(0);
    w.body.replaceChildren(hint("提供经授权的浏览器测试地址。客户端只能使用允许公开的测试点。"), search, rows, foot);
    w.actions(button("添加测试点", "plus", () => edit({}), "primary"));
    draw(0);
  }
  function edit(point) {
    const name = input("测试点名称", point.name, "例如 香港测速", { required: true, maxlength: 80 });
    const url = input("测试地址", point.url, "https://speed.example.com/64k.bin", { type: "url", required: true });
    const region = input("测试点地区", point.region);
    const isp = input("测试点运营商", point.isp);
    const search = input("搜索关联线路", "", "线路名称或 ID", { type: "search" });
    const path = pick("关联线路", point.path_id ? [[point.path_id, point.path_id]] : [], point.path_id);
    const bytes = numeric("最大字节数", point.max_bytes || 65536, 1, 1048576);
    const apps = check("允许已授权的第三方应用读取", "apps", point.allow_apps);
    const visible = check("允许应用提供给最终用户", "public", point.public);
    const probe = check("作为该线路的端到端 HTTPS 探测地址", "probe", point.probe);
    const refresh = () => {
      visible.firstChild.disabled = !apps.firstChild.checked;
      if (visible.firstChild.disabled) visible.firstChild.checked = false;
    };
    apps.onchange = refresh;
    refresh();
    let token = 0,
      timer;
    const find = () =>
      w.run(async () => {
        const id = ++token;
        const { items } = await request(
          "/api/work/paths?" + new URLSearchParams({ search: search.value.trim(), limit: 25 }),
          "GET",
          undefined,
          w.signal,
        );
        if (token !== id || !search.isConnected) return;
        const selected = path.value;
        const options = items.map((p) =>
          h(
            "option",
            { value: p.id, selected: p.id === selected },
            p.name + " · " + p.client_host + " · " + p.id.slice(0, 8),
          ),
        );
        if (selected && !items.some((p) => p.id === selected))
          options.unshift(h("option", { value: selected, selected: true }, selected));
        path.replaceChildren(h("option", { value: "" }, "请选择关联线路"), ...options);
      });
    search.oninput = () => {
      clearTimeout(timer);
      timer = setTimeout(find, 250);
    };
    w.signal.addEventListener("abort", () => clearTimeout(timer), { once: true });
    const form = h(
      "form",
      { class: "work-form", onsubmit: (e) => e.preventDefault() },
      field("名称", name),
      grid(field("查找线路", search), field("关联线路", path)),
      field("HTTPS 测试地址", url, "公开域名，不能包含管理地址、实际落地地址、私密令牌或查询参数。"),
      grid(field("地区", region), field("运营商", isp)),
      field("文件上限（字节）", bytes, "最大 1 MiB。文件大小、限流、CORS 和缓存策略也需在测试站点设置。"),
      apps,
      visible,
      probe,
      hint("端到端检测只会对匹配客户端入口域名和端口的地址发起 HEAD 请求。"),
    );
    w.body.replaceChildren(form);
    find();
    const save = button(
      "保存测试点",
      "check",
      () =>
        w.run(
          async () => {
            if (!form.reportValidity()) return;
            if (!path.value) throw new Error("请先选择关联线路。");
            const data = {
              id: point.id,
              name: name.value.trim(),
              url: url.value.trim(),
              path_id: path.value,
              isp: isp.value.trim(),
              region: region.value.trim(),
              allow_apps: apps.firstChild.checked,
              public: visible.firstChild.checked,
              probe: probe.firstChild.checked,
              max_bytes: +bytes.value,
            };
            if (
              (data.probe || data.public || data.allow_apps) &&
              !(await confirmAction(
                "确认测试点授权？",
                data.url +
                  " 将关联到所选线路。" +
                  (data.public ? "允许应用将此地址提供给最终用户。" : "禁止提供给最终用户。"),
                "保存授权",
                false,
              ))
            )
              return;
            await request(base, "POST", data, undefined, revision);
            toast("已保存测试点");
            await load();
          },
          save,
          true,
        ),
      "primary",
    );
    const remove =
      point.id &&
      button(
        "移除",
        null,
        () =>
          w.run(
            async () => {
              if (!(await confirmAction("移除测试点？", "停止分发该测试地址，保留关联线路。", "移除"))) return;
              await request(base + "/" + point.id, "DELETE", undefined, undefined, revision);
              toast("已移除测试点");
              await load();
            },
            remove,
            true,
          ),
        "link remove",
      );
    w.actions(back, remove, save);
  }
  w.run(load);
}

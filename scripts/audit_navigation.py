#!/usr/bin/env python3
"""Measure the built-in admin menu and search on a disposable, empty controller."""
import json

from playwright.sync_api import expect

from isolated_next import run


# Measure current presets and the legacy IX combination separately. The latter
# is now personal use with DNS and notifications enabled via app customization.
PROFILES = {
    "full": None,
    "light": [],
    "personal": ["observe"],
    "ix": ["observe", "dns", "notifications"],
    "business": ["commerce", "accounting", "tickets", "bulletins", "notifications", "observe"],
}
TERMS = ["节点管理", "添加节点", "接入节点", "节点配置", "SSH", "节点管理通道", "中转", "备份",
         "迁移", "升级", "主题", "监控", "流量", "登录邮箱", "用户 ID", "账户 ID", "更换邮箱",
         "固定出口", "外部服务", "外置服务", "限速", "工单", "SMTP", "数据库"]


def inventory(lab):
    page = lab.page
    page.set_viewport_size({"width": 1360, "height": 768})
    for name, enabled in PROFILES.items():
        if enabled is not None:
            cfg = lab.call("apps", dict(action="light", revision=lab.call("apps")["revision"]))
            for app in enabled:
                cfg = lab.call("apps", dict(action="enable", id=app, revision=cfg["revision"]))
            assert {k for k, v in cfg["status"].items() if v == "enabled"} == set(enabled)
        # Distinct document URLs avoid same-fragment visits reusing the old state.
        page.goto(lab.origin + "/admin?sample=" + name + "#more", wait_until="networkidle")
        search = lab.loc("#feature-search")
        expect(search).to_be_visible()
        data = page.evaluate("""() => {
          const read = selector => [...document.querySelectorAll(selector)].map(group => ({
            name: group.querySelector('.menu-toggle span').textContent,
            entries: [...group.querySelectorAll('.menu-items > button[data-id], .menu-items .module-link[data-id]')].map(b => [b.dataset.id, b.textContent.trim()])
          }))
          return {
            rail: read('.sidebar .nav-scroll > .nav-group'),
            directory: read('.feature-groups > .module-group'),
            pinned: [...document.querySelectorAll('.sidebar .preference > button')].map(b=>b.dataset.id)
          }
        }""")
        disabled = set(lab.call().get("disabled_pages") or [])
        for group in ("rail", "directory"):
            ids = [key for section in data[group] for key, _ in section["entries"]]
            assert len(ids) == len(set(ids)) and disabled.isdisjoint(ids)
            data[group + "_count"] = len(ids)
        assert not lab.errors
        assert len(data["rail"][0]["entries"]) == 9
        data["queries"] = {}
        for term in TERMS:
            search.fill(term)
            data["queries"][term] = lab.loc(".feature-groups .module-link:visible").evaluate_all(
                "rows => rows.map(b => b.dataset.id)")
        search.fill("")
        lab.loc("#rail-node").click()
        expect(lab.loc("#rail-node")).to_have_attribute("aria-expanded", "true")
        data["node_operations"] = lab.loc(".nav-scroll").evaluate(
            "rail => ({height:rail.clientHeight, content:rail.scrollHeight})")
        lab.loc('.preference [data-id="apps"]').click()
        expect(lab.loc("#apps-search")).to_be_visible()
        lab.button("apps-menu")
        checkboxes = lab.loc('#sheet [name^="show_"]').evaluate_all(
            "items => items.map(el => el.name.slice(5))")
        data["preferences_count"] = len(checkboxes)
        data["preferences_unavailable"] = sorted(disabled.intersection(checkboxes))
        assert not data["preferences_unavailable"]
        page.keyboard.press("Escape")
        if lab.out:
            lab.out.mkdir(parents=True, exist_ok=True)
            (lab.out / f"{lab.engine}-{name}.json").write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n")
        print(lab.engine, name, "groups", len(data["rail"]), "links", data["rail_count"],
              "pinned", len(data["pinned"]), "index", data["directory_count"],
              "preferences", len(checkboxes), "unavailable", len(data["preferences_unavailable"]),
              "node operations", data["node_operations"], flush=True)


if __name__ == "__main__":
    run(inventory, {"HOPAXIS_MIRROR_ONLY": "1"})

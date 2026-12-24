"""Exercise the owner flow with real local HTTP, isolated mTLS peers and no business inventory."""

import os
import sys
from pathlib import Path

from fleet import click, fits, login
from playwright.sync_api import expect, sync_playwright


def exercise(browser, url):
    assert url.startswith("https://127.0.0.1:")
    ctx = browser.new_context(
        locale="zh-CN",
        reduced_motion="reduce",
        ignore_https_errors=True,
        viewport={"width": 1368, "height": 946},
    )
    page = ctx.new_page()
    headers = {"Authorization": "Bearer test-panel"}

    def api(path, body=None, version=None):
        res = ctx.request.fetch(
            url + "/api" + path,
            method="PUT" if body is not None else "GET",
            data=body,
            headers={
                **headers,
                **({"If-Match": '"' + version + '"'} if version else {}),
            },
        )
        assert res.ok, (path, res.status)
        return res.json()

    def profile(server):
        return next(
            row for row in api("/work/profiles")["items"] if row["server_id"] == server
        )

    peers = api("/peers/name", {"name": "香港入口"})
    relay = next(item["id"] for item in peers["servers"] if item["name"] == "东京中转")
    read = next(item["id"] for item in peers["servers"] if item["name"] == "杭州边缘")
    relay_path = "/peers/servers/" + relay
    # Force the missing address branch without resetting real credentials.
    settings = api(relay_path + "/settings")
    api(relay_path + "/settings", {"entry_host": ""}, settings["revision"])
    folder = os.environ.get("REALMCTL_TEST_SHOTS")
    errors = []
    page.on("pageerror", lambda err: errors.append(str(err)))
    login(page, url, "test-panel")
    page.wait_for_load_state("networkidle")
    axe = os.environ.get("REALMCTL_TEST_AXE")
    if axe:
        page.evaluate(Path(axe).read_text())

    def capture(title, dialog):
        for width in [320, 390, 768, 1368]:
            page.set_viewport_size(
                {"width": width, "height": 900 if width < 500 else 968}
            )
            page.emulate_media(color_scheme="dark" if width == 390 else "light")
            page.evaluate(
                "()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)))"
            )
            fits(page)
            overflow = dialog.evaluate(
                """e=>[e,...e.querySelectorAll('.route-chain,.route-hop,.route-meta,.route-choose,.tool-line,.work-body,.sheet-actions,.work-tabs,.work-content,.probe-control,.line-options')].filter(r=>r.clientWidth&&r.scrollWidth>r.clientWidth+1).map(r=>[r.className,r.clientWidth,r.scrollWidth])"""
            )
            assert not overflow, (title, width, overflow)
            if axe and width in (390, 1368):
                issues = dialog.evaluate(
                    """async elem=>(await axe.run(elem,{runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21aa']}})).violations.map(x=>[x.id,x.nodes.slice(0,3).map(n=>n.target)])"""
                )
                assert not issues, (title, width, issues)
            if folder and width in (390, 1368):
                expect(page.locator("#toast")).to_be_empty(timeout=6500)
                page.mouse.move(5, 5)
                page.screenshot(path=Path(folder) / (title + str(width) + ".png"))

    requests = []
    page.locator(".work-link").click()
    main = page.locator(".work-view")
    expect(main.get_by_role("heading", name="线路管理", exact=True)).to_be_visible()
    expect(main.get_by_role("button", name="执行记录")).to_be_visible()
    expect(main.get_by_role("button", name="变更审批")).to_have_count(0)
    expect(main.get_by_role("button", name="业务资料")).to_have_count(0)
    page.on("request", lambda r: requests.append(r.url))
    click(main, "新建线路")
    dlg = page.locator(".route-editor[open]")
    expect(dlg).to_contain_text("hk.example.com")
    expect(dlg.get_by_label("线路分组", exact=True)).not_to_be_visible()
    expect(dlg.get_by_label("第 1 跳监听 IP")).not_to_be_visible()
    assert not any("/peers/servers/" in req for req in requests)
    first = dlg.get_by_label("第 1 跳监听端口")
    first.fill("24101")
    click(dlg, "添加中转")
    second = dlg.get_by_label("第 2 跳服务器")
    expect(second).to_have_value(relay)
    for unavailable in (read, "local"):
        expect(
            second.locator('option[value="' + unavailable + '"]')
        ).to_have_js_property("disabled", True)
    expect(dlg.get_by_label("第 2 跳监听端口")).to_have_attribute(
        "placeholder", "同入口"
    )
    click(dlg, "设置地址")
    card = page.locator(".server-lines[open]")
    edit = card.get_by_label("对外访问地址", exact=True)
    edit.fill("10.22.0.10")
    probe = card.get_by_role("switch", name="线路健康检测")
    expect(probe).not_to_be_checked()
    with page.expect_response(
        lambda r: r.url.endswith(relay + "/checks") and r.status == 200
    ):
        probe.check()
    row = profile(relay)
    assert (
        not row["registered"]
        and row["profile"]["probe_targets"]
        and row["profile"]["probe_entry"]
    )
    await_done = card.get_by_role("button", name="保存地址")
    expect(await_done).to_be_enabled()
    capture("route-server", card)
    click(card, "保存地址")
    expect(card).to_have_count(0)
    expect(dlg).to_contain_text("10.22.0.10:24101")
    click(dlg, "设置第 2 跳地址")
    expect(probe).to_be_checked()
    with page.expect_response(
        lambda r: r.url.endswith(relay + "/checks") and r.status == 200
    ):
        probe.uncheck()
    click(card, "关闭")
    expect(card).to_have_count(0)
    assert not profile(relay)["profile"].get("probe_targets")
    click(dlg, "上移第 2 跳")
    expect(dlg.get_by_label("第 1 跳服务器")).to_have_value(relay)
    click(dlg, "上移第 2 跳")
    expect(second).to_have_value(relay)
    expect(first).to_have_value("24101")
    dlg.get_by_label("落地地址", exact=True).fill("192.0.2.6")
    dlg.get_by_label("落地端口", exact=True).fill("443")
    dlg.get_by_label("转发协议", exact=True).select_option("tcp")
    assert not any(read in req for req in requests)
    capture("quick-route", dlg)
    with page.expect_request(lambda req: req.url.endswith("/work/preview")) as sent:
        click(dlg, "预览线路")
    spec = sent.value.post_data_json["paths"][0]["path"]
    assert spec["name"] and spec["target_port"] == 443
    assert [h["listen_port"] for h in spec["hops"]] == [24101, 24101]
    assert [h["server_id"] for h in spec["hops"]] == ["local", relay]
    plan = page.locator(".work-plan[open]")
    expect(plan).to_contain_text("1 条线路，2 个规则动作")
    assert not api("/work/paths")["items"]
    assert not any(row["registered"] for row in api("/work/profiles")["items"])
    click(plan, "确认执行")
    expect(plan).to_contain_text("已完成", timeout=15000)
    page.keyboard.press("Escape")
    expect(main.locator(".work-line")).to_have_count(1)
    capture("quick-result", main)
    assert not any(row["registered"] for row in api("/work/profiles")["items"])
    for path, dest, port in [("", "10.22.0.10", 24101), (relay_path, "192.0.2.6", 443)]:
        actual = next(
            r for r in api(path + "/rules")["rules"] if r["listen_port"] == 24101
        )
        assert actual["remote_host"] == dest and actual["remote_port"] == port
    click(main, "执行记录")
    expect(main.locator(".work-request")).to_have_count(1)
    expect(main).not_to_contain_text("待审批 0")
    click(main, "线路列表")
    click(main, "服务器管理")
    manager = page.locator(".server-sheet[open]")
    click(manager, "编辑连接 东京中转")
    click(manager, "地址与线路设置")
    expect(edit).to_have_value("10.22.0.10")
    click(card, "高级线路设置")
    advanced = page.locator(".work-profile[open]")
    expect(advanced.get_by_label("业务主机")).to_have_value("10.22.0.10")
    expect(advanced.get_by_label("地址标识")).to_have_count(0)
    expect(advanced.get_by_label("可用端口范围")).to_be_hidden()
    expect(advanced.get_by_label("NAT 端口映射")).to_be_hidden()
    page.keyboard.press("Escape")
    assert not profile(relay)["registered"]
    # Existing one-direction consent, server permissions and address
    # references must survive editing an unrelated field in the new UI.
    page.keyboard.press("Escape")
    expect(card).to_have_count(0)
    saved = {
        "addresses": [
            {
                "id": "inside",
                "host": "10.22.0.10",
                "kind": "private",
                "mappings": [{"listen_port": 24101, "client_port": 30101}],
            }
        ],
        "probe_entry": True,
        "allow_apps": False,
        "targets": [
            {"host": "192.0.2.6", "ports": [{"start": 443}], "protocols": ["tcp"]}
        ],
    }
    api("/work/profiles/" + relay, saved, profile(relay)["revision"])
    click(manager, "地址与线路设置")
    expect(card).to_contain_text("当前仅检测客户端入口")
    expect(probe).to_be_checked()
    click(card, "高级线路设置")
    expect(advanced.get_by_label("NAT 端口映射")).to_have_value("24101=30101")
    advanced.get_by_text("分组、标签与运营商", exact=True).click()
    advanced.get_by_label("服务器分组", exact=True).fill("亚太")
    click(advanced, "保存线路设置")
    click(page.locator("dialog.confirm[open]"), "确认保存")
    expect(advanced).to_have_count(0)
    current = profile(relay)["profile"]
    assert (
        current["addresses"] == saved["addresses"]
        and current["targets"] == saved["targets"]
    )
    assert (
        current["group"] == "亚太"
        and current["probe_entry"]
        and not current.get("probe_targets")
    )
    assert not current["allow_apps"]
    assert not errors, errors
    ctx.close()


if __name__ == "__main__":
    url, engine = sys.argv[1:]
    with sync_playwright() as pw:
        browser = (
            pw.chromium.launch(channel="chrome")
            if engine == "chrome"
            else getattr(pw, engine).launch()
        )
        try:
            exercise(browser, url)
        finally:
            browser.close()

"""Persist the panel host alias without changing any real hostname or address."""

import os
import sys
from pathlib import Path

from fleet import click, fits, login, switch
from playwright.sync_api import expect, sync_playwright


def exercise(browser, url):
    assert url.startswith("https://127.0.0.1:")
    ctx = browser.new_context(
        locale="zh-CN",
        reduced_motion="reduce",
        ignore_https_errors=True,
        viewport={"width": 1270, "height": 910},
    )
    page = ctx.new_page()
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    folder = os.environ.get("REALMCTL_TEST_SHOTS")
    if folder:

        def demo_host(route):
            response = route.fetch()
            data = response.json()
            data["hostname"] = "edge-01.local"
            route.fulfill(response=response, json=data)

        for path in ("/api/peers", "/api/peers/name", "/api/overview"):
            page.route(url + path, demo_host)
    login(page, url, "test-panel")
    page.wait_for_load_state("networkidle")
    axe = os.environ.get("REALMCTL_TEST_AXE")
    if axe:
        page.evaluate(Path(axe).read_text())

    def inspect(label, dialog):
        for width in [320, 390, 1270]:
            page.emulate_media(color_scheme="dark" if width == 390 else "light")
            page.set_viewport_size({"width": width, "height": 910})
            page.evaluate(
                "()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)))"
            )
            fits(page)
            assert dialog.evaluate(
                """el=>[el,...el.querySelectorAll('.peer-owner,.peer-row,.sheet-actions,.work-body,.field')].every(row=>row.scrollWidth<=row.clientWidth+2)"""
            ), (label, width)
            if axe and width != 320:
                issues = dialog.evaluate(
                    """async root=>(await axe.run(root,{runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21aa']}})).violations.map(x=>[x.id,x.nodes.slice(0,3).map(n=>n.target)])"""
                )
                assert not issues, (label, width, issues)
            if folder and width != 320:
                page.mouse.move(1, 1)
                expect(page.locator("#toast")).to_be_empty(timeout=6500)
                page.screenshot(path=Path(folder) / (label + str(width) + ".png"))

    headers = {"Authorization": "Bearer test-panel"}

    def get(path):
        res = ctx.request.get(url + "/api/" + path, headers=headers)
        assert res.ok
        return res.json()

    before = get("overview")
    alias = "上海 · 入口 A"
    servers = page.locator(".server-sheet[open]")
    editor = page.locator(".local-name-sheet[open]")
    name = editor.get_by_label("本机名称", exact=True)
    page.locator(".server-picker:visible").first.click()
    click(servers, "编辑本机名称")
    expect(name).to_have_value("")
    name.fill("🚀" * 64)
    expect(editor.get_by_role("button", name="保存名称")).to_be_enabled()
    name.fill("超" * 65)
    expect(editor.get_by_role("button", name="保存名称")).to_be_disabled()
    name.fill(alias)
    inspect("local-edit", editor)
    with page.expect_request(
        lambda r: r.url == url + "/api/peers/name" and r.method == "PUT"
    ) as edit:
        click(editor, "保存名称")
    assert edit.value.post_data_json == {"name": alias, "previous": ""}
    expect(editor).to_have_count(0)
    expect(servers.locator(".peer-owner")).to_contain_text(alias)
    expect(servers.locator(".choose-peer").first).to_contain_text(alias)
    inspect("local-directory", servers)
    click(servers, "管理关系图")
    expect(servers.locator(".relation-self")).to_contain_text(alias)
    page.keyboard.press("Escape")
    expect(page.locator(".fleet-server").first).to_contain_text(alias)
    after = get("overview")
    assert after["local_name"] == alias and all(
        before[k] == after[k] for k in ("hostname", "config_revision", "entry_host")
    )
    assert get("peers")["local_name"] == alias
    assert [n["name"] for n in get("peers")["servers"]] == ["东京中转", "杭州边缘"]
    page.reload(wait_until="domcontentloaded")
    expect(page.locator(".fleet-server").first).to_contain_text(alias)
    click(page, "应用接入")
    apps = page.locator(".integration-sheet[open]")
    click(apps, "新增应用")
    expect(apps.locator(".grant-server").first).to_contain_text(alias)
    page.keyboard.press("Escape")
    switch(page, "网络拓扑")
    path = page.locator(".topology-path").filter(has_text="文件同步")
    expect(path.locator("button.hop")).to_have_count(2)
    expect(path).to_contain_text(alias)
    switch(page, "全部规则")
    click(page.locator("main"), "添加转发")
    form = page.locator("dialog.editor[open]")
    for title in ["转发服务器", "下一跳服务器"]:
        expect(
            form.get_by_label(title, exact=True).locator('option[value="local"]')
        ).to_contain_text(alias)
    page.keyboard.press("Escape")
    page.goto(url + "/#/settings", wait_until="domcontentloaded")
    expect(page.locator(".local-name-setting")).to_contain_text(alias)
    expect(page.locator(".server-picker:visible").first).to_contain_text(alias)
    click(page.locator("#settings"), "编辑本机名称")
    expect(name).to_have_value(alias)
    click(editor, "恢复系统主机名")
    expect(name).to_have_value("")
    name.press("Enter")
    expect(editor).to_have_count(0)
    expect(page.locator(".local-name-setting")).not_to_contain_text(alias)
    assert get("peers")["local_name"] == ""
    assert get("overview")["hostname"] == before["hostname"]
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

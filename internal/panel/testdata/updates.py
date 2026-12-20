"""Check the new controls in a real TLS panel with simulated SSH responses."""

import os
import re
import sys
from datetime import UTC, datetime, timedelta
from pathlib import Path
from urllib.parse import urlparse

from fleet import click, fits, login, switch
from playwright.sync_api import expect, sync_playwright


def exercise(browser, address):
    assert address.startswith("https://127.0.0.1:")
    context = browser.new_context(
        locale="zh-CN",
        ignore_https_errors=True,
        reduced_motion="reduce",
        viewport={"width": 1320, "height": 940},
    )
    page = context.new_page()
    errors = []
    page.on("pageerror", lambda err: errors.append(str(err)))
    login(page, address, "test-panel")
    update = page.locator("dialog.updates-sheet")
    click(page, "批量升级")
    expect(update).to_contain_text("SSH 清单为空")
    expect(update).not_to_have_attribute("aria-busy", "true")
    page.keyboard.press("Escape")
    expect(update).to_be_hidden()

    hosts = ["edge-hk", "ops@edge-tokyo:2223", "ops@[2001:db8::21]:2222"]
    messages = []
    job = None
    last = None

    def route(req):
        nonlocal job, last
        path = urlparse(req.request.url).path
        if path == "/api/ssh":
            return req.fulfill(
                json={"hosts": hosts, "job": job, "supports_updates": True}
            )
        if path == "/api/ssh/updates" and req.request.method == "GET":
            return req.fulfill(json={"job": last})
        if path.startswith("/api/ssh/jobs/"):
            return req.fulfill(json=job)
        data = req.request.post_data_json
        messages.append(data)
        if path == "/api/ssh/updates":
            rows = [
                {
                    "host": v,
                    "stage": "检查通过",
                    "outcome": "ready",
                    "arch": "arm64",
                    "from": "v0.2.0",
                    "to": "v0.3.0",
                    "digest": "deac542727ab",
                }
                for v in data["hosts"]
            ]
            job = {
                **data,
                "id": "plan",
                "preview": True,
                "items": rows,
                "done": True,
                "can_apply": True,
                "expires": (datetime.now(UTC) + timedelta(minutes=15)).isoformat(),
            }
            if data["action"] == "rollback":
                rows[0].update(
                    outcome="failed",
                    error="没有匹配当前版本的可用回滚快照",
                    stage="未完成",
                )
                job["can_apply"] = False
            return req.fulfill(
                status=202, json={**job, "done": False, "can_apply": False}
            )
        assert path == "/api/ssh/updates/plan" and data == {"confirm": True}
        rows = job["items"]
        rows[0].update(
            stage="更新失败，已恢复原版本",
            outcome="rolled_back",
            error="systemd 重启失败",
        )
        for row in rows[1:]:
            row.update(
                stage="未执行",
                outcome="skipped",
                error="前一批未全部通过，已停止后续更新",
            )
        last = job = {
            **job,
            "id": "applied",
            "updated": datetime.now(UTC).isoformat(),
            "can_apply": False,
            "preview": False,
            "done": True,
        }
        return req.fulfill(status=202, json=job)

    axe = os.environ.get("REALMCTL_TEST_AXE")
    if axe:
        page.evaluate(Path(axe).read_text())

    def check(name):
        page.evaluate(
            "()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done)))"
        )
        fits(page)
        assert not re.search(r"(false|undefined|null)", update.inner_text())
        if axe:
            issues = update.evaluate(
                """async el => (await axe.run(el, {runOnly:{type:"tag",values:["wcag2a","wcag2aa","wcag21aa"]}})).violations.map(v=>[v.id,v.nodes.slice(0,3).map(n=>[n.target,n.failureSummary])])"""
            )
            assert not issues, (name, issues)
        if os.environ.get("REALMCTL_UPDATE_SHOTS"):
            page.screenshot(
                path=str(Path(os.environ["REALMCTL_UPDATE_SHOTS"]) / (name + ".png"))
            )

    page.route("**/api/ssh**", route)
    click(page, "批量升级")
    expect(update.get_by_role("button", name="检查并预览")).to_be_disabled()
    click(update, "全选")
    update.get_by_label("首台验证", exact=True).select_option(hosts[1])
    update.get_by_label("后续每批", exact=True).select_option("2")
    update.get_by_label("目标版本", exact=True).select_option("custom")
    update.get_by_label("指定版本号").fill("invalid")
    click(update, "检查并预览")
    expect(update.get_by_role("alert")).to_contain_text("正式版本号")
    assert not messages
    update.get_by_label("指定版本号").fill("v0.3.0")
    error_message = update.locator(".error")
    click(update, "回滚")
    click(update, "升级")
    check("update-pick")
    click(update, "检查并预览")
    expect(update).to_contain_text("待升级 3 台")
    expect(error_message).to_be_hidden()
    assert messages == [
        {
            "hosts": [hosts[1], hosts[0], hosts[2]],
            "action": "upgrade",
            "parallel": 2,
            "version": "v0.3.0",
        }
    ], messages
    expect(update.locator(".update-item").first).to_contain_text(hosts[1])
    check("update-review")
    click(update, "确认升级")
    click(page.locator("dialog.confirm"), "取消")
    assert len(messages) == 1
    expect(update).not_to_have_attribute("aria-busy", "true")
    page.keyboard.press("Escape")
    expect(update).to_be_hidden()
    page.set_viewport_size({"width": 375, "height": 812})
    page.emulate_media(color_scheme="dark")
    click(page, "批量升级")
    expect(update).to_contain_text("待升级 3 台")
    check("update-mobile")
    click(update, "确认升级")
    click(page.locator("dialog.confirm"), "开始升级")
    expect(update).to_contain_text("更新失败，已恢复原版本")
    expect(update.locator(".update-item").last).to_contain_text("未执行")
    check("update-problem")
    expect(update).not_to_have_attribute("aria-busy", "true")
    page.keyboard.press("Escape")
    expect(update).to_be_hidden()
    click(page, "批量升级")
    click(update, "回滚")
    update.get_by_label(hosts[0]).check()
    click(update, "检查并预览")
    expect(update).to_contain_text("没有匹配当前版本")
    expect(update.get_by_role("button", name="确认回滚")).to_have_count(0)
    check("update-refused")
    expect(update).not_to_have_attribute("aria-busy", "true")
    page.keyboard.press("Escape")
    expect(update).to_be_hidden()
    page.set_viewport_size({"width": 1320, "height": 940})
    page.get_by_role("link", name="单机视图", exact=True).first.click()
    switch(page, "设置")
    mode = page.locator("[name=reload_mode]")
    expect(mode).to_be_hidden()
    page.locator("#settings .settings-advanced summary").click()
    expect(mode).to_have_value("auto")
    mode.select_option("single")
    click(page, "保存设置")
    expect(page.locator("dialog.confirm")).to_contain_text("已建立的连接可能断开")
    click(page.locator("dialog.confirm"), "确认切换")
    expect(page.locator("#toast")).to_contain_text("设置已保存")
    expect(mode).to_have_value("single")
    fits(page)
    assert not errors, errors
    context.close()


if __name__ == "__main__":
    url, engine = sys.argv[1:]
    with sync_playwright() as p:
        instance = (
            p.chromium.launch(channel="chrome", headless=True)
            if engine == "chrome"
            else getattr(p, engine).launch(headless=True)
        )
        try:
            exercise(instance, url)
        finally:
            instance.close()

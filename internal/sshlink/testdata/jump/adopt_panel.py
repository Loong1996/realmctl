"""Optional isolated Firefox sidecar sharing the fixture manager's network only."""

import sys
from pathlib import Path

from playwright.sync_api import expect, sync_playwright


def click(where, text):
    where.get_by_role("button", name=text, exact=True).first.click()


assert Path("/.dockerenv").is_file()
with sync_playwright() as p:
    browser = p.firefox.launch()
    try:
        page = browser.new_page(
            ignore_https_errors=True,
            locale="zh-CN",
            viewport={"width": 1360, "height": 910},
            reduced_motion="reduce",
        )
        page.set_default_timeout(20000)
        page.goto("https://127.0.0.1:9911/#/fleet")
        page.locator("[name=username]").fill("fixture")
        page.locator("[name=password]").fill(sys.stdin.readline().strip())
        click(page, "进入面板")
        if sys.argv[3] == "rollback":
            click(page, "批量升级")
            updates = page.locator(".updates-sheet[open]")
            click(updates, "回滚")
            updates.get_by_label("ix", exact=True).check()
            click(updates, "检查并预览")
            expect(updates).to_contain_text("待回滚 1 台", timeout=150000)
            expect(updates).to_contain_text(sys.argv[1])
            expect(updates).to_contain_text(sys.argv[2])
            click(updates, "确认回滚")
            click(page.locator("dialog.confirm[open]"), "开始回滚")
            expect(updates).to_contain_text("回滚成功 1 台", timeout=240000)
        else:
            if sys.argv[3] == "retry":
                click(page, "批量升级")
                updates = page.locator(".updates-sheet[open]")
                expect(updates).to_contain_text("ix 待配对")
                click(updates, "继续配对")
                expect(updates.get_by_label("front", exact=True)).not_to_be_checked()
            else:
                click(page, "SSH 安装")
                deploy = page.locator(".deploy-sheet[open]")
                deploy.get_by_label("选择 ix", exact=True).check()
                deploy.get_by_label("授权范围").select_option("manage")
                click(deploy, "检查环境")
                expect(deploy.locator(".report")).to_contain_text(
                    "检测到已有服务", timeout=60000
                )
                click(deploy.locator(".report"), "接管已有安装")
                updates = page.locator(".updates-sheet[open]")
            expect(updates.get_by_label("接管后配对")).to_have_value("manage")
            expect(updates.get_by_label("ix", exact=True)).to_be_checked()
            click(updates, "检查并预览")
            expect(updates).to_contain_text("待接管 1 台", timeout=140000)
            expect(updates).to_contain_text(sys.argv[1])
            expect(updates).to_contain_text(sys.argv[2])
            expect(updates).to_contain_text(
                "3 条" if sys.argv[3] == "retry" else "1 条"
            )
            click(updates, "确认接管")
            confirm = page.locator("dialog.confirm[open]")
            expect(confirm).to_contain_text("可管理")
            click(confirm, "开始接管")
            expect(updates).to_contain_text("已接管并配对", timeout=230000)
            expect(updates).to_contain_text(
                "SSH 专用会话" if sys.argv[4] == "session" else "SSH 隧道"
            )
            click(updates, "打开服务器")
            expect(page.locator(".server-picker").first).to_contain_text(
                "ix", timeout=35000
            )
        print("PASS actual web panel via isolated SSH")
    finally:
        browser.close()

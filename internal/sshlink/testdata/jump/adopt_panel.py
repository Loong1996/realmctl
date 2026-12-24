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
        mode = sys.argv[3]
        if mode in ("guided", "fresh"):
            click(page, "添加服务器")
            click(page.locator(".server-sheet[open]"), "通过 SSH 添加")
            join = page.locator(".add-ssh[open]")
            pin = sys.stdin.readline().strip() if mode == "fresh" else ""
            if pin:
                join.get_by_label("SSH 地址", exact=True).fill("127.0.0.1")
                join.get_by_label("SSH 端口", exact=True).fill("2223")
                join.get_by_label("主机别名").fill(sys.argv[5])
                join.get_by_label("SSH 跳板", exact=True).select_option("front")
                expect(join.get_by_label("登录账号", exact=True)).to_have_value("root")
                click(join, "获取主机指纹")
                expect(join.locator(".ssh-trust")).to_contain_text(pin, timeout=30000)
                join.get_by_label("我已从目标机控制台核对指纹").check()
                join.get_by_label("SSH 密码", exact=True).fill(
                    sys.stdin.readline().strip()
                )
                click(join, "保存并检查")
                click(page.locator("dialog.confirm[open]"), "保存并检查")
                expect(join.get_by_label("SSH 密码", exact=True)).to_have_count(0)
            else:
                join.get_by_label("SSH 登录信息", exact=True).select_option("ix")
                click(join, "检查服务器")
            expect(join.get_by_label("管理权限")).to_have_value("read", timeout=60000)
            join.get_by_label("管理权限").select_option("manage")
        if mode == "fresh":
            join.get_by_text("安装选项", exact=True).click()
            join.get_by_label("同时开启端口流量计量").check()
            click(join, "添加服务器")
            confirm = page.locator("dialog.confirm[open]")
            expect(confirm).to_contain_text("可管理")
            click(confirm, "确认添加")
            expect(join).to_contain_text("已添加", timeout=230000)
            expect(join).to_contain_text(
                "SSH 专用会话" if sys.argv[4] == "session" else "SSH 隧道"
            )
            click(join, "打开服务器")
            expect(page.locator(".server-picker").first).to_contain_text(
                sys.argv[5], timeout=35000
            )
        elif mode == "rollback":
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
            if mode == "guided":
                expect(join).to_contain_text("已有服务")
                click(join, "预览接管")
                updates = page.locator(".updates-sheet[open]")
            elif mode == "retry":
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
            if mode != "guided":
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
                sys.argv[5], timeout=35000
            )
        print("PASS actual web panel via isolated SSH")
    finally:
        browser.close()

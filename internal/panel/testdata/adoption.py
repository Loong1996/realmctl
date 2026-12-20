"""Owner UI: recover from both v0.5.0 preflight failures without widening the selection."""

import os
import sys
from datetime import UTC, datetime, timedelta
from pathlib import Path
from urllib.parse import urlparse

from fleet import click, fits, login
from playwright.sync_api import expect, sync_playwright


def exercise(browser, address):
    assert address.startswith("https://127.0.0.1:")
    ctx = browser.new_context(
        ignore_https_errors=True,
        locale="zh-CN",
        reduced_motion="reduce",
        viewport={"width": 1370, "height": 927},
    )
    page = ctx.new_page()
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    login(page, address, "test-panel")
    page.wait_for_load_state("networkidle")
    axe = os.getenv("REALMCTL_TEST_AXE")
    if axe:
        page.evaluate(Path(axe).read_text())
    target = "Edge-VPS"
    hosts = [target, "Paris-Backup"]
    latest = None
    current = None
    messages = []
    unavailable = True

    def respond(req):
        nonlocal current, latest
        path = urlparse(req.request.url).path
        if path == "/api/ssh":
            if unavailable:
                return req.fulfill(
                    status=403,
                    json={"error": "配置服务和凭据请使用 HTTPS 或 SSH 本机转发"},
                )
            return req.fulfill(
                json={
                    "hosts": hosts,
                    "profiles": {},
                    "jumps": {},
                    "revision": "inventory-version",
                    "supports_adoption": True,
                    "supports_ssh_session": True,
                    "supports_updates": True,
                    "job": current,
                }
            )
        if path == "/api/ssh/updates" and req.request.method == "GET":
            return req.fulfill(json={"job": latest})
        if path.startswith("/api/ssh/jobs/"):
            return req.fulfill(json=current)
        data = req.request.post_data_json
        messages.append(data)
        if path == "/api/ssh/updates/preview":
            assert data == {"confirm": True, "adopt": True, "pair": "manage"}
            row = {
                **current["items"][0],
                "stage": "已接管并配对",
                "outcome": "succeeded",
                "adopted": True,
                "linked": True,
                "server": "test",
                "ssh_mode": "session",
            }
            current = latest = {
                **current,
                "items": [row],
                "id": "done",
                "can_apply": False,
                "preview": False,
                "updated": datetime.now(UTC).isoformat(),
            }
            return req.fulfill(status=202, json=current)
        assert data["revision"] == "inventory-version"
        if path == "/api/ssh/jobs" or data["action"] == "upgrade":
            rows = [
                {
                    "host": name,
                    "stage": "未完成",
                    "error": "检测到已有服务或安装目录，未修改。请选择「接管已有安装」检查原服务，或用现有服务的配对码连接",
                    "outcome": "failed",
                    "needs_adoption": True,
                }
                if name == target
                else {"host": name, "stage": "已是相同构建", "outcome": "unchanged"}
                for name in data["hosts"]
            ]
            current = {"id": "refused", "items": rows, "done": True}
            if path != "/api/ssh/jobs":
                current.update({"action": "upgrade", "preview": True})
            return req.fulfill(status=202, json=current)
        assert path == "/api/ssh/updates"
        assert data["hosts"] == [target] and data["version"] == "current"
        rollback = data["action"] == "rollback"
        if not rollback:
            assert data["action"] == "adopt" and data["pair"] == "manage"
        row = {
            "host": target,
            "stage": "检查通过",
            "outcome": "ready",
            "arch": "arm64",
            "from": "v0.6.1" if rollback else "v0.6.0",
            "to": "v0.6.0" if rollback else "v0.6.1",
            "digest": "b1179e4d78a0",
            "directory": "/root/realmctl",
            "data_dir": "/var/lib/realmctl/data",
            "rules": 12,
            "pair": data.get("pair", ""),
        }
        current = {
            **data,
            "done": True,
            "can_apply": True,
            "preview": True,
            "id": "preview",
            "items": [row],
            "expires": (datetime.now(UTC) + timedelta(minutes=15)).isoformat(),
        }
        return req.fulfill(status=202, json=current)

    def check(name, root):
        for width in (320, 375, 760, 1370):
            page.set_viewport_size(
                {"width": width, "height": 845 if width < 600 else 927}
            )
            page.emulate_media(color_scheme="dark" if width == 375 else "light")
            page.evaluate(
                "()=>new Promise(ok=>requestAnimationFrame(()=>requestAnimationFrame(ok)))"
            )
            fits(page)
            assert not root.evaluate(
                """el=>[...el.querySelectorAll('dt,dd,.update-item,.sheet-actions,.segment,.adopt-form,.installation-details')].some(x=>x.offsetWidth && x.scrollWidth>x.clientWidth+2)"""
            ), (name, width)
            assert not any(
                x in root.inner_text()
                for x in ("undefined", "false", "[object Object]")
            )
            if axe and width in (1370, 375):
                issues = root.evaluate(
                    """async el=>(await axe.run(el,{runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21aa']}})).violations.map(v=>[v.id,v.nodes.slice(0,2).map(n=>n.target)])"""
                )
                assert not issues, (name, width, issues)
            folder = os.environ.get("REALMCTL_ADOPT_SHOTS")
            if folder and width in (375, 1370):
                page.mouse.move(1, 1)
                page.screenshot(path=Path(folder) / (name + str(width) + ".png"))
            assert not errors, errors

    page.route("**/api/ssh**", respond)
    update = page.locator(".updates-sheet[open]")
    deploy = page.locator(".deploy-sheet[open]")
    confirm = page.locator("dialog.confirm[open]")
    click(page, "SSH 安装")
    expect(deploy).to_contain_text("未能读取 SSH 清单")
    expect(deploy).not_to_contain_text("正在读取")
    unavailable = False
    click(deploy, "重新读取")
    deploy.get_by_label("选择 " + target).check()
    click(deploy, "检查环境")
    expect(deploy.locator(".report")).to_contain_text("检测到已有服务")
    click(deploy.locator(".report"), "接管已有安装")
    expect(update.get_by_label(target)).to_be_checked()
    expect(update.get_by_label("Paris-Backup")).not_to_be_checked()
    expect(update.get_by_label("接管后配对")).to_have_value("read")
    expect(update).not_to_have_attribute("aria-busy", "true")
    page.keyboard.press("Escape")
    expect(update).to_be_hidden()
    click(page, "批量升级")
    click(update, "全选")
    click(update, "检查并预览")
    expect(update).to_contain_text("1 台未通过，未执行")
    check("adopt-entry", update)
    click(update, "接管已有安装")
    expect(update.get_by_label(target)).to_be_checked()
    expect(update.get_by_label("Paris-Backup")).not_to_be_checked()
    update.get_by_label("接管后配对").select_option("manage")
    expect(update).to_contain_text("无需修改 sshd")
    check("adopt-pick", update)
    click(update, "检查并预览")
    expect(update).to_contain_text("待接管 1 台")
    expect(update).to_contain_text("/var/lib/realmctl/data")
    expect(update).to_contain_text("12 条")
    expect(update).to_contain_text("127.0.0.1:8688 · 可管理")
    check("adopt-review", update)
    click(update, "确认接管")
    expect(confirm).to_contain_text("可管理")
    click(confirm, "取消")
    assert len(messages) == 3
    expect(update).not_to_have_attribute("aria-busy", "true")
    page.keyboard.press("Escape")
    expect(update).to_be_hidden()
    click(page, "批量升级")
    expect(update).to_contain_text("待接管 1 台")
    click(update, "确认接管")
    click(confirm, "开始接管")
    expect(update).to_contain_text("已接管并配对")
    expect(update.get_by_role("button", name="打开服务器")).to_be_visible()
    expect(update).to_contain_text("SSH 专用会话")
    check("adopt-success", update)
    click(update, "预览回滚")
    expect(update.get_by_role("button", name="回滚", exact=True)).to_have_attribute(
        "aria-pressed", "true"
    )
    click(update, "检查并预览")
    expect(update).to_contain_text("待回滚 1 台")
    assert messages[-1]["action"] == "rollback" and "pair" not in messages[-1]
    # A previous manager may have left a successful installation with no
    # pairing. Recover only the failed hosts, never replay a stale approval.
    page.keyboard.press("Escape")
    expect(update).to_be_hidden()
    pending = {
        **latest["items"][0],
        "linked": False,
        "outcome": "pair_failed",
        "error": "SSH 管理隧道不可用",
        "stage": "程序已就绪，配对未完成",
        "ssh_mode": "",
    }
    latest = current = {
        **latest,
        "items": [
            pending,
            {**pending, "host": "removed-host"},
            {**latest["items"][0], "host": hosts[1]},
        ],
    }
    sent = len(messages)
    click(page, "批量升级")
    expect(update).to_contain_text(target + " 待配对")
    check("adopt-resume", update)
    click(update, "继续配对")
    expect(update.get_by_label(target)).to_be_checked()
    expect(update.get_by_label(hosts[1])).not_to_be_checked()
    expect(update.get_by_label("接管后配对")).to_have_value("manage")
    expect(update.locator(".resume-pair")).to_be_hidden()
    assert len(messages) == sent
    click(update, "检查并预览")
    expect(update).to_contain_text("待接管 1 台")
    assert len(messages) == sent + 1 and messages[-1]["hosts"] == [target]
    assert not errors, errors
    ctx.close()


if __name__ == "__main__":
    panel_url, engine = sys.argv[1:]
    with sync_playwright() as p:
        browser = (
            p.chromium.launch(channel="chrome")
            if engine == "chrome"
            else getattr(p, engine).launch()
        )
        try:
            exercise(browser, panel_url)
        finally:
            browser.close()

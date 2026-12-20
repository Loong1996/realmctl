"""Real, isolated panel service, account and SSH profile checks."""

import base64
import hmac
import os
import re
import secrets
import sys
import time
from pathlib import Path

from fleet import click, fits, login
from playwright.sync_api import expect, sync_playwright


def code(secret, step):
    now = (int(time.time()) // 30 + step).to_bytes(8, "big")
    mac = hmac.digest(base64.b32decode(secret), now, "sha1")
    start = mac[-1] & 15
    return str(
        (int.from_bytes(mac[start : start + 4], "big") & 0x7FFFFFFF) % 1000000
    ).zfill(6)


def exercise(browser, panel, ssh_port, pin, api_port):
    assert panel.startswith("https://127.0.0.1:")
    ctx = browser.new_context(
        ignore_https_errors=True,
        locale="zh-CN",
        reduced_motion="reduce",
        viewport={"width": 1370, "height": 927},
    )
    page = ctx.new_page()
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    login(page, panel, "test-panel")
    page.wait_for_load_state("networkidle")
    page.set_default_timeout(10000)
    if os.environ.get("REALMCTL_TEST_AXE"):
        page.evaluate(Path(os.environ["REALMCTL_TEST_AXE"]).read_text())

    def capture(name, root, widths=(320, 375, 760, 1370)):
        for width in widths:
            page.set_viewport_size(
                {"width": width, "height": 850 if width < 600 else 927}
            )
            page.evaluate(
                "() => new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done)))"
            )
            fits(page)
            assert not re.search(
                r"(false|undefined|\bnull\b|\[object [^\]]+\])", root.inner_text()
            ), name
            clipped = root.evaluate(
                """el=>[...el.querySelectorAll(".ssh-list-row, .service-table, .service-cell, .host-and-port, .service-tabs, .work-form, .sheet-actions, .service-block, .ssh-verify")].filter(e=>e.offsetWidth&&e.scrollWidth>e.clientWidth+1).map(e=>[e.className,e.clientWidth,e.scrollWidth])"""
            )
            assert not clipped, (name, width, clipped)
            if width in (375, 1370) and os.environ.get("REALMCTL_TEST_SHOTS"):
                page.mouse.move(1, 1)
                expect(page.locator("#toast")).to_be_empty(timeout=7000)
                page.screenshot(
                    path=str(
                        Path(os.environ["REALMCTL_TEST_SHOTS"])
                        / (name + str(width) + ".png")
                    )
                )
        if os.environ.get("REALMCTL_TEST_AXE"):
            issues = root.evaluate(
                """async el=>(await axe.run(el,{runOnly:{type:"tag",values:["wcag2a","wcag2aa","wcag21aa"]}})).violations.map(v=>[v.id,v.nodes.slice(0,3).map(n=>n.target)])"""
            )
            assert not issues, (name, issues)
        assert not errors, errors

    def show():
        click(page.locator(".side-foot"), "服务与登录")
        expect(service.locator(".service-table").first).to_be_visible()

    def tab(name):
        click(service.locator(".service-tabs"), name)

    confirm = page.locator("dialog.confirm[open]")
    service = page.locator(".services-sheet[open]")
    deploy = page.locator(".deploy-sheet[open]")
    editor = page.locator(".ssh-editor[open]")
    show()
    capture("services", service)
    page.emulate_media(color_scheme="dark")
    capture("services-dark", service, (375, 1370))
    page.emulate_media(color_scheme="light")
    tab("面板")
    expect(service.get_by_label("面板监听 IP")).to_have_value("127.0.0.1")
    service.get_by_label("面板连接方式").select_option("self")
    service.get_by_label("面板端口").fill("9786")
    click(service, "保存面板设置")
    click(confirm, "保存设置")
    expect(service.get_by_label("面板端口")).to_have_value("9786")
    tab("第三方 API")
    service.get_by_label("启用独立的第三方 API").check()
    service.get_by_label("对外 HTTPS 地址").fill("https://access.example.org")
    service.get_by_label("API端口").fill(api_port)
    await_api = "http://127.0.0.1:" + api_port
    click(service, "应用 API 设置")
    click(confirm, "确认应用")
    expect(service.locator(".state-mark")).to_contain_text("运行中")
    assert ctx.request.get(await_api + "/api/v1/servers").status == 401
    assert ctx.request.get(await_api + "/api/services").status == 404
    capture("api-config", service)
    service.get_by_label("启用独立的第三方 API").uncheck()
    click(service, "应用 API 设置")
    click(confirm, "关闭接口")
    expect(service.locator(".state-mark")).to_contain_text("未启用")
    page.keyboard.press("Escape")

    click(page, "SSH 安装")
    click(deploy, "添加主机")
    click(editor, "保存并测试")
    expect(editor.get_by_label("主机别名")).to_be_focused()
    editor.get_by_label("主机别名").fill("GuGuYunVPS")
    editor.get_by_label("SSH 地址").fill("127.0.0.1")
    editor.get_by_label("SSH 端口").fill(ssh_port)
    editor.get_by_label("登录账号").fill("tester")
    click(editor, "获取主机指纹")
    expect(editor.locator(".ssh-trust")).to_contain_text(pin)
    editor.get_by_label("我已从目标机控制台核对指纹").check()
    capture("ssh-profile", editor)
    editor.get_by_label("SSH 密码").fill("only-this-test")
    click(editor, "保存并测试")
    click(confirm, "保存并测试")
    expect(deploy.locator(".host-tested")).to_contain_text("登录成功", timeout=15000)
    expect(deploy.locator(".ssh-list-row")).to_have_count(1)
    expect(deploy.get_by_label("选择 GuGuYunVPS")).to_be_checked()
    click(deploy, "测试登录 GuGuYunVPS")
    expect(deploy.locator(".host-tested")).to_contain_text("登录成功")
    capture("ssh-inventory", deploy)
    click(deploy, "编辑 GuGuYunVPS")
    expect(editor.get_by_label("SSH 密码")).to_have_value("")
    editor.get_by_label("登录方式").select_option("key")
    expect(editor.get_by_label("SSH 私钥")).to_be_visible()
    editor.get_by_label("登录方式").select_option("password")
    editor.get_by_label("SSH 端口").fill("56530")
    expect(editor.locator(".ssh-trust")).to_contain_text("尚未核对")
    page.keyboard.press("Escape")
    click(deploy, "移除 GuGuYunVPS")
    click(confirm, "移除主机")
    expect(deploy).to_contain_text("SSH 清单为空")
    page.keyboard.press("Escape")
    show()
    tab("登录")
    capture("account", service)
    pw = secrets.token_urlsafe(22)
    service.get_by_label("管理员账号", exact=True).fill("fixture")
    service.get_by_label("新密码", exact=True).fill(pw)
    service.get_by_label("确认新密码", exact=True).fill(pw)
    click(service, "设置固定账号")
    click(confirm, "保存并重新登录")
    username = page.locator("input[name=username]")
    expect(username).to_be_visible()
    capture("named-login", page.locator(".login"))
    username.fill("fixture")
    page.locator("input[name=password]").fill(pw)
    click(page, "进入面板")
    expect(page.locator(".fleet-server")).to_have_count(3)
    assert page.evaluate(
        "()=>sessionStorage.getItem('realmctl.token').startsWith('rcs_')"
    )
    assert pw not in page.evaluate("()=>JSON.stringify([sessionStorage,localStorage])")
    show()
    tab("登录")
    click(service, "绑定验证器")
    factor = page.locator(".factor-sheet[open]")
    seed = factor.locator("bdi").inner_text()
    factor.get_by_label("新的动态验证码").fill(code(seed, -1))
    click(factor, "启用并重新登录")
    expect(username).to_be_visible()
    username.fill("fixture")
    page.locator("input[name=password]").fill(pw)
    click(page, "进入面板")
    page.locator("input[name=otp]").fill(code(seed, 0))
    click(page, "进入面板")
    expect(page.locator(".fleet-server")).to_have_count(3)
    show()
    tab("登录")
    click(service, "停用验证器")
    factor.get_by_label("新的动态验证码").fill(code(seed, 1))
    click(factor, "停用并重新登录")
    expect(username).to_be_visible()
    username.fill("fixture")
    page.locator("input[name=password]").fill(pw)
    click(page, "进入面板")
    expect(page.locator(".fleet-server")).to_have_count(3)
    show()
    tab("登录")
    service.get_by_text("移除固定账号", exact=True).click()
    click(service, "切回临时口令")
    factor.get_by_label("核对当前密码").fill(pw)
    click(factor, "移除并退出")
    click(confirm, "确认移除")
    temporary = page.locator(".bootstrap-password[open] bdi").inner_text()
    assert len(temporary) == 32
    click(factor, "已保存，去登录")
    expect(username).to_be_hidden()
    page.locator("input[name=password]").fill(temporary)
    click(page, "进入面板")
    expect(page.locator(".fleet-server")).to_have_count(3)
    assert not errors, errors
    ctx.close()


if __name__ == "__main__":
    panel_url, engine, *params = sys.argv[1:]
    with sync_playwright() as pw:
        browser = (
            pw.chromium.launch(channel="chrome")
            if engine == "chrome"
            else getattr(pw, engine).launch()
        )
        try:
            exercise(browser, panel_url, *params)
        finally:
            browser.close()

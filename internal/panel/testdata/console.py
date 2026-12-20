"""Real, isolated panel service, account and SSH profile checks."""

import base64
import hashlib
import hmac
import os
import re
import secrets
import socket
import ssl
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


def exercise(browser, panel, ssh_port, pin, api_port, pair):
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
    if os.environ.get("REALMCTL_TEST_SHOTS"):
        # Documentation must not display the workstation's real hostname.
        def display_name(route):
            response = route.fetch()
            payload = response.json()
            payload["hostname"] = "edge-01.local"
            route.fulfill(response=response, json=payload)

        page.route(panel + "/api/overview", display_name)

    page.goto(panel + "/#/settings", wait_until="networkidle")
    settings = page.locator(".settings")
    expect(settings).to_be_visible()
    more_settings = settings.locator(".settings-advanced summary")
    expect(settings.locator("[name=realm_bin]")).to_be_hidden()
    capture("settings", settings)
    more_settings.click()
    expect(settings.locator("[name=realm_bin]")).to_be_visible()
    capture("settings-advanced", settings, (375, 1370))
    more_settings.click()
    click(settings, "第三方 API")
    expect(service.get_by_role("button", name="直接对外访问")).to_have_attribute(
        "aria-pressed", "true"
    )
    click(service, "使用 hk.example.com")
    expect(service.get_by_label("API 域名或 IP")).to_have_value("hk.example.com")
    expect(service).to_contain_text("https://hk.example.com:9443/api/v1")
    page.keyboard.press("Escape")
    expect(service).to_have_count(0)
    page.goto(panel + "/#/fleet", wait_until="networkidle")
    expect(page.locator(".fleet-server")).to_have_count(3)
    show()
    capture("services", service)
    page.emulate_media(color_scheme="dark")
    capture("services-dark", service, (375, 1370))
    page.emulate_media(color_scheme="light")
    tab("面板")
    expect(service.get_by_label("面板监听 IP")).to_have_value("127.0.0.1")
    expect(service.get_by_label("面板监听 IP")).to_be_hidden()
    capture("panel-options", service)
    panel_tls = service.get_by_label("面板连接方式")
    panel_ip = service.get_by_label("面板监听 IP")
    panel_tls.select_option("self")
    service.locator(".service-more summary").click()
    panel_ip.fill("10.0.0.5")
    panel_tls.select_option("local")
    expect(panel_ip).to_have_value("127.0.0.1")
    panel_tls.select_option("self")
    expect(panel_ip).to_have_value("10.0.0.5")
    panel_ip.fill("127.0.0.1")
    service.get_by_label("面板端口").fill("9786")
    click(service, "保存面板设置")
    click(confirm, "保存设置")
    expect(service.get_by_label("面板端口")).to_have_value("9786")
    tab("第三方 API")
    direct = service.get_by_role("button", name="直接对外访问", exact=True)
    proxy = service.get_by_role("button", name="反向代理", exact=True)
    only_local = service.get_by_role("button", name="仅本机", exact=True)
    status = service.locator(".state-mark")
    domain = service.get_by_label("API 域名或 IP")
    port = service.get_by_label("API 对外端口")
    bind = service.get_by_label("API 监听 IP")
    internal = service.get_by_label("API 监听端口")
    more = service.locator(".service-more summary")
    cert = service.get_by_label("证书文件")
    key = service.get_by_label("私钥文件")
    expect(status).to_have_text("当前仅本机")
    expect(direct).to_have_attribute("aria-pressed", "true")
    expect(bind).to_be_hidden()
    expect(bind).to_have_value("0.0.0.0")
    expect(port).to_have_value("9443")
    choice = service.get_by_label("API 证书方式", exact=True)
    expect(choice).to_have_value("auto")
    expect(cert).to_be_hidden()
    expect(key).to_be_hidden()
    capture("api-default", service)
    domain.fill("http://example.org")
    click(service, "启用第三方 API")
    expect(service.get_by_role("alert")).to_contain_text("HTTPS")
    domain.fill("https://access.example.org:8443/api/v1")
    domain.blur()
    expect(domain).to_have_value("access.example.org")
    expect(port).to_have_value("8443")
    expect(service).to_contain_text("https://access.example.org:8443/api/v1")
    capture("api-auto", service)
    choice.select_option("acme")
    expect(cert).to_be_hidden()
    click(service, "启用第三方 API")
    expect(service.get_by_role("alert")).to_contain_text("订户协议")
    expect(confirm).to_have_count(0)
    service.get_by_label("我已阅读并同意").check()
    capture("api-acme", service)
    click(service, "启用第三方 API")
    expect(confirm).to_contain_text("TCP 80")
    click(confirm, "取消")
    choice.select_option("files")
    expect(cert).to_be_visible()
    click(service, "启用第三方 API")
    expect(service.get_by_role("alert")).to_contain_text("证书")
    cert.fill("/etc/realmctl/fullchain.pem")
    key.fill("/etc/realmctl/privkey.pem")
    key.blur()
    expect(service.get_by_role("alert")).to_be_hidden()
    capture("api-direct", service)
    page.emulate_media(color_scheme="dark")
    capture("api-dark", service, (375, 1370))
    page.emulate_media(color_scheme="light")
    click(service, "启用第三方 API")
    expect(confirm).to_contain_text("0.0.0.0:8443")
    click(confirm, "取消")
    expect(status).to_have_text("当前仅本机")

    proxy.click()
    expect(port).to_have_value("443")
    expect(bind).to_have_value("127.0.0.1")
    expect(cert).to_be_hidden()
    expect(service).to_contain_text("http://127.0.0.1:9443")
    expect(service).to_contain_text("https://access.example.org/api/v1")
    capture("api-proxy", service)
    more.click()
    bind.fill("0.0.0.0")
    more.click()
    click(service, "启用第三方 API")
    expect(service.get_by_role("alert")).to_contain_text("回环 IP")
    expect(bind).to_be_visible()
    expect(confirm).to_have_count(0)
    bind.fill("127.0.0.1")
    internal.fill(api_port)
    direct.click()
    expect(port).to_have_value("8443")
    expect(key).to_have_value("/etc/realmctl/privkey.pem")
    expect(bind).to_have_value("0.0.0.0")
    expect(internal).to_have_value("")
    proxy.click()
    expect(internal).to_have_value(api_port)
    await_api = "http://127.0.0.1:" + api_port
    click(service, "启用第三方 API")
    with page.expect_request("**/api/services/api") as pending:
        click(confirm, "确认应用")
    assert pending.value.post_data_json["config"] == {
        "listen": "127.0.0.1:" + api_port,
        "origin": "https://access.example.org",
    }
    expect(status).to_have_text("当前通过反向代理")
    expect(proxy).to_have_attribute("aria-pressed", "true")
    assert ctx.request.get(await_api + "/api/v1/servers").status == 401
    assert ctx.request.get(await_api + "/api/services").status == 404
    capture("api-config", service)

    # Actual TLS listener, always on the isolated fixture's loopback address.
    direct.click()
    more.click()
    bind.fill("127.0.0.1")
    internal.fill(api_port)
    port.fill("8443")
    choice.select_option("files")
    cert.fill(pair)
    key.fill(pair + ".missing")
    click(service, "应用 API 设置")
    expect(confirm).to_contain_text("OAuth")
    click(confirm, "确认应用")
    expect(service.get_by_role("alert")).to_contain_text("私钥")
    assert ctx.request.get(await_api + "/api/v1/servers").status == 401
    key.fill(pair)
    click(service, "应用 API 设置")
    with page.expect_request("**/api/services/api") as pending:
        click(confirm, "确认应用")
    assert pending.value.post_data_json["config"] == {
        "listen": "127.0.0.1:" + api_port,
        "origin": "https://access.example.org:8443",
        "cert": pair,
        "key": pair,
    }
    expect(status).to_have_text("当前直接对外访问")
    tls_url = "https://127.0.0.1:" + api_port
    assert ctx.request.get(tls_url + "/api/v1/servers").status == 401
    metadata = ctx.request.get(tls_url + "/.well-known/oauth-authorization-server")
    assert metadata.json()["issuer"] == "https://access.example.org:8443"
    tab("状态")
    expect(service).to_contain_text("https://access.example.org:8443")
    tab("第三方 API")
    expect(direct).to_have_attribute("aria-pressed", "true")
    expect(bind).to_have_value("127.0.0.1")
    expect(internal).to_have_value(api_port)
    expect(port).to_have_value("8443")
    expect(cert).to_have_value(pair)
    only_local.click()
    expect(cert).to_be_hidden()
    expect(domain).to_be_hidden()
    expect(service).to_contain_text("http://127.0.0.1:8687/api/v1")
    click(service, "切换为仅本机")
    with page.expect_request("**/api/services/api") as pending:
        click(confirm, "关闭接口")
    assert pending.value.post_data_json["config"] == {"disabled": True}
    expect(status).to_have_text("当前仅本机")
    expect(only_local).to_have_attribute("aria-pressed", "true")
    capture("api-local", service)
    direct.click()
    expect(port).to_have_value("8443")
    expect(cert).to_have_value(pair)
    expect(bind).to_have_value("127.0.0.1")
    expect(internal).to_have_value(api_port)
    # Enable the built-in CA on the same socket without sending file paths.
    choice.select_option("auto")
    click(service, "启用第三方 API")
    with page.expect_request("**/api/services/api") as begin:
        click(confirm, "确认应用")
    assert begin.value.post_data_json["config"] == {
        "listen": "127.0.0.1:" + api_port,
        "origin": "https://access.example.org:8443",
        "tls_mode": "auto",
    }
    trust = service.locator(".certificate-active")
    expect(trust).to_contain_text("本地 CA")
    expect(choice).to_have_value("auto")
    expect(cert).to_be_hidden()
    capture("api-trust", service)
    with page.expect_download() as download:
        click(trust, "下载 CA 证书")
    assert download.value.suggested_filename == "realmctl-api-ca.pem"
    ca = download.value.path().read_text()
    assert ca.startswith("-----BEGIN CERTIFICATE") and "PRIVATE" not in ca
    ctx_tls = ssl.create_default_context(cadata=ca)
    with (
        socket.create_connection(("127.0.0.1", int(api_port)), timeout=4) as tcp,
        ctx_tls.wrap_socket(tcp, server_hostname="access.example.org") as https,
    ):
        leaf = https.getpeercert(binary_form=True)
        https.sendall(
            b"GET /api/v1/servers HTTP/1.1\r\nHost: access.example.org\r\nConnection: close\r\n\r\n"
        )
        assert b"401" in https.recv(256)
    trust.locator("summary").click()
    for der in (leaf, ssl.PEM_cert_to_DER_cert(ca)):
        expect(trust).to_contain_text(hashlib.sha256(der).hexdigest().upper())
    with page.expect_download() as public_cert:
        click(trust, "下载服务证书")
    exported = public_cert.value.path().read_text()
    assert "PRIVATE" not in exported and ssl.PEM_cert_to_DER_cert(exported) == leaf
    capture("api-fingerprints", service)
    only_local.click()
    click(service, "切换为仅本机")
    click(confirm, "关闭接口")
    expect(status).to_have_text("当前仅本机")
    direct.click()
    expect(choice).to_have_value("auto")
    expect(domain).to_have_value("access.example.org")
    page.keyboard.press("Escape")

    # Simulate a delayed order in the browser. No request goes to a real CA.
    pending_api = {
        "managed_tls": True,
        "active": False,
        "config": {},
        "revision": "pending-id",
        "pending": {
            "tls_mode": "acme",
            "origin": "https://pending.example.org",
            "listen": "0.0.0.0:9443",
        },
    }

    def order_view(route):
        response = route.fetch()
        data = response.json()
        data["api"] = pending_api
        route.fulfill(response=response, json=data)

    def pending_status(route):
        assert route.request.method == "GET"
        route.fulfill(json=pending_api)

    def cancel_order(route):
        assert route.request.method == "POST"
        assert route.request.post_data_json == {
            "revision": "pending-id",
            "confirm": True,
        }
        route.fulfill(
            json={
                "managed_tls": True,
                "active": False,
                "config": {},
                "revision": "cancelled",
            }
        )

    page.route("**/api/services", order_view)
    page.route("**/api/services/api", pending_status)
    page.route("**/api/services/api/cancel", cancel_order)
    show()
    expect(service).to_contain_text("申请中")
    tab("第三方 API")
    expect(service).to_contain_text("正在申请可信证书")
    capture("api-pending", service)
    click(service, "取消申请")
    click(confirm, "取消申请")
    expect(choice).to_have_value("auto")
    expect(status).to_have_text("当前仅本机")
    page.keyboard.press("Escape")
    expect(service).to_have_count(0)
    show()
    tab("第三方 API")
    expect(service).to_contain_text("正在申请可信证书")
    pending_api.pop("pending")
    pending_api.update(tls_problem="证书机构未能验证 TCP 80", revision="failed")
    expect(service).to_contain_text("证书机构未能验证 TCP 80")
    expect(status).to_have_text("当前仅本机")
    page.keyboard.press("Escape")
    expect(service).to_have_count(0)
    page.unroute("**/api/services", order_view)
    page.unroute("**/api/services/api", pending_status)
    page.unroute("**/api/services/api/cancel", cancel_order)

    # Command line overrides are read-only, including both mode and IP.
    def flag_config(route):
        response = route.fetch()
        data = response.json()
        data["api"].update(
            from_flags=True,
            active=True,
            config={"origin": "https://access.example.org:443", "listen": "[::1]:8443"},
        )
        route.fulfill(response=response, json=data)

    page.route("**/api/services", flag_config)
    show()
    tab("第三方 API")
    expect(proxy).to_have_attribute("aria-pressed", "true")
    expect(direct).to_be_disabled()
    expect(only_local).to_be_disabled()
    expect(bind).to_be_disabled()
    expect(port).to_be_disabled()
    expect(service).to_contain_text("http://[::1]:8443")
    expect(service).to_contain_text("https://access.example.org:443/api/v1")
    expect(service.get_by_role("button", name="应用 API 设置")).to_have_count(0)
    page.keyboard.press("Escape")
    expect(service).to_have_count(0)
    page.unroute("**/api/services", flag_config)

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
    expect(service.get_by_label("当前密码")).to_be_hidden()
    edit = service.get_by_text("修改账号或密码", exact=True)
    edit.click()
    expect(service.get_by_role("button", name="更新登录凭据")).to_be_visible()
    service.get_by_label("新密码", exact=True).fill("discarded-test")
    edit.click()
    expect(service.get_by_role("button", name="更新登录凭据")).to_be_hidden()
    expect(service.get_by_label("新密码", exact=True)).to_have_value("")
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

"""Browser coverage for the panel, dedicated HTTPS API, and OAuth consent."""

import base64
import hashlib
import os
import re
import secrets
import sys
from pathlib import Path
from urllib.parse import parse_qs, urlencode, urlsplit

from fleet import click, fits, login
from playwright.sync_api import expect, sync_playwright


def exercise(browser, panel, origin, callback):
    context = browser.new_context(
        locale="zh-CN",
        reduced_motion="reduce",
        ignore_https_errors=True,
        viewport={"width": 1340, "height": 920},
    )
    page = context.new_page()
    errors = []
    page.on("pageerror", lambda err: errors.append(str(err)))
    if os.environ.get("REALMCTL_TEST_SHOTS"):
        # Only substitute public demo labels when capturing documentation.
        def labels(route):
            if route.request.method != "GET":
                route.continue_()
                return
            response = route.fetch()
            payload = response.json()
            if "hostname" in payload:
                payload["hostname"] = "入口 A"
            if "origin" in payload:
                payload["origin"] = "https://api.example.org"
            if "servers" in payload:
                for node in payload["servers"]:
                    if node.get("id") == "local":
                        node["name"] = node["hostname"] = "入口 A"
            route.fulfill(response=response, json=payload)

        for resource in ("apps", "peers", "fleet"):
            page.route(panel + "/api/" + resource, labels)
    login(page, panel, "test-panel")
    if os.environ.get("REALMCTL_TEST_AXE"):
        page.evaluate(Path(os.environ["REALMCTL_TEST_AXE"]).read_text())
    click(page, "应用接入")
    sheet = page.locator("dialog.integration-sheet:not(.server-grant-sheet)")
    individual = page.locator("dialog.server-grant-sheet[open]")
    confirm = page.locator("dialog.confirm[open]")
    expect(sheet).to_contain_text("还没有接入应用")

    with page.expect_download() as info:
        sheet.locator("a[download]").click()
    spec = context.request.get(origin + "/api/v1/openapi.yaml")
    assert spec.ok and info.value.path().read_bytes() == spec.body()
    assert (
        spec.body()
        == (Path(__file__).resolve().parents[2] / "web/openapi.yaml").read_bytes()
    )

    def record(name):
        page.evaluate(
            "() => new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done)))"
        )
        fits(page)
        assert not re.search(r"(false|undefined|null)", sheet.inner_text())
        assert sheet.evaluate(
            """(el)=>[...el.querySelectorAll(".integration-title,.grant-custom,.grant-servers,.integration-row")].every(n=>n.getBoundingClientRect().left>=el.getBoundingClientRect().left)"""
        )
        if os.environ.get("REALMCTL_TEST_AXE"):
            issues = sheet.evaluate(
                """async el => (await axe.run(el, {runOnly: {type:"tag",values:["wcag2a","wcag2aa","wcag21aa"]}})).violations.map(v=>[v.id, v.nodes.slice(0,3).map(n=>n.target)])"""
            )
            assert not issues, (name, issues)
        if os.environ.get("REALMCTL_TEST_SHOTS"):
            expect(page.locator("#toast")).to_be_empty()
            page.screenshot(
                path=str(Path(os.environ["REALMCTL_TEST_SHOTS"]) / (name + ".png"))
            )

    def widths():
        for width in (320, 375, 390, 560, 730, 900, 1024, 1340):
            page.set_viewport_size(
                {"width": width, "height": 800 if width < 600 else 920}
            )
            page.evaluate(
                "() => new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done)))"
            )
            overflow = sheet.evaluate(
                """(el)=>{const box=el.getBoundingClientRect();return [...el.querySelectorAll(".work-body *")].filter(n=>n.getBoundingClientRect().right>box.right+1).map(n=>[n.tagName,n.className?.baseVal||n.className,n.clientWidth,n.scrollWidth]).slice(0,8)}"""
            )
            assert not overflow, (width, overflow)
            fits(page)

    def add(name, kind="service"):
        click(sheet, "新增应用")
        sheet.get_by_label("应用名称").fill(name)
        sheet.get_by_label("接入方式").select_option(kind)

    def secret():
        box = sheet.locator("textarea")
        expect(box).to_be_visible()
        key = box.input_value()
        app_id = sheet.locator(".integration-address code").first.inner_text()
        click(sheet, "已保存，返回列表")
        expect(sheet.locator(".integration-row").first).to_be_visible()
        return app_id, key

    def go(name):
        sheet.locator(".integration-row").filter(has_text=name).click()

    def request(path, token):
        return context.request.get(
            origin + "/api/v1" + path, headers={"Authorization": "Bearer " + token}
        )

    add("值班机器人")
    tenant = sheet.get_by_label("租户标识")
    expect(tenant).to_be_hidden()
    sheet.get_by_text("高级设置 · 租户", exact=True).click()
    expect(tenant).to_have_value("default")
    sheet.get_by_text("高级设置 · 租户", exact=True).click()
    lifetime = sheet.get_by_label("有效期", exact=True)
    expect(lifetime).to_have_value("30")
    lifetime.select_option(label="永久有效")
    expect(sheet).to_contain_text("密钥不会自动到期")
    expect(sheet.get_by_role("button", name="仅监控", exact=True)).to_have_attribute(
        "aria-pressed", "true"
    )
    expect(sheet.get_by_role("switch", name="操作需要审批")).to_be_hidden()
    click(sheet, "启停管理")
    sheet.get_by_label("授权 东京中转", exact=True).check()
    expect(sheet.get_by_label("授权 杭州边缘", exact=True)).to_be_disabled()
    expect(sheet.get_by_role("switch", name="操作需要审批")).not_to_be_checked()
    record("preset-toggle")
    click(sheet, "单独设置 东京中转")
    individual.get_by_label("可操作范围").select_option("some")
    click(individual, "全部匹配可操作")
    expect(individual.get_by_label(re.compile("可操作 归档"))).to_be_checked()
    click(individual, "应用到此服务器")
    expect(individual).to_have_count(0)
    widths()
    if os.environ.get("REALMCTL_TEST_SHOTS"):
        page.set_viewport_size({"width": 1340, "height": 1040})
    record("integration-grant")
    click(sheet, "创建应用")
    expect(confirm).to_contain_text("启停管理")
    click(confirm, "确认授权")
    _app_id, key = secret()
    assert key.startswith("rci_")
    expect(sheet.locator(".integration-row")).to_contain_text("永久有效")
    permanent = request("/capabilities", key).json()
    assert permanent["permanent"] is True and permanent["expires_at"] is None
    auth = request("/servers", key)
    assert auth.ok and len(auth.json()["items"]) == 1
    peer = auth.json()["items"][0]["id"]
    rule = request("/servers/" + peer + "/rules", key).json()["items"][0]
    assert rule["can_toggle"] and "target" not in rule and not rule["can_edit"]
    assert request("/servers/local/rules", key).status == 404
    go("值班机器人")
    sheet.get_by_text("核对指定规则", exact=True).click()
    expect(sheet.locator(".integration-rule-details")).to_contain_text("归档 · 22001")
    click(sheet, "添加订阅")
    sheet.get_by_label("Webhook 地址").fill("https://events.example.org/relay")
    sheet.get_by_label("离线", exact=True).check()
    click(sheet, "保存订阅")
    assert secret()[1].startswith("rcw_")
    go("值班机器人")
    widths()
    record("integration-detail")
    click(sheet, "轮换密钥")
    click(page.locator("dialog.confirm"), "轮换密钥")
    _, rotated = secret()
    assert request("/servers", key).status == 401 and request("/servers", rotated).ok
    go("值班机器人")
    expect(sheet).to_contain_text("永久有效")
    click(sheet, "编辑权限")
    expect(lifetime).to_have_value("permanent")
    lifetime.select_option("7")
    click(sheet, "单独设置 东京中转")
    click(individual, "只读管理")
    click(individual, "应用到此服务器")
    expect(individual).to_have_count(0)
    click(sheet, "保存权限")
    expect(sheet.locator(".integration-row")).to_be_visible()
    assert not request("/servers/" + peer + "/rules", rotated).json()["items"][0][
        "can_toggle"
    ]
    fixed = request("/capabilities", rotated).json()
    assert fixed["expires_at"] and not fixed.get("permanent")
    go("值班机器人")
    click(sheet, "编辑权限")
    expect(lifetime).to_have_value("keep")
    lifetime.select_option("permanent")
    click(sheet, "保存权限")
    expect(sheet.locator(".integration-row")).to_contain_text("永久有效")
    assert request("/capabilities", rotated).json()["expires_at"] is None
    add("第三方控制台", "oauth")
    lifetime.select_option("permanent")
    expect(sheet).to_contain_text("客户端长期有效")
    sheet.locator(".grant-server").first.get_by_role("checkbox").check()
    sheet.get_by_label("回调地址").fill(callback + "/callback")
    click(sheet, "创建应用")
    cid, password = secret()
    verifier = secrets.token_urlsafe(48)
    challenge = (
        base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest())
        .decode()
        .rstrip("=")
    )
    query = urlencode(
        {
            "response_type": "code",
            "client_id": cid,
            "redirect_uri": callback + "/callback",
            "code_challenge": challenge,
            "code_challenge_method": "S256",
            "scope": "servers:read",
            "state": "test-flow",
        }
    )
    tab = context.new_page()
    tab.set_default_timeout(8000)
    tab.goto(origin + "/oauth/authorize?" + query)
    user_code = tab.locator("main strong").inner_text()
    click(sheet, "我的授权")
    expect(sheet).to_contain_text("第三方控制台")
    sheet.get_by_label("授权码", exact=True).fill(user_code)
    click(sheet, "允许接入")
    click(page.locator("dialog.confirm"), "允许接入")
    expect(sheet.locator(".integration-approval")).to_have_count(0)
    click(tab, "已确认，返回应用")
    expect(tab.locator("body")).to_contain_text("authorized")
    params = parse_qs(urlsplit(tab.url).query)
    assert params["state"] == ["test-flow"]
    basic = base64.b64encode((cid + ":" + password).encode()).decode()
    token = context.request.post(
        origin + "/oauth/token",
        headers={"Authorization": "Basic " + basic},
        form={
            "grant_type": "authorization_code",
            "code": params["code"][0],
            "code_verifier": verifier,
            "redirect_uri": callback + "/callback",
        },
    )
    assert token.ok
    access = token.json()["access_token"]
    assert 0 < token.json()["expires_in"] <= 600
    session = request("/capabilities", access).json()
    assert session["expires_at"] and not session.get("permanent")
    assert (
        request("/servers", access).ok
        and request("/servers/local/rules", access).status == 403
    )
    click(sheet, "刷新")
    expect(sheet).to_contain_text("已授权会话")
    click(sheet, "断开")
    click(page.locator("dialog.confirm"), "断开")
    expect(sheet).to_contain_text("暂无授权")
    assert request("/servers", access).status == 401
    click(sheet, "应用")
    add("内网接入", "connector")
    sheet.get_by_label("接收端地址").fill("https://control.example.org/api/connector")
    sheet.locator(".grant-server").first.get_by_role("checkbox").check()
    click(sheet, "创建应用")
    assert secret()[1].startswith("rcc_")
    widths()
    record("integration-apps")
    click(sheet, "审计")
    expect(sheet).to_contain_text("rules.read")
    widths()
    click(sheet, "应用")
    page.set_viewport_size({"width": 390, "height": 844})
    expect(sheet.locator(".integration-row")).to_have_count(3)
    record("integration-mobile")
    page.emulate_media(color_scheme="dark")
    record("integration-dark")
    go("值班机器人")
    click(sheet, "撤销应用")
    click(page.locator("dialog.confirm"), "撤销应用")
    expect(sheet.locator(".integration-row")).to_have_count(2)
    page.keyboard.press("Escape")
    click(page, "应用接入")
    expect(sheet.locator(".integration-row")).to_have_count(2)
    assert request("/servers", rotated).status == 401
    assert not errors, errors
    context.close()


if __name__ == "__main__":
    panel, engine, origin, callback = sys.argv[1:]
    with sync_playwright() as p:
        browser = (
            p.chromium.launch(channel="chrome", headless=True)
            if engine == "chrome"
            else getattr(p, engine).launch(headless=True)
        )
        try:
            exercise(browser, panel, origin, callback)
        finally:
            browser.close()

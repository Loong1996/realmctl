"""Run through TestPanelBrowser against its temporary loopback-only panel."""

import re
import sys

from playwright.sync_api import expect, sync_playwright


def check(page, url):
    errors = []
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    page.set_default_timeout(5000)
    page.goto(url, wait_until="networkidle")

    def click(name, scope=page):
        scope.get_by_role("button", name=name, exact=True).first.click()

    def navigate(name):
        page.get_by_role("navigation").get_by_role("link", name=re.compile("^" + name)).click()
        expect(page.get_by_role("heading", name=name, exact=True)).to_be_visible()

    def field(name):
        return page.locator('[name="' + name + '"]')

    def fits():
        assert page.evaluate("""() => [document.documentElement, ...document.querySelectorAll(
          "main, .view, nav, .toolbar, .group, dialog[open]"
        )].every(e => e.scrollWidth <= e.clientWidth + 1)"""), page.url

    dialog = page.locator("dialog.editor[open]")
    confirm = page.locator("dialog.confirm[open]")
    password = field("password")
    password.fill("wrong")
    click("进入面板")
    expect(page.get_by_role("alert")).to_contain_text("密码不正确")
    password.fill("test-panel")
    click("进入面板")
    expect(page.get_by_text("还没有转发规则")).to_be_visible()
    assert not page.evaluate('localStorage.getItem("realmctl.token")')
    page.reload(wait_until="networkidle")
    expect(page.locator(".health")).to_have_text("空闲")

    click("添加来源")
    field("kind").select_option("domain")
    field("value").fill("home.example.com")
    click("添加来源", dialog)
    expect(dialog).not_to_be_visible()
    navigate("白名单")
    expect(page.get_by_text("2001:db8::1", exact=True)).to_be_visible()
    click("编辑 home.example.com")
    field("value").fill("bad.example.com")
    click("保存更改", dialog)
    expect(page.locator(".dns-error")).to_contain_text("查询超时")
    expect(page.get_by_text("2001:db8::1", exact=True)).to_have_count(0)
    click("添加来源")
    field("kind").select_option("cidr")
    field("value").fill("192.0.2.8/0")
    click("添加来源", dialog)
    expect(confirm).to_contain_text("所有 IPv4")
    click("取消", confirm)
    expect(field("value")).to_have_value("192.0.2.8/0")
    field("value").fill("192.0.2.8/24")
    click("添加来源", dialog)
    expect(page.get_by_text("192.0.2.0/24", exact=True)).to_be_visible()

    navigate("转发规则")
    click("添加转发")
    field("name").fill("测试转发")
    field("listen_port").fill("22")
    field("remote_host").fill("2001:db8::2")
    field("remote_port").fill("8443")
    click("添加转发", dialog)
    expect(dialog.get_by_role("alert")).to_contain_text("SSH")
    field("listen_port").fill("443")
    field("tcp").uncheck()
    field("udp").uncheck()
    click("添加转发", dialog)
    expect(dialog.get_by_role("alert")).to_contain_text("协议")
    field("tcp").check()
    click("添加转发", dialog)
    expect(page.get_by_text("[2001:db8::2]:8443")).to_be_visible()
    click("编辑 测试转发")
    field("name").fill("主站")
    field("remark").fill("访问入口")
    click("保存更改", dialog)
    toggle = page.get_by_role("switch", name="主站")
    expect(toggle).to_be_checked()
    # A second client updates the target while the current tab still shows 8443.
    other = page.context.new_page()
    other.goto(url + "/#/rules", wait_until="networkidle")
    other.locator('[name="password"]').fill("test-panel")
    click("进入面板", other)
    click("编辑 主站", other)
    other.locator('[name="remote_port"]').fill("9443")
    click("保存更改", other.locator("dialog.editor"))
    expect(other.get_by_text("[2001:db8::2]:9443")).to_be_visible()
    other.close()
    with page.expect_request(lambda req: req.method == "PATCH") as patch:
        toggle.click()
    assert patch.value.post_data_json == {"enabled": False}
    expect(toggle).not_to_be_checked()
    expect(page.get_by_text("[2001:db8::2]:9443")).to_be_visible()
    page.get_by_role("searchbox").fill("访问入口")
    click("已启用")
    expect(page.get_by_text("没有匹配项")).to_be_visible()
    click("清除筛选")
    toggle.click()
    expect(toggle).to_be_checked()

    navigate("总览")
    expect(page.locator(".health")).to_have_text("运行中")
    click("配置预览")
    expect(page.locator("pre")).to_contain_text("[2001:db8::2]:9443")
    click("防火墙")
    expect(page.locator("pre")).to_contain_text("443")
    page.keyboard.press("Escape")
    click("立即同步")
    click("立即同步", confirm)
    expect(page.locator("#toast")).to_contain_text("同步")

    page.set_viewport_size({"width": 390, "height": 844})
    for tab in ("总览", "转发规则", "白名单", "事件记录", "设置"):
        navigate(tab)
        fits()
    field("nameservers").fill("1.1.1.1，8.8.8.8")
    field("dns_interval_sec").fill("90")
    page.get_by_role("navigation").get_by_text("总览").click()
    click("取消", confirm)
    expect(field("dns_interval_sec")).to_have_value("90")
    click("保存设置")
    expect(page.locator("#toast")).to_contain_text("设置已保存")
    expect(field("dns_interval_sec")).to_have_value("90")
    expect(field("nameservers")).to_have_value("1.1.1.1:53 8.8.8.8:53")
    field("firewall").select_option("off")
    click("保存设置")
    expect(confirm).to_contain_text("关闭防火墙管理")
    click("取消", confirm)
    click("还原更改")

    navigate("白名单")
    page.get_by_role("switch", name="192.0.2.0/24").click()
    expect(confirm).to_contain_text("最后一个")
    click("取消", confirm)
    click("删除 bad.example.com")
    click("删除", confirm)
    expect(page.get_by_text("bad.example.com", exact=True)).to_have_count(0)
    navigate("转发规则")
    click("删除 主站")
    click("取消", confirm)
    expect(toggle).to_be_checked()
    click("删除 主站")
    click("删除", confirm)
    expect(page.get_by_text("还没有转发规则")).to_be_visible()
    navigate("设置")
    click("退出登录")
    expect(password).to_be_visible()
    assert not page.evaluate('sessionStorage.getItem("realmctl.token")')
    # Retry and session expiry should never leave a cached authenticated view.
    password.fill("test-panel")
    page.route("**/api/overview", lambda route: route.fulfill(status=502, body="unavailable"), times=1)
    click("进入面板")
    expect(page.get_by_text("无法读取数据")).to_be_visible()
    click("重新加载")
    expect(page.get_by_role("heading", name="设置", exact=True)).to_be_visible()
    page.route("**/api/overview", lambda route: route.fulfill(status=401, json={}), times=1)
    click("刷新数据")
    expect(page.get_by_role("alert")).to_contain_text("登录已失效")
    assert not page.evaluate('sessionStorage.getItem("realmctl.token")')
    assert not errors, errors


if __name__ == "__main__":
    address, engine = sys.argv[1:]
    with sync_playwright() as playwright:
        browser = (playwright.chromium.launch(channel="chrome", headless=True) if engine == "chrome"
                   else getattr(playwright, engine).launch(headless=True))
        try:
            check(browser.new_context(locale="zh-CN").new_page(), address)
        finally:
            browser.close()

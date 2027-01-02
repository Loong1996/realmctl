#!/usr/bin/env python3
"""Exercise dashboard modules on a disposable, loopback-only HTTPS controller."""
import argparse
import contextlib
from pathlib import Path
import secrets
import socket
import tempfile
import time
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright
from test_ui import menu_item, launch, running, spare_port


# Wait for content rendered after each module's own API call. Checking only
# the heading misses failures after the navigation shell has already rendered.
PAGES = {
    "map": ("线路地图", "2 个已标注位置"),
    "ports": ("端口池", "21003"),
    "dns": ("动态 DNS", "暂无记录"),
    "notifications": ("通知与日报", "通知已关闭"),
    "maintenance": ("节点维护", "暂无维护记录"),
    "statusboard": ("状态看板", "管理在线率"),
    "assistant": ("AI 运维助手", "模型未启用"),
    "plugins": ("应用中心", "BBR 参数管理"),
    "observe": ("监控与测速", "最近 72 小时"),
    "commerce": ("用户与套餐", "添加用户"),
    "accounting": ("经营概览", "每日变动"),
    "dispatch-quota": ("节点调度额度", "配置额度"),
    "renewals": ("续费与加量", "请先在「用户与套餐」创建套餐。"),
    "selfservice": ("自助转发", "暂无账户"),
    "metered": ("按流量计费", "还没有按流量计费的授权。"),
    "staff": ("管理员与权限", "尚未创建子管理员"),
    "payments": ("支付渠道", "收款配置"),
    "settings": ("系统设置", "加密备份"),
}


def seed(page, origin):
    def post(path, body):
        result = page.request.post(origin + "/api/v2/" + path, data=body)
        assert result.ok, (path, result.status, result.text())
        return result.json()

    # Only catalog metadata. No listeners, enrolled machines, real recipients,
    # external accounts, DNS profiles, payment gateways or API keys.
    catalog = {
        "nodes": [{
            "id": "a", "name": "测试前置", "address": "127.0.0.1",
            "pool": "21000-21012", "excluded": [21003],
            "location": {"latitude": 23.12, "longitude": 113.26},
        }, {"id": "b", "name": "备用节点", "address": "192.0.2.2"}],
        "templates": [{
            "id": "first", "name": "连通性测试", "driver": "native",
            "protocol": "tcp", "paths": [{"entry": "a"}], "allow": ["127.0.0.1"],
        }],
        "destinations": [{
            "id": "hk", "name": "测试落地", "target": "127.0.0.1:443",
            "location": {"latitude": 25.1, "longitude": 120.5},
        }],
    }
    draft = post("plans", {"revision": 0, "catalog": catalog})
    applied = post("plans/" + draft["id"] + "/apply", {})
    assert applied["job"]["status"] == "succeeded"


def check_layout(page):
    issues = page.evaluate("""() => {
        const issues = []
        for (const box of document.querySelectorAll(
            'html, main, .sheet-form, .sheet-head, .sheet-foot, .sheet-body'
        )) {
            if (box.scrollWidth > box.clientWidth + 2) {
                issues.push([box.className || box.localName, box.scrollWidth, box.clientWidth])
            }
        }
        // A native dialog can fit horizontally but clip its controls below
        // the fold. The body can scroll, whereas both action bars must fit.
        const controls = document.querySelector('#sheet[open]')
            ? '#sheet .sheet-head button, #sheet .sheet-foot button'
            : '.tab-bar button'
        for (const item of document.querySelectorAll(controls)) {
            const r = item.getBoundingClientRect()
            if (!r.width) continue
            const top = document.elementFromPoint(r.left+r.width/2, r.top+r.height/2)
            if (!item.contains(top) || r.left < -1 || r.top < -1 ||
                r.right > innerWidth+1 || r.bottom > innerHeight+1) {
                issues.push([item.dataset.do, item.dataset.id, item.textContent, r.toJSON()])
            }
        }
        return issues
    }""")
    assert not issues, (page.url, page.viewport_size, issues)
    expect(page.locator("#sheet-error:visible, #unavailable:visible, #toast.visible.problem")).to_have_count(0)


def search_features(page, mobile):
    loc = page.locator
    if mobile:
        loc('.tab-bar [data-id="more"]').click()
    else:
        page.keyboard.press("Control+k")
        expect(loc("#feature-search")).to_be_focused()
    search = loc("#feature-search")
    links = loc(".feature-groups .module-link:visible")
    expect(loc("body.busy")).to_have_count(0)
    check_layout(page)
    search.fill("not-a-module")
    expect(loc("#no-feature")).to_be_visible()
    expect(links).to_have_count(0)
    for query, key in (("工单", "commerce"), ("端口 自动分配", "ports"), ("bBr", "plugins")):
        search.fill(query)
        expect(links).to_have_count(1)
        expect(links).to_have_attribute("data-id", key)
    expect(loc("#no-feature")).to_be_hidden()
    search.press("Enter")
    expect(loc("main h1")).to_have_text(PAGES["plugins"][0])
    expect(loc("main")).to_contain_text(PAGES["plugins"][1])
    expect(loc("body.busy")).to_have_count(0)


def visit(page, key, mobile):
    loc = page.locator
    title, marker = PAGES[key]

    def click(action, value=None, scope="main"):
        sel = f'{scope} [data-do="{action}"]'
        if value is not None:
            sel += f'[data-id="{value}"]'
        target = loc(sel + ":visible")
        # Scroll past the fixed bottom navigation without forcing clicks
        # through overlays. Playwright still verifies that the target is hit.
        target.evaluate("el => el.scrollIntoView({block:'center', inline:'nearest'})")
        target.click()
        expect(loc("body.busy")).to_have_count(0)

    def loaded():
        expect(loc("main h1")).to_have_text(title)
        expect(loc("main")).to_contain_text(marker)
        assert urlsplit(page.url).fragment == key, page.url
        check_layout(page)

    @contextlib.contextmanager
    def sheet(action, name, value=None):
        click(action, value)
        expect(loc("#sheet[open] #sheet-title")).to_have_text(name)
        check_layout(page)
        yield
        check_layout(page)
        click("close", scope="#sheet")
        expect(loc("#sheet[open]")).to_have_count(0)

    if mobile:
        click("page", "more", ".tab-bar")
        check_layout(page)
    menu_item(page, key, ".feature-groups" if mobile else ".sidebar").click()
    expect(loc("body.busy")).to_have_count(0)
    loaded()
    if key == "observe":
        # First live data used to shift the footer below the pointer between
        # pointerdown and pointerup. Isolate that transition from network timing.
        assert loc("[data-live-at]").evaluate("""line=>{
          const footer=document.querySelector('footer .sync-time')
          const original=line.textContent
          line.textContent=''
          const top=footer.getBoundingClientRect().top
          line.textContent='— · ↓ 0 B/s ↑ 0 B/s'
          const delta=footer.getBoundingClientRect().top-top
          line.textContent=original
          return Math.abs(delta)<1
        }""")
    if page.locator(".ql-quick:not([open]) summary:visible").count():
        page.locator(".ql-quick summary").click()
    with page.expect_response(lambda r: urlsplit(r.url).path == "/api/v2/state") as refresh:
        click("refresh", scope=".compact-header" if mobile else "footer")
    assert refresh.value.ok
    expect(loc("#toast.visible")).to_contain_text("状态已刷新")
    loaded()

    if key == "map":
        click("map-zoom", "2")
        expect(loc(".world.z2 .map-pin")).to_have_count(2)
        check_layout(page)
        click("map-zoom", "1")
        with sheet("inspect-nodes", "测试前置", "a"):
            expect(loc("#sheet")).to_contain_text("127.0.0.1")
    elif key == "accounting":
        click("biz-period","30")
        expect(loc(".biz-series tr")).to_have_count(31)
        check_layout(page)
        click("biz-period","7")
        expect(loc(".biz-series tr")).to_have_count(8)
    elif key == "ports":
        click("pool-state", "excluded")
        expect(loc(".pool-slot")).to_have_count(1)
        expect(loc(".pool-slot")).to_contain_text("21003")
        click("pool-state", "")
        with sheet("edit-nodes", "编辑节点", "a"):
            expect(loc('#sheet [name="pool"]')).to_have_value("21000-21012")
    elif key == "dns":
        if not mobile:
            expect(loc("[data-do=new-dns]")).to_have_count(0)
            with sheet("dns-start", "新建 DNS 配置"):
                expect(loc("#sheet [name=profile_name]")).to_be_visible()
                expect(loc("#sheet [name=provider] option[value=webhook]")).to_have_count(0)
                expect(loc("#toast.visible.problem")).to_have_count(0)
        else:
            with sheet("new-dns", "动态 DNS 记录"):
                picker = loc('#dns-priority select')
                picker.select_option("a")
                picker.select_option("b")
                expect(loc(".dns-choice")).to_have_count(2)
                expect(picker).to_have_count(0)
                click("move-dns", "1", "#sheet")
                expect(loc(".dns-choice").first).to_contain_text("备用节点")
                click("drop-dns", "1", "#sheet")
                expect(loc(".dns-choice")).to_have_count(1)
                expect(picker).to_be_visible()
    elif key == "notifications":
        with sheet("notice-edit", "配置通知"):
            mode = loc('#sheet [name="kind"]')
            mode.select_option("smtp")
            expect(loc("#smtp-settings")).to_be_visible()
            check_layout(page)
            mode.select_option("webhook")
            expect(loc("#smtp-settings")).to_be_hidden()
            expect(loc("#notify-recipient")).to_be_hidden()
    elif key == "maintenance":
        loc(".maintenance-work summary").click()
        with sheet("discovery-open", "批量接入新节点"):
            expect(loc('#sheet [name="count"]')).to_have_value("5")
        expect(loc("[data-do=maintain]")).to_have_count(0)
        expect(loc(".maintenance-work")).to_contain_text("暂无可升级的在线节点")
    elif key == "statusboard":
        with sheet("sb-config", "公开状态页"):
            expect(loc('#sheet [name="enabled"]')).not_to_be_checked()
            loc('#sb-choices [data-choice="0"]').check()
            expect(loc('#sb-choices [data-label="0"]')).to_be_enabled()
            expect(loc('#sb-choices [data-label="1"]')).to_be_disabled()
    elif key == "assistant":
        click("assistant-example", "运行概览")
        expect(loc(".assistant-turn")).to_contain_text("本地数据")
        check_layout(page)
        click("assistant-clear")
        expect(loc(".assistant-turn")).to_have_count(0)
        with sheet("assistant-settings", "模型与 MCP"):
            expect(loc('#sheet [data-do=assistant-model-new]')).to_be_visible()
            expect(loc('#sheet [data-do=assistant-mcp-policy]')).to_be_visible()
            expect(loc("#sheet")).not_to_contain_text("HOPAXIS_MCP_TOKEN")
    elif key == "plugins":
        with sheet("plugin-details", "核对清单与摘要", "bbr"):
            expect(loc("#sheet")).to_contain_text("SHA-256")
        with sheet("plugin-import", "导入离线清单"):
            expect(loc('#sheet [name="file"]')).to_be_visible()
    elif key == "observe":
        click("observe-mode", "memory")
        expect(loc("#observe-chart")).to_contain_text("暂无该指标历史")
        click("observe-mode", "cpu")
        for section in ("link", "speed"):
            click("observe-view", section)
            expect(loc("#observe-results")).to_contain_text("暂无测试记录")
            check_layout(page)
        click("observe-view", "monitor")
    elif key == "commerce":
        with sheet("biz-settings", "用户中心设置"):
            expect(loc('#sheet [name="registration"]')).not_to_be_checked()
        click("biz-section", "plans")
        with sheet("biz-offer", "发布套餐"):
            expect(loc('#sheet [name="destination"]')).to_have_value("hk")
        for section in ("orders", "billing", "tickets", "withdrawals", "accounts"):
            click("biz-section", section)
            check_layout(page)
    elif key == "payments":
        with sheet("payment-edit", "配置支付渠道"):
            expect(loc('#sheet [name="minimum"]')).to_have_value("1.00")
    elif key == "settings":
        with sheet("backup-encrypted", "加密备份"):
            expect(loc('#sheet [type="password"]')).to_have_count(2)
    check_layout(page)


def english_layout(page, mobile):
    page.evaluate("localStorage.setItem('hopaxis-language','en')")
    page.reload()
    expect(page.locator("html")).to_have_attribute("lang", "en")
    for key in PAGES:
        if mobile:
            page.click('.tab-bar [data-id="more"]')
        link = menu_item(page, key, ".feature-groups" if mobile else ".sidebar")
        link.evaluate("el => el.scrollIntoView({block:'center'})")
        label = link.inner_text().strip()
        assert label and not any("\u4e00" <= c <= "\u9fff" for c in label), (label, key)
        link.click()
        expect(page.locator("body.busy")).to_have_count(0)
        expect(page.locator("main h1")).to_be_visible()
        page.wait_for_function("!/[" + "\u4e00-\u9fff" + "]/.test(document.querySelector('main h1').innerText)")
        check_layout(page)
    page.evaluate("localStorage.setItem('hopaxis-language','zh-CN')")
    page.reload()
    expect(page.locator("html")).to_have_attribute("lang", "zh-CN")
    expect(page.locator(".compact-header" if mobile else ".side-panel")).to_be_visible()


def run(binary, engine, playwright, english_only=False):
    with contextlib.ExitStack() as stack:
        root = Path(stack.enter_context(tempfile.TemporaryDirectory(prefix="hopaxis-modules-")))
        port = spare_port(socket.AF_INET)
        address = f"127.0.0.1:{port}"
        origin = "https://" + address
        password = secrets.token_urlsafe(20)
        server = stack.enter_context(running(binary, [
            "controller", "--listen", address, "--data", root,
        ], HOPAXIS_ADMIN_PASSWORD=password))
        browser = launch(playwright, engine)
        stack.callback(browser.close)
        page = browser.new_page(
            ignore_https_errors=True, locale="zh-CN", reduced_motion="reduce",
            viewport={"width": 1280, "height": 820}, service_workers="block",
        )
        page.set_default_timeout(6500)
        errors = []
        before_login = True

        def allow_local(route):
            req = route.request
            path = urlsplit(req.url).path
            if req.url == origin + "/api/v2/dns" and req.method == "GET" and page.viewport_size["width"] <= 1000:
                return route.fulfill(json={"profiles": {"sample": "webhook"}, "rules": []})
            if req.url.startswith(origin + "/") and (
                req.method == "GET" or req.method == "POST" and (
                    path in ("/api/v2/login", "/api/v2/logout", "/api/v2/commerce/directory", "/api/v2/management-traffic/live") or
                    path == "/api/v2/assistant/chat" and req.post_data_json.get("analyze") is False
                )
            ):
                route.continue_()
            else:
                errors.append(("blocked", req.method, path))
                route.abort()

        def response(res):
            path = urlsplit(res.url).path
            if res.status >= 400 and not (before_login and res.status == 401 and path == "/api/v2/state"):
                errors.append((res.status, path))

        def console(msg):
            if msg.type == "error" and not (before_login and "401" in msg.text):
                errors.append(("console", msg.text))

        page.context.route("**/*", allow_local)
        page.on("pageerror", lambda exc: errors.append(("pageerror", str(exc))))
        page.on("console", console)
        page.on("response", response)
        for _ in range(120):
            assert server.poll() is None, "controller failed to start"
            try:
                with socket.create_connection(("127.0.0.1", port), timeout=.2):
                    break
            except OSError:
                time.sleep(.05)
        else:
            raise AssertionError("controller not listening")
        page.goto(origin + "/admin")
        page.wait_for_load_state("networkidle")
        before_login = False
        for width, height in ((1280, 820), (390, 844), (320, 680)):
            page.set_viewport_size({"width": width, "height": height})
            mobile = width <= 1000
            tools = ".compact-header" if mobile else ".side-panel"
            check_layout(page)
            page.fill("#password", password)
            page.click('#login [type="submit"]')
            expect(page.locator(tools)).to_be_visible()
            expect(page.locator("body.busy")).to_have_count(0)
            if not mobile:
                expect(page.locator(".welcome")).to_be_visible()
                seed(page, origin)
                page.click("footer [data-do=refresh]")
                expect(page.locator("#toast.visible")).to_contain_text("状态已刷新")
                expect(page.locator("body.busy")).to_have_count(0)
            if not english_only:
                search_features(page, mobile)
            for key in ([] if english_only else PAGES):
                try:
                    visit(page, key, mobile)
                    assert not errors, errors
                except Exception as exc:
                    raise AssertionError(f"{engine} {width}×{height} #{key}, browser errors {errors}") from exc
            english_layout(page, mobile)
            if page.locator(".ql-quick:not([open]) summary:visible").count():
                page.locator(".ql-quick summary").click()
            page.click(tools + " [data-do=logout]")
            expect(page.locator("#login")).to_be_visible()
            expect(page.locator(".side-panel")).to_have_count(0)
            expect(page.locator("#password")).to_have_value("")
            assert not errors, errors
            print(f"PASS {engine} {width}×{height} · {len(PAGES)} pages", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--browser", choices=["chromium", "webkit", "both"], default="both")
    parser.add_argument("--english-only", action="store_true")
    args = parser.parse_args()
    with sync_playwright() as pw:
        for engine in (["chromium", "webkit"] if args.browser == "both" else [args.browser]):
            run(args.binary.resolve(strict=True), engine, pw, args.english_only)

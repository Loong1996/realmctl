#!/usr/bin/env python3
"""Exercise a fresh CLI controller, application lifecycle and offline dashboard."""
import argparse
import contextlib
import hashlib
import json
from pathlib import Path
import secrets
import socket
import tempfile
import time
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright
from test_modules import check_layout
from test_ui import menu_item, launch, running, spare_port


MANIFEST = Path(__file__).resolve().parents[1] / "plugins" / "ix-operations.json"


def api(page, path, status=200):
    response = page.request.get("/api/v2/" + path, max_redirects=0)
    assert response.status == status, (path, response.status, status)
    return response.json()


def submit(page, feedback):
    page.locator('#sheet [type="submit"]').click()
    expect(page.locator("#toast.visible[role=status]")).to_contain_text(feedback)
    expect(page.locator("body.busy, #sheet[open]")).to_have_count(0)


def feedback(page):
    # A destination alone creates a real completed job without any listeners.
    loc = page.locator
    menu_item(page, "destinations").click()
    loc('[data-do="new-destinations"]').click()
    loc('#sheet [name="name"]').fill("本机回环")
    loc('#sheet [name="target"]').fill("127.0.0.1:443")
    apply = loc('#sheet [type="submit"]')
    apply.click()
    expect(loc("#sheet-title")).to_have_text("变更预览")
    apply.click()
    expect(loc(".job-result.success")).to_contain_text("本机回环")
    expect(loc("#change-status")).to_contain_text("配置已保存")
    stored = "sessionStorage.getItem('hopaxis-current-job')"
    assert page.evaluate(stored) == api(page, "state")["jobs"][0]["id"]
    page.reload()
    expect(loc(".job-result.success")).to_contain_text("已完成")
    loc('[data-do="dismiss-result"]').click()
    expect(loc("#change-status")).to_be_empty()
    assert page.evaluate(stored) is None
    page.evaluate("sessionStorage.setItem('hopaxis-current-job','old-session-job')")
    page.reload()
    expect(loc(".inventory")).to_contain_text("本机回环")
    expect(loc(".job-result")).to_have_count(0)
    assert page.evaluate(stored) is None


def applications(page):
    loc = page.locator
    menu_item(page, "apps").click()
    expect(loc(".app-mode h2")).to_have_text("轻量模式")
    data = api(page, "apps")
    assert not data["status"], data["status"]
    disabled = {key for app in data["apps"] for key in app.get("pages", [])}
    assert {"commerce", "payments", "observe", "dns"} <= disabled
    # Audit is installed separately from the 13 built-in applications.
    assert set(api(page, "state")["disabled_pages"]) == disabled | {"security-records"}
    expect(loc(".sidebar [data-id=security-records]")).to_have_count(0)
    sidebar = set(loc(".sidebar [data-id]").evaluate_all("els => els.map(e => e.dataset.id)"))
    assert {"routes", "resources", "traffic", "activity", "apps"} <= sidebar
    assert not sidebar.intersection({"plugins", "market", "themes", "features"})
    expect(loc('.hub-tabs [data-id=features]')).to_be_visible()
    expect(loc('.hub-tabs [data-id=plugins]')).to_be_visible()
    assert sidebar.isdisjoint(disabled), sidebar & disabled
    api(page, "commerce/state", 404)
    api(page, "payments", 404)
    check_layout(page)

    def change(action, key, message, note=""):
        loc(f'[data-do="apps-{action}"][data-id="{key}"]').click()
        if note:
            expect(loc(".sheet-body")).to_contain_text(note)
        submit(page, message)
        expect(loc(f'[data-component="{key}"]')).to_be_visible()

    payment = loc('[data-component="payments"]')
    commerce = loc('[data-component="commerce"]')
    loc("#apps-search").fill("payments")
    expect(loc(".app-row")).to_have_count(1)
    change("install", "payments", "安装「在线支付」")
    expect(payment).to_contain_text("已停用")
    api(page, "payments", 404)
    loc("#apps-search").fill("")
    change("enable", "payments", "启用「在线支付」", "同时启用依赖应用 用户与套餐")
    expect(commerce).to_contain_text("已启用")
    expect(payment).to_contain_text("已启用")
    api(page, "payments")
    api(page, "commerce/state")

    # Reject disabling a prerequisite without losing either enabled app.
    commerce.locator('[data-do="apps-disable"]').click()
    expect(loc(".sheet-body")).to_contain_text("请先停用 在线支付")
    expect(loc('#sheet [type="submit"]')).to_have_count(0)
    denied = page.request.post("/api/v2/apps", data={
        "revision": api(page, "apps")["revision"], "action": "disable", "id": "commerce"})
    assert denied.status == 409 and "请先停用依赖应用「在线支付」" in denied.json()["error"]
    assert api(page, "apps")["status"] == {"payments": "enabled", "commerce": "enabled"}
    loc('#sheet [data-do="close"]').click()

    loc('[data-do="apps-menu"]').click()
    loc('#sheet [name="show_payments"]').uncheck()
    submit(page, "菜单已保存")
    page.reload()
    expect(loc(".app-mode h2")).to_have_text("自定义模式")
    expect(loc('.sidebar [data-id="payments"]')).to_have_count(0)
    assert "payments" in api(page, "state")["hidden_pages"]
    page.keyboard.press("Control+k")
    loc("#feature-search").fill("payments")
    expect(loc('.module-link[data-id="payments"]')).to_be_visible()
    loc("#feature-search").press("Enter")
    expect(loc("main")).to_contain_text("收款配置")
    # Keep the first tab open while another tab disables the active page.
    with contextlib.closing(page.context.new_page()) as manager:
        manager.goto("/admin#apps", wait_until="networkidle")
        manager.locator('[data-do="apps-disable"][data-id="payments"]').click()
        submit(manager, "停用「在线支付」")
    loc('footer [data-do="refresh"]').click()
    expect(loc("#feature-search")).to_be_visible()
    expect(loc('.module-link[data-id="payments"]')).to_have_count(0)
    api(page, "payments", 404)
    api(page, "commerce/state")
    menu_item(page, "apps").click()
    change("remove", "payments", "卸载「在线支付」")
    expect(payment).to_contain_text("未安装")
    change("disable", "commerce", "停用「用户与套餐」")
    change("remove", "commerce", "卸载「用户与套餐」")
    expect(loc(".app-mode h2")).to_have_text("轻量模式")
    assert not api(page, "apps")["status"]
    api(page, "commerce/state", 404)


def plugins(page):
    loc = page.locator
    page.set_viewport_size({"width": 320, "height": 680})
    loc('.tab-bar [data-id="more"]').click()
    loc("#feature-search").fill("应用中心")
    loc('.module-link[data-id="apps"]').click()
    expect(loc("#apps-search")).to_be_visible()
    check_layout(page)
    loc('[data-do="apps-store"]').click()
    expect(loc("#plugin-list")).to_contain_text("BBR")
    check_layout(page)
    raw = MANIFEST.read_bytes()
    digest = hashlib.sha256(raw).hexdigest()
    manifest = json.loads(raw)
    assert manifest["actions"] == []
    loc('[data-do="plugin-import"]').click()
    check_layout(page)
    loc('#sheet [name="source"]').fill("local-test")
    loc('#sheet [name="file"]').set_input_files(MANIFEST)
    loc('#sheet [name="sha256"]').fill("0" * 64)
    loc('#sheet [type="submit"]').click()
    expect(loc("#sheet-error")).to_contain_text("SHA-256 与固定摘要不符")
    loc('#sheet [name="sha256"]').fill(digest)
    submit(page, "清单已校验并导入")
    row = loc(".plugin-package").filter(has_text=manifest["name"])
    view = row.locator('[data-do="plugin-view"]')
    expect(row).to_contain_text("未安装")

    def manage(operation, label):
        row.locator(f'[data-id="ix-operations/{operation}"]').click()
        expect(loc(".plugin-digest")).to_have_text(digest)
        check_layout(page)
        submit(page, label + "完成")

    def dashboard():
        expect(row).to_contain_text("已启用")
        expect(row.locator('[data-do="plugin-run"]')).to_have_count(0)
        view.click()
        expect(loc("#sheet-title")).to_have_text(manifest["name"])
        expect(loc(".sheet-body section h3")).to_have_text([
            "节点健康", "中转引用", "网卡速率", "入口流量", "最近变更",
        ])
        expect(loc(".sheet-body section").last).to_contain_text("已完成")
        expect(loc('#sheet input, #sheet [type="submit"], .sheet-body button')).to_have_count(0)
        check_layout(page)
        loc('#sheet [data-do="close"]').click()

    manage("install", "安装")
    dashboard()
    manage("disable", "停用")
    expect(row).to_contain_text("已停用")
    expect(view).to_have_count(0)
    manage("enable", "启用")
    page.reload()
    dashboard()
    manage("uninstall", "卸载")
    expect(row).to_contain_text("未安装")
    expect(view).to_have_count(0)
    store = api(page, "plugins")
    assert not store["jobs"] and not store["plans"]


def expired_session(page):
    # A sign-out elsewhere must clear an authenticated tab on its next refresh.
    assert page.request.post("/api/v2/logout", data={}, max_redirects=0).ok
    menu = page.locator(".compact-header .ql-quick:not([open]) summary:visible")
    if menu.count():
        menu.click()
    page.locator('.compact-header [data-do="refresh"]').click()
    expect(page.locator("#login-error")).to_contain_text("会话已过期")
    expect(page.locator("#password")).to_have_value("")
    expect(page.locator(".console, #sheet[open], #toast.visible")).to_have_count(0)
    check_layout(page)


def run(binary, engine, playwright):
    with contextlib.ExitStack() as stack:
        root = stack.enter_context(tempfile.TemporaryDirectory(prefix="hopaxis-wave-"))
        password = secrets.token_urlsafe(24)
        port = spare_port(socket.AF_INET)
        origin = f"https://127.0.0.1:{port}"
        # Start in explicit light mode to exercise activation and dependencies.
        # test_portal_journey covers the standard CLI's full default.
        ctl = stack.enter_context(running(
            binary, ["controller", "--data", root, "--listen", f"127.0.0.1:{port}"],
            HOPAXIS_PROFILE="light", HOPAXIS_ADMIN_PASSWORD=password,
        ))
        browser = launch(playwright, engine)
        stack.callback(browser.close)
        context = browser.new_context(base_url=origin, ignore_https_errors=True, locale="zh-CN",
                                      reduced_motion="reduce", service_workers="block")
        context.set_default_timeout(7000)
        errors = []

        def local_only(route):
            req = route.request
            path = urlsplit(req.url).path
            if req.url.startswith(origin + "/") and (req.method == "GET" or (
                req.method == "POST" and (path in {
                    "/api/v2/login", "/api/v2/apps", "/api/v2/plans",
                    "/api/v2/plugins/sources", "/api/v2/plugins/manage",
                } or path.startswith("/api/v2/plans/") and path.endswith("/apply"))
            )):
                route.continue_()
            else:
                errors.append(("blocked", req.method, path))
                route.abort()

        def check_response(response):
            path = urlsplit(response.url).path
            if response.status >= 400 and (path, response.status) not in {
                ("/api/v2/state", 401), ("/api/v2/apps", 409), ("/api/v2/plugins/sources", 422),
            }:
                errors.append((path, response.status))

        context.route("**/*", local_only)
        context.on("response", check_response)
        context.on("weberror", lambda event: errors.append(str(event.error)))
        page = context.new_page()
        for _ in range(120):
            assert ctl.poll() is None, "controller exited before listening"
            try:
                with socket.create_connection(("127.0.0.1", port), timeout=.2):
                    break
            except OSError:
                time.sleep(.05)
        else:
            raise AssertionError("controller not listening")
        page.goto(origin + "/admin", wait_until="networkidle")
        page.fill("#password", password)
        page.click('#login [type="submit"]')
        expect(page.locator(".welcome")).to_be_visible()
        for scenario in (feedback, applications, plugins, expired_session):
            try:
                scenario(page)
                assert not errors, errors
            except Exception as exc:
                raise AssertionError((engine, scenario.__name__, page.url, errors)) from exc
            print(f"PASS {engine} · {scenario.__name__}", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--browser", choices=["chromium", "webkit", "both"], default="both")
    args = parser.parse_args()
    with sync_playwright() as pw:
        for engine in (["chromium", "webkit"] if args.browser == "both" else [args.browser]):
            run(args.binary.resolve(strict=True), engine, pw)

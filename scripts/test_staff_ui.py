#!/usr/bin/env python3
"""在本机临时 HTTPS 控制器上回归桌面及手机管理员权限。

python3 scripts/test_staff_ui.py --binary bin/verify-next/staff-check
检查二进制内置资源。测试仅创建停用线路，不绑定业务端口，不下发动作。
复用 test_ui 的 Playwright 和 test_modules 的本地数据，不连接实际节点。
"""
import argparse
import contextlib
from pathlib import Path
import secrets
import socket
import tempfile
import time
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright
from test_modules import check_layout, seed
from test_ui import menu_item, launch, running, spare_port


ROUTES = {"routes", "templates", "resources", "mappings", "destinations", "map", "ports"}
OBSERVE = {"activity", "observe"}
JOBS = {"jobs", "history"}
WRITE = ('[data-do^=new-], [data-do^=edit-], [data-do^=delete-], [data-do=duplicate], '
         '[data-do=toggle], [data-do=enroll], [data-do=revoke], [data-do=cancel-job], '
         '[data-do=batch], [data-do=rollback], [data-do=use-template], [data-do=observe-run], '
         '[data-do=observe-schedule], [data-observe=period], [data-do=staff-new], [data-backup]')


def exercise(page, origin, admin, password, errors):
    loc = page.locator
    account = "reader"
    secret = secrets.token_urlsafe(18)
    mobile = page.viewport_size["width"] < 800
    tools = ".compact-header " if mobile else ".side-panel "

    def post(client, path, **payload):
        res = client.post(origin + "/api/v2/" + path, data=payload)
        assert res.ok, (path, res.status)
        return res.json()

    def ready():
        expect(loc("body.busy")).to_have_count(0)
        assert not errors, errors
        check_layout(page)

    def login(name, value):
        loc("#admin-name").fill(name)
        loc("#password").fill(value)
        loc("#login [type=submit]").click()
        expect(loc(".console")).to_be_visible()
        ready()

    def host_tool(name):
        menu = loc(".ql-quick:not([open]) summary:visible")
        if mobile and menu.count():
            menu.click()
        # Desktop refresh is the last-sync control in the content footer.
        scope = ".content > footer " if name == "refresh" and not mobile else tools
        loc(scope + f'[data-do="{name}"]').click()

    def action(name):
        if name in ("refresh", "logout"):
            host_tool(name)
            ready()
            return
        loc(f'[data-do="{name}"]:visible').first.click()
        ready()

    def check_scope(allowed):
        ready()
        assert set(loc(".sidebar .nav-group [data-id]").evaluate_all("els=>els.map(e=>e.dataset.id)")) == allowed
        assert set(loc(".tab-bar [data-id]").evaluate_all("els=>els.map(e=>e.dataset.id)")) <= allowed | {"more"}
        denied = WRITE
        if "routes" not in allowed:
            denied += ", [data-do=view-nodes], [data-do=view-templates], [data-do=inspect-nodes]"
        if "activity" not in allowed:
            denied += ", [data-do=activity][data-id=nodes], [data-do=page][data-id=activity]"
        if "traffic" not in allowed:
            denied += ", [data-do=service-usage]"
        if "jobs" not in allowed:
            denied += ", [data-do=view-jobs], [data-do=activity][data-id=jobs], [data-do=activity][data-id=history]"
        visible = loc(f":is({denied}):visible").evaluate_all("els=>els.map(e=>e.outerHTML.slice(0,100))")
        assert not visible, (page.url, visible)

    def observe_history(allowed):
        # 仅补充浏览器看到的活动路径和延迟样本，不发布监听或发送探测。
        state_url = origin + "/api/v2/state"
        state = page.request.get(state_url).json()
        assert state["staff"]["role"] == "observer"
        state["catalog"]["services"] = [dict(id="demo", name="模拟线路", template_id="first",
                                             target="127.0.0.1:443")]
        state["plan"] = dict(listeners=[dict(id="demo-in", node_id="a")], routes=[
            dict(service_id="demo", entry="a", port=21002, listener_ids=["demo-in"])])
        page.route(state_url, lambda r: r.fulfill(json=state), times=1)
        latency = origin + "/api/v2/observe/latency?*"
        page.route(latency, lambda r: r.fulfill(json={"minutes": 15, "series": []}))
        try:
            action("refresh")
            expect(loc("#observe-quality")).to_be_visible()
            check_scope(allowed)
            loc("[data-observe=kind]").select_option("ping")
            expect(loc("#observe-quality")).to_be_visible()
            check_scope(allowed)
        finally:
            page.unroute(latency)
        action("refresh")
        expect(loc("#observe-results")).to_contain_text("暂无测试记录")

    def visit(scope, audit=False):
        allowed = scope | {"staff"}
        for key in sorted(allowed):
            loc((".tab-bar " if mobile else ".sidebar ") + '[data-id=more]').click()
            links = loc(".module-link")
            assert set(links.evaluate_all("els=>els.map(e=>e.dataset.id)")) == allowed
            menu_item(page, key, ".feature-groups").click()
            expect(loc("main h1")).to_be_visible()
            expect(page).to_have_url(origin + "/admin#" + key)
            if key == "ports":
                expect(loc("#pool-result")).to_contain_text("21003")
            elif key == "observe":
                expect(loc("#observe-chart")).to_be_visible()
                action("observe-mode")
                for section in ("speed", "link"):
                    loc(f'[data-do="observe-view"][data-id="{section}"]').click()
                    expect(loc("#observe-results")).to_contain_text("暂无测试记录")
                    check_scope(allowed)
                if "routes" in allowed:
                    observe_history(allowed)
            elif key == "resources":
                action("inspect-nodes")
                check_scope(allowed)
                action("close")
            elif key == "staff":
                expect(loc("#staff-panel")).to_contain_text(account)
                expect(loc("[data-do=view-audit]")).to_have_count(int(audit))
                if audit:
                    action("view-audit")
                    expect(loc("#sheet")).to_contain_text("staff:reader")
                    action("close")
                action("staff-self-password")
                expect(loc("#sheet [name=current_password]")).to_be_visible()
                action("close")
            elif key == "traffic":
                loc('[data-do=scope][data-id=entry]').click()
            check_scope(allowed)
        for key in restricted:
            if key in allowed:
                continue
            page.evaluate("key => location.hash = key", key)
            expect(page).to_have_url(origin + "/admin#" + key)
            expect(loc("#feature-search")).to_be_visible()
            check_scope(allowed)

    page.goto(origin + "/admin#staff", wait_until="networkidle")
    login("admin", password)
    restricted = loc(".nav-scroll [data-id]").evaluate_all("els=>els.map(e=>e.dataset.id)") + ["settings"]
    seed(page, origin)
    post(admin, "login", password=password)
    action("staff-new")
    role = loc('#sheet select[name=role]')
    usage = loc('#staff-rights [name="usage.read"]')
    usage.check()
    role.select_option("auditor")
    expect(usage).to_be_disabled()
    role.select_option("operator")
    expect(loc("#staff-picker [data-count]")).to_be_visible()
    expect(loc("#staff-rights")).to_be_hidden()
    ready()
    role.select_option("custom")
    expect(usage).to_be_checked()
    expect(loc("#staff-rights input:checked")).to_have_count(1)
    role.select_option("observer")
    loc("#sheet [name=username]").fill(account)
    loc("#sheet [name=password]").fill(secret)
    loc("#sheet [name=mfa]").uncheck()
    loc("#sheet [type=submit]").click()
    expect(loc(".staff-row")).to_contain_text(account)
    ready()
    action("logout")
    page.evaluate("location.hash='settings'")

    for index, (role_name, permissions, scope) in enumerate([
        ("observer", [], ROUTES | OBSERVE | {"traffic"}),
        ("auditor", [], JOBS),
        ("custom", ["usage.read"], {"traffic"}),
        ("custom", ["observe.read"], OBSERVE),
        ("custom", ["routes.read"], ROUTES),
        ("custom", [], set()),
    ]):
        if index:
            version = admin.get(origin + "/api/v2/staff").json()["accounts"][0]["version"]
            post(admin, f"staff/{account}/grant", role=role_name, version=version, permissions=permissions)
            host_tool("refresh")
            expect(loc("#login")).to_be_visible()
            expect(loc("#password")).to_have_value("")
            expect(loc("#sheet *, #toast *, .console")).to_have_count(0)
            # 保留同一浏览器会话，分批在新标签页测试深链接，避免密集切换
            # 数百个 URL 时浏览器限制单页导航。先在原页验证撤权清理。
            if index % 2 == 0:
                previous = page
                page = previous.context.new_page()
                previous.close()
                loc = page.locator
                page.goto(origin + "/admin#settings", wait_until="networkidle")
                expect(loc("#login")).to_be_visible()
        login(account, secret)
        if not index:
            expect(loc("#feature-search")).to_be_visible()
        visit(scope, role_name == "auditor")
        print("PASS", page.viewport_size["width"], role_name, permissions, flush=True)

    # 同源另一标签页登录后，原标签的刷新不得沿用之前的输入或账号详情。
    page.evaluate("location.hash='more'")
    post(page.request, "login", password=password)
    host_tool("refresh")
    menu_item(page, "settings", ".feature-groups")
    loc("#feature-search").fill("private-search-marker")
    post(page.request, "login", username=account, password=secret)
    host_tool("refresh")
    expect(loc(".module-link[data-id=settings]")).to_have_count(0)
    expect(loc("#feature-search")).to_have_value("")
    check_scope({"staff"})
    action("logout")
    expect(loc("#login")).to_be_visible()
    print("PASS", page.viewport_size["width"], "跨会话刷新和退出", flush=True)

    # 仅授予一条停用线路的启用权。用另一条未授权线路检查选择器和数据隔离。
    state = admin.get(origin + "/api/v2/state").json()
    catalog = state["catalog"]
    catalog["services"] = [
        dict(id=key, name=label, template_id="first", target="127.0.0.1:443", disabled=True)
        for key, label in (("demo", "授权测试线路"), ("private", "未授权测试线路"))
    ]
    draft = post(admin, "plans", revision=state["revision"], catalog=catalog)
    assert post(admin, "plans/" + draft["id"] + "/apply")["job"]["status"] == "succeeded"
    page.evaluate("location.hash='staff'")
    login("admin", password)
    action("staff-grant")
    loc('#sheet select[name=role]').select_option("operator")
    entry = loc('#staff-picker [data-service="demo"]')
    entry.locator("[name=service]").check()
    entry.locator("[name=start]").check()
    loc("#staff-picker [name=service_filter]").fill("private")
    expect(entry).to_have_count(0)
    ready()
    loc("#sheet [type=submit]").click()
    expect(loc("#sheet-title")).to_contain_text("确认授权")
    expect(loc("#sheet")).to_contain_text("demo")
    expect(loc("#sheet")).not_to_contain_text("private")
    loc("#sheet [type=submit]").click()
    expect(loc(".staff-row")).to_contain_text("线路运维员")
    action("logout")
    login(account, secret)
    check_scope({"staff"})
    expect(loc(".staff-operations [data-do=staff-start]")).to_have_attribute("data-id", "demo")
    expect(loc("[data-do=staff-stop], [data-do=staff-restart], [data-do=view-audit]")).to_have_count(0)
    expect(loc("body")).not_to_contain_text("未授权测试线路")
    expect(loc("body")).not_to_contain_text("127.0.0.1:443")
    action("refresh")
    check_scope({"staff"})
    action("logout")
    print("PASS", page.viewport_size["width"], "线路运维员", flush=True)


def run(binary, engine, pw):
    with contextlib.ExitStack() as stack:
        root = Path(stack.enter_context(tempfile.TemporaryDirectory(prefix="hopaxis-staff-")))
        port = spare_port(socket.AF_INET)
        origin = f"https://127.0.0.1:{port}"
        password = secrets.token_urlsafe(20)
        proc = stack.enter_context(running(binary, ["controller", "--listen", origin[8:], "--data", root],
                                           HOPAXIS_ADMIN_PASSWORD=password))
        browser = launch(pw, engine)
        stack.callback(browser.close)
        mobile = engine == "webkit"
        context = browser.new_context(ignore_https_errors=True, locale="zh-CN", reduced_motion="reduce",
                                      is_mobile=mobile, has_touch=mobile, service_workers="block",
                                      viewport={"width": 390 if mobile else 1360, "height": 844})
        stack.callback(context.close)
        context.set_default_timeout(5000)
        page = context.new_page()
        admin = pw.request.new_context(ignore_https_errors=True)
        stack.callback(admin.dispose)
        errors = []

        def local(route):
            req = route.request
            path = urlsplit(req.url).path
            if (req.method == "POST" and req.url == origin + "/api/v2/management-traffic/live"
                    and req.post_data_json == {"nodes": ["a"]}):
                return route.continue_()
            if req.url.startswith(origin + "/") and (req.method == "GET" or
                    req.method == "POST" and path in ("/api/v2/login", "/api/v2/logout", "/api/v2/staff",
                                                      "/api/v2/staff/reader/grant")):
                return route.continue_()
            errors.append(("blocked", req.method, path))
            route.abort()

        def response(res):
            path = urlsplit(res.url).path
            if res.status >= 400 and (res.status, path) != (401, "/api/v2/state"):
                errors.append((res.status, path))

        page.context.route("**/*", local)
        page.context.on("response", response)
        def watch(tab):
            tab.on("pageerror", lambda exc: errors.append(str(exc)))
        watch(page)
        page.context.on("page", watch)
        for _ in range(150):
            assert proc.poll() is None, "临时控制器启动失败"
            try:
                with socket.create_connection(("127.0.0.1", port), timeout=.2):
                    break
            except OSError:
                time.sleep(.05)
        else:
            raise AssertionError("控制器未就绪")
        try:
            exercise(page, origin, admin, password, errors)
        finally:
            assert not errors, errors


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument("--browser", choices=("chromium", "webkit", "both"), default="both")
    args = parser.parse_args()
    with sync_playwright() as playwright:
        for name in (["chromium", "webkit"] if args.browser == "both" else [args.browser]):
            run(args.binary.resolve(strict=True), name, playwright)

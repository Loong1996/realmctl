"""Use real grants, disposable peers and the external API to verify preset boundaries."""

import os
import secrets
import sys
from pathlib import Path

from fleet import click, fits, login
from playwright.sync_api import expect, sync_playwright


def exercise(browser, panel, origin):
    assert all(s.startswith("https://127.0.0.1:") for s in (panel, origin))
    ctx = browser.new_context(
        locale="zh-CN",
        ignore_https_errors=True,
        reduced_motion="reduce",
        viewport={"width": 1380, "height": 1030},
    )
    page = ctx.new_page()
    errors = []
    page.on("pageerror", lambda err: errors.append(str(err)))
    if os.environ.get("REALMCTL_TEST_SHOTS"):

        def labels(route):
            res = route.fetch()
            data = res.json()
            data["hostname"] = "入口 A"
            route.fulfill(response=res, json=data)

        page.route(panel + "/api/peers", labels)
    login(page, panel, "test-panel")
    page.wait_for_load_state("networkidle")
    axe = os.environ.get("REALMCTL_TEST_AXE")
    if axe:
        page.evaluate(Path(axe).read_text())
    page.set_default_timeout(9000)
    click(page, "应用接入")
    app = page.locator(".integration-sheet:not(.server-grant-sheet)")
    detail = page.locator(".server-grant-sheet")
    confirm = page.locator("dialog.confirm[open]")

    def capture(label, el):
        for width in (320, 390, 780, 1380):
            page.set_viewport_size(
                {"width": width, "height": 906 if width < 600 else 1210}
            )
            page.emulate_media(color_scheme="dark" if width == 390 else "light")
            if label == "grant-custom":
                el.locator(".grant-custom").evaluate(
                    "e=>e.scrollIntoView({block:'center'})"
                )
            if label in ("grant-by-port", "grant-bulk"):
                el.locator(".work-body").evaluate("e=>e.scrollTop=e.scrollHeight")
            page.evaluate(
                "() => new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done)))"
            )
            fits(page)
            clipped = el.evaluate(
                """root=>[...root.querySelectorAll('.grant-server,.grant-fields,.grant-servers,.grant-presets,.grant-rule,.rule-selection,.grant-bulk,.grant-custom,.grant-range,.preset-options,.sheet-actions,.grant-review,.integration-grants')].filter(e=>e.offsetWidth&&e.scrollWidth>e.clientWidth+1).map(e=>[e.className,e.clientWidth,e.scrollWidth])"""
            )
            assert not clipped, (label, width, clipped)
            if axe and width in (390, 1380):
                issues = el.evaluate(
                    """async el=>(await axe.run(el,{runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21aa']}})).violations.map(v=>[v.id,v.nodes.slice(0,3).map(n=>n.target)])"""
                )
                assert not issues, (label, width, issues)
            if os.environ.get("REALMCTL_TEST_SHOTS") and width in (390, 1380):
                page.mouse.move(1, 1)
                expect(page.locator("#toast")).to_be_empty(timeout=5500)
                page.screenshot(
                    path=Path(os.environ["REALMCTL_TEST_SHOTS"])
                    / (label + str(width) + ".png")
                )

    def create(name, preset):
        click(app, "新增应用")
        app.get_by_label("应用名称", exact=True).fill(name)
        click(app, preset)

    def finish(review=False):
        with page.expect_request(
            lambda r: r.url == panel + "/api/apps" and r.method == "POST"
        ) as captured:
            click(app, "创建应用")
            if review:
                click(confirm, "确认授权")
        key = app.get_by_label("应用密钥").input_value()
        grants = captured.value.post_data_json["grants"]
        click(app, "已保存，返回列表")
        expect(app.locator(".integration-row").first).to_be_visible()
        return key, grants

    def api(key, path, method="GET", data=None, expected=200):
        url = origin + "/api/v1" + path
        headers = {"Authorization": "Bearer " + key}
        if method != "GET":
            tag = ctx.request.get(url, headers=headers).headers.get("etag")
            if tag:
                headers.update(
                    {"If-Match": tag, "Idempotency-Key": secrets.token_hex(16)}
                )
        r = ctx.request.fetch(url, method=method, headers=headers, data=data)
        assert r.status == expected, (path, method, r.status, r.json().get("code"))
        return r.json()

    def rule(port, host="10.0.0.11", dest=8080):
        return {
            "name": "转发 " + str(port),
            "listen_addr": "0.0.0.0",
            "listen_port": port,
            "remote_host": host,
            "remote_port": dest,
            "tcp": True,
            "udp": False,
            "enabled": True,
        }

    catalog = ctx.request.get(
        panel + "/api/apps", headers={"Authorization": "Bearer test-panel"}
    ).json()["scopes"]
    assert len(set(catalog)) == 22
    local = app.locator(".grant-server").first.get_by_role("checkbox")
    audit_path = "/servers/local/rules"
    create("全局监测", "仅监控")
    click(app, "全选")
    expect(app.locator(".grant-bulk")).to_contain_text("已选 3 / 3")
    group = app.get_by_label("筛选服务器分组")
    group.select_option("华东")
    click(app, "清除匹配")
    expect(app.locator(".grant-bulk")).to_contain_text("已选 2 / 3")
    group.select_option("")
    click(app, "全选")
    key, grants = finish()
    assert len(grants) == 3 and all(
        g["mode"] == "read"
        and set(g["scopes"])
        == {"servers:read", "metrics:read", "events:read", "alerts:read"}
        for g in grants
    )
    assert len(api(key, "/servers")["items"]) == 3
    api(key, audit_path, expected=403)
    api(key, "/alerts")
    api(key, "/servers/local/metrics")

    create("批量只读", "只读管理")
    app.get_by_label("搜索授权服务器").fill("东京")
    click(app, "全选匹配")
    app.get_by_label("搜索授权服务器").fill("")
    local.check()
    app.get_by_text("批量指定规则", exact=True).click()
    app.get_by_label("批量筛选规则").fill("443")
    click(app, "创建应用")
    expect(app).to_contain_text("东京中转 没有匹配规则")
    expect(confirm).to_have_count(0)
    app.get_by_label("批量筛选规则").fill("443,22000-22001")
    key, grants = finish(True)
    assert {g["server_id"]: set(g["rule_ids"]) for g in grants}["local"] == {
        "rulea",
        "ruleb",
    }
    assert len(grants) == 2
    peer = next(g["server_id"] for g in grants if g["server_id"] != "local")
    assert len(api(key, "/servers/" + peer + "/rules")["items"]) == 1
    assert all(
        not item["can_toggle"] and "target" not in item
        for item in api(key, audit_path)["items"]
    )

    create("运维机器人", "启停管理")
    approve = app.get_by_role("switch", name="操作需要审批")
    approve.check()
    click(app, "全选")
    expect(app.locator(".grant-bulk")).to_contain_text("已选 2 / 3")
    expect(app.get_by_label("授权 杭州边缘")).to_be_disabled()
    capture("grant-preset", app)
    key, grants = finish(True)
    assert all(
        g["mode"] == "request"
        and {"rules:toggle", "proposals:submit", "proposals:read", "proposals:cancel"}
        <= set(g["scopes"])
        and "rules:write" not in g["scopes"]
        for g in grants
    )
    existing = api(key, audit_path + "/ruleb")
    assert (
        existing["permissions"]["actions"]["toggle"] == "request"
        and not existing["can_toggle"]
    )
    denied = api(key, audit_path + "/ruleb", "PATCH", {"enabled": False}, 403)
    assert denied["code"] == "approval_required"
    auth = {"Authorization": "Bearer " + key}
    proposal = {
        "rules": [
            {"server_id": "local", "changes": [{"id": "ruleb", "action": "disable"}]}
        ]
    }
    preview = ctx.request.post(
        origin + "/api/v1/proposals/preview", headers=auth, data=proposal
    )
    assert (
        preview.ok
        and preview.json()["requires_approval"]
        and preview.json()["can_submit"]
    )
    receipt = ctx.request.post(
        origin + "/api/v1/proposals",
        headers={
            **auth,
            "Idempotency-Key": secrets.token_hex(16),
            "If-Match": preview.headers["etag"],
            "X-Preview-ID": preview.json()["preview_id"],
        },
        data=proposal,
    )
    assert receipt.status == 202, receipt.status
    assert api(key, audit_path + "/ruleb")["enabled"]

    create("自助转发", "自主管理")
    local.check()
    key, grants = finish(True)
    assert grants[0]["own_only"] and "rules:write" not in grants[0]["scopes"]
    empty = api(key, audit_path)
    assert not empty["items"] and empty["can_create"]
    api(key, audit_path + "/rulea", expected=404)
    api(key, audit_path, "POST", rule(24500, dest=443), 403)
    api(key, audit_path, "POST", rule(24500))
    owned = api(key, audit_path)["items"]
    assert (
        len(owned) == 1
        and owned[0]["owned"]
        and owned[0]["can_toggle"]
        and owned[0]["can_edit"]
    )
    item = audit_path + "/" + owned[0]["id"]
    api(key, item, "PATCH", {"enabled": False})
    api(key, item, "DELETE")
    assert not api(key, audit_path)["items"]

    create("规则运维", "完整管理")
    local.check()
    app.locator(".grant-server").first.get_by_role("button").click()
    detail.get_by_label("可见规则").select_option("some")
    detail.get_by_label("可操作范围").select_option("some")
    query = detail.get_by_label("筛选规则")
    query.fill("22000-22001,443")
    click(detail, "全部匹配可见")
    expect(detail).to_contain_text("可见 2 条")
    query.fill("家庭")
    click(detail, "全部匹配可操作")
    query.fill("")
    expect(detail).to_contain_text("可操作 1 条")
    capture("grant-by-port", detail)
    click(detail, "应用到此服务器")
    click(app, "同步统一预设")
    click(confirm, "取消")
    key, grants = finish(True)
    assert set(grants[0]["rule_ids"]) == {"rulea", "ruleb"} and grants[0][
        "write_ids"
    ] == ["ruleb"]
    assert grants[0]["listed_only"] and set(grants[0]["scopes"]) == set(catalog)
    assert set(api(key, "/capabilities")["scopes"]) == set(catalog)
    api(key, audit_path, "POST", rule(25553), 403)
    rules = api(key, audit_path)
    assert not rules["can_create"] and len(rules["items"]) == 2
    assert not api(key, audit_path + "/rulea")["can_edit"]
    assert api(key, audit_path + "/ruleb")["can_edit"]
    api(key, audit_path + "/rulec", expected=404)
    # A lifetime-only edit must not turn a limited grant into an unrestricted one.
    app.locator(".integration-row").filter(has_text="规则运维").click()
    click(app, "编辑权限")
    app.locator(".grant-server").first.get_by_role("button").click()
    click(detail, "仅监控")
    click(detail, "应用到此服务器")
    expect(confirm).to_contain_text("移除原有规则范围")
    click(confirm, "取消")
    click(detail, "关闭")
    expect(app.locator(".grant-server").first).to_contain_text("2 条可见")
    app.get_by_label("有效期", exact=True).select_option("7")
    with page.expect_request(
        lambda r: r.method == "PUT" and "/api/apps/" in r.url
    ) as updated:
        click(app, "保存权限")
        click(confirm, "确认授权")
    assert updated.value.post_data_json["grants"] == grants
    expect(app.locator(".integration-row").first).to_be_visible()
    assert not api(key, audit_path)["can_create"]
    api(key, audit_path + "/rulec", expected=404)

    # One group of rules controls multiple servers with a read-only exception.
    create("混合授权", "只读管理")
    click(app, "全选")
    click(app, "完整管理")
    click(app, "移除不适用")
    expect(app.locator(".grant-bulk")).to_contain_text("已选 2 / 3")
    click(app, "单独设置 东京中转")
    click(detail, "仅监控")
    click(detail, "应用到此服务器")
    app.get_by_text("限定转发目标", exact=True).click()
    app.get_by_label("允许目标").fill("10.0.0.11:8080, 192.0.2.22:8443")
    key, grants = finish(True)
    cap = {g["server_id"]: g for g in grants}
    assert (
        set(cap["local"]["scopes"]) == set(catalog)
        and "rules:read" not in cap[peer]["scopes"]
    )
    api(key, "/servers/" + peer + "/rules", expected=403)
    assert api(key, audit_path)["can_create"]
    api(key, audit_path, "POST", rule(24501, "10.0.0.11", 8443), 403)
    api(key, audit_path, "POST", rule(24501, "192.0.2.22", 8443))

    create("审批全权", "完整管理")
    approve.check()
    local.check()
    capture("grant-full", app)
    key, grants = finish(True)
    assert set(grants[0]["scopes"]) == set(catalog)
    assert len(grants[0]["scopes"]) == len(catalog)
    assert grants[0]["mode"] == "request"
    assert set(api(key, "/capabilities")["scopes"]) == set(catalog)
    assert (
        api(key, audit_path + "/ruleb", "PATCH", {"enabled": False}, 403)["code"]
        == "approval_required"
    )

    create("平铺权限", "自定义")
    scopes = app.locator(".scope-list")
    expect(scopes.get_by_role("checkbox")).to_have_count(len(catalog))
    expect(app.locator(".grant-custom select")).to_have_count(0)
    click(app, "全选权限")
    expect(scopes.locator("input:checked")).to_have_count(len(catalog))
    expect(app.get_by_label("授权 杭州边缘")).to_be_disabled()
    click(app, "清空可选权限")
    expect(scopes.locator("input:checked")).to_have_count(1)
    expect(scopes.get_by_label("服务器状态", exact=True)).to_be_disabled()
    scopes.get_by_label("编排线路", exact=True).check()
    expect(scopes.get_by_label("查看线路", exact=True)).to_be_checked()
    expect(scopes.get_by_label("查看目标地址", exact=True)).to_be_checked()
    approve.check()
    expect(scopes.get_by_label("提交申请", exact=True)).to_be_checked()
    expect(scopes.get_by_label("查看申请", exact=True)).to_be_disabled()
    approve.uncheck()
    expect(scopes.get_by_label("提交申请", exact=True)).not_to_be_checked()
    expect(scopes.get_by_label("查看申请", exact=True)).not_to_be_checked()
    scopes.get_by_label("查看规则", exact=True).uncheck()
    expect(scopes.get_by_label("查看目标地址", exact=True)).not_to_be_checked()
    expect(scopes.get_by_label("编排线路", exact=True)).not_to_be_checked()
    click(app, "全选权限")
    scopes.get_by_label("删除规则", exact=True).uncheck()
    expect(scopes.get_by_label("增删改规则", exact=True)).not_to_be_checked()
    expect(scopes.get_by_label("管理自建规则", exact=True)).not_to_be_checked()
    click(app, "全选权限")
    local.check()
    key, grants = finish(True)
    assert len(grants) == 1 and set(grants[0]["scopes"]) == set(catalog)
    assert set(api(key, "/capabilities")["scopes"]) == set(catalog)
    assert api(key, audit_path)["can_create"]

    create("只读运维", "自定义")
    click(app, "全选")
    for label in ["查看规则", "业务资料", "端口查询", "测试点", "线路健康"]:
        scopes.get_by_label(label, exact=True).check()
    expect(scopes.get_by_label("查看线路", exact=True)).to_be_checked()
    expect(scopes.get_by_label("发起检测", exact=True)).not_to_be_checked()
    capture("grant-custom", app)
    app.get_by_text("批量指定规则", exact=True).click()
    app.get_by_label("批量筛选规则").fill("443，22000 - 22002")
    key, grants = finish(True)
    assert len(grants) == 3 and all(g["rule_ids"] for g in grants)
    assert len(api(key, audit_path)["items"]) == 2
    assert {
        "business:read",
        "paths:read",
        "health:read",
        "test-points:read",
        "ports:read",
    } <= set(grants[0]["scopes"])
    assert all(s.endswith(":read") for s in grants[0]["scopes"])
    create("分批启停", "启停管理")
    click(app, "全选")
    app.get_by_text("批量指定规则", exact=True).click()
    app.get_by_label("批量筛选规则").fill("443,22001-22099")
    app.get_by_label("批量限定范围").select_option("write")
    capture("grant-bulk", app)
    key, grants = finish(True)
    assert {g["server_id"]: g["write_ids"] for g in grants} == {
        "local": ["ruleb"],
        peer: ["files"],
    }
    assert all("rule_ids" not in g for g in grants)
    assert api(key, "/servers/" + peer + "/rules/files")["can_toggle"]
    assert api(key, audit_path + "/rulea")["can_toggle"] is False
    assert api(key, audit_path + "/ruleb")["can_toggle"] is True
    api(key, audit_path + "/ruleb", "PATCH", {"enabled": False})
    assert not api(key, audit_path + "/ruleb")["enabled"]
    api(key, audit_path + "/ruleb", "PATCH", {"enabled": True})
    # An offline node must not cause a partial grant or turn a filter into "all".
    create("断线重试", "启停管理")
    click(app, "全选")
    changes = []

    def observe(request):
        if request.method == "POST" and request.url == panel + "/api/apps":
            changes.append(request.url)

    page.on("request", observe)
    remote_path = panel + "/api/peers/servers/" + peer + "/rules"
    page.route(
        remote_path, lambda route: route.fulfill(status=503, json={"error": "offline"})
    )
    click(app, "创建应用")
    expect(app).to_contain_text("无法读取 东京中转 的现有规则")
    expect(app.get_by_label("应用名称", exact=True)).to_have_value("断线重试")
    expect(app.locator(".grant-bulk")).to_contain_text("已选 2 / 3")
    assert not changes
    page.unroute(remote_path)
    _, recovery = finish(True)
    assert len(recovery) == 2 and len(changes) == 1
    page.remove_listener("request", observe)

    # Pre-preset registrations can omit mode. Preserve their bindings and
    # exact scopes on edit until an explicit, confirmed bulk replacement.
    headers = {"Authorization": "Bearer test-panel"}
    legacy = [
        {
            "server_id": "local",
            "scopes": ["servers:read", "rules:read", "rules:toggle"],
            "write_ids": ["ruleb"],
        },
        {"server_id": peer, "scopes": ["servers:read"]},
    ]
    added = ctx.request.post(
        panel + "/api/apps",
        headers=headers,
        data={
            "name": "历史接入",
            "kind": "service",
            "permanent": True,
            "grants": legacy,
        },
    )
    assert added.ok, added.status
    old_key = added.json()["key"]
    click(app, "刷新")
    old_row = app.locator(".integration-row").filter(has_text="历史接入")
    old_row.click()
    click(app, "编辑权限")
    app.get_by_label("有效期", exact=True).select_option("30")
    with page.expect_request(
        lambda r: r.method == "PUT" and "/api/apps/" in r.url
    ) as saved:
        click(app, "保存权限")
        click(confirm, "确认授权")
    assert saved.value.post_data_json["grants"] == legacy
    old_row.click()
    assert not api(old_key, audit_path + "/rulea")["can_toggle"]
    assert api(old_key, audit_path + "/ruleb")["can_toggle"]
    click(app, "编辑权限")
    app.get_by_text("统一设置权限或新增授权", exact=True).click()
    click(app, "只读管理")
    click(app, "同步统一预设")
    expect(confirm).to_contain_text("2 台服务器")
    click(confirm, "统一权限")
    click(app, "保存权限")
    expect(old_row).to_be_visible()
    assert not api(old_key, audit_path + "/ruleb")["can_toggle"]
    assert len(api(old_key, "/servers/" + peer + "/rules")["items"]) == 1

    # v0.9.0 "full" contained eight scopes. Editing a date or opening
    # the new form must not silently upgrade an existing service credential.
    old_full = {
        "server_id": "local",
        "mode": "direct",
        "scopes": [
            "servers:read",
            "metrics:read",
            "events:read",
            "alerts:read",
            "rules:read",
            "targets:read",
            "rules:toggle",
            "rules:write",
        ],
        "policies": [
            {
                "mode": "direct",
                "target_addresses": ["10.0.0.11"],
                "target_ports": [{"start": 8080}],
                "protocols": ["tcp"],
            }
        ],
    }
    previous = ctx.request.post(
        panel + "/api/apps",
        headers=headers,
        data={
            "name": "旧版规则管理",
            "kind": "service",
            "permanent": True,
            "grants": [old_full],
        },
    )
    assert previous.ok, previous.status
    old_key = previous.json()["key"]
    click(app, "刷新")
    old_row = app.locator(".integration-row").filter(has_text="旧版规则管理")
    old_row.click()
    expect(app.locator(".integration-grants")).to_contain_text("自定义")
    click(app, "编辑权限")
    app.locator(".grant-server").first.get_by_role("button").click()
    expect(detail.locator(".scope-list input:checked")).to_have_count(8)
    click(detail, "应用到此服务器")
    app.get_by_label("有效期", exact=True).select_option("7")
    with page.expect_request(
        lambda r: r.method == "PUT" and "/api/apps/" in r.url
    ) as saved:
        click(app, "保存权限")
        click(confirm, "确认授权")
    assert saved.value.post_data_json["grants"] == [old_full]
    old_row.click()
    assert set(api(old_key, "/capabilities")["scopes"]) == set(old_full["scopes"])
    click(app, "编辑权限")
    app.locator(".grant-server").first.get_by_role("button").click()
    click(detail, "完整管理")
    click(detail, "应用到此服务器")
    click(confirm, "替换权限")
    with page.expect_request(
        lambda r: r.method == "PUT" and "/api/apps/" in r.url
    ) as upgraded:
        click(app, "保存权限")
        click(confirm, "确认授权")
    final_grant = upgraded.value.post_data_json["grants"][0]
    assert final_grant["policies"] == old_full["policies"]
    expect(old_row).to_be_visible()
    assert set(api(old_key, "/capabilities")["scopes"]) == set(catalog)

    # Newly installed, empty machine. A grant is allowed, but missing
    # business inventory must never turn into unrestricted rule writes.
    create("新机接入", "完整管理")
    local.check()
    page.route(
        panel + "/api/rules",
        lambda route: route.fulfill(status=200, json={"rules": []}),
    )
    click(app, "创建应用")
    expect(confirm).to_contain_text("还没有转发目标")
    click(confirm, "确认授权")
    fresh_key = app.get_by_label("应用密钥").input_value()
    click(app, "已保存，返回列表")
    page.unroute(panel + "/api/rules")
    assert set(api(fresh_key, "/capabilities")["scopes"]) == set(catalog)
    assert not api(fresh_key, audit_path)["can_create"]
    api(fresh_key, audit_path, "POST", rule(26502), 403)

    # A manually maintained target allowlist is authoritative. Never fall
    # back to the current rule list when profile access has been disabled.

    def register(allow):
        url = panel + "/api/work/profiles"
        rows = ctx.request.get(url, headers=headers).json()["items"]
        local_profile = next(r for r in rows if r["server_id"] == "local")
        result = ctx.request.put(
            url + "/local",
            headers={**headers, "If-Match": '"' + local_profile["revision"] + '"'},
            data={
                "allow_apps": allow,
                "ports": [{"start": 26000, "end": 26999}],
                "targets": [
                    {
                        "host": "192.0.2.48",
                        "ports": [{"start": 8081}],
                        "protocols": ["tcp"],
                    }
                ],
            },
        )
        assert result.ok, result.status

    register(False)
    create("已登记节点", "完整管理")
    local.check()
    click(app, "创建应用")
    expect(app).to_contain_text("未允许第三方应用访问")
    register(True)
    key, grants = finish(True)
    assert "policies" not in grants[0]
    api(key, audit_path, "POST", rule(26502), 403)
    api(key, audit_path, "POST", rule(25002, "192.0.2.48", 8081), 403)
    api(key, audit_path, "POST", rule(26502, "192.0.2.48", 8081))
    assert not errors, errors
    ctx.close()


if __name__ == "__main__":
    panel, engine, origin, _ = sys.argv[1:]
    with sync_playwright() as pw:
        browser = (
            pw.chromium.launch(channel="chrome")
            if engine == "chrome"
            else getattr(pw, engine).launch()
        )
        try:
            exercise(browser, panel, origin)
        finally:
            browser.close()

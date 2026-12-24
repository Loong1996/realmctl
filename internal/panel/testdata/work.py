"""An isolated management and external client round-trip with synthetic data."""

import hmac
import os
import re
import secrets
import sys
import time
from pathlib import Path

from fleet import click, fits
from playwright.sync_api import expect, sync_playwright


def once():
    # The public RFC 4226 test key, confined to the test panel.
    data = (int(time.time()) // 30).to_bytes(8, "big")
    digest = hmac.digest(b"12345678901234567890", data, "sha1")
    start = digest[-1] & 15
    return f"{(int.from_bytes(digest[start : start + 4], 'big') & 0x7FFFFFFF) % 1000000:06d}"


def exercise(browser, panel, external):
    assert all(url.startswith("https://127.0.0.1:") for url in [panel, external])
    ctx = browser.new_context(
        locale="zh-CN",
        reduced_motion="reduce",
        ignore_https_errors=True,
        viewport={"width": 1370, "height": 940},
    )
    page = ctx.new_page()
    page.set_default_timeout(8000)
    errors = []
    requests = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on("request", lambda r: requests.append(r.url))
    page.on(
        "console",
        lambda m: (
            print(m.text)
            if m.type == "error" and "Failed to load resource" not in m.text
            else None
        ),
    )
    page.goto(panel + "/#/fleet", wait_until="domcontentloaded")
    page.locator("[name=password]").fill("test-panel")
    click(page, "进入面板")
    page.get_by_label("动态验证码").fill(once())
    click(page, "进入面板")
    expect(page.locator(".fleet-server")).to_have_count(3)
    click(page, "SSH 安装")
    deploy = page.locator(".deploy-sheet[open]")
    click(deploy, "管理跳板")
    jump = page.locator(".jump-sheet[open]")
    jump.get_by_label("SSH 目标").select_option("ix-lab")
    jump.get_by_label("授权跳板").select_option("edge-lab")
    expect(jump.locator(".ssh-route")).to_contain_text("edge-lab")
    click(jump, "保存管理路径")
    click(page.locator("dialog.confirm"), "切换路径")
    expect(deploy.locator(".jump-routes")).to_contain_text("ix-lab")
    page.keyboard.press("Escape")
    page.locator(".work-link").click()
    expect(page.locator(".work-content")).to_contain_text("还没有线路")
    requests.clear()
    if os.environ.get("REALMCTL_TEST_AXE"):
        page.evaluate(Path(os.environ["REALMCTL_TEST_AXE"]).read_text())

    def record(name, selector=".work-view", widths=(320, 375, 710, 1024, 1370)):
        for width in widths:
            page.set_viewport_size(
                {"width": width, "height": 830 if width < 600 else 940}
            )
            page.evaluate(
                "() => new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done)))"
            )
            try:
                fits(page)
            except AssertionError as err:
                layout = page.locator(selector).last.evaluate(
                    """el => [...el.querySelectorAll("*")].filter(e=>e.offsetWidth && (e.scrollWidth>e.clientWidth+1 || e.offsetWidth>e.parentElement.clientWidth+1)).map(e=>[e.tagName,e.className.baseVal||e.className,e.clientWidth,e.scrollWidth,e.getAttribute('aria-label'),e.firstChild?.textContent.slice(0,18),[...e.children].map(k=>[k.tagName,k.clientWidth,k.scrollWidth])]).slice(0,12)"""
                )
                raise AssertionError((name, width, layout)) from err
            bad = page.locator(selector).last.evaluate(
                """el => [...el.querySelectorAll(".work-line,.work-machine,.work-content,.work-ribbon,.work-hop,.work-request,.work-fields,.work-search,.work-tabs")].filter(e=>e.offsetWidth && e.scrollWidth > e.clientWidth+1).map(e=>[e.className,e.scrollWidth,e.clientWidth])"""
            )
            assert not bad, (name, width, bad)
            if width in (375, 1370) and os.environ.get("REALMCTL_TEST_SHOTS"):
                expect(page.locator("#toast")).to_be_empty(timeout=7500)
                page.mouse.move(1, 1)
                page.screenshot(
                    path=str(
                        Path(os.environ["REALMCTL_TEST_SHOTS"])
                        / (name + str(width) + ".png")
                    )
                )
        root = page.locator(selector).last
        assert not re.search(
            r"(false|undefined|\bnull\b|\[object [^\]]+\])", root.inner_text()
        ), name
        if os.environ.get("REALMCTL_TEST_AXE"):
            issues = root.evaluate(
                """async el => (await axe.run(el, {runOnly:{type:"tag",values:["wcag2a","wcag2aa","wcag21aa"]}})).violations.map(v=>[v.id,v.nodes.slice(0,3).map(n=>n.target)])"""
            )
            assert not issues, (name, issues)
        assert not errors, errors

    confirm = page.locator("dialog.confirm")
    main = page.locator(".work-view")
    expect(main.get_by_role("button", name="执行记录")).to_be_visible()
    expect(main.get_by_role("button", name="变更审批")).to_have_count(0)
    click(main, "服务器管理")
    directory = page.locator(".server-sheet[open]")
    directory.get_by_text("批量维护", exact=True).click()
    requests.clear()
    click(directory, "服务器线路设置")
    inventory = page.locator(".inventory-sheet[open]")
    rows = inventory.locator(".work-machine")
    expect(rows).to_have_count(3)
    assert not any("/api/fleet" in r or "/api/peers/servers/" in r for r in requests)
    for local in (False, True):
        label = "本机" if local else "东京中转"
        row = rows.filter(has_text=label)
        click(row, "高级设置")
        card = page.locator(".work-profile")
        card.get_by_label("允许已获授权的第三方应用使用").check()
        expect(card.get_by_label("地址标识")).to_have_count(0)
        expect(card.get_by_label("服务器分组", exact=True)).to_be_hidden()
        card.get_by_text("分组、标签与运营商", exact=True).click()
        card.get_by_label("服务器分组", exact=True).fill("华南" if local else "东亚")
        card.get_by_label("角色", exact=True).fill("前置机" if local else "IX, 中转")
        expect(card.get_by_label("业务主机")).to_have_value(
            "hk.example.com" if local else "jp.example.com"
        )
        card.get_by_label("业务主机").fill(
            "edge.example.org" if local else "10.22.0.10"
        )
        card.get_by_text("监听与端口池", exact=True).click()
        card.get_by_label("可用端口范围", exact=True).fill(
            "20000-21999" if local else "30000-30999"
        )
        if local:
            card.get_by_label("东京中转").check()
            card.get_by_text("NAT 端口映射", exact=True).click()
            card.get_by_label("NAT 端口映射").fill("20001=41001")
            card.get_by_label("保留端口", exact=True).fill("20005")
            # A local landing is also used by the rule-only service account.
        else:
            card.get_by_label("地址用途", exact=True).select_option("private")
        click(card, "添加落地目标")
        card.get_by_label("允许的落地地址").fill("192.0.2.6")
        card.get_by_label("允许的目标端口").fill("443")
        if local:
            record("business", ".work-profile")
        click(card, "保存线路设置")
        click(confirm, "确认保存")
        expect(card).to_have_count(0)
        expect(row).to_contain_text("可授权给应用")
    record("inventory", ".inventory-sheet")
    click(rows.filter(has_text="本机"), "端口")
    ports = page.locator(".work-port")
    ports.get_by_label("检查指定端口", exact=True).fill("20001,20005,50000")
    click(ports, "查询可用端口")
    expect(ports).to_contain_text("超出端口池")
    expect(ports).to_contain_text("系统或管理员保留")
    record("ports", ".work-port")
    page.keyboard.press("Escape")
    page.keyboard.press("Escape")
    expect(inventory).to_have_count(0)
    page.keyboard.press("Escape")
    expect(directory).to_have_count(0)
    click(main, "线路列表")
    click(main, "新建线路")
    sheet = page.locator(".route-editor")
    sheet.get_by_label("线路名称", exact=True).fill("香港落地")
    sheet.get_by_text("高级设置", exact=True).click()
    sheet.get_by_label("线路分组", exact=True).fill("华南 · 香港")
    sheet.get_by_label("第 1 跳服务器").select_option("local")
    sheet.get_by_label("第 1 跳监听端口").fill("20001")
    click(sheet, "添加中转")
    sheet.get_by_label("第 2 跳服务器").select_option(label="东京中转")
    sheet.get_by_label("第 2 跳监听端口").fill("30001")
    sheet.get_by_label("落地端口", exact=True).fill("8888")
    sheet.get_by_label("已登记落地目标", exact=True).select_option("0")
    expect(sheet.get_by_label("落地地址", exact=True)).to_have_value("192.0.2.6")
    expect(sheet.get_by_label("落地端口", exact=True)).to_have_value("443")
    sheet.get_by_label("落地地址", exact=True).fill("192.0.2.6")
    sheet.get_by_text("批量生成", exact=True).click()
    sheet.get_by_label("生成线路数").fill("3")
    page.keyboard.press("Escape")
    click(main, "新建线路")
    expect(sheet).to_contain_text("已恢复")
    expect(sheet.get_by_label("第 2 跳监听端口")).to_have_value("30001")
    record("prepare", ".route-editor")
    click(sheet, "预览线路")
    plan = page.locator(".work-plan[open]")
    expect(plan).to_contain_text("3 条线路，4 个规则动作")
    expect(plan.locator(".work-delta")).to_have_count(4)
    record("plan", ".work-plan")
    click(plan, "确认执行")
    click(confirm, "开始执行")
    expect(plan).to_contain_text("已完成", timeout=15000)
    page.keyboard.press("Escape")
    lines = page.locator(".work-line")
    expect(lines).to_have_count(3)
    expect(lines.filter(has_text="香港落地 1")).to_contain_text(
        "edge.example.org:41001"
    )
    record("paths")
    page.emulate_media(color_scheme="dark")
    record("paths-dark")
    page.emulate_media(color_scheme="light")
    lines.first.click()
    detail = page.locator(".work-path-detail")
    expect(detail).to_contain_text("3 条线路引用")
    expect(detail).to_contain_text("连续成功")
    click(detail, "立即检测")
    record("health", ".work-path-detail")
    click(detail, "查看引用线路")
    expect(main).to_contain_text("清除筛选")
    expect(lines).to_have_count(3)
    click(main, "选择线路")
    main.get_by_label("当前页可编辑线路").check()
    click(main, "修改所选 3 条")
    bulk = page.locator(".work-bulk")
    bulk.get_by_label("批量操作").select_option("group")
    bulk.get_by_label("新线路分组").fill("亚太直连")
    click(bulk, "预览变更")
    expect(plan).to_contain_text("3 条线路，0 个规则动作")
    expect(plan).to_contain_text("亚太直连")
    click(plan, "确认执行")
    click(confirm, "开始执行")
    expect(plan).to_contain_text("已完成", timeout=15000)
    page.keyboard.press("Escape")
    expect(lines.filter(has_text="亚太直连")).to_have_count(3)
    click(main, "高级设置")
    click(main, "测试点")
    points = page.locator(".work-points")
    click(points, "添加测试点")
    points.get_by_label("测试点名称").fill("公开下载")
    points.get_by_label("测试地址", exact=True).fill(
        "https://speed.example.org/64k.bin"
    )
    expect(points.locator("select option")).to_have_count(4)
    points.get_by_label("关联线路", exact=True).select_option(index=1)
    points.get_by_label("允许已授权的第三方应用读取").check()
    points.get_by_label("允许应用提供给最终用户").check()
    click(points, "保存测试点")
    click(confirm, "保存授权")
    expect(points).to_contain_text("公开下载")
    click(points, "编辑")
    click(points, "移除")
    click(confirm, "移除")
    expect(points).to_contain_text("还没有匹配的测试点")
    page.keyboard.press("Escape")
    click(main, "高级设置")
    expect(main).to_contain_text("检测任务")
    record("capacity")
    click(main, "调整设置")
    settings = page.locator(".work-settings")
    settings.get_by_label("单应用", exact=True).fill("12")
    record("limits", ".work-settings")
    click(settings, "更新设置")
    click(confirm, "应用设置")
    expect(settings).to_have_count(0)
    click(main, "管理授权")
    app = page.locator(".integration-sheet:not(.server-grant-sheet)")
    click(app, "新增应用")
    app.get_by_label("应用名称").fill("线路编排服务")
    app.locator(".grant-server").first.get_by_role("checkbox").check()
    click(app, "自定义")
    app.get_by_label("创建规则", exact=True).check()
    app.get_by_role("switch", name="操作需要审批").check()
    app.get_by_text("范围与额度", exact=True).click()
    app.get_by_label("仅允许操作本应用创建的规则").check()
    app.get_by_label("最大规则数").fill("6")
    click(app, "添加匹配条件")
    app.get_by_label("授权监听端口").fill("21000-21999")
    app.get_by_label("授权目标地址").fill("192.0.2.6")
    app.get_by_label("授权目标端口").fill("443")
    record("grant", ".integration-sheet")
    click(app, "创建应用")
    click(confirm, "确认授权")
    key = app.locator("textarea").input_value()
    click(app, "已保存，返回列表")
    app.locator(".integration-row").click()
    click(app, "编辑权限")
    app.locator(".grant-server").first.get_by_role("button").click()
    individual = page.locator(".server-grant-sheet[open]")
    expect(individual.get_by_label("授权监听端口")).to_have_value("21000-21999")
    expect(individual.get_by_label("仅允许操作本应用创建的规则")).to_be_checked()
    click(individual, "应用到此服务器")
    click(app, "保存权限")
    click(confirm, "确认授权")
    expect(app.locator(".integration-row")).to_have_count(1)
    page.keyboard.press("Escape")

    auth = {"Authorization": "Bearer " + key}
    endpoint = external + "/api/v1/proposals"

    def submit(port):
        rule = {
            "name": "体检 " + str(port),
            "listen_addr": "0.0.0.0",
            "listen_port": port,
            "remote_host": "192.0.2.6",
            "remote_port": 443,
            "tcp": True,
            "udp": False,
            "enabled": True,
        }
        data = {
            "rules": [
                {"server_id": "local", "changes": [{"action": "create", "rule": rule}]}
            ]
        }
        preview = ctx.request.post(endpoint + "/preview", headers=auth, data=data)
        assert preview.status == 200, preview.text()
        assert preview.json()["requires_approval"]
        headers = {
            **auth,
            "Idempotency-Key": secrets.token_hex(16),
            "If-Match": preview.headers["etag"],
            "X-Preview-ID": preview.json()["preview_id"],
        }
        response = ctx.request.post(endpoint, headers=headers, data=data)
        assert response.status == 202, response.text()
        return response.json()["id"]

    submit(21001)
    submit(21002)
    click(main, "变更审批")
    expect(main.locator(".work-request")).to_have_count(2)
    main.get_by_label("本页待审批").check()
    record("review")
    click(main, "审阅所选 2 份")
    expect(plan).to_contain_text("2 份申请")
    expect(plan.locator(".work-delta")).to_have_count(2)
    click(plan, "拒绝")
    expect(plan).to_contain_text("请填写拒绝原因")
    plan.get_by_label("处理意见", exact=True).fill("重复申请，请合并提交")
    click(plan, "拒绝")
    click(confirm, "拒绝")
    expect(
        plan.locator(".work-job .state-mark").filter(has_text="已拒绝")
    ).to_have_count(2)
    page.keyboard.press("Escape")
    proposal = submit(21003)
    click(main, "刷新当前页面")
    expect(main.locator(".work-request")).to_have_count(1)
    main.locator(".work-request-open").first.click()
    expect(plan).to_contain_text("21003")
    record("decision", ".work-plan")
    click(plan, "批准")
    click(confirm, "批准")
    expect(plan).to_contain_text("已完成", timeout=15000)
    assert (
        ctx.request.get(endpoint + "/" + proposal, headers=auth).json()["status"]
        == "success"
    )
    page.keyboard.press("Escape")
    click(main, "高级设置")
    with page.expect_download() as exported:
        click(main, "导出历史")
    assert proposal in exported.value.path().read_text()
    click(main, "清理过期数据")
    click(confirm, "清理过期数据")
    click(main, "管理授权")
    app.locator(".integration-row").click()
    click(app, "暂停应用")
    click(confirm, "暂停")
    expect(app.locator(".integration-row")).to_contain_text("已暂停")
    assert ctx.request.get(endpoint, headers=auth).status == 401
    assert not errors, errors
    ctx.close()


if __name__ == "__main__":
    panel, engine, origin = sys.argv[1:]
    with sync_playwright() as browser:
        session = (
            browser.chromium.launch(channel="chrome")
            if engine == "chrome"
            else getattr(browser, engine).launch()
        )
        try:
            exercise(session, panel, origin)
        finally:
            session.close()

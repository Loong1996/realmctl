"""Add-server and forwarding from the operator's point of view. No production nodes."""

import os
import re
import sys
from pathlib import Path

from fleet import click, fits, login, switch
from playwright.sync_api import expect, sync_playwright


def exercise(browser, address):
    assert address.startswith("https://127.0.0.1:")
    ctx = browser.new_context(
        ignore_https_errors=True,
        locale="zh-CN",
        reduced_motion="reduce",
        viewport={"width": 1368, "height": 884},
    )
    page = ctx.new_page()
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    login(page, address, "test-panel")
    page.wait_for_load_state("networkidle")
    axe = os.environ.get("REALMCTL_TEST_AXE")
    if axe:
        page.evaluate(Path(axe).read_text())

    def check(name, dialog):
        for width in (320, 390, 768, 1368):
            page.set_viewport_size(
                {"width": width, "height": 844 if width < 640 else 884}
            )
            page.emulate_media(color_scheme="dark" if width == 390 else "light")
            page.evaluate(
                "()=>new Promise(ok=>requestAnimationFrame(()=>requestAnimationFrame(ok)))"
            )
            fits(page)
            assert not dialog.evaluate(
                """el => [...el.querySelectorAll('fieldset,.field,.sheet-actions,.server-route,.peer-body,.server-method')].some(s=>s.clientWidth && s.scrollWidth>s.clientWidth+2)"""
            ), (name, width)
            if axe and width in (390, 1368):
                issues = dialog.evaluate(
                    """async el => (await axe.run(el,{runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21aa']}})).violations.map(v=>[v.id,v.nodes.slice(0,3).map(n=>n.target)])"""
                )
                assert not issues, (name, width, issues)
            folder = os.environ.get("REALMCTL_JOURNEY_SHOTS")
            if folder and width in (390, 1368):
                page.mouse.move(1, 1)
                page.screenshot(path=Path(folder) / (name + str(width) + ".png"))
            assert not errors, errors

    def api(path, method="GET", data=None, revision=""):
        return page.evaluate(
            """async ([path,method,data,rev])=>{
            const headers={Authorization:'Bearer '+sessionStorage.getItem('realmctl.token'),'Content-Type':'application/json'};
            if(rev) headers['If-Match']='"'+rev+'"';
            const res=await fetch('/api'+path,{method,headers,body:data?JSON.stringify(data):undefined});
            if(!res.ok)throw Error(path+' '+res.status+' '+(await res.json()).error);
            return res.json();
        }""",
            [path, method, data, revision],
        )

    peers = {x["name"]: x["id"] for x in api("/peers")["servers"]}
    tokyo, hangzhou = peers["东京中转"], peers["杭州边缘"]
    tokyo_path = "/peers/servers/" + tokyo
    root = page.locator("main")
    check("servers", root)
    expect(root.get_by_role("button", name="添加服务器", exact=True)).to_be_visible(
        timeout=2200
    )
    server_sheet = page.locator("dialog.server-sheet[open]")
    click(root, "添加服务器")
    expect(server_sheet).to_contain_text("通过 SSH 添加")
    expect(server_sheet).to_contain_text("使用配对码")
    expect(server_sheet).to_contain_text("让对方主动连接")
    ssh_method = server_sheet.get_by_role("button", name="通过 SSH 添加", exact=True)
    check("add-server", server_sheet)
    ssh_method.click()
    join = page.locator(".add-ssh[open]")
    expect(join.get_by_label("SSH 端口")).to_have_value("22")
    alias = "node-127.0.0.1-" + ssh_port
    join.get_by_label("SSH 地址", exact=True).evaluate(
        """(el,value)=>{
        const event=new Event('paste',{bubbles:true,cancelable:true});
        Object.defineProperty(event,'clipboardData',{value:{getData:kind=>kind==='text'?value:''}});
        el.dispatchEvent(event);
    }""",
        "tester@127.0.0.1:" + ssh_port,
    )
    expect(join.get_by_label("SSH 地址", exact=True)).to_have_value("127.0.0.1")
    expect(join.get_by_label("登录账号", exact=True)).to_have_value("tester")
    expect(join.get_by_label("SSH 端口", exact=True)).to_have_value(ssh_port)
    expect(join.get_by_label("主机别名")).to_have_attribute("placeholder", alias)
    alias = "香港 · 中转 01"
    join.get_by_label("主机别名").fill(alias)
    check("ssh-add", join)
    click(join, "获取主机指纹")
    expect(join).to_contain_text(pin)
    join.get_by_label("SSH 密码").fill("only-this-test")
    click(join, "保存并检查")
    expect(join.get_by_role("alert")).to_contain_text("请先获取并核对")
    join.get_by_label("我已从目标机控制台核对指纹").check()
    click(join, "保存并检查")
    confirm = page.locator("dialog.confirm[open]")
    expect(confirm).not_to_contain_text("only-this-test")
    with page.expect_request(
        lambda req: req.url.endswith("/ssh/jobs") and req.method == "POST"
    ) as pre:
        click(confirm, "保存并检查")
    assert (
        pre.value.post_data_json["hosts"] == [alias]
        and not pre.value.post_data_json["install"]
    )
    # The temporary server only accepts authentication and refuses all commands.
    expect(join.locator(".host-check .error")).to_be_visible(timeout=15000)
    expect(join).not_to_contain_text("only-this-test")
    click(join, "重新选择")
    expect(join.get_by_label("SSH 登录信息")).to_have_value(alias)
    expect(join.get_by_role("button", name="检查服务器")).to_be_visible()
    click(join, "编辑登录信息")
    expect(join.get_by_label("SSH 密码", exact=True)).to_have_value("")
    expect(join.get_by_label("主机别名", exact=True)).to_have_value(alias)
    expect(join.get_by_label("主机别名", exact=True)).to_be_disabled()
    join.get_by_label("SSH 密码", exact=True).fill("discard-this")
    click(join, "返回")
    click(join, "编辑登录信息")
    expect(join.get_by_label("SSH 密码", exact=True)).to_have_value("")
    click(join, "返回")
    page.keyboard.press("Escape")
    click(server_sheet, "返回服务器列表")
    expect(server_sheet.locator(".choose-peer")).to_have_count(3)
    expect(
        server_sheet.get_by_role("button", name="设置对外地址 杭州边缘")
    ).not_to_be_visible()
    expect(server_sheet.locator(".pending-ssh-list li")).to_have_count(1)
    expect(server_sheet.locator(".pending-ssh-list")).to_contain_text(alias)
    check("directory", server_sheet)
    click(server_sheet, "继续添加 " + alias)
    expect(join.get_by_label("SSH 登录信息")).to_have_value(alias)
    page.keyboard.press("Escape")
    expect(join).to_have_count(0)
    click(server_sheet, "设置对外地址 东京中转")
    entry = page.locator(".entry-sheet[open]")
    expect(entry.get_by_label("对外访问地址", exact=True)).to_have_value(
        "jp.example.com"
    )
    entry.get_by_label("对外访问地址", exact=True).fill("relay.example.org")
    with page.expect_request(
        lambda r: r.method == "PUT" and r.url.endswith("/settings")
    ) as saved_host:
        click(entry, "保存地址")
    assert saved_host.value.url.endswith(tokyo_path + "/settings")
    assert (
        saved_host.value.post_data_json == {"entry_host": "relay.example.org"}
        and "if-match" in saved_host.value.headers
    )
    expect(entry).to_have_count(0)
    expect(server_sheet).to_contain_text("relay.example.org")
    assert api("/settings")["entry_host"] == "hk.example.com"
    page.keyboard.press("Escape")
    expect(server_sheet).to_have_count(0)
    expect(root.get_by_text("relay.example.org", exact=True)).to_be_visible()
    click(page, "应用接入")
    apps = page.locator(".integration-sheet[open]")
    expect(apps).to_contain_text("应用可以做什么")
    expect(apps).to_contain_text("本机脚本")
    check("apps", apps)
    click(apps, "配置 API 入口")
    service = page.locator(".services-sheet[open]")
    # This limited manager deliberately has no optional listener controller.
    expect(service).to_contain_text("当前运行环境未提供独立监听控制")
    assert not api("/services")["api"]["active"]
    expect(service.get_by_role("button", name="直接对外访问")).to_have_attribute(
        "aria-pressed", "true"
    )
    check("api", service)
    click(service, "管理应用授权")
    click(apps, "返回 API 设置")
    expect(service).to_be_visible()
    page.keyboard.press("Escape")

    switch(page, "全部规则")
    click(root, "添加转发")
    form = page.locator("dialog.editor[open]")
    source = form.get_by_label("转发服务器", exact=True)
    dest = form.get_by_label("下一跳服务器", exact=True)
    field = lambda name: form.locator('[name="' + name + '"]')
    expect(source.locator('option[value="' + hangzhou + '"]')).to_have_js_property(
        "disabled", True
    )
    source.select_option(tokyo)
    field("name").fill("分站接入")
    field("listen_port").fill("30443")
    dest.select_option("local")
    expect(field("remote_host")).to_have_value("hk.example.com")
    form.get_by_label("已有服务", exact=True).select_option(
        label="家庭相册 · 443 · TCP"
    )
    expect(field("remote_port")).to_have_value("443")
    expect(field("tcp")).to_be_checked()
    expect(field("udp")).not_to_be_checked()
    form.get_by_label("来源策略", exact=True).select_option("selected")
    form.get_by_label(re.compile("192.0.2.9")).check()
    expect(form).not_to_contain_text("办公室")
    check("selected-rule", form)
    with page.expect_request(
        lambda req: req.method == "POST" and req.url.endswith("/rules")
    ) as sent:
        click(form, "添加转发")
    assert sent.value.url.endswith(tokyo_path + "/rules")
    assert sent.value.post_data_json["source_ids"] == ["src"]
    expect(form).to_have_count(0)
    saved = [r for r in api(tokyo_path + "/rules")["rules"] if r["name"] == "分站接入"]
    assert (
        len(saved) == 1
        and saved[0]["remote_host"] == "hk.example.com"
        and saved[0]["remote_port"] == 443
    )
    assert not any(r["name"] == "分站接入" for r in api("/rules")["rules"])
    expect(page.locator(".remote-context")).to_contain_text("东京中转")
    # A service's public mapping belongs to that host, never its SSH port.
    record = next(n for n in api("/work/profiles")["items"] if n["server_id"] == tokyo)
    api(
        "/work/profiles/" + tokyo,
        "PUT",
        {
            "addresses": [
                {
                    "id": "web",
                    "kind": "public",
                    "host": "relay.example.org",
                    "mappings": [{"listen_port": 22001, "client_port": 43001}],
                },
                {"id": "clients", "kind": "client", "host": "only-client.example.org"},
                {"id": "lan", "kind": "private", "host": "10.25.0.9"},
            ],
            "targets": [
                {
                    "host": "origin.example.org",
                    "ports": [{"start": 8443}],
                    "protocols": ["tcp"],
                }
            ],
            "allow_apps": False,
        },
        record["revision"],
    )
    click(root, "添加转发")
    expect(source).to_have_value(tokyo)
    form.locator(".rule-listen summary").click()
    click(form, "仅本机")
    expect(field("listen_addr")).to_have_value("127.0.0.1")
    expect(form.locator(".server-route")).not_to_contain_text("relay.example.org")
    click(form, "全部 IPv4")
    form.locator(".rule-listen summary").click()
    source.select_option("local")
    expect(form.get_by_label("来源策略", exact=True)).to_be_visible()
    dest.select_option(tokyo)
    expect(field("remote_host")).to_have_value("relay.example.org")
    expect(form.get_by_label("业务地址", exact=True).locator("option")).to_have_count(2)
    presets = form.get_by_label("已有服务", exact=True)
    presets.select_option("files")
    expect(field("remote_port")).to_have_value("43001")
    form.get_by_label("业务地址", exact=True).select_option("10.25.0.9")
    expect(field("remote_port")).to_have_value("22001")
    expect(field("remote_host")).to_have_value("10.25.0.9")
    field("listen_port").fill("443")
    click(form, "添加转发")
    expect(form.get_by_role("alert")).to_contain_text("已有规则")
    # A different machine must not inherit another device's source IDs.
    form.get_by_label("来源策略", exact=True).select_option("selected")
    form.get_by_label(re.compile("办公室")).check()
    source.select_option(tokyo)
    expect(form.get_by_label(re.compile("192.0.2.9"))).not_to_be_checked()
    expect(field("remote_host")).to_have_value("")
    expect(field("remote_port")).to_have_value("")
    expect(field("listen_port")).to_have_value("443")
    source.select_option("local")
    expect(form.get_by_label(re.compile("办公室"))).not_to_be_checked()
    field("listen_port").fill("30555")
    field("remote_host").fill("2001:db8::56")
    form.get_by_label("来源策略", exact=True).select_option("inherit")
    expect(form.locator(".server-route")).to_contain_text("[2001:db8::56]:30555")
    with page.expect_request(
        lambda req: req.method == "POST" and req.url.endswith("/rules")
    ) as sent:
        click(form, "添加转发")
    assert (
        sent.value.url == address + "/api/rules"
        and sent.value.post_data_json["remote_port"] == 30555
    )
    expect(form).to_have_count(0)
    expect(page.locator(".remote-context")).to_have_count(0)
    click(root, "多端口配置")
    multi = page.locator("dialog.target-sheet[open]")
    multi.get_by_label("下一跳服务器", exact=True).select_option(tokyo)
    expect(multi.get_by_label("目标主机", exact=True)).to_have_value(
        "relay.example.org"
    )
    multi.get_by_label("业务地址", exact=True).select_option("10.25.0.9")
    expect(multi.get_by_label("目标主机", exact=True)).to_have_value("10.25.0.9")
    multi.locator(".endpoint-import summary").click()
    multi.get_by_label(re.compile("归档 · 22001")).check()
    multi.get_by_label(re.compile("分站接入 · 30443")).check()
    click(multi, "加入端口表")
    expect(multi.locator(".mapping-rows .mapping-row")).to_have_count(2)
    expect(multi.get_by_label("目标端口", exact=True).first).to_have_value("22001")
    expect(multi.get_by_label("目标端口", exact=True).last).to_have_value("30443")
    expect(multi.get_by_label("监听端口", exact=True).last).to_have_value("30443")
    check("multi", multi)
    page.keyboard.press("Escape")
    click(confirm, "放弃更改")
    expect(multi).to_have_count(0)

    # An existing host selected from the same editor must not be recreated.
    before = api("/rules")["rules"]
    click(root, "多端口配置")
    multi.get_by_label("目标主机", exact=True).fill("10.0.0.11")
    expect(multi).to_contain_text("组名和原规则保持不变")
    multi.get_by_label("监听端口", exact=True).fill("32500")
    with page.expect_request(
        lambda r: r.method == "PUT" and r.url.endswith("/targets/10.0.0.11")
    ) as group:
        click(multi, "追加 1 条转发")
        expect(confirm).to_contain_text("原有端口和来源策略保持不变")
        click(confirm, "保存更改")
    assert "if-match" in group.value.headers
    expect(multi).to_have_count(0)
    now = api("/rules")
    assert [r for r in now["rules"] if r["listen_port"] != 32500] == before
    assert (
        next(r for r in now["rules"] if r["listen_port"] == 32500)["remote_port"]
        == 32500
    )
    assert (
        next(t for t in now["targets"] if t["host"] == "10.0.0.11")["name"]
        == "家庭 NAS"
    )

    # Failure to read a new destination blocks the write without losing the user's draft.
    click(root, "添加转发")
    field("name").fill("保留草稿")
    route = "**" + tokyo_path + "/overview"
    page.route(route, lambda r: r.fulfill(status=503, json={"error": "测试节点离线"}))
    source.select_option(tokyo)
    expect(form).to_contain_text("测试节点离线")
    expect(form.get_by_role("button", name="添加转发")).to_be_disabled()
    expect(field("name")).to_have_value("保留草稿")
    page.unroute(route)
    click(form, "重新读取")
    expect(form.get_by_role("button", name="添加转发")).to_be_enabled()
    expect(source).to_have_value(tokyo)
    page.keyboard.press("Escape")

    assert not errors, errors
    ctx.close()


if __name__ == "__main__":
    panel_url, agent, ssh_port, pin = sys.argv[1:]
    with sync_playwright() as p:
        browser = (
            p.chromium.launch(channel="chrome")
            if agent == "chrome"
            else getattr(p, agent).launch()
        )
        try:
            exercise(browser, panel_url)
        finally:
            browser.close()

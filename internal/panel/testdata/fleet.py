"""Exercise local and paired server workflows against isolated real APIs."""
import json
import re
import sys
from pathlib import Path

from playwright.sync_api import expect, sync_playwright


def click(scope, label):
    scope.get_by_role("button", name=label, exact=True).first.click()


def switch(page, name):
    page.get_by_role("navigation").get_by_role("link", name=re.compile("^" + name)).click()
    expect(page.get_by_role("heading", name=name, exact=True)).to_be_visible()


def login(page, url, key):
    page.set_default_timeout(7200)
    page.goto(url + "/#/fleet", wait_until="domcontentloaded")
    page.locator("[name=password]").fill(key)
    click(page, "进入面板")
    expect(page.locator(".fleet-server").first).to_be_visible()


def fits(page):
    overflow = page.evaluate("""() => [...document.querySelectorAll(
      "html,main,.toolbar,.view,.group,.fleet-filter,.fleet-server,.sheet[open],.work-body,.pick-list,.source-addresses,.traffic-content,.global-row"
    )].filter(el=>el.scrollWidth>el.clientWidth+1).map(el=>[el.className,el.clientWidth,el.scrollWidth])""")
    assert not overflow, (page.url, overflow)


def exercise(browser, address):
    # This isolated fixture generates a fresh self-signed certificate.
    # Trust and hostname verification are tested separately in tls_test.go.
    assert address.startswith("https://127.0.0.1:")
    context = browser.new_context(locale="zh-CN", reduced_motion="reduce", ignore_https_errors=True)
    page = context.new_page()
    errors = []
    page.on("pageerror", lambda error: errors.append(str(error)))
    login(page, address, "test-panel")
    expect(page.locator(".fleet-server")).to_have_count(3)
    expect(page.locator(".stream")).to_have_text("实时", timeout=10000)
    page.get_by_label("按服务器分组筛选").select_option("东亚")
    expect(page.locator(".fleet-server")).to_have_count(1)
    page.get_by_label("按服务器分组筛选").select_option("")
    click(page, "SSH 安装")
    expect(page.locator(".deploy-sheet")).to_contain_text("清单为空")
    page.keyboard.press("Escape")
    switch(page, "网络拓扑")
    path = page.locator(".topology-path").filter(has_text="文件同步")
    expect(path.locator("button.hop")).to_have_count(2)
    path.locator(".hop-wire").first.click()
    expect(page.locator(".topology-path.chosen")).to_have_count(1)
    path.locator("button.hop").last.click()
    expect(page.locator(".node-sheet")).to_contain_text("东京中转")
    click(page.locator(".node-sheet"), "编辑转发")
    expect(page.locator("dialog.editor [name=listen_port]")).to_have_value("22001")
    expect(page.locator(".remote-context")).to_contain_text("东京中转")
    page.keyboard.press("Escape")
    click(page, "回到本机")
    expect(page.locator(".host-card")).to_have_count(3)
    click(page, "编辑 家庭相册")
    dialog = page.locator("dialog.editor")
    dialog.locator(".policy-picker select").select_option("selected")
    dialog.get_by_label(re.compile("办公室")).check()
    click(dialog, "保存更改")
    expect(page.get_by_text("指定来源 1", exact=True)).to_be_visible()
    click(page, "批量操作")
    batch = page.locator(".batch-sheet")
    batch.get_by_label(re.compile("家庭相册")).check()
    batch.get_by_label("批量操作类型").select_option("copy")
    expect(batch.locator(".sub-fields select")).to_have_count(1)
    expect(batch.locator(".sub-fields select option")).to_have_count(1)
    click(batch, "预览更改")
    preview = page.locator("dialog.preview-changes")
    expect(preview).to_contain_text("东京中转")
    expect(preview).to_contain_text("198.51.100.18")
    click(preview, "应用更改")
    expect(preview).not_to_be_visible()
    expect(page.locator(".host-card")).to_have_count(3)
    page.locator(".scope-link:visible").first.click()
    switch(page, "全部规则")
    page.get_by_role("searchbox").fill("家庭相册")
    expect(page.locator("button.global-row")).to_have_count(2)
    switch(page, "流量统计")
    click(page, "按日")
    expect(page.locator(".chart-head")).to_contain_text("流量趋势")
    switch(page, "告警")
    expect(page.locator(".alerts-list")).to_be_visible()
    page.set_viewport_size({"width": 390, "height": 844})
    for tab in ("全局总览", "网络拓扑", "全部规则", "流量统计", "告警"):
        switch(page, tab)
        fits(page)
    page.locator(".scope-link:visible").first.click()
    switch(page, "事件记录")
    click(page, "配置历史")
    history = page.locator("dialog.history-sheet")
    expect(history.locator(".audit-list button").first).to_be_visible()
    with page.expect_download() as download:
        click(history, "导出备份")
    doc = json.loads(Path(download.value.path()).read_text())
    assert doc["format"] == "realmctl-config-v1" and "token" not in doc["settings"]
    assert len(doc["rules"]) == 3
    history.locator(".audit-list button").first.click()
    click(history, "恢复到修改前")
    expect(preview).to_contain_text("全局")
    click(preview, "应用更改")
    expect(history).not_to_be_visible()
    click(page, "配置历史")
    history.locator('input[type=file]').set_input_files(
        {"name": "config.json", "mimeType": "application/json", "buffer": json.dumps(doc).encode()})
    expect(preview).to_contain_text("指定来源")
    click(preview, "应用更改")
    expect(history).not_to_be_visible()
    switch(page, "转发规则")
    click(page, "批量操作")
    batch.get_by_label(re.compile("会议")).check()
    batch.get_by_label("批量操作类型").select_option("move")
    expect(batch.locator(".sub-fields select")).to_have_count(1)
    click(batch, "预览更改")
    expect(preview).to_contain_text("东京中转")
    click(preview, "应用更改")
    click(page.locator("dialog.confirm"), "删除源规则")
    expect(page.locator(".host-card")).to_have_count(2)
    page.locator(".scope-link:visible").first.click()
    switch(page, "全部规则")
    page.get_by_role("searchbox").fill("3478")
    expect(page.locator("button.global-row")).to_have_count(1)
    expect(page.locator("button.global-row")).to_contain_text("东京中转")
    page.locator(".scope-link:visible").first.click()
    # Another operator changes the receiver while the source deletion
    # confirmation is open. Both the copy and the original must survive.
    switch(page, "转发规则")
    click(page, "批量操作")
    batch.get_by_label(re.compile("文件同步")).check()
    batch.get_by_label("批量操作类型").select_option("move")
    server = batch.get_by_label("接收服务器").input_value()
    click(batch, "预览更改")
    click(preview, "应用更改")
    confirm = page.locator("dialog.confirm")
    expect(confirm).to_be_visible()
    settings_url = address + "/api/peers/servers/" + server + "/settings"
    headers = {"Authorization": "Bearer test-panel"}
    current = page.request.get(settings_url, headers=headers).json()
    headers["If-Match"] = '"' + current["revision"] + '"'
    changed = page.request.put(settings_url, headers=headers, data={"entry_host": "new.example.org"})
    assert changed.ok
    click(confirm, "删除源规则")
    expect(page.locator("#toast")).to_contain_text("未删除源规则")
    expect(page.locator(".host-card")).to_have_count(2)
    expect(page.get_by_role("switch", name="文件同步")).to_be_checked()
    switch(page, "设置")
    click(page, "账号管理")
    accounts = page.locator(".users-sheet")
    click(accounts, "新增账号")
    accounts.get_by_label("账号名称").fill("区域观察员")
    accounts.get_by_label("东京中转").check()
    click(accounts, "创建访问码")
    key = accounts.get_by_label("个人访问码").input_value()
    assert key.startswith("rctl_")
    viewer = browser.new_context(locale="zh-CN", reduced_motion="reduce", ignore_https_errors=True).new_page()
    viewer.on("pageerror", lambda error: errors.append(str(error)))
    login(viewer, address, key)
    expect(viewer.locator(".fleet-server")).to_have_count(1)
    expect(viewer.locator(".fleet-server")).to_contain_text("东京中转")
    expect(viewer.get_by_role("button", name="SSH 安装")).to_have_count(0)
    expect(viewer.get_by_role("button", name="添加服务器")).to_have_count(0)
    expect(viewer.locator(".fleet-server button[aria-label*='添加转发']")).to_have_count(0)
    viewer.locator(".fleet-identity").click()
    expect(viewer.locator(".remote-context")).to_contain_text("只读")
    expect(viewer.get_by_role("button", name="添加转发")).to_have_count(0)
    click(accounts, "返回账号列表")
    click(accounts, "撤销账号 区域观察员")
    click(page.locator("dialog.confirm"), "撤销账号")
    expect(accounts.locator("li.actor-row")).to_have_count(0)
    click(viewer, "刷新数据")
    expect(viewer.locator("input[name=password]")).to_be_visible()
    assert not errors, errors


if __name__ == "__main__":
    url, engine = sys.argv[1:]
    with sync_playwright() as p:
        instance = (p.chromium.launch(channel="chrome", headless=True) if engine == "chrome"
                    else getattr(p, engine).launch(headless=True))
        try:
            exercise(instance, url)
        finally:
            instance.close()

"""Exercise real local and paired quota operations with no system mutations."""

import os
import re
import sys
from pathlib import Path

from fleet import click, fits, login, switch
from playwright.sync_api import expect, sync_playwright


def exercise(browser, panel):
    assert panel.startswith("https://127.0.0.1:")
    context = browser.new_context(
        locale="zh-CN",
        reduced_motion="reduce",
        ignore_https_errors=True,
        viewport={"width": 1350, "height": 940},
    )
    page = context.new_page()
    errors = []
    page.on("pageerror", lambda err: errors.append(str(err)))
    login(page, panel, "test-panel")
    switch(page, "流量统计")
    card = page.locator(".traffic-content")
    quota = page.locator("dialog.quota-sheet")
    settings = page.locator("dialog.meter-sheet")
    doctor = page.locator("dialog.doctor-sheet")
    headers = {"Authorization": "Bearer test-panel"}
    axe = os.environ.get("REALMCTL_TEST_AXE")
    shots = os.environ.get("REALMCTL_METER_SHOTS")
    if axe:
        page.evaluate(Path(axe).read_text())

    def check(area, name):
        page.evaluate(
            "() => new Promise(f=>requestAnimationFrame(()=>requestAnimationFrame(f)))"
        )
        fits(page)
        assert not re.search(r"(false|undefined|null)", area.inner_text())
        if axe:
            issues = area.evaluate(
                """async el => (await axe.run(el, {runOnly:{type:"tag",values:["wcag2a","wcag2aa","wcag21aa"]}})).violations.map(v=>[v.id,v.nodes.slice(0,3).map(n=>[n.target,n.failureSummary])])"""
            )
            assert not issues, (name, issues)
        if shots:
            page.screenshot(path=str(Path(shots) / (name + ".png")))

    expect(card.get_by_label("统计服务器")).to_have_value("local")
    check(card, "traffic-initial")
    click(page, "计量设置")
    expect(settings.get_by_label("计量后端")).to_be_visible()
    settings.get_by_label("开启端口流量计量").check()
    settings.get_by_label("计量后端").select_option("iptables")
    settings.get_by_label("网卡范围").select_option("manual")
    check(settings, "traffic-devices")
    click(settings, "系统自检")
    expect(doctor.locator(".doctor-list")).to_contain_text("nftables")
    expect(doctor.locator(".disk-report")).to_contain_text("64.0 MiB")
    check(doctor, "traffic-doctor")
    page.keyboard.press("Escape")
    settings.get_by_label("网卡范围").select_option("all")
    click(settings, "保存设置")
    expect(settings).not_to_be_visible()
    cfg = context.request.get(panel + "/api/traffic", headers=headers).json()
    assert cfg["metering"] and cfg["policy"]["backend"] == "iptables"
    click(card, "按目标")
    card.locator("button.usage-row").filter(has_text="家庭 NAS").click()
    expect(card.get_by_label("统计范围")).to_have_value("target/10.0.0.11")
    card.get_by_label("计量口径").select_option("upstream")
    click(card, "按月")
    click(page, "添加配额")
    expect(quota.get_by_label("计量口径")).to_have_value("upstream")
    expect(quota.get_by_label("目标主机", exact=True)).to_have_value("10.0.0.11")
    quota.get_by_label("流量上限").fill("1.5")
    quota.get_by_label("每月重置日").fill("31")
    quota.get_by_label("预警比例", exact=False).fill("90")
    quota.get_by_label("达到上限时").select_option("pause")
    check(quota, "traffic-form")
    click(quota, "保存配额")
    click(page.locator("dialog.confirm"), "确认并保存")
    expect(quota).not_to_be_visible()
    expect(card.locator(".quota-row").first).to_contain_text("1.50 GiB")
    current = context.request.get(panel + "/api/traffic", headers=headers).json()
    item = current["policy"]["quotas"][0]
    assert (
        item["bytes"] == 1610612736
        and item["warn_percent"] == 90
        and item["action"] == "pause"
    )
    assert item["reset_day"] == 31 and item["scope"] == "target"
    card.locator("button.quota-row").first.click()
    expect(quota.get_by_label("流量上限")).to_be_visible()
    # A second authentic session changes the same policy while editing.
    changed = current["policy"]
    changed["quotas"][0]["action"] = "warn"
    result = context.request.put(
        panel + "/api/traffic",
        headers=headers,
        data={"metering": True, "revision": current["revision"], "policy": changed},
    )
    assert result.ok
    quota.get_by_label("达到上限时").select_option("warn")
    click(quota, "保存配额")
    expect(quota.get_by_role("alert")).to_contain_text("另一位管理者")
    click(quota, "重新读取")
    expect(quota.get_by_label("达到上限时")).to_have_value("warn")
    quota.get_by_label("流量上限").fill("15")
    quota.get_by_label("上限单位").select_option("GB")
    click(quota, "保存配额")
    expect(quota).not_to_be_visible()
    expect(card.locator("button.quota-row").first).to_contain_text("14.0 GiB")
    click(card, "按端口")
    card.locator("button.usage-row").filter(has_text="家庭相册").click()
    card.get_by_label("计量口径").select_option("client")
    click(page, "添加配额")
    expect(quota.get_by_label("监听端口", exact=True)).to_have_value("443")
    quota.get_by_label("统计方向").select_option("tx")
    quota.get_by_label("流量上限").fill("400")
    for width in [390, 320, 768, 1100]:
        page.set_viewport_size({"width": width, "height": 800})
        check(quota, "traffic-form-" + str(width))
    click(quota, "保存配额")
    expect(quota).not_to_be_visible()
    expect(card.locator(".quota-row")).to_have_count(2)
    for width in [320, 390, 768, 920, 1024, 1350]:
        page.set_viewport_size({"width": width, "height": 900})
        check(card, "traffic-" + str(width))
    card.locator("button.quota-row").filter(has_text="端口 443").click()
    click(quota, "移除配额")
    click(page.locator("dialog.confirm"), "移除配额")
    expect(card.locator(".quota-row")).to_have_count(1)
    server = card.get_by_label("统计服务器")
    server.select_option(label="东京中转")
    expect(page.get_by_role("button", name="计量设置")).to_have_count(0)
    click(page, "添加配额")
    expect(quota.get_by_label("计量口径")).to_have_value("host")
    quota.get_by_label("流量上限").fill("500")
    click(quota, "保存配额")
    expect(quota).not_to_be_visible()
    expect(card.locator(".quota-row").first).to_contain_text("500.0 GiB")
    remote = panel + "/api/peers/servers/" + server.input_value() + "/traffic"
    assert (
        context.request.get(remote, headers=headers).json()["policy"]["quotas"][0][
            "side"
        ]
        == "host"
    )
    local = context.request.get(panel + "/api/traffic", headers=headers).json()[
        "policy"
    ]["quotas"]
    assert len(local) == 1 and local[0]["bytes"] == 15000000000
    server.select_option(label="杭州边缘")
    expect(page.get_by_role("button", name="添加配额")).to_have_count(0)
    expect(page.get_by_role("button", name="计量设置")).to_have_count(0)
    assert not errors, errors
    context.close()


if __name__ == "__main__":
    url, engine = sys.argv[1:]
    with sync_playwright() as p:
        instance = (
            p.chromium.launch(channel="chrome", headless=True)
            if engine == "chrome"
            else getattr(p, engine).launch(headless=True)
        )
        try:
            exercise(instance, url)
        finally:
            instance.close()

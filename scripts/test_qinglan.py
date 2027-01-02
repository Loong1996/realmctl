#!/usr/bin/env python3
"""Qinglan Ferry on ephemeral TLS control and two real loopback nodes."""
import secrets
import socket

from playwright.sync_api import expect

from isolated_next import LOOP, eventually, port, roundtrip, run


def check(lab):
    page, loc = lab.page, lab.loc
    loads = []
    page.on("request", lambda req: loads.append(req.url.removeprefix(lab.origin)))
    page.on("console", lambda m: lab.errors.append(m.text) if "Content Security Policy" in m.text else None)

    def capture(tab, name, width, height):
        tab.set_viewport_size({"width": width, "height": height})
        tab.evaluate("() => document.fonts.ready.then(()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(()=>done(true)))))")
        overflow = tab.evaluate("""() => [...document.querySelectorAll(
            'html,.compact-header,.ql-lines,.ql-stats,#portal-content,.sheet-body,.sheet-foot,.biz-auth'
          )].filter(el=>el.clientWidth&&el.scrollWidth>el.clientWidth+1)
          .map(el=>[el.id||el.className,el.clientWidth,el.scrollWidth])""")
        assert not overflow, (name, width, overflow)
        if lab.out and lab.engine == "chromium":
            lab.out.mkdir(parents=True, exist_ok=True)
            tab.screenshot(path=lab.out / f"{name}-{width}.png", caret="initial")

    def layout(tab):
        expect(tab.locator("html")).to_have_attribute("data-theme-layout", "qinglan")
        eventually(lambda: "qinglan.png" in tab.locator("body").evaluate(
            "el=>getComputedStyle(el,'::before').backgroundImage"), "Qinglan background")
        assert tab.locator('link[data-theme-sheet=xboard]').count() == 0

    # A fresh installation uses Classic until Qinglan is published.
    page.goto(lab.origin + "/admin#themes", wait_until="networkidle")
    expect(loc("[data-theme-id=qinglan]")).to_be_visible()
    expect(loc("html[data-theme-layout]")).to_have_count(0)
    assert lab.call("themes")["default_theme"] == "classic"
    assert not lab.call("public/theme")
    assert not lab.call("themes")["active"]
    expect(loc("#theme-market .theme-current h2")).to_contain_text("经典")
    before = lab.call("themes")
    lab.button("theme-preview", "qinglan")
    expect(page.frame_locator("#theme-demo iframe").locator(".stage-grid")).to_be_visible()
    expect(loc("#theme-demo")).to_have_attribute("data-layout", "qinglan")
    page.keyboard.press("Escape")
    assert before == lab.call("themes")
    lab.button("theme-install", "qinglan")
    lab.button("theme-publish", "qinglan")
    expect(lab.field("layout")).to_have_value("qinglan")
    lab.submit()
    layout(page)
    expect(loc(".ql-appearance,.ql-mobile-theme")).to_have_count(0)
    capture(page, "market", 1440, 920)
    loc(".hub-tabs [data-id=features]").click()
    expect(loc("#ability-scope")).to_be_visible()
    expect(loc(".hub-tabs [data-id=features]")).to_have_attribute("aria-current", "page")
    for width, height in [(1440, 920), (390, 844), (320, 680)]:
        capture(page, "features", width, height)
        expect(loc(".hub-tabs button")).to_have_count(5)
        assert loc(".hub-tabs").evaluate("el=>el.scrollWidth<=el.clientWidth+1")
    page.set_viewport_size({"width": 1440, "height": 920})
    assert lab.call("public/theme")["layout"] == "qinglan"
    lab.visit("routes")
    expect(loc(".welcome-map .ql-icon")).to_have_count(4)
    capture(page, "welcome", 1440, 920)
    capture(page, "welcome", 390, 844)

    # These names are labels only. Both sockets and every target are loopback.
    edge, middle = port(), port()
    while middle == edge:
        middle = port()
    nodes = [dict(id="a", name="岭南入口", address=LOOP, bind=LOOP, pool=str(edge)),
             dict(id="b", name="云海中转", address=LOOP, bind=LOOP, pool=str(middle))]
    lab.call("management-traffic", {"revision": lab.call("management-traffic")["config"]["revision"],
                                    "action": "default", "policy": {"mode": "realtime"}})
    lab.commit(dict(nodes=nodes))
    for n in nodes:
        lab.node(n["id"])
    lab.ready()
    tpl = dict(id="crossing", name="山海相连", driver="native", protocol="both", allow=[LOOP],
               paths=[dict(entry="a", hops=["b"])], meter=True)
    target = lab.echo()
    routes = [dict(id="mist", name="岚山 · 回环线路", template_id="crossing", port=edge, target=target)]
    for i, label in enumerate(["江南 · 备用线", "岭南 · 备用线", "鹤影 · 测试线", "保存"]):
        routes.append(dict(id="spare"+str(i), name=label, template_id="crossing", disabled=True,
                           port=port(), target=target))
    routes[0]["destination_id"] = "harbor"
    lab.commit(dict(nodes=nodes, templates=[tpl], services=routes,
                    destinations=[dict(id="harbor", name="江畔落地", target=target)]))
    for proto in (socket.SOCK_STREAM, socket.SOCK_DGRAM):
        roundtrip((LOOP, edge), proto)
    eventually(lambda: any(u["service_id"] == "mist" and u["rx"] and u["tx"] for u in lab.call()["usage"] or []),
               "reported bytes", timeout=40)
    # A navigation to the same fragment may reuse the pre-enrollment shell.
    page.reload(wait_until="networkidle")
    layout(page)
    expect(loc(".ql-track,.ql-map,.ql-caption")).to_have_count(0)
    expect(loc(".ql-stats")).to_be_visible()
    expect(loc(".ql-overview")).to_have_css("background-color", "rgba(0, 0, 0, 0)")
    expect(loc("main")).not_to_contain_text("规划路径")
    expect(loc(".ql-lines tbody tr")).to_have_count(5)
    expect(loc(".ql-spark circle").first).to_be_attached()
    expect(loc(".ql-port .copy-port")).to_have_count(1)
    expect(loc(".ql-port .copy-port")).to_have_attribute("data-id", f"{LOOP}:{edge}")
    for width, height in [(1440, 920), (1024, 768), (804, 980), (390, 844), (320, 680)]:
        capture(page, "routes", width, height)
        gap = loc(".ql-stats").evaluate("e=>document.querySelector('.route-toolbar').getBoundingClientRect().top-e.getBoundingClientRect().bottom")
        assert 0 <= gap <= 28, (width, gap)
    loc(".ql-quick summary").click()
    expect(loc(".ql-quick [data-do=logout]")).to_be_visible()
    loc(".ql-quick summary").click()
    loc("#search").fill("备用")
    expect(loc(".ql-lines tbody tr")).to_have_count(2)
    expect(loc(".ql-track")).to_have_count(0)
    loc("#search").fill("")
    loc(".ql-lines [data-id=mist]").first.click()
    expect(loc(".station .ql-icon").first).to_be_visible()
    capture(page, "map", 390, 844)
    loc(".inspector [data-do=route-view][data-id=overview]").click()
    expect(loc(".ql-lines")).to_be_visible()
    page.set_viewport_size({"width": 1440, "height": 920})
    expect(loc("#rail-star-items")).to_be_visible()
    loc("#rail-routes").click()
    expect(loc("#rail-star-items")).to_be_hidden()
    expect(loc("#rail-routes-items")).to_be_visible()
    loc("#rail-routes").click()
    expect(loc("#rail-routes-items")).to_be_hidden()
    loc("#rail-routes").click()
    expect(loc("#rail-routes-items")).to_be_visible()
    page.emulate_media(color_scheme="dark")
    expect(loc("html")).to_have_attribute("data-dark", "true")
    capture(page, "dark", 1440, 920)
    page.evaluate("async () => (await import('/assets/i18n.js')).setLanguage('en')")
    expect(loc('.ql-lines [data-id="spare3"] bdi')).to_have_text("保存")
    capture(page, "english", 320, 680)
    page.evaluate("async () => (await import('/assets/i18n.js')).setLanguage('zh-CN')")

    client = lab.new_page()
    for path, field, label in (("/admin", "#login", "login"), ("/", "#portal-login", "portal-login")):
        client.goto(lab.origin + path, wait_until="networkidle")
        layout(client)
        expect(client.locator(field)).to_be_visible()
        for width, height in [(1440, 920), (390, 844), (320, 680)]:
            capture(client, label, width, height)
    credentials = dict(email="reader@example.test", password=secrets.token_urlsafe(24))
    lab.call("commerce/accounts", credentials)
    lab.call("portal/login", credentials, page=client)
    client.goto(lab.origin + "/", wait_until="networkidle")
    layout(client)
    capture(client, "portal", 1440, 920)
    capture(client, "portal", 390, 844)
    client.locator("#theme-menu").click()
    expect(client.locator("#portal-nav")).to_be_visible()
    client.keyboard.press("Escape")
    expect(client.locator("#portal-nav")).to_be_hidden()
    capture(client, "portal", 320, 680)
    client.close()

    staff = lab.new_page(390)
    reader = dict(username="mist-reader", password=secrets.token_urlsafe(24))
    lab.call("staff", dict(**reader, role="custom", permissions=["routes.read"], mfa=False))
    lab.call("login", reader, page=staff)
    staff.goto(lab.origin + "/admin#routes", wait_until="networkidle")
    expect(staff.locator(".ql-lines")).to_be_visible()
    expect(staff.locator(".ql-trend,.ql-bytes,.ql-mobile-theme,.ql-stats>span:nth-child(3)")).to_have_count(0)
    expect(staff.locator("[data-do=new-services]:visible,[data-do=batch]:visible")).to_have_count(0)
    capture(staff, "staff", 390, 844)
    staff.close()
    page.set_viewport_size({"width": 1440, "height": 920})
    loc(".side-panel [data-id=apps]").click()
    loc(".hub-tabs [data-id=themes]").click()
    lab.button("theme-reset")
    lab.submit()
    expect(loc("[data-theme-sheet=qinglan]")).to_have_count(0)
    expect(loc(".ql-appearance")).to_have_count(0)
    assert not lab.call("public/theme")
    lab.button("theme-uninstall", "qinglan")
    lab.submit()
    assert "qinglan" not in lab.call("themes")["installed"]
    print(lab.engine, "Qinglan: preview, publish, TCP/UDP, overview and topology, narrow screens, portal and reset passed")


if __name__ == "__main__":
    run(check, {"HOPAXIS_MIRROR_ONLY": "1"})

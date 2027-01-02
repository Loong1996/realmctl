#!/usr/bin/env python3
"""Assert first-paint behavior with delayed public themes and independently delayed CSS."""
from playwright.sync_api import expect

from isolated_next import run, port
from test_i18n import CSP, DASHBOARD


def slow_public_views(lab):
    """Wait for each first snapshot after the theme is already available."""
    page = lab.new_page(390)
    page.add_init_script("localStorage.setItem('hopaxis-language','en')")
    page.emulate_media(reduced_motion="no-preference", color_scheme="dark")
    for url, shell, path in (
        ("/monitor/sample", "monitor.html", "public/monitor/sample"),
        ("/home", "home.html", "public/home"),
        ("/pay", None, "pay"),
        ("/status", None, "public/status"),
        ("/portal", None, "portal/options"),
    ):
        held = []
        if shell:
            # No public site or monitoring endpoint is published by the test.
            page.route(lab.origin + url, lambda route: route.fulfill(
                path=DASHBOARD / shell, headers={"Content-Security-Policy": CSP}), times=1)
        page.route(lab.api + path, lambda route: held.append(route), times=1)
        with page.expect_request(lab.api + path):
            page.goto(lab.origin + url, wait_until="commit")
        loader = page.locator("#page-loader")
        expect(loader).to_be_visible()
        expect(loader).to_have_text("Loading…")
        assert loader.evaluate("el=>el.clientWidth<=innerWidth")
        if shell:
            held[0].fulfill(status=503, json={"error": "offline"})
        else:
            held[0].continue_()
        expect(page.locator("body")).to_be_visible()
        expect(loader).to_have_count(0)
        assert page.evaluate("document.body.innerText.trim().length>0")


def exercise(lab):
    theme = lab.api + "public/theme"
    css = lab.origin + "/assets/"
    # A real authenticated page, then an independent anonymous document.
    app, guest = lab.page, lab.new_page()
    errors = []
    for page in (app, guest):
        page.emulate_media(color_scheme="light")
        page.on("console", lambda m: errors.append(m.text) if "Content Security Policy" in m.text else None)
        page.add_init_script("""(() => {
            localStorage.setItem('hopaxis-theme','dark')
            window.framesSeen = []
            function frame() {
                const root = document.documentElement, body = document.body
                if (body && window.framesSeen.length < 200 && [...body.children].some(el =>
                    el.id !== 'page-loader' && el.getClientRects().length && getComputedStyle(el).visibility !== 'hidden')) {
                    const layout = root.dataset.themeLayout
                    const layer = document.querySelector('.console,.login-shell,.portal-shell,#portal-login,.sb-public,.pay-portal')
                    window.framesSeen.push({
                        surface: layer?.className || layer?.id || '', dark: root.dataset.dark, layout,
                        base:getComputedStyle(root).getPropertyValue('--base').trim(),
                        sheets:[...document.querySelectorAll('link[data-theme-sheet]')].filter(l=>l.sheet).map(l=>l.dataset.themeSheet)
                    })
                }
                requestAnimationFrame(frame)
            }
            requestAnimationFrame(frame)
        })()""")

    def settle(page):
        page.evaluate("() => new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(()=>done(true))))")

    def hidden(page):
        settle(page)
        assert page.evaluate("document.documentElement.dataset.dark") == "true"
        assert page.evaluate("""[...document.body.children].every(el =>
            el.id === 'page-loader' || getComputedStyle(el).display === 'none')""")
        assert page.evaluate("getComputedStyle(document.body,'::before').display") == "none"
        expect(page.locator("#page-loader #ha-swallow")).to_be_visible()
        expect(page.locator("#page-loader")).to_have_text("正在加载…")
        assert not page.evaluate("window.framesSeen"), page.evaluate("window.framesSeen.slice(0,3)")

    def slow(page, url, layout, selector, reload=False):
        requested, held_theme, held_css = [], [], []
        def record(req):
            if req.url == theme:
                requested.append(req)
        page.on("request", record)
        page.route(theme, lambda route: held_theme.append(route), times=1)
        sheet = css + layout + ".css"
        page.route(sheet, lambda route: held_css.append(route), times=1)
        with page.expect_request(theme):
            if reload:
                page.reload(wait_until="commit")
            else:
                page.goto(lab.origin + url, wait_until="commit")
        page.wait_for_selector(selector, state="attached")
        hidden(page)
        with page.expect_request(sheet):
            held_theme[0].fulfill(json=dict(layout=layout, light="#10574a", dark="#96ffed", brand="Theme test",
                                              design={"template": {"console": "wide"}}))
        hidden(page)
        held_css[0].continue_()
        expect(page.locator(selector)).to_be_visible()
        expect(page.locator("#page-loader")).to_have_count(0)
        settle(page)
        frames = page.evaluate("window.framesSeen")
        assert frames and all(f.get("layout") == layout and f.get("dark") == "true"
                              and {layout, "theme-surface"} <= set(f["sheets"]) for f in frames), frames[:4]
        assert len(requested) == 1, requested
        page.remove_listener("request", record)
        if selector == "#login":
            expect(page.locator("#password")).to_be_focused()

    slow(app, "/admin#routes", "xboard", ".console")
    slow(app, "/admin#routes", "qinglan", ".console", reload=True)
    slow(guest, "/admin", "xboard", "#login")
    slow(guest, "/portal", "qinglan", "#portal-login")
    slow(guest, "/status", "xboard", ".sb-public")

    # Built-in Qinglan uses a smaller sheet for sign-in. A slow auth check
    # can reveal that sheet before it is time to request the full console.
    held_state, held_sheet = [], []
    app.route(theme, lambda r: r.fulfill(headers={"X-HopAxis-Default-Theme": "qinglan"}, json={}), times=1)
    app.route(lab.api + "state", lambda r: held_state.append(r), times=1)
    app.route(css + "qinglan.css", lambda r: held_sheet.append(r), times=1)
    with app.expect_request(lab.api + "state"):
        app.reload(wait_until="commit")
    mark = app.locator("#page-loader svg")
    expect(mark).to_be_visible()
    # The fixture requests reduced motion. Enabling motion banks just the
    # swallow, without turning or displacing the app icon's frame.
    assert mark.evaluate("svg=>svg.animationsPaused() && svg.getCurrentTime()===0")
    assert mark.evaluate("""svg=>{
        const bird=svg.querySelector('#ha-swallow')
        const poses=bird.querySelector('animate').getAttribute('values').split(';').map(p=>p.trim())
        // The river is the trailing edge of the bird itself. The closing
        // pose must match the opening logo, including every control point.
        const commands=p=>p.replace(/[^A-Z]/g,'')
        return poses[0]===bird.getAttribute('d') && poses.at(-1)===poses[0] &&
            poses.every(p=>commands(p)===commands(poses[0]) && commands(p).split('M').length===2)
    }""")
    app.emulate_media(reduced_motion="no-preference")
    assert mark.evaluate("""async svg=>{
        const bird=svg.querySelector('#ha-swallow'), tile=svg.querySelector('rect')
        const pose=node=>node.getScreenCTM().b
        const initial=pose(bird), frame=pose(tile), length=bird.getTotalLength()
        await new Promise(done=>setTimeout(done,380))
        return !svg.animationsPaused() && Math.abs(initial-pose(bird))>.05 && frame===pose(tile)
          && Math.abs(length-bird.getTotalLength())>1
    }""")
    app.emulate_media(reduced_motion="reduce")
    settle(app)
    assert mark.evaluate("svg=>svg.animationsPaused() && svg.getCurrentTime()===0")
    expect(app.locator("html")).to_have_attribute("data-theme-layout", "qinglan")
    with app.expect_request(css + "qinglan.css"):
        held_state[0].continue_()
    settle(app)
    assert not app.locator(".console").is_visible(), app.evaluate("window.framesSeen.slice(-2)")
    held_sheet[0].continue_()
    expect(app.locator(".console")).to_be_visible()
    expect(app.locator("#page-loader")).to_have_count(0)
    settle(app)
    assert app.evaluate("framesSeen.filter(f=>f.surface.includes('console')).every(f=>f.sheets.includes('qinglan'))")

    # A failed stylesheet or a stalled API must never make sign-in unusable.
    guest.route(theme, lambda r: r.fulfill(json=dict(layout="xboard", brand="Test", light="#10574a", dark="#96ffed")), times=1)
    guest.route(css + "xboard.css", lambda r: r.abort(), times=1)
    guest.goto(lab.origin + "/admin", wait_until="domcontentloaded")
    expect(guest.locator("#password")).to_be_focused()
    stalled = []
    guest.route(theme, lambda r: stalled.append(r), times=1)
    guest.reload(wait_until="domcontentloaded")
    expect(guest.locator("#password")).to_be_visible(timeout=5400)
    expect(guest.locator("#password")).to_be_focused()
    stalled[0].abort()
    # Nested React views must become visible too. WebKit can otherwise
    # retain inherited visibility even after the outer console is revealed.
    lab.commit({"nodes": [{"id": "edge", "name": "本机", "address":"127.0.0.1",
                           "bind":"127.0.0.1", "pool":str(port())}]})
    app.set_viewport_size({"width": 1100, "height": 530})
    app.goto(lab.origin + "/admin?cold=1#observe", wait_until="networkidle")
    expect(app.locator("[data-observe=node]")).to_be_visible()
    app.reload(wait_until="networkidle")
    expect(app.locator("[data-observe=node]")).to_be_visible()
    app.goto(lab.origin + "/admin?cold=2#external-services", wait_until="networkidle")
    expect(app.locator(".sidebar [data-id=external-services]")).to_be_in_viewport()
    # The login handoff mounts the rail while the loader is still active.
    # Keep page error collection enabled through the first visible layout.
    sign_in = lab.new_page(1360)
    sign_in.set_viewport_size({"width": 1360, "height": 820})
    sign_in.goto(lab.origin + "/admin#themes", wait_until="networkidle")
    sign_in.locator("#password").fill(lab.secret)
    sign_in.locator("#login [type=submit]").click()
    expect(sign_in.locator("#theme-market article").first).to_be_visible()
    settle(sign_in)
    expect(sign_in.locator(".nav-scroll")).to_be_visible()
    slow_public_views(lab)
    assert not errors, errors
    lab.evidence("theme-start", dict(reload=True, delayed_css=True, implicit=True, bounded_fallback=True,
                                     swallow=True, reduced_motion=True))


if __name__ == "__main__":
    run(exercise)

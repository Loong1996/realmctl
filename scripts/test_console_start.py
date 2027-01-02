#!/usr/bin/env python3
"""Measure sign-in and first console render against disposable loopback controllers."""
import argparse
from collections import Counter
import contextlib
import hashlib
import json
import os
from pathlib import Path
import secrets
import sys
import tempfile

from playwright.sync_api import expect, sync_playwright

from test_idle_resources import Case
from test_ui import launch


OUT = Path(__file__).resolve().parents[1] / "bin/next/test-41"
STATE = "/api/v2/state"
LOGIN = "/api/v2/login"
THEME = "/api/v2/public/theme"
ENTRY = "/assets/console.js"
EARLY = {"/admin", STATE, THEME, LOGIN} | {"/assets/" + name for name in (
    "app.js", "react.js", "react-root.js", "react-dom.js", "ui.js", "state.js", "sheet.js",
    "qinglan-start.css", "qinglan-mist.svg", "qinglan.svg",
    "console-preferences.js", "console-login-en.js", "i18n-labels.js", "theme-library.js",
    "theme-start.js", "theme-runtime.js", "logo.svg", "style.css", "mobile.css", "modules.css", "i18n.css", "themes.css",
)}


def measure(requests, origin):
    # A compressed response's HTTP Content-Length is the encoded representation.
    # request.sizes() may also count framing and headers, differently by engine.
    stats = Counter(requests=len(requests))
    for req in requests:
        path = req.url.removeprefix(origin)
        res = req.response()
        assert res.ok or (path == STATE and res.status == 401) or (path == THEME and res.status == 404), path
        size = len(res.body())
        stats["decoded_B"] += size
        if path.endswith(".js"):
            stats["js_B"] += size
        if path.endswith(".css"):
            stats["css_B"] += size
        if path.endswith(".svg"):
            stats["svg_requests"] += 1
        encoding = res.headers.get("content-encoding")
        if encoding:
            assert encoding == "gzip" and not path.startswith("/api/"), (path, encoding)
            stats["gzip_requests"] += 1
            size = int(res.headers["content-length"])
        stats["encoded_B"] += size
        if not path.startswith("/api/"):
            assert res.headers["cache-control"] == "no-store"
    return stats


class Visit:
    def __init__(self, page, case, baseline=False):
        self.page, self.case = page, case
        self.loc = page.locator
        self.completed, self.errors, self.started = [], [], []
        self.ready = False
        self.injected = None
        page.set_default_timeout(12000)

        def route_local(route):
            request = route.request
            path = request.url.removeprefix(case.origin)
            if request.url.startswith(case.origin + "/") and (
                    request.method == "GET" or request.method == "POST" and path in (LOGIN, "/api/v2/logout")):
                return route.continue_()
            self.errors.append(("blocked", request.method, path))
            route.abort()

        def start(req):
            path = req.url.removeprefix(case.origin)
            if path == ("/" if baseline else "/admin"):
                self.ready = False
            if not baseline and not self.ready and path not in EARLY:
                self.errors.append(("before successful state", path))
            self.started.append(path)

        def received(res):
            if res.url == case.origin + STATE and res.ok:
                self.ready = True

        page.context.route("**/*", route_local)
        page.on("request", start)
        page.on("response", received)
        page.on("requestfinished", lambda req: self.completed.append(req))
        page.on("pageerror", lambda exc: self.errors.append(str(exc)))
        page.on("requestfailed", lambda req: self.errors.append((req.url, req.failure))
                if req != self.injected else None)

    def submit(self, password):
        self.loc("#password").fill(password)
        self.loc("#login [type=submit]").click()
        expect(self.loc("body.busy")).to_have_count(0, timeout=12000)

    def cold(self, baseline):
        self.page.goto(self.case.origin + ("/" if baseline else "/admin"), wait_until="networkidle")
        expect(self.loc("#password")).to_be_focused()
        expect(self.loc(".portal-login")).to_have_count(int(self.case.name.startswith("full")))
        self.loc("#login img").evaluate("img=>img.decode()")
        styles = self.page.evaluate("""() => [...document.querySelectorAll(
            'link[rel=stylesheet],template[data-console]'
        )].flatMap(el => el.content ? [...el.content.querySelectorAll('link')].map(link =>
            link.getAttribute('href')) : [el.getAttribute('href')])""")
        home = len(self.completed)
        assert len(self.started) == home and {STATE, THEME, "/assets/app.js"} <= set(self.started)
        self.submit(self.case.password)
        expect(self.loc(".console main h1")).to_be_visible(timeout=12000)
        # networkidle may still refer to the earlier anonymous document.
        # The full artwork and setup status begin after its event fired.
        self.page.wait_for_load_state("networkidle")
        if not baseline:
            for path in ("/api/v2/setup/status",):
                url = self.case.origin + path
                if not any(req.url == url for req in self.completed):
                    self.page.wait_for_event("requestfinished", predicate=lambda req: req.url == url)
        assert not self.errors, self.errors
        assert len(self.started) == len(self.completed), Counter(self.started)-Counter(req.url.removeprefix(self.case.origin) for req in self.completed)
        loaded = self.page.evaluate("() => [...document.styleSheets].map(s=>new URL(s.href).pathname)")
        if not baseline:
            assert not any(path.startswith("/assets/qinglan") for path in self.started)
        assert styles == loaded, (styles, loaded)
        later = self.started[home:]
        # The setup-capable console reads the wizard status once after state.
        expected = [LOGIN, STATE] if baseline else [LOGIN, STATE, "/api/v2/setup/status"]
        assert [path for path in later if path.startswith("/api/")] == expected, later
        if not baseline:
            assert self.ready and {ENTRY, "/assets/react-dom.js", "/assets/renderer.js",
                                   "/assets/staff-scope.css"} <= set(later)
            # Internal modules may be coalesced into common ES chunks. No
            # authenticated chunk may be fetched before successful /state.
            chunks = [path for path in later if path.startswith("/assets/view-")]
            if chunks:
                assert len(later) <= 115, len(later)
            else:
                assert {"/assets/modules.js", "/assets/i18n-en.js", "/assets/land.js"} <= set(later)
        home_stats = measure(self.completed[:home], self.case.origin)
        login_stats = measure(self.completed[home:], self.case.origin)
        if not baseline:
            assert "/assets/react-dom.js" not in self.started[:home]
            assert "/assets/react-dom.js" in later
            assert home_stats["requests"] <= 25 and home_stats["decoded_B"] < 160000, home_stats
        return dict(home=home_stats, login=login_stats, total=home_stats + login_stats)

    def post(self, path, **payload):
        res = self.page.request.post(self.case.origin + "/api/v2/" + path, data=payload, max_redirects=0)
        assert res.ok, (path, res.status)
        return res.json()

    def keyboard(self, engine):
        # One disabled route, no node process, service listeners or external hosts.
        catalog = dict(nodes=[dict(id="a", name="设置", address="127.0.0.1", pool="21000-21002")],
                       templates=[dict(id="t", name="登录", driver="native", protocol="tcp", paths=[dict(entry="a")],
                                       allow=["127.0.0.1"])],
                       services=[dict(id="s", name="保存", template_id="t", target="127.0.0.1:443", disabled=True)])
        draft = self.post("plans", revision=0, catalog=catalog)
        assert self.post("plans/" + draft["id"] + "/apply")["job"]["status"] == "succeeded"
        self.page.evaluate("location.hash='traffic'")
        self.page.reload(wait_until="networkidle")
        expect(self.loc(".traffic")).to_be_visible()
        for action, value in (("period", "week"), ("scope", "entry")):
            target = self.loc(f'[data-do="{action}"][data-id="{value}"]')
            target.press("Enter")
            expect(target).to_have_attribute("aria-pressed", "true")
            expect(target).to_be_focused()
        node, service = self.loc("[data-filter=nodeFilter]"), self.loc("[data-filter=serviceFilter]")
        node.focus()
        node.select_option("a")
        expect(node).to_be_focused()
        self.page.keyboard.press("Alt+Tab" if engine == "webkit" and sys.platform == "darwin" else "Tab")
        expect(service).to_be_focused()
        service.select_option("s")
        expect(service).to_be_focused()
        self.page.evaluate("async () => (await import('/assets/i18n.js')).setLanguage('en')")
        expect(node.locator("option:checked")).to_have_text("设置")
        expect(service.locator("option:checked")).to_have_text("保存")
        expect(service).to_be_focused()
        host = self.loc("[data-do=scope][data-id=host]")
        host.click()
        expect(host).to_be_focused()
        expect(service).to_have_count(0)
        prior = host.element_handle()
        before = self.page.evaluate("async () => (await import('/assets/state.js')).ui.updated")
        poll = self.page.wait_for_event("response", predicate=lambda r: r.url == self.case.origin + STATE,
                                        timeout=20000)
        assert poll.ok
        # Wait for the response to be rendered, then verify the same control retained focus.
        self.page.wait_for_function("async last => (await import('/assets/state.js')).ui.updated > last", arg=before)
        assert prior.evaluate("el => el.isConnected && el === document.activeElement")
        expect(host).to_be_focused()
        assert not self.errors, self.errors

    def mobile(self):
        page, loc = self.page, self.loc
        page.goto(self.case.origin + "/admin#traffic", wait_until="networkidle")
        loc("#password").fill("temporary")
        loc(".login-theme [data-language]").click()
        dialog = loc("#language-picker")
        dialog.locator("[name=language][value=en]").check()
        dialog.locator("[name=theme][value=dark]").check()
        dialog.locator("[name=brand]").fill("Local Lab")
        dialog.locator("[type=submit]").click()
        expect(page).to_have_title("Sign in Local Lab")
        expect(loc("#password")).to_have_value("temporary")
        expect(loc("html")).to_have_attribute("data-dark", "true")
        expect(loc("#password")).to_have_attribute("placeholder", "Enter your admin password")
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth + 1")
        self.submit(secrets.token_urlsafe(24))
        expect(loc("#login-error")).to_be_visible()
        assert not self.ready and ENTRY not in self.started

        # Even a valid login must not start an application if /state failed.
        page.route(self.case.origin + STATE,
                   lambda r: r.fulfill(status=503, json={"error": "local test"}), times=1)
        self.submit(self.case.password)
        expect(loc("#login-error")).to_have_text("local test")
        expect(loc("#password")).to_have_value("")
        assert not self.ready and ENTRY not in self.started

        # A failed lazy import leaves an authenticated session. Reload to recover
        # without another password submission, retaining the original deep link.
        def fail_module(route):
            self.injected = route.request
            route.fulfill(status=503, body="")

        page.route(self.case.origin + ENTRY, fail_module, times=1)
        page.reload(wait_until="networkidle")
        expect(loc("[data-do=reload]")).to_be_focused()
        expect(loc("[data-do=reload]")).to_have_text("Reload")
        expect(loc(".console, #password")).to_have_count(0)
        loc("[data-do=reload]").click()
        expect(loc(".traffic")).to_be_visible(timeout=12000)
        expect(loc("html")).to_have_attribute("lang", "en")
        expect(loc("html")).to_have_attribute("data-dark", "true")
        assert self.started.count(LOGIN) == 2
        page.wait_for_load_state("networkidle")

        # Hold the staff restrictions sheet to check both the render barrier
        # and invalidation of the in-flight response on session expiry.
        held = []
        path = self.case.origin + "/assets/staff-scope.css"
        page.route(path, lambda route: held.append(route), times=1)
        with page.expect_request(path):
            page.reload(wait_until="commit")
        page.wait_for_function("document.querySelector('link[href*=staff-scope]') !== null")
        expect(loc(".console")).to_have_count(0)
        self.post("logout")
        page.evaluate("window.dispatchEvent(new Event('session-expired'))")
        held[0].continue_()
        page.wait_for_load_state("networkidle")
        expect(loc("#login")).to_be_visible()
        expect(loc(".console")).to_have_count(0)
        expect(loc("#password")).to_have_value("")
        self.submit(self.case.password)
        expect(loc(".traffic")).to_be_visible()
        assert not self.errors, self.errors


def exercise(binary, browser, engine, profile, baseline):
    with contextlib.ExitStack() as stack:
        root = Path(stack.enter_context(tempfile.TemporaryDirectory(dir=OUT)))
        case = Case(stack, root, binary, profile, False)
        options = dict(locale="zh-CN", color_scheme="light", reduced_motion="reduce",
                       service_workers="block", ignore_https_errors=True)
        page = stack.enter_context(contextlib.closing(browser.new_page(**options)))
        visit = Visit(page, case, baseline)
        stats = visit.cold(baseline)
        print(json.dumps(dict(engine=engine, version=browser.version, profile=profile, baseline=baseline,
                              sha256=hashlib.sha256(binary.read_bytes()).hexdigest()[:12], **stats)), flush=True)
        if not baseline and profile == "full":
            visit.keyboard(engine)
            mobile = stack.enter_context(contextlib.closing(browser.new_page(
                **options, is_mobile=True, has_touch=True, viewport={"width": 320, "height": 700})))
            Visit(mobile, case).mobile()
            print(json.dumps(dict(engine=engine, keyboard=True, poll=True, mobile=True, recovery=True)), flush=True)
        case.check()
        return stats


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--baseline", type=Path, help="Optional local executable from before the split")
    parser.add_argument("--browser", choices=("chromium", "webkit", "both"), default="both")
    args = parser.parse_args()
    OUT.mkdir(parents=True, exist_ok=True)
    os.environ["TMPDIR"] = str(OUT)
    with sync_playwright() as pw:
        for engine in (("chromium", "webkit") if args.browser == "both" else (args.browser,)):
            with contextlib.closing(launch(pw, engine)) as browser:
                for profile in ("light", "full"):
                    if args.baseline:
                        before = exercise(args.baseline.resolve(strict=True), browser, engine, profile, True)
                    after = exercise(args.binary.resolve(strict=True), browser, engine, profile, False)
                    if args.baseline:
                        for key in ("requests", "decoded_B", "encoded_B"):
                            assert after["home"][key] < before["home"][key], (profile, key)


if __name__ == "__main__":
    main()

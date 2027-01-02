#!/usr/bin/env python3
"""New-installation and returning-admin browser checks. Uses loopback and a temporary data directory."""

import argparse
import contextlib
from pathlib import Path
import secrets
import socket
import tempfile
import time

from playwright.sync_api import expect, sync_playwright

from test_ui import launch, running, spare_port


def exercise(binary, engine, out, factor=False, profile="light"):
    with contextlib.ExitStack() as stack:
        directory = Path(stack.enter_context(tempfile.TemporaryDirectory(prefix="hopaxis-setup-")))
        initial, final = secrets.token_urlsafe(23), secrets.token_urlsafe(23)
        secret = directory / "initial"
        secret.write_text(initial)
        secret.chmod(0o600)
        port = spare_port(socket.AF_INET)
        tcp = spare_port(socket.AF_INET)
        while tcp == port:
            tcp = spare_port(socket.AF_INET)
        host = f"127.0.0.1:{port}"
        origin = "https://" + host
        proc = stack.enter_context(
            running(
                binary,
                [
                    "controller",
                    "--listen",
                    host,
                    "--data",
                    directory / "data",
                    "--password-file",
                    secret,
                    "--profile",
                    profile,
                ],
            )
        )
        pw = stack.enter_context(sync_playwright())
        browser = stack.enter_context(launch(pw, engine))
        page = browser.new_page(
            ignore_https_errors=True, locale="zh-CN", reduced_motion="reduce", service_workers="block",
            **({"user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/140.0.0.0 Safari/537.36",
                "device_scale_factor":2} if factor else {})
        )
        page.set_default_timeout(8500)
        errors = []
        page.route(
            "**/*",
            lambda route: route.continue_()
            if route.request.url.startswith(origin + "/")
            else route.abort(),
        )
        page.on("pageerror", lambda exc: errors.append(exc.stack or str(exc)))
        loc = page.locator
        api = origin + "/api/v2/"

        def ready():
            deadline = time.monotonic() + 12
            while time.monotonic() < deadline:
                assert proc.poll() is None
                try:
                    if page.request.get(origin + "/healthz", timeout=1000).ok:
                        return
                except Exception:
                    pass
                time.sleep(0.1)
            raise AssertionError("controller not ready")

        def login(password):
            loc("#password").fill(password)
            loc("#login [type=submit]").click()

        def step(n):
            expect(loc(f".ps-guide li:nth-child({n})")).to_have_attribute("aria-current", "step")
            expect(loc(".console")).to_have_count(0)
            if profile == "full" and n > 1:
                expect(loc(".ps-actions [type=button]")).to_have_text("Back")
            assert not errors, errors
            for width, height in [(1280, 840), (360, 780)]:
                page.set_viewport_size({"width": width, "height": height})
                page.evaluate(
                    "() => new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done)))"
                )
                assert page.evaluate("() => document.documentElement.scrollWidth<=innerWidth"), (
                    n,
                    width,
                )
                if out:
                    out.mkdir(parents=True, exist_ok=True)
                    page.screenshot(
                        path=out / f"{engine}-{n}-{width}.png", full_page=True, animations="disabled"
                    )

        def next_step():
            loc(".ps-form [type=submit]").click()

        ready()
        page.goto(origin + "/admin#plugins", wait_until="networkidle")
        if profile == "full":
            # The same origin may still have a previous installation's preferences.
            page.evaluate("""() => {
                localStorage.setItem('hopaxis-language', 'zh-CN')
                localStorage.setItem('hopaxis-setup-controller', 'previous-installation')
            }""")
            page.reload(wait_until="networkidle")
        login(initial)
        expect(loc(".ps-source h1")).to_have_text("Choose how to start")
        expect(loc('.ps-language [value="en"]')).to_have_attribute("aria-pressed", "true")
        expect(loc("#setup-db")).to_have_value("sqlite")
        expect(loc(".ps-source [value=import]")).to_be_enabled()
        if out:
            out.mkdir(parents=True, exist_ok=True)
        for lang in (("zh-CN", "en") if profile == "light" else ()):
            loc(f'.ps-language [value="{lang}"]').click()
            if lang == "zh-CN":
                page.reload(wait_until="networkidle")
                expect(loc(".ps-source h1")).to_have_text("选择安装方式")
            for width in (375, 1280):
                page.set_viewport_size(dict(width=width, height=840))
                assert page.evaluate("document.documentElement.scrollWidth<=innerWidth")
                if out:
                    page.screenshot(path=out / f"{engine}-source-{lang}-{width}.png", full_page=True, animations="disabled")
        loc(".ps-source [type=submit]").click()
        step(1)
        assert page.request.get(api + "setup/status").json()["draft"]["selection"]["enabled"] == ["observe"]
        assert page.request.get(api + "audit").status == 428
        assert page.request.post(api + "keys", data={"name": "probe", "scope": "read"}).status == 428
        expect(loc('.ps-language [value="en"]')).to_have_attribute("aria-pressed", "true")
        expect(loc("#setup-title")).to_have_text("Welcome to HopAxis")
        if out:
            page.set_viewport_size({"width": 1280, "height": 840})
            page.screenshot(path=out / f"{engine}-english.png", animations="disabled")
        language = "zh-CN" if profile == "light" else "en"
        if language == "zh-CN":
            loc('.ps-language [value="zh-CN"]').click()
            expect(loc("#setup-title")).to_have_text("欢迎使用 HopAxis")
        page.reload(wait_until="networkidle")
        step(1)
        expect(loc(f'.ps-language [value="{language}"]')).to_have_attribute("aria-pressed", "true")
        assert loc(".ps-swatches button").count()==7
        loc(".ps-swatches button").nth(2).click()
        expect(loc(".ps-swatches button").nth(2)).to_have_attribute("aria-pressed","true")
        if factor:
            expect(loc(".ps-scaling")).to_be_visible()
            loc(".ps-scaling button").last.click()
            assert page.evaluate("localStorage.getItem('hopaxis-windows-fit')")=="off"
            loc(".ps-scaling button").first.click()
        loc(".ps-choice").nth(1).click()
        next_step()
        step(2)
        loc(".ps-body [name=new_password]").fill("too-short")
        loc(".ps-body [name=repeat]").fill("too-short")
        next_step()
        expect(loc(".ps-form [role=alert]")).to_be_visible()
        loc(".ps-body [name=new_password]").fill(final)
        loc(".ps-body [name=repeat]").fill(final)
        if factor:
            from test_admin_factor import totp
            loc(".ps-factor button").first.click()
            expect(loc(".ps-pair svg")).to_be_visible()
            expect(loc(".ps-actions [type=submit]")).to_be_disabled()
            assert not loc(".ps-body [name=password],.ps-body [name=confirm]").count()
            loc(".ps-pair input").fill(totp(loc(".ps-pair code").text_content()))
            expect(loc(".ps-factor textarea")).to_be_visible()
            codes=loc(".ps-factor textarea").input_value().splitlines()
            assert len(codes)==8
        next_step()
        step(3)
        loc("[name=site_name]").fill("HopAxis QA")
        loc("[name=time_zone]").select_option("Asia/Shanghai")
        next_step()
        step(4)
        assert not loc("[name=tcpEnabled]").is_checked()
        loc("[name=tcpEnabled]").check()
        expect(loc("[name=tcpIP]")).to_have_value("0.0.0.0")
        expect(loc("[name=tcpPort]")).to_have_value(str(port + 1))
        loc("[name=tcpIP]").fill("127.0.0.1")
        loc("[name=tcpPort]").fill(str(tcp))
        assert not loc(".ps-body [name=password],.ps-body [name=confirm]").count()
        next_step()
        step(5)
        selected = loc('.ps-choice[aria-pressed="true"] strong')
        scenario = "个人自用" if language == "zh-CN" else "Personal use"
        expect(selected).to_have_text(scenario)
        if language == "en":
            expect(loc(".ps-body")).to_contain_text("Will enable Link monitoring")
        assert not page.request.get(api + "security/listeners").json()["tcp"]["active"]
        expected = {"observe"}
        expect(loc(".ps-use-cases .ps-choice")).to_have_count(2)
        expect(loc(".ps-use-cases")).to_contain_text("IX")
        expect(loc(".ps-body [role=switch]")).to_have_count(0)
        # App customization is independent from the intended use.
        loc(".ps-apps summary").click()
        loc(".ps-apps .actions button").first.click()
        expect(loc(".ps-apps :checked")).to_have_count(13)
        loc(".ps-apps [value=commerce]").uncheck()
        expect(loc(".ps-apps [value=payments]")).not_to_be_checked()
        loc(".ps-apps [value=payments]").check()
        expect(loc(".ps-apps [value=commerce]")).to_be_checked()
        loc(".ps-apps .actions button").last.click()
        expect(loc(".ps-apps :checked")).to_have_count(1)
        loc(".ps-choice").nth(1).click()
        expect(loc(".ps-apps :checked")).to_have_count(6)
        expect(loc(".ps-apps [value=payments]")).not_to_be_checked()
        loc(".ps-choice").first.click()
        expect(selected).to_have_text(scenario)
        expect(loc(".ps-apps :checked")).to_have_count(1)
        purpose = "personal"
        if profile == "light":
            expected.update(["dns", "notifications"])
            loc(".ps-apps [value=dns]").check()
            loc(".ps-apps [value=notifications]").check()
            loc(".ps-choice").nth(1).click()
            loc(".ps-choice").first.click()
            expect(loc(".ps-apps :checked")).to_have_count(3)
            # Going all the way back to the source screen must preserve the
            # user's choices, including the still-unapplied listener.
            for n in range(4, 0, -1):
                loc(".ps-actions [type=button]").click()
                expect(loc(f".ps-guide li:nth-child({n})")).to_have_attribute("aria-current", "step")
            loc(".ps-actions .plain").click()
            expect(loc(".ps-source h1")).to_have_text("选择安装方式")
            loc(".ps-source [type=submit]").click()
            expect(loc("#setup-title")).to_have_text("欢迎使用 HopAxis")
            next_step()
            loc(".ps-body [name=new_password]").fill(final)
            loc(".ps-body [name=repeat]").fill(final)
            next_step()
            expect(loc("[name=site_name]")).to_have_value("HopAxis QA")
            next_step()
            expect(loc("[name=tcpPort]")).to_have_value(str(tcp))
            next_step()
            expect(selected).to_have_text(scenario)
            expect(loc(".ps-apps :checked")).to_have_count(3)
        elif not factor:
            purpose = "business"
            scenario = "Business"
            expected.update(["commerce", "accounting", "tickets", "bulletins", "notifications"])
            loc(".ps-choice").nth(1).click()
        next_step()
        step(6)
        cfg = page.request.get(api + "setup/status").json()
        assert cfg["draft"]["step"] == 6 and cfg["draft"]["selection"]["name"] == "HopAxis QA"
        assert set(cfg["draft"]["selection"]["enabled"]) == expected
        assert cfg["draft"]["selection"]["use_case"] == purpose
        assert initial not in str(cfg) and final not in str(cfg)
        page.goto(origin + "/admin#settings", wait_until="networkidle")
        page.reload(wait_until="networkidle")
        step(6)
        expect(loc(".ps-body [name=new_password]")).to_have_value("")
        loc(".ps-body [name=new_password]").fill(final)
        loc(".ps-body [name=repeat]").fill(final)
        assert not loc(".ps-body [name=password],.ps-body [name=confirm]").count()
        next_step()
        expect(loc("#login")).to_be_visible()
        ready()
        assert page.request.post(api + "login", data={"password": initial}).status == 401
        page.reload(wait_until="networkidle")
        login(final)
        if factor:
            loc("#admin-otp").fill(codes[0])
            loc("#login [type=submit]").click()
        expect(loc(".console main h1")).to_be_visible()
        cfg = page.request.get(api + "apps").json()
        assert {k for k, v in cfg["status"].items() if v == "enabled"} == expected, cfg["status"]
        assert cfg["menu"]["use_case"] == purpose
        assert page.request.get(api + "state").json()["menu"]["use_case"] == purpose
        page.set_viewport_size({"width": 1280, "height": 800})
        expect(loc("#rail-star")).to_have_attribute("aria-expanded", "true")
        ids = loc("#rail-star-items button").evaluate_all("els => els.map(e => e.dataset.id)")
        assert ids == ["routes","templates","resources","traffic","activity","jobs"] + (
            ["groups","ports","dispatch-quota"] if purpose == "personal" else ["commerce","accounting","selfservice"]
        ), ids
        assert page.request.get(api + "security/listeners").json()["tcp"]["active"]
        assert not page.request.get(api + "setup/status").json()["defaults"]["required"]
        page.goto(origin + "/admin#settings", wait_until="networkidle")
        loc("main [data-do=panel-setup]").first.click()
        step(1)
        expect(loc(f'.ps-language [value="{language}"]')).to_have_attribute("aria-pressed", "true")
        expect(loc(".ps-head a")).to_be_visible()
        for n in range(2, 6):
            next_step()
            expect(loc(f".ps-guide li:nth-child({n})")).to_have_attribute("aria-current", "step")
        expect(selected).to_have_text(scenario)
        loc(".ps-head a").click()
        expect(loc(".console main h1")).to_be_visible()
        assert not errors, errors
        print(
            f"PASS {engine}/{profile}: forced setup, defaults, resume, display, listeners, apps, re-login and rerun"
        )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, default=Path("bin/hopaxis"))
    parser.add_argument("--browser", choices=["chromium", "webkit", "firefox"], default="chromium")
    parser.add_argument("--out", type=Path)
    parser.add_argument("--factor", action="store_true")
    parser.add_argument("--profile", choices=["light", "full"], default="light")
    opts = parser.parse_args()
    exercise(opts.binary.resolve(), opts.browser, opts.out, opts.factor, opts.profile)

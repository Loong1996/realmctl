"""Live control-channel smoke test. Temporary controller and Nodes on loopback only."""

import argparse
import contextlib
from pathlib import Path
import secrets
import tempfile

from playwright.sync_api import expect, sync_playwright
from test_ui import launch, running

from test_channel_listeners import free_range, wait, reachable

HOST = "127.0.0.1"


def exercise(options, engine, pw):
    with contextlib.ExitStack() as stack:
        tmp = Path(stack.enter_context(tempfile.TemporaryDirectory(prefix="hop-listeners-")))
        passwd = tmp / "admin"
        password = secrets.token_urlsafe(24)
        passwd.write_text(password)
        passwd.chmod(0o600)
        port = free_range()
        addr = f"{HOST}:{port}"
        origin = "https://" + addr
        stream = f"{HOST}:{port+1}"

        old = options.previous.resolve()

        def start(version):
            proc = stack.enter_context(
                running(
                    version,
                    [
                        "controller",
                        "--data",
                        tmp / "ctl",
                        "--listen",
                        addr,
                        "--advertise",
                        origin,
                        "--password-file",
                        passwd,
                    ],
                )
            )
            wait(lambda: reachable(port) and proc.poll() is None, "controller unavailable")
            return proc

        server = start(old)
        browser = launch(pw, engine)
        stack.callback(browser.close)
        errors = []
        page = browser.new_page(
            ignore_https_errors=True,
            service_workers="block",
            locale="zh-CN",
            viewport={"width": 1380, "height": 900},
            reduced_motion="reduce",
        )
        page.on("pageerror", lambda e: errors.append(str(e)[:200]))
        page.route("**/*", lambda r: r.continue_() if r.request.url.startswith(origin + "/") else r.abort())
        page.set_default_timeout(10500)
        loc = page.locator

        def api(path="security/channels", body=None, expected=200):
            res = page.request.fetch(
                origin + "/api/v2/" + path,
                data=body,
                max_redirects=0,
                method="GET" if body is None else "POST",
            )
            assert res.status == expected, (path, res.status, res.text()[:150])
            return res.json()

        def open_page():
            page.goto(origin + "/admin#secure-channels", wait_until="networkidle")
            expect(loc('[data-record-action="listeners"]')).to_be_visible()

        def open_action(action):
            loc(f'[data-record-action="{action}"]').click()
            expect(loc("#sheet")).to_be_visible()

        def save():
            assert loc("#sheet [name=password]").count() == 0
            loc("#sheet [name=confirm]").check()
            loc("#sheet button[type=submit]").click()
            expect(loc("#sheet")).not_to_be_visible()
            assert not errors, errors

        def fit(name):
            over = page.evaluate(
                """() => [...document.querySelectorAll(
              'html,main,.sec-records,.sec-binding,.sec-channel,.sec-strip,#sheet[open],#sheet[open] .sheet-body'
            )].filter(e=>e.clientWidth && e.scrollWidth>e.clientWidth+1).map(e=>[e.className,e.scrollWidth,e.clientWidth])"""
            )
            assert not over, (name, over)
            if options.screenshots:
                options.screenshots.mkdir(exist_ok=True, parents=True)
                page.screenshot(path=options.screenshots / f"listeners-{engine}-{name}.png")

        api("login", {"password": password})
        import sqlite3

        names = ["plain", "automatic", "saved", "system"]
        catalog = {"nodes": [{"id": k, "name": k, "address": HOST} for k in names]}
        plan = api("plans", dict(revision=api("state")["revision"], catalog=catalog))
        j = api("plans/" + plan["id"] + "/apply", {})["job"]
        wait(lambda: api("state")["revision"] == j["revision"], "catalog")
        fingerprint = api("state")["fingerprint"]

        def launch_node(binary, name, **env):
            return stack.enter_context(
                running(
                    binary,
                    [
                        "node",
                        "--data",
                        tmp / name,
                        "--id",
                        name,
                        "--controller",
                        origin,
                        "--fingerprint",
                        fingerprint,
                        "--token-file",
                        tmp / (name + ".token"),
                    ],
                    **env,
                )
            )

        procs = {}
        for name in names:
            reg = api("nodes/" + name + "/enroll", {})
            token = tmp / (name + ".token")
            token.write_text(reg["token"])
            token.chmod(0o600)
            procs[name] = launch_node(old, name)

        def ready(version):
            return all(n["online"] and n["version"] == version for n in api("state")["nodes"])

        wait(lambda: ready("v2.12.0"), "old enrollment")
        ids = {name: api("onboarding/" + name)["node_key"] for name in names}
        api("maintenance", dict(action="proxy", nodes=["system"], proxy="system"))

        def system_saved():
            with sqlite3.connect((tmp / "system" / "node.db").as_uri() + "?mode=ro", uri=True) as db:
                s = db.execute("select v from kv where k='proxy'").fetchone()
            db.close()
            return s and s[0] == b'"system"'

        wait(system_saved, "proxy not saved")
        print("four old nodes enrolled, system mode persisted")
        for p in [*procs.values(), server]:
            p.terminate()
            p.wait(timeout=12)
        # Simulate only the saved one-paste preferences in these disposable DBs.
        for name, mode in [("automatic", "auto"), ("saved", "direct")]:
            with sqlite3.connect(tmp / name / "node.db") as db:
                db.execute(
                    "INSERT OR REPLACE INTO kv(k,v) VALUES(?,?)",
                    ("management-channel/v1", ('{"Mode":"' + mode + '"}').encode()),
                )
            db.close()
        start(options.binary)
        page.context.clear_cookies()
        api("login", {"password": password})
        for name in names:
            procs[name] = launch_node(options.binary, name)
        wait(lambda: ready("v2.18.1"), "upgraded enrollment")
        open_page()
        btn = lambda k: loc(f'[data-record-action="link-{k}"]')
        assert all(btn(n).is_enabled() for n in names)
        fit("upgraded")
        print("PASS persisted direct, system and auto restored", flush=True)

        def restart(name, **env):
            procs[name].terminate()
            procs[name].wait(timeout=12)
            procs[name] = launch_node(options.binary, name, **env)

        def refresh():
            loc("main button").filter(has_text="刷新").first.click()

        restart("saved", HOPAXIS_MANAGEMENT_MODE="direct")
        wait(lambda: api()["live"]["saved"].get("restriction") == "mode", "local lock not reported")
        refresh()
        expect(btn("saved")).to_be_disabled()
        expect(page.get_by_text("本机已固定管理协议")).to_be_visible()
        restart("saved")
        wait(lambda: api()["live"]["saved"].get("available"), "old direct not restored")
        refresh()
        expect(btn("saved")).to_be_enabled()
        print("PASS explicit local pin and in-place refresh", flush=True)

        def choose(version, address):
            api(
                "security/channels",
                dict(node="saved", address=address, version=version, password=password, confirm=True),
            )

        choose(0, "tcp://" + stream)
        wait(lambda: api()["live"]["saved"].get("failure") == "refused", "missing refused diagnosis")
        assert api()["live"]["saved"]["version"] == 0
        refresh()
        expect(page.get_by_text("连接被拒绝", exact=False)).to_be_visible()
        fit("refused")
        open_action("listeners")
        loc("[name=tcpEnabled]").check()
        loc("[name=tcpIP]").fill(HOST)
        save()
        choose(1, "tcp://" + stream)
        wait(lambda: api()["live"]["saved"]["mode"] == "tcp", "no tcp switch", 35)
        restart("saved")
        wait(lambda: api()["live"]["saved"]["mode"] == "tcp" and ready("v2.18.1"), "TCP reboot")
        choose(2, "")
        wait(lambda: api()["live"]["saved"]["version"] == 3, "restore failed", 35)
        assert api()["live"]["saved"]["mode"] == "mtls"
        assert all(ids[n] == api("onboarding/" + n)["node_key"] for n in names)
        assert not errors, errors
        print("PASS refused, secure switch, restore and preserved identities", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--previous", type=Path, required=True)
    parser.add_argument("--browser", choices=["webkit", "chromium", "both"], default="both")
    parser.add_argument("--screenshots", type=Path)
    args = parser.parse_args()
    args.binary = args.binary.resolve()
    with sync_playwright() as pw:
        for engine in (["chromium", "webkit"] if args.browser == "both" else [args.browser]):
            exercise(args, engine, pw)

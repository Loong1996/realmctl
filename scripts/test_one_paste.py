#!/usr/bin/env python3
"""Real local controller and browser UI, denied clipboard. No installer runs.

The packages here are metadata fixtures. The real package, terminal and Caddy
acceptance uses lab_linux/caddy_join.py with disposable Linux machines.
"""

import hashlib
import re
import tempfile
from pathlib import Path

from isolated_next import LOOP, port, run
from playwright.sync_api import expect

ROOT = "https://panel.example.test:9800"
VERSION = "v2.18.1"


def fixture(path):
    target = path / VERSION
    target.mkdir()
    manifest = ""
    for name in (
        "install.sh",
        "join-node.sh",
        "setup-bbr.sh",
        "hopaxis-node.service",
        "hopaxis-linux-amd64",
        "hopaxis-claim-linux-amd64",
    ):
        raw = b"#!/bin/sh\n# HOPAXIS_SUMS_SHA256 HOPAXIS_MIRROR_ONLY\n"
        if name.endswith("-amd64"):
            raw = b"\x7fELF\x02\x01" + bytes(12) + b"\x3e\x00"
        (target / name).write_bytes(raw)
        manifest += hashlib.sha256(raw).hexdigest() + "  " + name + "\n"
    (target / "SHA256SUMS").write_text(manifest)
    return dict(
        HOPAXIS_ADVERTISE=ROOT,
        HOPAXIS_RELEASE_DIR=str(path),
        HOPAXIS_SUMS_SHA256=hashlib.sha256(manifest.encode()).hexdigest(),
        HOPAXIS_SUMS_VERSION=VERSION,
        HOPAXIS_MIRROR_ONLY="1",
    )


def exercise(lab):
    page, loc, field = lab.page, lab.loc, lab.field
    lab.commit(dict(nodes=[dict(id="edge", name="Caddy", address=LOOP, bind=LOOP, pool=str(port()))]))
    page.add_init_script("""Object.defineProperty(navigator,'clipboard',{configurable:true,
      value:{write:()=>Promise.reject(new Error('denied')),writeText:()=>Promise.reject(new Error('denied'))}})""")
    actions = []
    page.on(
        "request",
        lambda r: actions.append(r.post_data_json["action"])
        if r.url.endswith("/onboarding/edge/one-paste")
        else None,
    )

    def state():
        return lab.call("onboarding/edge")

    def button(key):
        return loc(f'[data-paste="{key}"]')

    def dismiss():
        page.keyboard.press("Escape")
        expect(loc("#sheet")).to_be_hidden()

    def width():
        assert page.evaluate("""() => [...document.querySelectorAll('html,main,dialog[open],.sheet-body,#paste-card,#join-install')]
          .every(el=>el.scrollWidth<=el.clientWidth+2)"""), "horizontal overflow"

    def open_wizard():
        lab.visit("maintenance")
        lab.button("enroll", "edge")
        expect(field("manager")).to_have_value(ROOT)

    def read_once():
        button("reveal").click()
        area = loc("#paste-value")
        expect(area).to_be_visible()
        command = area.input_value()
        assert command.isascii() and " --one-paste wss" in command
        assert " --automated" not in command and "HOPAXIS_ALLOW_BBR=0" in command
        match = re.search(r"3<<'HOPAXIS_CLAIM'\n([A-Za-z0-9]{52})\nHOPAXIS_CLAIM\n", command)
        assert match
        secret = match[1]
        assert secret not in page.url and secret not in str(state())
        assert secret not in page.evaluate("JSON.stringify([localStorage,sessionStorage])")
        button("reveal").click()
        expect(area).to_have_count(0)
        assert secret not in page.content()
        return secret

    for lang, size in (("zh-CN", 320), ("en", 1360)):
        if lang == "en":
            page.evaluate("localStorage.setItem('hopaxis-language','en')")
            page.reload(wait_until="networkidle")
        page.set_viewport_size({"width": size, "height": 760})
        open_wizard()
        assert state()["phase"] == "new"
        expect(button("copy")).to_be_visible()
        expect(button("copy")).to_contain_text("Copy install" if lang == "en" else "一键安装")
        expect(loc("#join-steps")).not_to_have_attribute("open", "")
        # A Docker service name inherited from a forwarded Host is not a remote URL.
        assert page.evaluate("""async () => {
          const {joinTarget}=await import('/assets/join-address.js')
          const hosts=['controller','localhost','host.docker.internal','127.0.0.1','[::1]']
          return hosts.every(h=>joinTarget({advertised:'https://'+h+':9800'}).value==='https://panel.example.test:9800')
        }""")
        field("channelMode").select_option("wss")
        button("permissions").click()
        field("grant_ALLOW_BBR").uncheck()
        expect(button("permissions")).to_contain_text("11/13")
        assert state().get("install") is None and not actions
        width()
        button("copy").evaluate("b=>{b.click();b.click()}")
        expect(button("reveal")).to_be_visible()
        expect(field("channelMode")).to_be_disabled()
        expect(field("grant_ALLOW_BBR")).to_be_disabled()
        assert actions == ["issue"]
        first = read_once()
        expect(loc("#paste-clock")).to_be_visible()
        button("again").click()
        expect(button("reveal")).to_be_enabled()
        assert first == read_once() and actions == ["issue"]
        lab.shot("paste-masked-" + lang)
        width()
        dismiss()
        open_wizard()
        expect(field("channelMode")).to_have_value("wss")
        expect(field("grant_ALLOW_BBR")).not_to_be_checked()
        expect(button("reveal")).to_have_count(0)
        assert first not in page.content()
        button("rotate").click()
        expect(button("reveal")).to_be_visible()
        assert read_once() != first
        assert actions == ["issue", "reissue"]
        button("cancel").click()
        expect(button("copy")).to_be_enabled()
        expect(field("deploy")).to_be_enabled()
        assert actions == ["issue", "reissue", "cancel"]
        assert state()["phase"] == "new"
        actions.clear()
        width()
        dismiss()
    lab.evidence(
        "one-paste",
        dict(masked=True, disabledClipboard=True, stale=False, rotate=True, grantLock=True, locales=2),
    )


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory:
        run(exercise, fixture(Path(directory).resolve()))

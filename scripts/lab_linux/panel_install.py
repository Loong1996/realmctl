#!/usr/bin/env python3
"""Install the real controller from a restricted TLS mirror in disposable Debian."""
import argparse
import hashlib
import http.server
import json
import os
from pathlib import Path
import secrets
import shlex
import shutil
import ssl
import subprocess as sp
import sys
import tempfile
import threading

import lab
from journey import certificates
from playwright.sync_api import sync_playwright, expect

ROOT = lab.SOURCE.parents[1]
SCRIPT = "install-panel-docker.sh"
IMAGE = "hopaxis-docker-linux-arm64.tar.gz"


def finish_setup(page, origin):
    """Exercise the required wizard before checking protected package settings."""
    loc = page.locator
    expect(loc('.ps-language [value="en"]')).to_have_attribute("aria-pressed", "true")
    assert page.request.get(origin + "/api/v2/node-packages").status == 428
    loc(".ps-source [type=submit]").click()
    password = secrets.token_urlsafe(24)
    for step in range(1, 7):
        expect(loc(f".ps-guide li:nth-child({step})")).to_have_attribute("aria-current", "step")
        if step == 2:
            loc(".ps-body [name=new_password]").fill(password)
            loc(".ps-body [name=repeat]").fill(password)
        if step == 5:
            expect(loc(".ps-use-cases .ps-choice")).to_have_count(2)
            expect(loc('.ps-choice[aria-pressed="true"] strong')).to_have_text("Personal use")
            # Keep the full app coverage of this installation test.
            loc(".ps-apps summary").click()
            expect(loc(".ps-apps :checked")).to_have_count(1)
            loc(".ps-apps .actions button").first.click()
            expect(loc(".ps-apps :checked")).to_have_count(13)
        loc(".ps-form [type=submit]").click()
    expect(loc("#login")).to_be_visible()
    page.reload(wait_until="networkidle")
    loc("#password").fill(password)
    loc("#login [type=submit]").click()
    expect(loc(".console main h1")).to_be_visible()


def run(args):
    manifest = (args.packages / "SHA256SUMS").read_bytes()
    assert hashlib.sha256(manifest).hexdigest() == args.sha256
    image = (args.packages / IMAGE).read_bytes()
    assert (hashlib.sha256(image).hexdigest() + "  " + IMAGE).encode() in manifest.splitlines()
    script = (ROOT / "scripts" / SCRIPT).read_bytes()
    requests = []
    guest = "panel-" + secrets.token_hex(5)
    vm = lab.VMS / guest
    result = args.out.resolve()
    result.mkdir(parents=True, exist_ok=True, mode=0o700)

    class Mirror(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            assert not self.headers.get("Authorization") and not self.headers.get("Cookie")
            requests.append(self.path)
            p = self.path
            if p.startswith("/redirect/"):
                self.send_response(302)
                self.send_header("Location", "/unauthorized")
                self.end_headers()
                return
            tail = p.split("/")[-1]
            if p == "/" + SCRIPT:
                body = script
            elif p.startswith(("/files/" + args.version + "/", "/bad/" + args.version + "/")):
                body = {"SHA256SUMS": manifest, IMAGE: image}.get(tail)
                if body is None:
                    return self.send_error(404)
                if p.startswith("/bad/") and tail == IMAGE:
                    body = b"corrupt"
            else:
                return self.send_error(404)
            self.send_response(200)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *unused):
            pass

    def machine(*cmd):
        sp.run([sys.executable, "-B", lab.SOURCE / "lab.py", *cmd], check=True,
               stdout=sp.DEVNULL, timeout=300)

    def remote(command, ok=True):
        proc = sp.run([lab.SSH, "-F", vm / "ssh_config", "vm", command], capture_output=True, timeout=125)
        if (proc.returncode == 0) != ok:
            raise AssertionError("unexpected guest command status " + str(proc.returncode) +
                                 " " + proc.stderr.decode(errors="replace")[-400:])
        return proc.stdout.decode().strip()

    with tempfile.TemporaryDirectory() as td, http.server.ThreadingHTTPServer(("127.0.0.1", 0), Mirror) as server:
        temp = Path(td)
        certificates(temp)
        ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        ctx.load_cert_chain(temp / "mirror.crt", temp / "mirror.key")
        server.socket = ctx.wrap_socket(server.socket, server_side=True)
        t = threading.Thread(target=server.serve_forever, daemon=True)
        t.start()
        port = server.server_port
        def install(cmd, ok=True):
            prefix = "export COMPOSE_ENV_FILES=/nonexistent HOPAXIS_MIRROR_ONLY=1 DOCKER_HOST=tcp://invalid.test:1; set -o pipefail; "
            if args.defaults and cmd.startswith("install --language zh-CN"):
                # Keep exactly the documented CLI. Only replace network delivery
                # with the isolated HTTPS sources, never the embedded version/pin.
                root = f"https://{lab.IP}:{port}"
                prefix += f"export HOPAXIS_MIRRORS={root}/redirect,{root}/files; "
            return remote("bash -c " + shlex.quote(prefix + f"curl -fsSL https://{lab.IP}:{port}/{SCRIPT} | bash -s -- " + cmd), ok)
        try:
            machine("create", guest, "--docker", "--memory", "2048", "--ca", str(temp / "ca.crt"),
                    "--allow", str(port), "--publish", f"{args.publish}:9800")
            print("PASS clean guest with isolated Docker", flush=True)
            root = f"https://{lab.IP}:{port}"
            opt = f"--version {args.version} --sha256 {args.sha256}"
            main = "install --language zh-CN"
            if not args.defaults:
                main += f" {opt} --node-cache --mirror {root}/redirect --mirror {root}/files"
            for bad in ["--port 70000", "--bind 0.0.0.0", "--dir /var/../root", "--profile other",
                        "--mirror http://invalid", "--mirror https://github.com", "--advertise https://u:p@test",
                        "--advertise https://host:22/path", "--unknown foo"]:
                install("install " + bad, ok=False)
            install("install --mirror " + root + "/bad " + opt, ok=False)
            assert remote("docker ps -aq; docker images -q") == ""
            remote("docker volume create hopaxis-panel-data >/dev/null")
            install(main, ok=False)
            remote("docker volume rm hopaxis-panel-data >/dev/null")
            output = install(main)
            assert "HTTPS 检查通过" in output
            assert "/unauthorized" not in requests and any(x.endswith("/" + IMAGE) for x in requests)
            cid = remote("docker ps -q --no-trunc")
            assert len(cid) == 64
            passwd = remote("cat /opt/hopaxis/admin-password")
            assert len(passwd) >= 20 and passwd not in output
            assert remote("stat -c %a /opt/hopaxis /opt/hopaxis/{admin-password,controller-ca.pem}").split() == ["700", "600", "600"]
            assert "HTTPS check passed" in install("status --language en-US")
            before = len(requests)
            assert "HTTPS 检查通过" in install(main)
            assert len(requests) == before + 1
            install(main + " --port 19888", ok=False)
            assert remote("docker ps -q --no-trunc") == cid and remote("cat /opt/hopaxis/admin-password") == passwd
            assert passwd not in remote("docker logs " + cid + " 2>&1")
            print("PASS mirror fallback, tamper, existing volume, secret files, HTTPS and repeat", flush=True)
            machine("stop",guest)
            machine("start",guest)
            assert remote("docker ps -q --no-trunc") == cid
            install("status --language zh-CN")
            with sync_playwright() as pw:
                channel = {} if Path(pw.chromium.executable_path).exists() else {"channel": "chrome"}
                browser = pw.chromium.launch(**channel)
                try:
                    page = browser.new_page(ignore_https_errors=True, locale="zh-CN")
                    origin = f"https://127.0.0.1:{args.publish}"
                    page.route("**/*",lambda r: r.continue_() if r.request.url.startswith(origin+"/") else r.abort())
                    page.goto(origin + "/admin",wait_until="networkidle")
                    page.locator("#password").fill(passwd)
                    page.locator('#login [type="submit"]').click()
                    expect(page.locator("#login")).not_to_be_visible()
                    finish_setup(page, origin)
                    state = page.request.get(origin + "/api/v2/state")
                    assert state.ok and state.json()["version"] == args.version
                    assert state.json()["menu"]["use_case"] == "personal"
                    cache = page.request.get(origin + "/api/v2/node-packages").json()["capabilities"].get("cache", False)
                    assert cache is True
                    apps = page.request.get(origin + "/api/v2/apps").json()
                    assert len(apps["apps"]) == 13 and all(
                        apps["status"][app["id"]] == "enabled" for app in apps["apps"]
                    )
                    assert page.request.get(origin + "/portal").ok
                    page.screenshot(path=result / "controller.png")
                finally:
                    browser.close()
            (result / "install.json").write_text(json.dumps(dict(version=args.version, manifest=args.sha256,
                default_arguments=args.defaults, cache=cache, downloads=requests, script=hashlib.sha256(script).hexdigest(), restart=True, login=True), indent=2))
            print("PASS cold boot, browser login, version", args.version, "private Node cache", cache)
        finally:
            server.shutdown()
            t.join(timeout=3)
            if (vm/"instance.json").is_file():
                machine("destroy",guest,"--force")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--packages", type=Path, required=True)
    parser.add_argument("--version", default="v2.18.1")
    parser.add_argument("--defaults", action="store_true", help="verify the documented default arguments and pinned stable build")
    parser.add_argument("--sha256", required=True)
    parser.add_argument("--out", type=Path, default=lab.ROOT/"evidence/panel-install")
    parser.add_argument("--publish", type=int, default=19837)
    args = parser.parse_args()
    import re
    if args.defaults and args.version != "v2.18.1":
        parser.error("the default bootstrap uses v2.18.1")
    if (not __debug__ or not re.fullmatch("dev|v2[.][0-9]{1,4}[.][0-9]{1,4}",args.version) or
            not re.fullmatch("[0-9a-f]{64}",args.sha256)):
        parser.error("use an exact version and approved release digest")
    os.umask(0o077)
    run(args)

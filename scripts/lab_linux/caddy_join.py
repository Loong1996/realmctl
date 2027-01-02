#!/usr/bin/env python3
"""Exercise actual Caddy, a private controller and disposable Debian guests.
All VM addresses are routed through lab.py's isolated virtio transport. No
production server, real credentials, DNS configuration or trust store is used.
"""

import argparse
import base64
import http.client
import json
import os
import re
import secrets
import shutil
import socket
import ssl
import subprocess as sp
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
from pathlib import Path

import journey as j
import lab
from playwright.sync_api import expect, sync_playwright

NAME = "panel.hopaxis.test"
UNINSTALLED = ("existing", "unused-token")
LEGACY = ("baseline", "recovery", *UNINSTALLED)
HOST, ID = j.HOST, j.ID
require, wait = j.require, j.wait


def port():
    with socket.socket() as s:
        s.bind((HOST, 0))
        return s.getsockname()[1]


def certs(tmp):
    inner = j.certificates(tmp)

    def run(*args):
        return sp.run(["openssl", *args], cwd=tmp, capture_output=True, check=True).stdout

    # Use a separate, short-lived test CA on the public side. Caddy trusts
    # only the origin CA. The guest gets only the public-side test CA.
    pair = ["-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1", "-nodes", "-days", "2"]
    run(
        "req",
        "-x509",
        *pair,
        "-subj",
        "/CN=HopAxis isolated proxy CA",
        "-keyout",
        "outer.key",
        "-out",
        "outer.crt",
        "-addext",
        "basicConstraints=critical,CA:TRUE",
        "-addext",
        "keyUsage=critical,keyCertSign,cRLSign",
    )
    (tmp / "proxy.ext").write_text(
        "subjectAltName=DNS:" + NAME + "\nextendedKeyUsage=serverAuth\nbasicConstraints=critical,CA:FALSE\n"
    )
    pins = []
    for i in (1, 2):
        f = f"proxy{i}"
        run("req", "-new", *pair, "-subj", "/CN=" + NAME, "-keyout", f + ".key", "-out", f + ".csr")
        run(
            "x509",
            "-req",
            "-in",
            f + ".csr",
            "-CA",
            "outer.crt",
            "-CAkey",
            "outer.key",
            "-CAcreateserial",
            "-days",
            "1",
            "-extfile",
            "proxy.ext",
            "-out",
            f + ".crt",
        )
        pins.append(j.sha(run("pkey", "-in", f + ".key", "-pubout", "-outform", "DER")))
    assert len(set(pins + [inner])) == 3
    return inner, pins


class Site:
    def __init__(self, tmp, args):
        self.tmp, self.args = tmp, args
        self.node_id = ID
        self.public, self.private, self.published = port(), port(), port()
        self.origin = f"https://{NAME}:{self.public}"
        self.inner, self.pins = certs(tmp)
        if args.mode == "direct":
            self.private = self.public
            self.inner = self.pins[0]
            for ext in ("key", "crt"):
                (tmp / ("controller." + ext)).write_bytes((tmp / ("proxy1." + ext)).read_bytes())
        self.front = args.caddy.resolve()
        self.env = {**os.environ, "HOME": str(tmp), "XDG_DATA_HOME": str(tmp), "XDG_CONFIG_HOME": str(tmp)}
        self.front_log = tmp / "proxy.log"
        self.access = tmp / "access.log"
        self.config = tmp / "Caddyfile"
        self.proc = None

    def sign(self, packages, tag, env):
        source = packages.resolve() / tag
        target = self.tmp / "signed" / tag
        shutil.copytree(source, target)

        def execute(*args):
            return sp.run(["openssl", *args], cwd=self.tmp, check=True, capture_output=True).stdout

        execute("genpkey", "-algorithm", "Ed25519", "-out", "fixture.key")
        key = execute("pkey", "-in", "fixture.key", "-pubout", "-outform", "DER")[-32:]
        env["HOPAXIS_RELEASE_KEY"] = base64.b64encode(key).decode()
        signature = execute(
            "pkeyutl", "-sign", "-rawin", "-inkey", "fixture.key", "-in", str(target / "SHA256SUMS")
        )
        (target / "SHA256SUMS.sig").write_bytes(base64.b64encode(signature) + b"\n")
        (self.tmp / "fixture.key").unlink()
        return target.parent

    def configure(self, leaf=1, block=""):
        self.config.write_text(f"""{{
    admin unix/{self.tmp}/admin.sock
    auto_https off
}}
{self.origin} {{
    bind 127.0.0.1
    tls {self.tmp}/proxy{leaf}.crt {self.tmp}/proxy{leaf}.key
    log {{
        output file {self.access}
    }}
    {block}
    reverse_proxy https://127.0.0.1:{self.private} {{
        transport http {{
            tls_trust_pool file {self.tmp}/ca.crt
        }}
    }}
}}
""")

    def start(self, leaf=1, block=""):
        self.configure(leaf, block)
        with self.front_log.open("ab") as log:
            self.proc = sp.Popen(
                [self.front, "run", "--config", self.config],
                env=self.env,
                cwd=self.tmp,
                stdin=sp.DEVNULL,
                stdout=log,
                stderr=log,
            )

        def ready():
            require(self.proc.poll() is None, "standard Caddy exited: " + self.front_log.read_text()[-420:])
            try:
                with socket.create_connection((HOST, self.public), timeout=1):
                    return True
            except OSError:
                return False

        wait(ready, "Caddy listener missing", 12)

    def stop(self):
        if self.proc and self.proc.poll() is None:
            self.proc.terminate()
            self.proc.wait(timeout=15)
        self.proc = None

    def reload(self, leaf=1, block=""):
        self.configure(leaf, block)
        sp.run(
            [self.front, "reload", "--force", "--config", self.config],
            cwd=self.tmp,
            env=self.env,
            capture_output=True,
            check=True,
            timeout=15,
        )

    @contextmanager
    def container(self, packages, version, env, log):
        # Run the verified Linux payload as the controller too. No Docker
        # socket, shared network, customer volume or host service mounts.
        name = "hopaxis-caddy-check-" + secrets.token_hex(6)
        payload = packages.resolve() / version / "hopaxis-linux-arm64"
        pins = {
            n: d
            for d, n in (
                line.split()
                for line in (packages.resolve() / version / "SHA256SUMS").read_text().splitlines()
            )
        }
        assert j.sha(payload.read_bytes()) == pins[payload.name]
        executable = self.tmp / ("controller-" + version)
        shutil.copyfile(payload, executable)
        executable.chmod(0o500)
        (self.tmp / "data").mkdir(mode=0o700, exist_ok=True)
        flags = [
            "docker",
            "run",
            "--rm",
            "--name",
            name,
            "--network",
            name,
            "--pull=never",
            "--read-only",
            "--user",
            f"{os.getuid()}:{os.getgid()}",
            "--cap-drop",
            "ALL",
            "--security-opt",
            "no-new-privileges",
            "--tmpfs",
            "/tmp:rw,nosuid,noexec,nodev",
            "-p",
            f"127.0.0.1:{self.private}:9800",
            "-v",
            f"{executable}:/test-controller:ro",
            "-v",
            f"{self.tmp}/controller.crt:/test.crt:ro",
            "-v",
            f"{self.tmp}/controller.key:/test.key:ro",
            "-v",
            f"{packages.resolve()}:/test-release:ro",
            "-v",
            f"{self.tmp}/data:/test-store",
        ]
        for key in [
            "HOPAXIS_SUMS_VERSION",
            "HOPAXIS_SUMS_SHA256",
            "HOPAXIS_RELEASE_KEY",
            "HOPAXIS_MIRROR_ONLY",
        ]:
            if key in env:
                flags.extend(["-e", key])
        flags.extend(
            [
                "--entrypoint",
                "/test-controller",
                self.args.runtime_image,
                "controller",
                "--profile",
                "full",
                "--listen",
                "0.0.0.0:9800",
                "--advertise",
                self.origin,
                "--release-dir",
                "/test-release",
                "--data",
                "/test-store",
                "--tls-cert",
                "/test.crt",
                "--tls-key",
                "/test.key",
            ]
        )
        # Docker Desktop suppresses loopback publishing with --internal.
        # Use a dedicated bridge without outbound address masquerading.
        sp.run(
            [
                "docker",
                "network",
                "create",
                "-o",
                "com.docker.network.bridge.enable_ip_masquerade=false",
                "-o",
                "com.docker.network.bridge.enable_icc=false",
                name,
            ],
            check=True,
            capture_output=True,
        )
        try:
            with log.open("wb") as out, sp.Popen(flags, env=env, stdout=out, stderr=out) as proc:
                try:

                    def ready():
                        require(proc.poll() is None, "Linux controller failed: " + log.read_text()[-250:])
                        if self.inner not in log.read_text():
                            return False
                        try:
                            with socket.create_connection((HOST, self.private), timeout=1):
                                return True
                        except OSError:
                            return False

                    wait(ready, "Linux controller unavailable", 12)
                    print("PASS isolated Linux controller", version)
                    yield (self.tmp / "data/admin-password").read_text().strip(), env["HOPAXIS_SUMS_SHA256"]
                finally:
                    if proc.poll() is None:
                        sp.run(
                            ["docker", "stop", "-t", "8", name], capture_output=True, check=True, timeout=20
                        )
                        proc.wait(timeout=20)
        finally:
            sp.run(["docker", "network", "rm", name], check=True, capture_output=True, timeout=15)

    @contextmanager
    def server(self, binary, packages, version):
        env = {k: v for k, v in os.environ.items() if not k.startswith("HOPAXIS_")}
        digest = j.sha((packages / version / "SHA256SUMS").read_bytes())
        env.update(HOPAXIS_SUMS_SHA256=digest, HOPAXIS_SUMS_VERSION=version, HOPAXIS_MIRROR_ONLY="1")
        if getattr(self.args, "signed", False) and version != "v2.6.3":
            packages = self.sign(packages, version, env)
        log = self.tmp / "origin.log"
        if getattr(self.args, "runtime_image", None):
            with self.container(packages, version, env, log) as result:
                yield result
            return
        cmd = [
            binary.resolve(),
            "controller",
            "--profile",
            "full",
            "--listen",
            f"{HOST}:{self.private}",
            "--advertise",
            self.origin,
            "--release-dir",
            packages.resolve(),
            "--data",
            self.tmp / "data",
            "--tls-cert",
            self.tmp / "controller.crt",
            "--tls-key",
            self.tmp / "controller.key",
        ]
        with log.open("wb") as out, sp.Popen(cmd, cwd=self.tmp, env=env, stdout=out, stderr=out) as proc:
            try:

                def ready():
                    require(proc.poll() is None, "controller failed: " + log.read_text()[-250:])
                    return self.inner in log.read_text()

                wait(ready, "controller failed to start")
                yield (self.tmp / "data/admin-password").read_text().strip(), digest
            finally:
                if proc.poll() is None:
                    proc.terminate()
                    proc.wait(timeout=20)

    @contextmanager
    def machine(self, kind):
        name = "caddy-" + kind + "-" + secrets.token_hex(4)
        vm = lab.VMS / name
        opts = [
            "create",
            name,
            "--allow",
            str(self.public),
            "--publish",
            f"{self.published}:{j.ENTRY}",
            "--ca",
            self.tmp / "outer.crt",
            "--memory",
            "2048",
        ]
        if kind in ("docker", "compose"):
            opts.append("--docker")
        try:
            try:
                j.guest_task(*opts)
            except sp.CalledProcessError as error:
                raise RuntimeError("guest setup failed " + error.stderr[-490:]) from None
            j.initial(vm, kind)
            j.ssh(vm, f"set -eu; echo '{lab.IP} {NAME}' >> /etc/hosts")
            yield vm
        finally:
            if (vm / "instance.json").is_file():
                j.guest_task("destroy", name, "--force")

    @contextmanager
    def page(self, password):
        with sync_playwright() as pw:
            spkis = ",".join(base64.b64encode(bytes.fromhex(p)).decode() for p in self.pins)
            flags = [
                "--no-proxy-server",
                "--disable-background-networking",
                f"--host-resolver-rules=MAP {NAME} 127.0.0.1,MAP * ~NOTFOUND",
                "--ignore-certificate-errors-spki-list=" + spkis,
            ]
            b = pw.chromium.launch(channel="chrome", headless=True, args=flags)
            try:
                self.p = page = b.new_page(
                    permissions=["clipboard-read", "clipboard-write"],
                    reduced_motion="reduce",
                    viewport={"width": 1400, "height": 926},
                    locale="zh-CN",
                )
                page.set_default_timeout(12000)
                page.route(
                    "**/*",
                    lambda r: r.continue_() if r.request.url.startswith(self.origin + "/") else r.abort(),
                )
                page.goto(self.origin + "/admin#resources", wait_until="networkidle")
                page.locator("#password").fill(password)
                page.locator("#login [type=submit]").click()
                page.locator("#shell .console main").wait_for()
                assert self.api("state")["fingerprint"] == self.inner
                yield page
            finally:
                b.close()

    def api(self, path, body=None):
        result = self.p.evaluate(
            """async ([path,body])=>{
          const r=await fetch('/api/v2/'+path,body===null?{}:{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)})
          return [r.status,r.ok?await r.json():null]
        }""",
            [path, body],
        )
        require(result[0] == 200, f"panel API {path} HTTP {result[0]}")
        return result[1]

    def apply(self, catalog):
        p = self.api("plans", {"revision": self.api("state")["revision"], "catalog": catalog})
        job = self.api("plans/" + p["id"] + "/apply", {})["job"]

        def done():
            task = self.api("jobs/" + job["id"])
            require(task["status"] != "failed", "catalog failed")
            return task["status"] == "succeeded"

        wait(done, "catalog not applied", 60, 0.04)

    def open(self, create=False):
        if create and self.args.mode not in LEGACY:
            page = self.p
            page.locator('[data-do="new-nodes"]:visible').first.click()
            page.locator("#sheet [name=name]").fill("隔离测试节点")
            page.locator("#sheet [name=address]").fill(HOST)
            page.locator("#sheet [name=pool]").fill(str(j.ENTRY))
            page.locator("#sheet details").last.locator("summary").click()
            page.locator("#sheet [name=bind]").fill(HOST)
            page.locator("#sheet button[type=submit]").click()
            expect(page.locator("#sheet-title")).to_have_text("变更预览")
            page.locator("#sheet button[type=submit]").click()
            page.locator("#join-install").wait_for()
            nodes = self.api("state")["catalog"]["nodes"]
            assert len(nodes) == 1
            self.node_id = nodes[0]["id"]
            return
        if create:
            self.apply(
                {
                    "nodes": [
                        {
                            "id": self.node_id,
                            "address": HOST,
                            "name": "隔离测试节点",
                            "bind": HOST,
                            "pool": str(j.ENTRY),
                        }
                    ]
                }
            )
        self.p.reload(wait_until="networkidle")
        self.p.locator(f'[data-do="enroll"][data-id="{self.node_id}"]:visible').first.click()

    def old(self, vm):
        with (
            self.server(self.args.old_control, self.args.old_packages, "v2.6.3") as (pwd, pin),
            self.page(pwd) as page,
        ):
            j.ssh(vm, f"curl -q -fsS {self.origin}/healthz >/dev/null")
            self.open(create=True)
            if self.args.mode in UNINSTALLED:
                # Prepare only a controller-side record. No credential or
                # installed file is sent to the guest before the new command.
                path = "onboarding/" + self.node_id
                initial = self.api(path)
                assert initial["phase"] == "new"
                if self.args.mode == "unused-token":
                    self.api(path, {"action": "issue", "review": initial["review"]})
                    assert self.api(path)["phase"] == "pending"
                j.initial(vm, self.args.mode)
                print("PASS v2.6.3 preserved record, blank host", self.args.mode)
                return
            expected = page.locator("#join-recipe").input_value()
            assert self.origin + "/releases" in expected and pin in expected
            page.locator('[data-do="copy"][data-id="join-recipe"]').click()
            wait(lambda: page.evaluate("navigator.clipboard.readText()") == expected, "clipboard mismatch")
            terminal = j.Terminal(vm, expected, "native")
            try:
                stage = terminal.confirm(self.inner)
                if stage != terminal.token_prompt:
                    raise AssertionError(
                        "baseline did not reach credential step: " + "\n".join(terminal.safe_tail())[-330:]
                    )
                page.locator("[data-do=join-issue]").click()
                token = page.locator("#join-token").input_value()
                terminal.hidden(token)
                wait(
                    lambda: "指纹不匹配"
                    in j.ssh(vm, "journalctl -u hopaxis-node.service -n 20 --no-pager"),
                    "original node did not reject the public key",
                    40,
                )
                item = self.api("onboarding/" + self.node_id)
                assert item["phase"] == "pending" and not item["online"] and not item.get("node_key")
                assert j.ssh(vm, "systemctl is-active hopaxis-node.service") == "active"
                assert j.ssh(vm, "/usr/local/bin/hopaxis version") == "v2.6.3"
                assert token.encode() not in self.access.read_bytes()
                if self.args.lost_reply:
                    self.lost_reply(vm, token)
                self.old_key = self.key(vm)
                self.old_inode = j.ssh(vm, "stat -Lc %i /var/lib/hopaxis/node/node.db")
                print(
                    "PASS v2.6.3 verified download, distinct proxy SPKI rejected, service active, enrollment pending and no heartbeat"
                )
            finally:
                terminal.close()

    def lost_reply(self, vm, token):
        # Inject a lost response into the baseline. A signed public CSR leaves
        # the guest. Neither the key nor certificate is copied into its DB.
        serialized = j.ssh(
            vm,
            """python3 -I -B - <<'PY'
import sqlite3, json, subprocess, base64
db = sqlite3.connect("file:/var/lib/hopaxis/node/node.db?mode=ro",uri=True)
auth = json.loads(db.execute("select v from kv where k='identity'").fetchone()[0])
assert not auth['Pair']['cert']
csr = subprocess.run(["openssl","req","-new","-key","/dev/stdin","-subj","/CN="+auth["ID"],"-outform","DER"],
                     input=auth["Pair"]["key"].encode(),check=True,capture_output=True).stdout
print(base64.b64encode(csr).decode())
PY""",
        )
        ctx = ssl.create_default_context(cafile=str(self.tmp / "ca.crt"))
        client = http.client.HTTPSConnection(HOST, self.private, context=ctx, timeout=6)
        try:
            client.request(
                "POST",
                "/api/v2/node/enroll",
                json.dumps(dict(id=self.node_id, token=token, csr=serialized)),
                {"Content-Type": "application/json"},
            )
            response = client.getresponse()
            assert response.status == 200
            self.issued = json.load(response)["cert"]
        finally:
            client.close()
        original = self.api("onboarding/" + self.node_id)
        assert original["phase"] == "registered" and original.get("node_key") and not original["online"]
        print("PASS isolated lost enrollment response, only the controller has the issued certificate")

    def key(self, vm):
        # Return only the digest of the test Node's private key, never the key.
        return j.ssh(
            vm,
            """python3 -I -B - <<'PY'
import hashlib, json, sqlite3
db = sqlite3.connect("file:/var/lib/hopaxis/node/node.db?mode=ro",uri=True)
pair = json.loads(db.execute("select v from kv where k='identity'").fetchone()[0])['Pair']
print(hashlib.sha256(pair['key'].encode()).hexdigest())
PY""",
        )

    def copy(self, vm, kind, version, digest):
        page = self.p
        loc = page.locator
        if kind in ("docker", "compose"):
            loc("[name=deploy]").select_option(kind)
        expect(loc("[name=manager]")).to_have_value(self.origin)
        expect(loc("[name=channelMode]")).to_have_value("auto")
        if kind == "direct":
            loc("[name=channelMode]").select_option("direct")
        expect(loc("#paste-value")).to_have_count(0)
        primary = loc('[data-paste="fresh"]' if kind == "unused-token" else '[data-paste="copy"]')
        if kind in UNINSTALLED:
            expect(loc("#join-secret")).to_be_hidden()
            expect(primary).to_have_text(
                "作废旧令牌并新装" if kind == "unused-token" else "复制一键安装并接入命令"
            )
        if not primary.count():
            raise AssertionError("wizard not ready: " + loc("#paste-card").inner_text()[:160])
        expect(primary).to_be_enabled()
        for width in (390, 1440):
            page.set_viewport_size({"width": width, "height": 900})
            primary.scroll_into_view_if_needed()
            require(
                page.evaluate(
                    "() => [...document.querySelectorAll('html,#sheet .sheet-body,#join-install')].every(e=>e.scrollWidth<=e.clientWidth+2)"
                ),
                "wizard overflow",
            )
            if self.args.out:
                self.args.out.mkdir(exist_ok=True, parents=True)
                page.screenshot(path=self.args.out / (kind + "-" + str(width) + ".png"))
        before = time.monotonic()
        primary.click()
        wait(
            lambda: loc('[data-paste="again"]').count() or loc("#sheet-error").is_visible(),
            "no issuance",
            30,
        )
        if loc("#sheet-error").is_visible():
            raise AssertionError(loc("#sheet-error").inner_text()[:160])
        expect(loc("#paste-card")).to_contain_text("命令已复制")
        command = page.evaluate("navigator.clipboard.readText()")
        if kind in UNINSTALLED:
            assert "--one-paste auto" in command and "--recover-join" not in command
        if getattr(self.args, "signed", False):
            assert "ha_signature=" in command and "ha_release_key=" in command
        require(
            self.inner in command and digest in command and self.origin in command,
            "trusted launch metadata missing",
        )
        require(
            "3<<'HOPAXIS_CLAIM'" in command and " --automated" not in command, "missing private channel"
        )
        secret = command.split("3<<'HOPAXIS_CLAIM'\n")[1].splitlines()[0]
        assert len(secret) == 52
        before_state = self.api("onboarding/" + self.node_id)
        assert before_state["install"].get("claimed") is None
        assert not loc("#paste-value").count()
        assert secret not in page.content()
        assert secret not in page.evaluate("JSON.stringify([localStorage,sessionStorage])")
        print(
            "PASS " + kind,
            "one click",
            round(time.monotonic() - before, 3),
            "s",
            len(command.encode()),
            "bytes",
        )
        return command, secret

    @staticmethod
    def watch(vm, digest):
        # Independent, read-only sampling on the guest. Take only a hash as
        # input. Return counts, never process arguments or environments.
        result = j.ssh(
            vm,
            """python3 -I -B - <<'PY'
import glob, hashlib, os, re, time
until = time.monotonic() + 40
ticket = '%s'
samples, helpers = 0, 0
while time.monotonic() < until:
    samples += 1
    for base in glob.glob('/proc/[0-9]*'):
        for suffix in ('cmdline','environ'):
            try:
                with open(base + '/' + suffix, 'rb') as f:
                    raw = f.read(1048576)
            except OSError:
                continue
            if b'hopaxis-claim-linux-' in raw and b'--scope' in raw:
                helpers += 1
            if re.search(rb'lease[.][a-zA-Z0-9+/]{120,}', raw) or any(
                    hashlib.sha256(v).hexdigest() == ticket for v in re.findall(rb'[A-Za-z0-9]{52}', raw)):
                print('unexpected credential')
                raise SystemExit
    if os.path.isfile('/etc/hopaxis/.node-install/online'):
        break
    time.sleep(.025)
print(samples, helpers)
PY"""
            % digest,
            timeout=50,
        )
        require(re.fullmatch(r"[0-9]+ [0-9]+", result), "unexpected credential or sampling failure")
        require(int(result.split()[0]) >= 3, "missing process samples")
        print("PASS process argv and environment samples (passes / helper sightings)", result)

    def paste(self, vm, command, secret, kind):
        if self.args.watch and kind != "replay":
            with ThreadPoolExecutor(1) as pool:
                observed = pool.submit(self.watch, vm, j.sha(secret.encode()))
                self.terminal(vm, command, secret, kind)
                observed.result()
        else:
            self.terminal(vm, command, secret, kind)

    def terminal(self, vm, command, secret, kind):
        before = time.monotonic()
        terminal = j.Terminal(vm, command, "native")
        try:
            events = {}
            for part in ([] if kind == "replay" else ["验证节点安装版本", "已验证控制器"]) + [
                "3/3",
                "认证心跳与所需驱动已确认",
                terminal.prompt,
            ]:
                v = terminal.read(
                    part, terminal.prompt, terminal.fingerprint, terminal.token_prompt, timeout=165
                )
                if v != part:
                    terminal.secrets = [secret]
                    raise AssertionError("unexpected prompt: " + "\n".join(terminal.safe_tail())[-740:])
                events[part] = round(time.monotonic() - before, 3)
            printed = terminal.data.decode("utf-8", "replace").split("HOPAXIS_CLAIM")[-1]
            assert secret not in printed
            print("PASS", kind, "one paste, no answers", events)
        finally:
            terminal.close()

    def network(self):
        return self.api("management-traffic?node=" + self.node_id)

    def settled(self, earlier=None):
        def fresh():
            try:
                s = self.network()
                if (
                    s["online"]
                    and s["stream"]
                    and s.get("opened") != earlier
                    and s.get("stream_protocol") == "HTTP/2.0"
                ):
                    return s
            except Exception:
                pass

        return wait(fresh, "multiplexed event stream did not recover", 65)

    def benchmark(self, vm):
        """Linux TCP_INFO deltas count both TLS layers once at the outer socket."""
        seconds = self.args.measure
        if not seconds:
            return
        self.settled()
        observation = r"""set -eu
python3 -I -B - <<'PY'
import json,pathlib,re,subprocess,time
P=pathlib.Path
def cmd(*argv):return subprocess.check_output(argv,text=True).strip()
def stat(name):return cmd("systemctl","show","hopaxis-node.service","-p",name,"--value")
def sample():
 sockets=cmd('ss','-tinH','state','established','dst','192.0.2.1:PORT')
 def total(q):return sum(map(int,re.findall(q+r':(\d+)',sockets)))
 conns=[v for v in sockets.splitlines() if '192.0.2.1:PORT' in v]
 processes=(P('/sys/fs/cgroup'+stat('ControlGroup'))/'cgroup.procs').read_text().split()
 rss=fds=0
 for pid in processes:
  d=P('/proc')/pid
  rss+=int(re.search(r'VmRSS:\s*(\d+)',(d/'status').read_text()).group(1))
  fds+=len(list((d/'fd').iterdir()))
 statlines=[line.split() for line in P('/proc/net/snmp').read_text().splitlines() if line.startswith('Tcp:')]
 opened=int(statlines[1][statlines[0].index('ActiveOpens')])
 return dict(t=time.monotonic(),conns=len(conns),rx=total('bytes_received'),tx=total('bytes_sent'),
             fds=fds,rss=rss,opened=opened,cpu=int(stat('CPUUsageNSec')))
s=sample()
samples=[s]
while time.monotonic()-s['t']<SECONDS:
 time.sleep(min(4,SECONDS-(time.monotonic()-s['t'])) if time.monotonic()-s['t']<SECONDS-.001 else .01)
 samples.append(sample())
print(json.dumps(samples))
PY""".replace("PORT", str(self.public)).replace("SECONDS", str(seconds))
        data = json.loads(j.ssh(vm, observation, timeout=seconds + 24))
        head, end = data[0], data[-1]
        period = end["t"] - head["t"]
        rec = dict(
            mode=self.args.mode,
            seconds=round(period, 2),
            tcp_received=end["rx"] - head["rx"],
            tcp_sent=end["tx"] - head["tx"],
            cpu_percent=round((end["cpu"] - head["cpu"]) / 1e7 / period, 4),
            tcp_connections=sorted(set(d["conns"] for d in data)),
            active_opens=end["opened"] - head["opened"],
            rss_kib=[min(d["rss"] for d in data), max(d["rss"] for d in data)],
            descriptors=[min(d["fds"] for d in data), max(d["fds"] for d in data)],
        )
        rec["apply_ms"] = []
        catalog = self.api("state")["catalog"]
        for n in range(5):
            catalog["services"][0]["target"] = f"{HOST}:{j.ECHO + (n + 1) % 2}"
            begin = time.monotonic()
            self.apply(catalog)
            rec["apply_ms"].append(round(1000 * (time.monotonic() - begin), 2))
        catalog["services"][0]["target"] = f"{HOST}:{j.ECHO}"
        self.apply(catalog)
        print("Linux measurements", json.dumps(rec))
        if self.args.out:
            (self.args.out / (self.args.mode + "-measurement.json")).write_text(json.dumps(rec, indent=2))
        assert rec["tcp_connections"] == [1] and rec["tcp_received"] > 0 and rec["tcp_sent"] > 0

    def resilience(self, vm, expected, command, secret):
        if not self.args.resilience:
            return

        def same():
            current = self.api("onboarding/" + self.node_id)
            assert (
                current["node_key"] == expected["node_key"]
                and current["install"]["serial"] == expected["install"]["serial"]
            )
            assert current["install"]["activated"] == expected["install"]["activated"]

        before = self.settled()
        # The identical pasted command must only check the already active service.
        self.paste(vm, command, secret, "replay")
        same()
        print("PASS replay did not reenroll")
        stamp = before["opened"]
        self.reload()
        wait(lambda: self.network()["last_seen"] > before["last_seen"], "reload stopped traffic", 40)
        self.settled()
        same()
        print("PASS Caddy hot reload")
        for n in range(3):
            stamp = self.settled()["opened"]
            self.stop()
            j.echo(vm, self.published)
            self.start(leaf=2 if n % 2 == 0 else 1)
            restored = self.settled(stamp)
            same()
            print("PASS Caddy restart and certificate replacement", n + 1, restored["stream_protocol"])

        # Force authenticated polling; restore event wakeups on the same endpoint.
        def poll(only):
            config = self.api("management-traffic")["config"]
            self.api(
                "management-traffic",
                dict(
                    revision=config["revision"],
                    action="override",
                    nodes=[self.node_id],
                    policy=dict(mode="balanced", poll_only=only),
                ),
            )

        poll(True)
        wait(lambda: not self.network()["stream"] and self.network()["online"], "no secure polling", 42)
        initial = self.network()["last_seen"]
        wait(lambda: self.network()["last_seen"] > initial, "no authenticated poll", 45)
        poll(False)
        self.settled()
        same()
        print("PASS authenticated polling and SSE recovery")
        docker = self.args.mode in ("docker", "compose")
        stamp = self.settled()["opened"]
        j.ssh(
            vm,
            "docker restart hopaxis-node" if docker else "systemctl restart hopaxis-node.service",
            timeout=60,
        )
        self.settled(stamp)
        same()
        j.echo(vm, self.published)
        print("PASS Node service restart, certificate retained")
        stamp = self.settled()["opened"]
        j.guest_task("stop", vm.name)
        j.guest_task("start", vm.name)
        self.settled(stamp)
        same()
        j.echo(vm, self.published)
        print("PASS VM cold restart, autostart and data plane")

    def contested(self, vm, kind, secret, command):
        trace = re.search(r"HOPAXIS_INSTALL_TRACE='([0-9a-f]{32})'", command).group(1)

        def expect_rejected(cmd, substring, reason):
            term = j.Terminal(vm, cmd, "native")
            try:
                assert (
                    term.read(term.prompt, term.fingerprint, term.token_prompt, timeout=50) == term.prompt
                )
                text = term.data.decode("utf-8", "replace").split("HOPAXIS_CLAIM")[-1]
                require(substring in text and secret not in text, "missing safe diagnostic " + substring)
                hint = self.api("installation-stage/" + trace)
                require(
                    hint.get("stage") == "failed" and hint.get("reason") == reason,
                    "missing progress diagnostic " + reason,
                )
                expect(self.p.locator("#join-progress")).to_contain_text(
                    "公钥不符" if reason == "inner-pin" else reason[-3:], timeout=7000
                )
                assert not self.api("onboarding/" + self.node_id)["install"].get("claimed")
                j.ssh(vm, "test ! -e /etc/hopaxis/.node-install && test ! -e /usr/local/bin/hopaxis")
            finally:
                term.close()

        expect_rejected(command.replace(self.inner, "a" * 64), "控制器公钥", "inner-pin")
        for status in (403, 404, 502):
            self.reload(block=f"respond /api/v2/node/channel {status}")
            expect_rejected(command, "HTTP " + str(status), "ws-" + str(status))
        self.reload(block=f"respond /releases/{self.args.version}/hopaxis-linux-arm64 503")
        print(
            "PASS wrong pin and blocked WebSocket 403/404/502 have distinct diagnostics, no credential use"
        )
        original = self.published
        self.published = port()
        with self.machine("competitor") as other:
            contenders = [j.Terminal(m, command, "native") for m in [vm, other]]
            try:
                winners = []
                for participant, term in enumerate(contenders):
                    assert (
                        term.read(term.prompt, term.fingerprint, term.token_prompt, timeout=120)
                        == term.prompt
                    )
                    text = term.data.decode("utf-8", "replace").split("HOPAXIS_CLAIM")[-1]
                    assert secret not in text
                    if "已验证控制器并绑定本机" in text:
                        winners.append(participant)
                        if "无法保存短期续办密钥" in text:
                            raise AssertionError("test kernel lacks keyring support")
                        require("无可用的已核验下载" in text, "incomplete download was not rejected")
                    else:
                        require("认领冲突" in text, "unexpected other machine status")
            finally:
                for term in contenders:
                    term.close()
            assert len(winners) == 1
            winner = [vm, other][winners[0]]
            if winner == vm:
                self.published = original
            for machine in (other, vm):
                j.ssh(
                    machine,
                    "test ! -f /etc/hopaxis/node.env && test -z \"$(find /tmp -maxdepth 1 -name 'hopaxis-*' -print -quit)\"",
                )
            state = self.api("onboarding/" + self.node_id)
            assert state["install"].get("claimed") and not state["online"] and not state.get("node_key")
            self.reload()
            print(
                "PASS one of two clean guests claimed, interrupted image download left no service or staging files"
            )
            self.paste(winner, command, secret, kind)
            self.check(winner, kind, secret, command)
            assert (
                self.api("onboarding/" + self.node_id)["install"]["claimed"] == state["install"]["claimed"]
            )
            print("PASS only the original claimant resumed with the same unextended grant")

    def verify_old_guard(self, vm, command, secret):
        # Negative cases run separately from the one-paste recovery timing.
        # No on-disk files are changed to synthesize these conflicts.
        unit = "systemctl show -p MainPID --value hopaxis-node.service"
        pid = j.ssh(vm, unit)
        assert int(pid) > 0
        for bad in [
            command.replace("--id '" + self.node_id + "'", "--id 'other-host'"),
            command.replace(self.inner, "b" * 64),
        ]:
            assert bad != command
            terminal = j.Terminal(vm, bad, "native")
            try:
                assert (
                    terminal.read(terminal.prompt, terminal.fingerprint, terminal.token_prompt, timeout=40)
                    == terminal.prompt
                )
                text = terminal.data.decode("utf-8", "replace").split("HOPAXIS_CLAIM")[-1]
                require(secret not in text and "未更换原身份" in text, "missing original identity guard")
            finally:
                terminal.close()
            assert j.ssh(vm, unit) == pid and self.key(vm) == self.old_key
            assert j.ssh(vm, "/usr/local/bin/hopaxis version") == "v2.6.3"
            assert not self.api("onboarding/" + self.node_id)["install"].get("claimed")
        print(
            "PASS old ID and SPKI conflicts rejected before claim; original process, key and binary preserved"
        )

    def fresh(self, vm):
        kind = self.args.mode
        with self.server(self.args.binary, self.args.packages, self.args.version) as (pwd, digest):
            with self.page(pwd):
                self.open(create=kind not in LEGACY)
                command, secret = self.copy(vm, kind, self.args.version, digest)
                if self.args.recovery_conflicts:
                    self.verify_old_guard(vm, command, secret)
                if self.args.faults:
                    assert kind == "native" and not self.args.close_browser
                    return self.contested(vm, kind, secret, command)
                if not self.args.close_browser:
                    self.paste(vm, command, secret, kind)
                    return self.check(vm, kind, secret, command)
            self.paste(vm, command, secret, kind)
            with self.page(pwd):
                print("PASS installation completed while browser was closed")
                self.check(vm, kind, secret, command)

    def check(self, vm, kind, secret, command):
        def fresh():
            v = self.api("onboarding/" + self.node_id)
            return (
                v
                if v["online"] and v["version"] == self.args.version and v["install"].get("activated")
                else None
            )

        info = wait(fresh, "authenticated heartbeat missing")
        assert "native" in info["drivers"]
        if kind == "recovery":
            assert self.key(vm) == self.old_key
            assert j.ssh(vm, "stat -Lc %i /var/lib/hopaxis/node/node.db") == self.old_inode
            assert len(self.api("state")["nodes"]) == 1
            if self.args.lost_reply:
                public = j.ssh(
                    vm,
                    """python3 -I -B - <<'PY'
import sqlite3,json
db = sqlite3.connect("file:/var/lib/hopaxis/node/node.db?mode=ro",uri=True)
print(json.loads(db.execute("select v from kv where k='identity'").fetchone()[0])['Pair']['cert'])
PY""",
                )
                assert public == self.issued.strip()
                print("PASS original certificate recovered byte for byte")
            print("PASS same original Node key, DB inode and ID, one registered node")
        if kind in ("docker", "compose"):
            assert {"realm", "gost"} <= set(info["drivers"])
        for log in [self.access, self.tmp / "origin.log", self.front_log]:
            if log.is_file():
                assert secret.encode() not in log.read_bytes()
        raw = j.ssh(
            vm,
            """set -eu
cat /proc/[0-9]*/cmdline /proc/[0-9]*/environ 2>/dev/null || :
journalctl --no-pager -u hopaxis-node.service -n 100
find /etc/hopaxis/ -type f -size -500k -exec cat {} + 2>/dev/null || :
if command -v docker >/dev/null; then docker inspect hopaxis-node;docker logs hopaxis-node 2>&1;fi""",
        )
        assert secret not in raw
        print(
            "PASS matching certificate, Node capabilities, no ticket in process or service metadata or proxy logs"
        )
        self.apply(
            {
                "nodes": [
                    {
                        "id": self.node_id,
                        "address": HOST,
                        "name": "隔离测试节点",
                        "bind": HOST,
                        "pool": str(j.ENTRY),
                    }
                ],
                "templates": [
                    {
                        "id": "loop",
                        "name": "内网回显",
                        "driver": "native",
                        "protocol": "tcp",
                        "meter": True,
                        "allow": [HOST],
                        "paths": [{"entry": self.node_id}],
                    }
                ],
                "services": [
                    {"id": "echo", "template_id": "loop", "target": f"{HOST}:{j.ECHO}", "port": j.ENTRY}
                ],
            }
        )
        j.echo(vm, self.published)
        print("PASS real assignment and TCP echo", kind)
        self.benchmark(vm)
        self.resilience(vm, info, command, secret)


def run(args):
    if (args.lost_reply or args.recovery_conflicts) and args.mode != "recovery":
        raise SystemExit("Use --mode recovery with a recovery fault")
    if args.faults and (args.mode != "native" or args.close_browser):
        raise SystemExit("Use --mode native and an open browser for --faults")
    if args.measure and (args.measure < 5 or args.mode not in ("direct", "native")):
        raise SystemExit("Use --mode native or direct and at least five seconds for --measure")
    for tag, files, binary in (
        [("v2.6.3", args.old_packages, args.old_control)] if args.mode in LEGACY else []
    ) + ([(args.version, args.packages, args.binary)] if args.mode != "baseline" else []):
        if (
            not re.fullmatch(r"v2\.[0-9]{1,4}\.[0-9]{1,4}", tag)
            or not files
            or not (files / tag / "SHA256SUMS").is_file()
        ):
            raise SystemExit("Missing release directory and SHA256SUMS: " + tag)
        if not args.runtime_image and (not binary or not binary.is_file()):
            raise SystemExit("Provide a matching controller or --runtime-image")
        if args.published:
            pin = (j.REPO / "scripts" / "release-pins" / (tag + ".sha256")).read_text().strip()
            require(
                j.sha((files / tag / "SHA256SUMS").read_bytes()) == pin,
                "published manifest does not match " + tag,
            )
    with tempfile.TemporaryDirectory(prefix="hopaxis-caddy-") as d:
        site = Site(Path(d).resolve(), args)
        try:
            if args.mode != "direct":
                site.start()
            with site.machine(args.mode) as vm:
                if args.mode in LEGACY:
                    site.old(vm)
                if args.mode != "baseline":
                    site.fresh(vm)
        finally:
            site.stop()


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    for name in ("caddy", "old-control", "old-packages", "binary", "packages", "out"):
        cli.add_argument("--" + name, type=Path, required=name == "caddy")
    cli.add_argument("--mode", choices=[*LEGACY, "native", "direct", "docker", "compose"], required=True)
    cli.add_argument(
        "--published",
        action="store_true",
        help="Require the post-publication manifest pins in scripts/release-pins",
    )
    cli.add_argument(
        "--recovery-conflicts",
        action="store_true",
        help="Try a mismatched ID and controller key before recovering",
    )
    cli.add_argument("--resilience", action="store_true")
    cli.add_argument("--close-browser", action="store_true")
    cli.add_argument("--faults", action="store_true")
    cli.add_argument(
        "--lost-reply",
        action="store_true",
        help="Recovery only. Drop a real v2.6.3 enrollment response before local persistence.",
    )
    cli.add_argument(
        "--runtime-image",
        help="Isolated local Docker runtime to execute the real ARM64 Linux release as controller",
    )
    cli.add_argument(
        "--signed", action="store_true", help="Require and verify a temporary signed mirror manifest"
    )
    cli.add_argument(
        "--watch", action="store_true", help="Sample guest process metadata during the real installation"
    )
    cli.add_argument("--measure", type=int, default=0)
    cli.add_argument("--version", default="v2.18.0")
    run(cli.parse_args())

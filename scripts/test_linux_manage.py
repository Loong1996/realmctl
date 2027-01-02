#!/usr/bin/env python3
"""Release tools on relocated trees, fake Docker/systemd/OpenRC and synthetic data only."""
import contextlib
import copy
import hashlib
import importlib.util
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import types
import unittest
from unittest import mock

import test_china_install as china

ROOT = Path(__file__).resolve().parents[1]
SCRIPTS = ROOT / "scripts"
SHA = "a" * 64
CID = "c" * 64
IMAGE = "sha256:" + "b" * 64
ORIGIN = "ghcr.io/loong1996/hopaxis:"
LOCAL = "hopaxis-local-update:"


class ImageStore:
    """Only the Docker image and reference queries used during a cleanup."""
    def __init__(self):
        self.images, self.users, self.volumes = {}, {}, set()
        self.removed = []

    def add(self, image, version, *tags):
        self.images[image] = {
            "Id": image, "Os": "linux", "RepoTags": list(tags), "Config": {
                "User": "65532:65532", "Entrypoint": ["/usr/local/bin/hopaxis"],
                "Labels": {"org.opencontainers.image.title": "HopAxis",
                           "org.opencontainers.image.source": "https://github.com/Loong1996/HopAxis",
                           "org.opencontainers.image.version": version},
            },
        }
        return self.images[image]

    def __call__(self, *args):
        if args == ("volume", "ls", "--quiet", "--filter", "label=io.hopaxis.install"):
            return "\n".join(self.volumes)
        if args[:-1] == ("container", "ls", "--all", "--quiet", "--no-trunc", "--filter"):
            assert args[-1].startswith("ancestor=")
            return "\n".join(self.users.get(args[-1].split("=")[1], ()))
        if args[:4] == ("image", "ls", "--no-trunc", "--quiet"):
            assert args[4:6] == ("--filter", "reference=" + LOCAL + "*")
            assert args[6:] in ((), ("--filter", "reference=" + ORIGIN + "2.*"))
            # Do not rely on the engine filter alone for ownership.
            return "\n".join(self.images)
        ref = args[-1]
        image = next((key for key, row in self.images.items() if ref in row["RepoTags"]), ref)
        if args[:-1] == ("image", "inspect", "--format", "{{json .}}"):
            if image not in self.images:
                raise SystemExit("missing")
            return json.dumps(self.images[image])
        if args[:-1] == ("image", "rm", "--no-prune"):
            assert not self.volumes and not self.users.get(image)
            if ref != image:
                self.images[image]["RepoTags"].remove(ref)
            else:
                assert len(self.images[image]["RepoTags"]) <= 1
                del self.images[image]
            self.removed.append(ref)
            return ""
        raise AssertionError(args)


def helper():
    spec = importlib.util.spec_from_file_location("linux_manager", SCRIPTS / "hopaxis-manage-linux.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class Install(unittest.TestCase):
    def setUp(self):
        self.host = h = china.Downloads()
        h.setUp()
        self.addCleanup(h.doCleanups)
        self.root = h.root
        self.offline = ["--offline", h.release]
        self.tools = h.commands
        self.cli = h.local_install
        raw = self.cli.read_text().replace("/etc/init.d", '"$ROOT"/etc/init.d').replace(
            "/etc/runlevels", '"$ROOT"/etc/runlevels').replace("/etc/rc?", '"$ROOT"/etc/rc?')
        raw = raw.replace("safe_cli_dir /etc &&", 'safe_cli_dir "$ROOT/etc" &&')
        self.cli.write_text(raw)
        h.stub("python3", 'exec "' + sys.executable + '" "$@"')
        for name in ("apt-get", "dnf", "apk", "rc-update", "rc-service", "update-rc.d"):
            h.stub(name, 'echo "$0 $*" >> "$ROOT/forbidden"; exit 97')
        h.stub("flock", '[ "$*" = "-n 8" ]')
        h.stub("ps", 'echo "${PROVIDER:-init}"')
        h.stub("timedatectl", 'echo "${NTP:-no}"')
        h.stub("systemctl", r"""
case "$*" in
    --version) echo 'systemd 253' ;;
    *chronyd.service*LoadState*) echo loaded ;;
    *LoadState*) echo not-found ;;
    *ActiveState*) echo inactive ;;
    *UnitFileState*) echo disabled ;;
    *'enable --now chronyd.service') echo "$*" >> "$ROOT/time" ;;
    *'is-active --quiet chronyd.service') test -s "$ROOT/time" ;;
    *) exit 9 ;;
esac""")
        (self.root / "run/systemd/system").mkdir(parents=True)
        self.files = dict(h.files, **china.WORKERS)
        for name in ("hopaxis-manage.sh", "hopaxis-manage-linux.py", "join-node.sh", "install-panel-docker.sh"):
            self.files[name] = (SCRIPTS / name).read_bytes()
        self.files["install.sh"] = self.cli.read_bytes()
        for name, data in self.files.items():
            dst = h.release / name
            dst.parent.mkdir(parents=True, exist_ok=True)
            dst.write_bytes(data)
        (h.release / "SHA256SUMS").write_bytes(china.manifest(self.files))

    def execute(self, *args, **env):
        return self.host.run_script(self.cli, *args, *self.offline, **env)

    def tearDown(self):
        self.assertFalse((self.root / "forbidden").exists())

    def test_commands_only(self):
        self.host.stub("stat", 'case "$2" in %u) echo 0;; %a) echo 700;; %u:%a) echo 0:700;; *) exit 9;; esac')
        (self.root / "usr/local").mkdir(parents=True, exist_ok=True)
        (self.root / "etc").mkdir(exist_ok=True)
        self.execute("--commands-only")
        command = self.root / "usr/local/bin/hopaxis"
        self.assertEqual(command.read_bytes(), self.files[china.BINARY])
        self.assertEqual((self.root / "etc/hopaxis/.installed-hopaxis").read_text().strip(), china.digest(command.read_bytes()))
        self.assertFalse((self.root / "etc/systemd/system").exists())
        self.execute("--commands-only")
        command.write_text("previous launcher")
        self.execute("--commands-only")
        self.assertEqual(command.read_text(), "previous launcher")
        cli = command.with_name("hopaxis-cli")
        self.assertEqual(cli.read_bytes(), self.files[china.BINARY])
        cli.write_text("custom")
        self.execute("--commands-only", ok=False)
        self.assertEqual(cli.read_text(), "custom")
        self.execute("node", "--commands-only", ok=False)

    def test_controller_default_update_grant(self):
        (self.root / "run/systemd/system").rmdir()
        self.host.stub("systemctl", 'case "$*" in --version) echo "systemd 253";; *) exit 8;; esac')
        drop = self.root / "etc/systemd/system/hopaxis-controller.service.d/90-hopaxis-updates.conf"
        self.execute("controller", "--init", "systemd")
        self.assertEqual(drop.read_text(), "[Service]\nEnvironment=HOPAXIS_ALLOW_UPDATES=1\nKillMode=mixed\n")
        drop.unlink()
        drop.parent.rmdir()
        self.execute("controller", "--init", "systemd")
        self.assertFalse(drop.exists(), "a subsequent repair must not restore an operator opt-out")

    def test_controller_explicit_update_opt_out(self):
        (self.root / "run/systemd/system").rmdir()
        self.execute("controller", "--init", "systemd", "--no-updates")
        self.assertFalse((self.root / "etc/systemd/system/hopaxis-controller.service.d").exists())

    def test_standalone_dependencies(self):
        def block(path, name):
            return path.read_text().split("# Shared " + name + ".", 1)[1].split("# End shared " + name + ".", 1)[0]
        install = ROOT / "install.sh"
        for path in (ROOT / "internal/bootstrap/launch.sh", ROOT / "deploy/docker/load-image.sh",
                     *(SCRIPTS / name for name in ("install-node.sh", "install-panel-docker.sh",
                      "join-node.sh", "setup-bbr.sh", "setup-updates.sh", "hopaxis-manage.sh", "fetch-drivers.sh"))):
            self.assertEqual(block(path, "dependency hints"), block(install, "dependency hints"))
        for path in (SCRIPTS / "join-node.sh", SCRIPTS / "install-panel-docker.sh"):
            self.assertEqual(block(path, "host CLI"), block(install, "host CLI"))
        hints = "# " + block(install, "dependency hints")
        for package, cmd in [("apt-get", "apt-get update && apt-get install -y"), ("yum", "yum install -y"),
                             ("dnf", "dnf install -y"), ("apk", "apk add"), ("pacman", "pacman -S --needed"),
                             ("zypper", "zypper --non-interactive install")]:
            tools = self.root / ("tools-" + package)
            tools.mkdir()
            target = tools / package
            target.write_text('#!/bin/sh\necho bad >"$ROOT/forbidden"\n')
            target.chmod(0o755)
            for tool in ("curl", "docker", "python3"):
                result = subprocess.run(["/bin/sh", "-c", hints + '\nmissing_tool "$1"', "sh", tool],
                                        capture_output=True, text=True, env=dict(ROOT=str(self.root),PATH=str(tools)))
                self.assertEqual(result.returncode, 1)
                self.assertIn("缺少 " + tool, result.stderr)
                self.assertIn(cmd, result.stderr)
                self.assertIn("docker" if tool == "docker" else tool[:4], result.stderr.splitlines()[1])

    def test_time_opt_in_and_preservation(self):
        self.execute()
        for env in ({"PROVIDER": "chronyd"}, {"PROVIDER": "systemd-timesyn"}, {"PROVIDER": "ptp4l"}, {"NTP": "yes"}):
            self.execute("--time-sync", **env)
        log = self.root / "time"
        self.assertFalse(log.exists())
        self.execute("--time-sync")
        self.assertEqual(log.read_text().splitlines(), ["--system enable --now chronyd.service"])
        self.execute("--time-sync", NTP="unknown", ok=False)
        for script in (self.cli, SCRIPTS / "install-panel-docker.sh"):
            self.assertIn("enable_time_sync", script.read_text())
        blocks = [p.read_text().split("# Shared opt-in time sync.")[1].split("# End shared opt-in time sync.")[0]
                  for p in (ROOT / "install.sh", SCRIPTS / "install-panel-docker.sh")]
        self.assertEqual(*blocks)

    def test_manager_install_and_tamper(self):
        file = self.host.release / "hopaxis-manage-linux.py"
        file.write_bytes(b"tampered")
        self.execute("--manage-only", ok=False)
        installed = self.root / "usr/local/bin/hopaxis-manage"
        self.assertFalse(installed.exists())
        file.write_bytes(self.files[file.name])
        self.execute("--manage-only")
        self.assertEqual(installed.read_bytes(), self.files["hopaxis-manage.sh"])
        self.assertFalse(self.host.program.exists())
        installed.write_bytes(b"custom")
        self.execute("--manage-only", "--upgrade", ok=False)
        self.assertEqual(installed.read_bytes(), b"custom")

    def test_tools_offline_and_grants(self):
        h = self.host
        h.stub("nginx", "echo 'configure arguments: --with-stream'")
        h.stub("socat", 'test "$1" = -V && echo "#define WITH_TCP 1"')
        self.execute("--tools-only", "--tools", "nginx,socat,realm,gost")
        lib = self.root / "usr/local/lib/hopaxis"
        self.assertEqual((lib / "gost").read_bytes(), b"gost")
        self.assertFalse(h.program.exists())
        self.execute("--tools-only", "--tools", "socat", "--packages", ok=False)
        h.stub("nginx", "echo 'configure arguments: --with-stream_ssl_module'")
        self.execute("--tools-only", "--tools", "nginx", ok=False)
        source = self.root / "authorized-fxp"
        source.write_bytes(b"synthetic")
        pin = hashlib.sha256(source.read_bytes()).hexdigest()
        args = ["--tools-only", "--tools", "fxp", "--fxp", source]
        self.execute(*args, pin, ok=False)
        self.execute(*args, SHA, "--trusted-fxp-peers", ok=False)
        self.assertFalse((lib / "fxp").exists())
        h.stub("systemctl", """case "$*" in
    --version) echo 'systemd 253' ;;
    *LoadState*) echo not-found ;;
    *ActiveState*) echo inactive ;;
    *FragmentPath*|daemon-reload) : ;;
    *) exit 9 ;;
esac""")
        self.execute("node")
        self.execute(*args, pin, "--trusted-fxp-peers")
        self.assertEqual((lib / "fxp").read_bytes(), b"synthetic")
        env = (self.root / "etc/hopaxis/fxp.env").read_text()
        self.assertIn("HOPAXIS_FXP_SHA256=" + pin, env)
        self.assertNotIn("PLAINTEXT", env)
        self.assertTrue((self.root / "etc/systemd/system/hopaxis-node.service.d/60-fxp.conf").exists())

    def test_opt_in_transport_components(self):
        h = self.host
        h.stub("systemctl", """case "$*" in
    --version) echo 'systemd 253' ;;
    *LoadState*) echo not-found ;;
    *ActiveState*) echo inactive ;;
    *FragmentPath*|daemon-reload) : ;;
    *) exit 9 ;;
esac""")
        # A fixed test pin and a synthetic ELF header keep this unit independent
        # from any third-party runtime. Both transports still require approval.
        lib = self.root / "usr/local/lib/hopaxis"
        cfg = self.root / "etc/hopaxis"
        fxp = "forwardx-fxp-linux-amd64"
        wg = "hopaxis-forwardxwg-linux.tar.gz"
        fxp_data, adapter = b"synthetic-fxp", b"standalone-adapter"
        old = "1f9a7e658b0d54f3e119b046e32afff90e20cf7fa4879c544c8d157583e3740a"
        self.assertIn(old, self.cli.read_text())
        self.cli.write_text(self.cli.read_text().replace(old, china.digest(fxp_data)))
        self.execute("node")
        args = ["--tools-only", "--tools", "fxp,forwardxwg", "--fxp-release"]
        self.execute(*args, ok=False)
        args += ["--trusted-fxp-peers"]
        self.execute(*args, ok=False)
        args += ["--allow-forwardxwg"]
        def prepare(body):
            blob = china.archive({"forwardxwg/bin/forwardxwg-amd64": adapter,
                                  "forwardxwg/SHA256SUMS": china.manifest({"bin/forwardxwg-amd64": body})})
            self.files[wg] = blob
            (h.release / wg).write_bytes(blob)
            (h.release / "SHA256SUMS").write_bytes(china.manifest(self.files))
        (h.release / fxp).write_bytes(fxp_data)
        prepare(b"bad")
        self.execute(*args, ok=False)
        self.assertFalse((lib / "forwardxwg").exists())
        prepare(adapter)
        (h.release / fxp).write_bytes(b"bad")
        self.execute(*args, ok=False)
        self.assertFalse((lib / "forwardxwg").exists())
        (h.release / fxp).write_bytes(fxp_data)
        self.execute(*args)
        self.assertEqual((lib / "fxp").read_bytes(), fxp_data)
        self.assertEqual((lib / "forwardxwg").read_bytes(), adapter)
        self.assertEqual((lib / wg).read_bytes(), self.files[wg])
        settings = (cfg / "forwardxwg.env").read_text()
        self.assertIn("HOPAXIS_ALLOW_FORWARDXWG=1", settings)
        self.assertIn("HOPAXIS_FORWARDXWG_SHA256=" + china.digest(adapter), settings)
        self.assertNotIn("ALLOW_MANAGED_WG", settings)
        self.assertIn("HOPAXIS_FXP_TRUSTED_PEERS=yes", (cfg / "fxp.env").read_text())
        self.assertTrue((self.root / "etc/systemd/system/hopaxis-node.service.d/61-forwardxwg.conf").exists())
        # Both assets can be staged from the explicitly selected mirror with
        # no GitHub fallback, including when an optional artifact is missing.
        m = china.MIRROR
        h.serve(m, {china.VERSION + "/" + wg: self.files[wg]})
        opts = {"HOPAXIS_SUMS_FILE": str(h.release / "SHA256SUMS"), "HOPAXIS_MIRROR_ONLY": "1"}
        reqs = h.run_script(self.cli, *args, "--mirror", m, ok=False, **opts)
        self.assertTrue(all(url.startswith(m + "/") for url in reqs))
        h.serve(m, {"forwardx/v2.3.314/" + fxp: fxp_data})
        reqs = h.run_script(self.cli, *args, "--mirror", m, **opts)
        self.assertEqual(reqs, [m + "/" + china.VERSION + "/" + wg, m + "/forwardx/v2.3.314/" + fxp])

    def test_packages_are_explicit_and_fixed(self):
        h = self.host
        h.stub("apt-get", 'echo "$*" >>"$ROOT/packages"')
        h.stub("nginx", "echo 'configure arguments: --with-stream'")
        h.stub("socat", 'test "$1" = -V && echo "#define WITH_TCP 1"')
        sums = str(h.release / "SHA256SUMS")
        args = [self.cli, "--tools-only", "--tools", "nginx,socat"]
        h.run_script(*args, HOPAXIS_SUMS_FILE=sums)
        self.assertFalse((self.root / "packages").exists())
        h.run_script(*args, "--packages", "--mirror", china.MIRROR, HOPAXIS_SUMS_FILE=sums, ok=False)
        self.assertFalse((self.root / "packages").exists())
        h.run_script(*args, "--packages", HOPAXIS_SUMS_FILE=sums)
        self.assertEqual((self.root / "packages").read_text().splitlines(),
                         ["-y --no-remove install nginx libnginx-mod-stream socat"])

    def test_panel_offline_manage_and_clock(self):
        self.check_panel(cache=True)

    def test_panel_opt_out_of_package_cache(self):
        self.check_panel(cache=False)

    def test_panel_online_github_policy(self):
        self.check_panel(cache=True, online=True)

    def check_panel(self, cache, online=False):
        # Run the Bash bootstrap through verified installation, Compose creation
        # and health checks, replacing only host paths, OS getters and commands.
        h = self.host
        script = self.root / "panel.sh"
        raw = (SCRIPTS / "install-panel-docker.sh").read_text()
        raw = raw.replace("$EUID", "0").replace("EUID", "0")
        raw = raw.replace("export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
                          'export PATH="$ROOT/commands:/usr/bin:/bin"')
        raw = raw.replace("env -i PATH=", 'env -i ROOT="$ROOT" PATH=')
        raw = raw.replace("/run/hopaxis-clock.lock", str(self.root / "run/hopaxis-clock.lock"))
        raw = raw.replace("out=/usr/local/bin", "out=" + str(self.root / "usr/local/bin"))
        raw = raw.replace("records=/etc/hopaxis", "records=" + str(self.root / "etc/hopaxis"))
        raw = raw.replace("safe_cli_dir /etc &&", 'safe_cli_dir "$ROOT/etc" &&')
        raw = raw.replace("/run/systemd/system", str(self.root / "run/systemd/system"))
        raw = raw.replace("/proc/sys/kernel/random/uuid", str(self.root / "uuid"))
        raw = raw.replace("/tmp/hopaxis-panel.", str(self.root / "tmp/hopaxis-panel."))
        raw = raw.replace("/var/run/docker.sock", str(self.root / "socket")).replace("-S $socket", "-f $socket")
        raw = raw.replace("while [[ $p != / ]]", 'while [[ $p != "$ROOT" ]]')
        # macOS ships Bash 3.2, use already-lowercase fixture values.
        if subprocess.check_output(["bash", "-c", 'echo "${BASH_VERSINFO[0]}"']).strip() == b"3":
            raw = raw.replace("${pin,,}", "$pin").replace("${2,,}", "$2").replace("${host,,}", "$host")
            raw = raw.replace("local -a mirrors=() roots=()", "local -a mirrors=() roots=()\n    set +u")
        script.write_text(raw)
        self.assertNotIn("/proc/sys", raw)
        self.assertNotIn("unix:///var/run", raw)
        (self.root / "uuid").write_text("a" * 32)
        (self.root / "socket").touch()
        h.stub("flock", 'test "$*" = "-n 8" || test "$*" = "-n 7"')
        h.stub("stat", 'case "$2" in %s) wc -c < "$3";; %a) echo 700;; %u) echo 0;; *) echo 0:700;; esac')
        h.stub("curl", """case "$*" in *'https://127.0.0.1:9800/healthz'*) echo '{"ok":true}' ;;
*) echo forbidden >>"$ROOT/forbidden"; exit 97 ;; esac""")
        version = "v2.6.1" if online else "dev"
        if online:
            # Only simulate the exact release endpoints, never a public download.
            (self.root / "release-path").write_text(str(h.release))
            h.stub("curl", r'''
case "$*" in *'https://127.0.0.1:9800/healthz'*) echo '{"ok":true}'; exit ;; esac
[ "$1" = -q ] || exit 97
while [ "$#" -gt 0 ] && [ "$1" != -o ]; do shift; done
[ "$#" = 3 ] || exit 97
case "$3" in
  https://github.com/Loong1996/HopAxis/releases/download/v2.6.1/*)
    name=${3##*/}
    cp "$(cat "$ROOT/release-path")/$name" "$2" ;;
  *) exit 97 ;;
esac''')
        (self.root / "panel-tag").write_text(version)
        (self.root / "test-panel-cli").write_bytes(self.files[china.BINARY])
        h.stub("sleep", "exit 97")
        hash_code = "import sys,hashlib; print(hashlib.sha256(sys.stdin.buffer.read()).hexdigest())"
        h.stub("sha256sum", f'exec "{sys.executable}" -I -B -c "{hash_code}"')
        h.stub("docker", r'''
project=hopaxis-panel
marker=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
id=cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc
image=sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
case "$*" in
    'compose version') : ;;
    'info --format {{.Architecture}}') echo amd64 ;;
    'container ls '*volume=*) echo "$id" ;;
    'container ls '*) if [ -f "$ROOT/created" ]; then echo "$id"; fi ;;
    'network ls '*|'volume ls '*|'image ls '*) : ;;
    'load -i '*) : ;;
    'image inspect --format {{.Id}} '*) echo "$image" ;;
    'image inspect --format '*) echo "linux/amd64 65532:65532 [/usr/local/bin/hopaxis] $(cat "$ROOT/panel-tag")" ;;
    'compose '*"config --quiet") : ;;
    'compose '*"create --pull never --no-build --no-recreate controller") touch "$ROOT/created" ;;
    'container inspect '*State.Running*) echo false ;;
    'container inspect '*)
        echo "$image 65532:65532 $marker $ROOT/panel/compose.yaml"
        if grep -q 'packages:/node-packages' "$ROOT/panel/compose.yaml"; then
            echo 'false true unless-stopped [ALL] 2'
            echo 'volume hopaxis-panel-data true'
            echo 'volume hopaxis-panel-packages true'
        else
            echo 'false true unless-stopped [ALL] 1'
            echo 'volume hopaxis-panel-data true'
        fi ;;
    'volume inspect '*) echo "local local default $marker" ;;
    "start $id") touch "$ROOT/started" ;;
    'cp '*':/usr/local/bin/hopaxis '*) cp "$ROOT/test-panel-cli" "$3" ;;
    'cp '*) echo synthetic >"$3" ;;
    *) echo "$*" >>"$ROOT/forbidden"; exit 97 ;;
esac''')
        image = china.archive({"manifest.json": json.dumps([{"Config": "blobs/sha256/" + "b"*64}]).encode(),
                               "index.json": json.dumps({"digest": IMAGE}).encode()})
        self.files["hopaxis-docker-linux-amd64.tar.gz"] = image
        (h.release / "hopaxis-docker-linux-amd64.tar.gz").write_bytes(image)
        manifest = china.manifest(self.files)
        (h.release / "SHA256SUMS").write_bytes(manifest)
        args = ["bash", script, "install", "--dir", self.root / "panel",
                "--time-sync", "--manage", "--version", version, "--sha256", china.digest(manifest)]
        if not online:
            args.extend(["--offline", h.release])
        env = dict(ROOT=str(self.root), TMPDIR=str(self.root / "tmp"), PATH=str(self.tools) + ":/usr/bin:/bin")
        if not cache:
            args.append("--no-node-cache")
        for extra in (["--check"], []):
            result = subprocess.run([*args, *extra], env=env, capture_output=True, text=True, timeout=20)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            for path in ("created", "started", "time", "usr/local/bin/hopaxis-manage", "panel/.ready"):
                self.assertEqual((self.root / path).exists(), not extra)
        self.assertIn("https://127.0.0.1:9800/admin", result.stdout)
        if not online:  # dev carries the new host commands, v2.6.1 did not
            self.assertEqual((self.root / "usr/local/bin/hopaxis").read_bytes(), self.files[china.BINARY])
        config = (self.root / "panel/compose.yaml").read_text()
        self.assertIn('127.0.0.1:9800:9800', config)
        self.assertIn('["controller", "--listen", ":9800"]', config)
        self.assertEqual("hopaxis-panel-packages" in config, cache)
        self.assertEqual("packages:/node-packages" in config, cache)
        self.assertIn('HOPAXIS_PROFILE: "full"', config)
        self.assertEqual('HOPAXIS_AUTO_CHECK: "1"' in config, online)
        self.assertEqual('HOPAXIS_MIRROR_ONLY: "1"' in config, not online)
        self.assertIn('HOPAXIS_SUMS_VERSION: "' + version + '"', config)
        self.assertIn('HOPAXIS_SUMS_SHA256: "' + china.digest(manifest) + '"', config)
        if cache:
            self.assertIn('HOPAXIS_NODE_PACKAGE_DIR: "/node-packages"', config)
        else:
            self.assertIn('HOPAXIS_NODE_PACKAGE_DIR: ""', config)
        if cache and not online:
            h.stub("python3", 'test "$1 $2" = "-I -B"\nshift 3\nprintf "%s\\n" "$@" > "$ROOT/checked"')
            folder = self.root / "panel"
            for action in ("uninstall", "purge"):
                result = subprocess.run(["bash", script, action, "--check", "--dir", folder], env=env,
                                        capture_output=True, text=True, timeout=20)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                expected = ["lifecycle", "controller", str(folder), "docker", "check"]
                self.assertEqual((self.root / "checked").read_text().splitlines(),
                                 expected + (["purge"] if action == "purge" else []))
            # A verified older helper must only receive status, never a purge
            # action with an option it might not understand.
            old_helper = b'# task == "panel"\n'
            old_sums = china.manifest({"hopaxis-manage-linux.py": old_helper})
            (folder / "hopaxis-panel.py").write_bytes(old_helper)
            (folder / ".panel-sums").write_bytes(old_sums)
            journal = folder / ".install"
            journal.write_text(journal.read_text().replace(china.digest(manifest), china.digest(old_sums)))
            result = subprocess.run(["bash", script, "purge", "--check", "--dir", folder], env=env,
                                    capture_output=True, text=True, timeout=20)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn("仅显示当前状态", result.stdout)
            self.assertEqual((self.root / "checked").read_text().splitlines(),
                             ["panel", "controller", "status", str(folder), "hopaxis-panel"])

    def test_explicit_mirror_no_fallback(self):
        self.host.serve(china.MIRROR + "/" + china.VERSION, {**self.files, "SHA256SUMS": china.manifest(self.files)})
        pin = china.digest(china.manifest(self.files))
        for mirror, ok in (("https://github.com", False), ("https://trusted.test/missing", False), (china.MIRROR, True)):
            urls = self.host.run_script(self.cli, "--mirror", mirror, HOPAXIS_SUMS_SHA256=pin,
                                        HOPAXIS_MIRROR_ONLY="0", ok=ok)
            self.assertTrue(all(url.startswith(mirror + "/") for url in urls))



class NativeJoin(unittest.TestCase):
    def fixture(self):
        import test_join_node as join
        h = join.TestJoinNode()
        h.setUp()
        self.addCleanup(h.doCleanups)
        return join, h

    def test_panel_first_and_backup(self):
        join, h = self.fixture()
        log = h.invoke(["native", *join.PUBLIC, "--panel-first"], [join.CHOOSE, join.SECRET],
                       **dict(h.mirror, HOPAXIS_MIRROR_ONLY="0"))
        pin = h.mirror["HOPAXIS_SUMS_SHA256"]
        self.assertLess(log.index("https://[::1]:9810/node-packages/" + pin), log.index("https://[::1]:9810/releases"))
        self.assertLess(log.index("https://[::1]:9810/releases"), log.index("https://download.example.cn"))
        self.assertNotIn("github.com", log)

    def test_join_alternate_managers(self):
        for init in ("openrc", "sysv"):
            with self.subTest(init=init):
                join, h = self.fixture()
                (h.root / "run/systemd/system").rmdir()
                (h.root / "etc/init.d").mkdir()
                for name in ("install.sh", "join-node.sh", "hopaxis-manage.sh"):
                    path = h.release / name
                    raw = path.read_text()  # test_join_node already relocates /etc/init.d.
                    path.write_text(raw.replace("/sbin/openrc-run", str(h.tools / "openrc-run")))
                # Exercise the real shell installer and join flow. A fake Python
                # launcher records init operations instead of touching accounts.
                for name in ("hopaxis-manage-linux.py", "install-panel-docker.sh"):
                    (h.release / name).write_bytes((SCRIPTS / name).read_bytes())
                join.write(h.tools / "python3", r'''
case "$3" in -c) exit 0 ;; esac
case "$4" in
  render) echo '#!/bin/sh'
          echo "# HopAxis $6"
          echo 'if [ "$1" = start ]; then echo active >"$ROOT/state"; fi' ;;
  prepare) test "$5" = node ;;
  init) cat "$ROOT/state" ;;
  *) exit 9 ;;
esac''')
                if init == "openrc":
                    join.write(h.tools / "openrc-run", "exit 98")
                    join.write(h.tools / "rc-update", 'test "$*" = "add hopaxis-node default"')
                    join.write(h.tools / "rc-service", 'test "$*" = "hopaxis-node start"; echo active >"$ROOT/state"')
                else:
                    join.write(h.tools / "update-rc.d", 'test "$1" = hopaxis-node')
                manifest = h.release / "SHA256SUMS"
                manifest.write_text("".join(join.sha(p) + "  " + p.name + "\n" for p in sorted(h.release.iterdir()) if p != manifest))
                log = h.invoke(["native", *join.PUBLIC, "--init", init, *h.offline], [join.CHOOSE, join.SECRET])
                self.assertNotIn("systemctl ", log)
                self.assertFalse(h.unit.exists())
                self.assertTrue((h.root / "etc/init.d/hopaxis-node").is_file())
                self.assertTrue((h.root / "usr/local/bin/hopaxis-manage").is_file())
                self.assertIn("已上线", h.out)
                self.assertTrue((h.cfg / ".node-install/online").is_file())
                self.assertFalse((h.cfg / "enrollment-token").read_bytes())


class Lifecycle(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.h = h = helper()
        for key in ("CONFIG", "LIB", "INIT", "SYSTEM", "STATE", "PRIVATE", "RUN", "PROC", "LOG"):
            path = self.root / key
            path.mkdir(mode=0o700)
            setattr(h, key, path)
        h.JOURNAL = h.CONFIG / ".node-install"
        h.PROGRAM = h.LIB / "hopaxis"
        h.DOCKER_SOCKET = self.root / "socket"
        h.UPDATE_DIR = self.root / "updates"
        h.BBR_STATE = self.root / "bbr"
        h.BBR_BOOT = self.root / "99-hopaxis-bbr.conf"
        h.safe_dir = self.safe
        h.run = mock.Mock(side_effect=AssertionError("unmocked command"))
        self.calls = []
        self.state = "inactive"
        self.drop = ""
        self.silent = contextlib.redirect_stdout(io.StringIO())
        self.silent.__enter__()
        self.addCleanup(self.silent.__exit__, None, None, None)
        (h.PROC / "self").mkdir()
        self.mounts = h.PROC / "self/mountinfo"
        self.mounts.write_text("1 0 1:2 / / rw - ext4 local rw\n")

    def safe(self, path, private=False):
        self.assertIn(self.root, path.parents)
        self.h.require(path.resolve(strict=True) == path and path.is_dir(), "目录不符")
        if private:
            self.assertEqual(path.stat().st_mode & 0o777, 0o700)

    def install(self, path, value):
        path.write_text(value)
        (self.h.CONFIG / (".installed-" + path.name)).write_text(self.h.digest(path))

    def system(self, *args, **kw):
        self.calls.append(args)
        if args[0] == self.h.PROGRAM:
            self.assertEqual(kw["input"], b"temporary-test-credential")
            return ""
        self.assertEqual(args[0], "systemctl")
        service = self.h.SYSTEM / "hopaxis-bbr.service" if args[-1] == "hopaxis-bbr.service" else self.service
        for field, value in (("ActiveState", self.state), ("FragmentPath", str(service)), ("DropInPaths", self.drop)):
            if "--property=" + field in args:
                return value
        self.assertTrue("daemon-reload" in args or "disable" in args)
        return ""

    def native(self, role):
        h = self.h
        self.service = h.SYSTEM / ("hopaxis-" + role + ".service")
        self.install(self.service, "unit")
        self.install(h.PROGRAM, "binary")
        self.data = h.PRIVATE / role
        self.data.mkdir(mode=0o700)
        (h.STATE / role).symlink_to(self.data, target_is_directory=True)
        (self.data / (role + ".db")).write_bytes(b"test")
        (h.CONFIG / (role + ".env")).write_text("HOPAXIS_PROFILE=light")
        h.run = self.system

    def test_local_command_guarded_purge(self):
        h = self.h
        self.native("node")
        drop = h.SYSTEM / "hopaxis-node.service.d"
        drop.mkdir()
        self.state = "active"
        conf = drop / "90-hopaxis-node-exec.conf"
        self.drop = str(conf)
        conf.write_text("[Service]\nExecPaths=/extra\n")
        with self.assertRaises(SystemExit):
            h.lifecycle("node", str(self.root), "purge", "yes")
        self.assertTrue(self.service.is_file())
        conf.write_text("[Service]\nExecPaths=/var/lib/private/hopaxis/node\n")
        journal = self.data / "update.json"
        journal.write_text('{"Candidate":"v2.10.0"}')
        with self.assertRaises(SystemExit):
            h.lifecycle("node", str(self.root), "purge", "yes")
        journal.write_text('{"Current":"v2.10.0","Candidate":""}')
        native_cache = self.data / "update-cache" / "v2.8.0"
        native_cache.mkdir(parents=True)
        (native_cache / "hopaxis-linux-arm64").write_bytes(b"cached")
        (self.data / "update-trust").mkdir()
        (self.data / "update-trust/v2.8.0").write_text(SHA)
        external = self.root / "shared-offline"
        external.mkdir()
        (external / "SHA256SUMS").write_text("shared")
        (self.data / "custom").symlink_to(external, target_is_directory=True)
        h.lifecycle("node", str(self.root), "purge", "check")
        self.assertTrue((native_cache / "hopaxis-linux-arm64").exists())
        self.assertTrue(self.service.is_file())
        self.assertFalse(any("stop" in call for call in self.calls))
        def stop(*args, **kw):
            if "stop" in args:
                self.assertEqual(args[-1],"hopaxis-node.service")
                self.state = "inactive"
                return ""
            return self.system(*args, **kw)
        h.run = stop
        h.lifecycle("node", str(self.root), "purge", "yes")
        self.assertFalse(self.service.exists())
        self.assertFalse(self.data.exists())
        self.assertFalse(drop.exists())
        self.assertFalse(h.PROGRAM.exists())
        self.assertEqual((external / "SHA256SUMS").read_text(),"shared")

    def test_local_command_shared_role(self):
        h = self.h
        self.native("controller")
        other = h.SYSTEM / "hopaxis-node.service"
        self.install(other, "another")
        with self.assertRaises(SystemExit):
            h.lifecycle("", str(self.root), "check")
        with self.assertRaises(SystemExit):
            h.lifecycle("", str(self.root), "purge", "yes")
        h.confirm = lambda phrase: self.assertEqual(phrase, "DELETE controller BACKUP-VERIFIED")
        h.run = lambda *args, **kw: "" if "stop" in args else self.system(*args, **kw)
        with contextlib.redirect_stderr(io.StringIO()):
            h.lifecycle("controller", str(self.root), "purge")
        self.assertTrue(other.is_file())
        self.assertTrue(h.PROGRAM.is_file())

    def test_local_command_network_state(self):
        import sqlite3
        h = self.h
        h.BBR_STATE.mkdir(mode=0o700)
        db = h.BBR_STATE / "host.db"
        (h.BBR_STATE / "host.db.lock").touch()
        with contextlib.closing(sqlite3.connect(db)) as conn:
            conn.execute("CREATE TABLE kv(k TEXT PRIMARY KEY,v BLOB NOT NULL)")
            conn.execute("INSERT INTO kv VALUES('host.binding.v1',?)",
                         (json.dumps({"Pin":SHA, "Node":"edge", "Instance":"bbr-host-v1-native-"+"a"*32}),))
            conn.commit()
        with contextlib.redirect_stderr(io.StringIO()):
            h.cleanup_host_data(("docker","edge",SHA))
            self.assertTrue(db.exists())
            h.cleanup_host_data(("native","another",SHA))
            self.assertTrue(db.exists())
            h.BBR_BOOT.touch()
            h.cleanup_host_data(("native","edge",SHA))
            self.assertTrue(db.exists())
            h.BBR_BOOT.unlink()
            with contextlib.closing(sqlite3.connect(db)) as conn:
                conn.execute("INSERT INTO kv VALUES('plugin.bbr.journal',?)",
                             (json.dumps({"Original":{"algorithm":"cubic"}}),))
                conn.commit()
            h.cleanup_host_data(("native","edge",SHA))
            self.assertTrue(db.exists())
            with contextlib.closing(sqlite3.connect(db)) as conn:
                conn.execute("DELETE FROM kv WHERE k='plugin.bbr.journal'")
                conn.commit()
            h.cleanup_host_data(("native","edge",SHA))
            self.assertFalse(h.BBR_STATE.exists())

    def host_update_layout(self, role="node"):
        h = self.h
        self.docker_setup(role)
        self.install(h.PROGRAM, "local CLI")
        root = h.UPDATE_DIR / self.project / role
        private, mailbox = root / "private", root / "mailbox"
        root.mkdir(mode=0o700, parents=True)
        private.mkdir(mode=0o700)
        mailbox.mkdir(mode=0o700)
        h.MAILBOX_UID = mailbox.stat().st_uid
        name = f"hopaxis-update-{self.project}-{role}.service"
        unit = h.SYSTEM / name
        self.install(unit, "original")
        (root / "supervisor").write_text("verified")
        marker = h.CONFIG / ".installed-hopaxis-update-node-supervisor"
        marker.write_text(h.digest(root / "supervisor"))
        (private / "lock").touch()
        record = dict(Identity=f"docker/{self.project}/{role}/{role}/{self.site.yaml}/{mailbox}",
                      DataMount="volume:" + self.project + "-data",
                      Active=dict(Version="dev", Digest=IMAGE), Pending=None)
        (private / "journal.json").write_text(json.dumps(record))
        for item in ("request.json","proof.json","status.json",".pending-" + "A"*26):
            (mailbox / item).write_text("{}")
        version = "v2.8.0"
        if role == "node":
            flags = ["HOPAXIS_ALLOW_"+k+"=0" for k in
                     ("SUPPORT","STREAM","MANAGED_WG","FORWARDXWG","MIMIC","INGRESS","KERNELS","MANAGEMENT_RELAYS")]
            flags += ["HOPAXIS_ENABLE_IPTABLES=0","HOPAXIS_ENABLE_NFT=0","HOPAXIS_UPDATE_BRIDGE=/run/hopaxis-update"]
            (h.JOURNAL / "features").write_text("\n".join(flags)+"\n")
            self.bbr_flags = flags
            for item in ("package-request.json","package-offer.json","package-body","package-progress.json",
                         "package-protocol.json",".panel-"+"2"*26):
                (mailbox / item).write_text(json.dumps("A"*26) if item=="package-protocol.json" else "{}")
            trust = private / "update-trust"
            trust.mkdir(mode=0o700)
            (trust / version).write_text(SHA)
        cache = private / "update-cache"
        cache.mkdir(mode=0o700)
        leaf = cache / version
        leaf.mkdir(mode=0o700)
        (cache / "v2.7.1").mkdir(mode=0o700)
        for path in ("SHA256SUMS","SHA256SUMS.sig","hopaxis-docker-linux-amd64.tar.gz",".cache-"+"B"*26):
            (leaf / path).write_bytes(b"verified")
        (private / ("hopaxis-" + version + ".tar.gz")).write_bytes(b"archive")
        (private / ".release-23232323").touch()
        (private / "image.check.json").write_text("{}")

        def system(*args, **kw):
            if args[0]=="docker":
                return self.docker(*args, **kw)
            self.assertEqual(args[0],"systemctl")
            self.calls.append(args)
            if "--property=FragmentPath" in args:
                return str(unit)
            if "--property=DropInPaths" in args:
                return ""
            self.assertTrue("disable" in args or "daemon-reload" in args)
            return ""
        h.run = system
        if role=="node":
            self.site = self.target()
        else:
            # Panel enrollment has a dedicated signed binary and its own
            # systemd validation. Exercise cleanup after that validation.
            self.site.update_root, self.site.update_unit = root, unit
            self.site.update_files = [unit, root / "supervisor"]
            self.site.update_hashes = list(map(h.digest,self.site.update_files))
            self.site.update_record = h.digest(private / "journal.json")
        return root

    def test_managed_node_purge_mailbox_cache_and_cli(self):
        h = self.h
        root = self.host_update_layout()
        self.state = "running"
        h.lifecycle("node",str(self.root),"purge","check")
        self.assertTrue((root / "mailbox/package-protocol.json").exists())
        self.assertTrue((root / "private/update-trust/v2.8.0").exists())
        self.assertEqual(self.state,"running")
        h.lifecycle("node", str(self.root), "purge", "yes")
        self.assertFalse(h.UPDATE_DIR.exists())
        self.assertFalse(h.PROGRAM.exists())
        self.assertEqual(self.deleted, ["hopaxis-node-data"])
        self.assertFalse(self.folder.exists())

    def test_managed_panel_purge_cache(self):
        self.host_update_layout("controller")
        self.site.updater("remove")
        self.assertFalse(self.h.UPDATE_DIR.exists())

    def test_managed_node_purge_excludes_custom_sources_and_other_roles(self):
        h = self.h
        root = self.host_update_layout()
        custom = [root / "source.env", root / "private/update-cache/v2.8.0/extra.tar.gz",
                  root / "private/update-trust/pinned", root / "mailbox/custom.json",
                  h.UPDATE_DIR / "hopaxis-panel/controller/private/journal.json"]
        custom[-1].parent.mkdir(parents=True)
        for path in custom:
            path.write_text("operator")
        with contextlib.redirect_stderr(io.StringIO()):
            h.lifecycle("node", str(self.root), "purge", "yes")
        self.assertTrue(all(p.read_text()=="operator" for p in custom))
        self.assertFalse((root / "mailbox/package-protocol.json").exists())
        self.assertTrue((root / "private/update-cache/v2.8.0/SHA256SUMS").exists())
        self.assertTrue(h.PROGRAM.exists())

    def test_managed_node_purge_retained_data_then_final_removal(self):
        h = self.h
        root = self.host_update_layout()
        self.state = "running"
        h.lifecycle("node", str(self.root), "yes")
        self.assertTrue((root / "mailbox/package-protocol.json").exists())
        self.assertTrue((root / "private/update-cache/v2.8.0/SHA256SUMS").exists())
        self.assertFalse(self.deleted)
        h.lifecycle("node", str(self.root), "purge", "yes")
        self.assertFalse(h.UPDATE_DIR.exists())
        self.assertFalse(h.PROGRAM.exists())

    def test_managed_node_purge_refuses_pending_and_linked_state(self):
        h = self.h
        root = self.host_update_layout()
        record = root / "private/journal.json"
        original = record.read_text()
        self.state = "running"
        record.write_text(json.dumps(dict(json.loads(original), Pending={"Switching":True})))
        with self.assertRaises(SystemExit):
            h.lifecycle("node",str(self.root),"purge","yes")
        record.write_text(original)
        custom = self.root / "manual"
        custom.mkdir(mode=0o700)
        protected = custom / "protected"
        protected.write_text("keep")
        for entry, target in ((root / "private/update-cache/v2.9.1", custom),
                              (root / "mailbox/package-body", protected)):
            if entry.is_file():
                entry.unlink()
            entry.symlink_to(target)
            with self.assertRaises(SystemExit):
                h.lifecycle("node",str(self.root),"purge","yes")
            entry.unlink()
        self.assertEqual(protected.read_text(),"keep")
        self.assertEqual(self.state,"running")
        self.assertEqual(self.deleted,[])
        self.assertTrue(record.exists())

    def test_local_command_image_guards(self):
        h = self.h
        tags = ["ghcr.io/loong1996/hopaxis:2.10.0"]
        for bound, used, extra in ((True,False,False), (False,True,False),
                                   (False,False,True), (False,False,False)):
            calls = []
            def command(*args):
                calls.append(args)
                if args[:2] == ("volume","ls"):
                    return "other" if bound else ""
                if args[:2] == ("container","ls"):
                    return CID if used else ""
                if args[:2] == ("image","inspect"):
                    return json.dumps(dict(Id=IMAGE,RepoTags=tags + (["custom:v1"] if extra else [])))
                self.assertEqual(args, ("image","rm","--no-prune",IMAGE))
                return ""
            h.remove_images(command, h.preview_images(command, {IMAGE: "v2.10.0"}))
            self.assertEqual(("image","rm","--no-prune",IMAGE) in calls, not (bound or used or extra))

    def test_double_tag_cleanup_and_changed_image(self):
        h = self.h
        origin = "ghcr.io/loong1996/hopaxis:2.14.0"
        local = "hopaxis-local-update:" + IMAGE[7:]
        for changed in (False, True):
            removed = []
            def docker(*args):
                if args[1] == "ls":
                    return ""
                if args[1] == "inspect":
                    return json.dumps({"Id":"changed" if changed and args[-1]==origin else IMAGE,
                                       "RepoTags":[local] if removed else [local,origin]})
                self.assertEqual(args[:3], ("image","rm","--no-prune"))
                removed.append(args[3])
            with contextlib.redirect_stderr(io.StringIO()):
                h.remove_images(docker, h.preview_images(docker, {IMAGE:"v2.14.0"}))
            self.assertEqual(removed, [] if changed else [origin, IMAGE])

    def release_install(self, *, node=False):
        h, store = self.h, ImageStore()
        h.DOCKER_SOCKET.touch()
        instances = [self]
        self.docker_setup("controller", version="v2.17.0")
        if node:
            other = copy.copy(self)
            other.docker_setup("node", version="v2.13.0", image="sha256:" + SHA, cid="d" * 64)
            instances.append(other)
        for instance in instances:
            site = instance.site
            store.add(site.image, site.version, site.tag)
            store.volumes.update(site.volumes.values())
            store.users[site.image] = {instance.cid}

        def execute(*args, **kw):
            self.assertEqual(args[0], "docker")
            self.assertEqual(kw["env"]["DOCKER_HOST"], "unix:///var/run/docker.sock")
            if args[1] == "image" or args[1:3] == ("volume", "ls") or args[-1].startswith("ancestor="):
                return store(*args[1:])
            instance = next((s for s in instances if s.project in args[-1] or args[-1] == s.cid), self)
            result = instance.docker(*args, **kw)
            if args[1:3] == ("container", "rm"):
                store.users[instance.site.image].remove(args[-1])
            if args[1:3] == ("volume", "rm"):
                store.volumes.remove(args[-1])
            return result

        h.run = execute
        return store

    def test_keep_release_for_reinstall_then_purge(self):
        h, store = self.h, self.release_install()
        with contextlib.redirect_stdout(io.StringIO()) as out:
            h.lifecycle("controller", str(self.folder), "yes")
        self.assertIn("离线重装", out.getvalue())
        self.assertTrue(store.volumes and not self.cid)
        self.assertFalse(store.removed)
        with contextlib.redirect_stdout(io.StringIO()) as out:
            h.lifecycle("controller", str(self.folder), "purge", "check")
        self.assertIn(self.site.tag, out.getvalue())
        self.assertFalse(store.removed)
        h.lifecycle("controller", str(self.folder), "purge", "yes")
        self.assertEqual(store.removed, [IMAGE])

    def test_legacy_purge_cleans_recorded_image(self):
        store = self.release_install()
        self.target().operate("purge")
        self.assertEqual(store.removed, [IMAGE])

    def test_saved_panel_tool_can_preview_without_stopping(self):
        h, store = self.h, self.release_install()
        self.state = "running"
        with mock.patch.object(h.os, "geteuid", return_value=0), mock.patch.object(h.os, "umask"), \
                mock.patch.object(sys, "platform", "linux"), mock.patch.object(h, "__file__", str(self.folder / "hopaxis-panel.py")):
            with contextlib.redirect_stdout(io.StringIO()) as out:
                h.main(["purge", "--check"])
            self.assertIn(self.site.tag, out.getvalue())
            with contextlib.redirect_stdout(io.StringIO()) as out:
                h.main(["uninstall", "--check"])
            self.assertIn("离线重装", out.getvalue())
        self.assertEqual(self.state, "running")
        self.assertFalse(store.removed or self.deleted)
        self.assertFalse(list(h.RUN.glob("hopaxis*.lock")))

    def test_batch_reclaims_both_releases_after_last_volume(self):
        h, store = self.h, self.release_install(node=True)
        prior = "sha256:" + "e" * 64
        spare = "sha256:" + "f" * 64
        store.add(prior, "v2.15.0", LOCAL + prior[7:])
        store.add(spare, "v2.16.0", ORIGIN + "2.16.0")
        with contextlib.redirect_stdout(io.StringIO()) as out:
            h.lifecycle("all", str(self.folder), "purge", "check")
        for image in (IMAGE, "sha256:" + SHA, prior):
            self.assertIn(image, out.getvalue())
        self.assertNotIn(spare, out.getvalue())
        self.assertFalse(store.removed)
        self.assertEqual(len(store.volumes), 3)
        with contextlib.redirect_stderr(io.StringIO()) as err:
            h.lifecycle("all", str(self.folder), "purge", "yes")
        self.assertCountEqual(store.removed, [IMAGE, "sha256:" + SHA, prior])
        self.assertIn(spare, err.getvalue())
        self.assertEqual(list(store.images), [spare])

    def test_unrecorded_releases_need_separate_consent(self):
        h = self.h
        store = h.local_docker = ImageStore()
        h.DOCKER_SOCKET.touch()
        store.add(IMAGE, "v2.15.0", ORIGIN + "2.15.0")
        prior = "sha256:" + SHA
        store.add(prior, "v2.14.0", LOCAL + prior[7:])
        store.add("sha256:" + CID, "v2.16.0", ORIGIN + "2.16.0")["Config"]["User"] = "root"
        store.add("sha256:" + "d" * 64, "v2.16.0", "mysql:8.4")
        store.add("sha256:" + "e" * 64, "v2.16.0", ORIGIN + "2.17.0")
        store.add("sha256:" + "f" * 64, "v2.16.0", ORIGIN + "2.16.0", "custom:latest")
        with contextlib.redirect_stdout(io.StringIO()) as out:
            h.cleanup_only(self.root, ("check",))
        self.assertIn("可另行确认清理的镜像", out.getvalue())
        self.assertIn("存在其他标签", out.getvalue())
        self.assertFalse(store.removed)
        with contextlib.redirect_stderr(io.StringIO()):
            h.cleanup_only(self.root, ("yes",))
            self.assertEqual(store.removed, [prior])
            with mock.patch.object(sys.stdin, "isatty", return_value=True), \
                    mock.patch.object(sys.stderr, "isatty", return_value=True):
                with mock.patch("builtins.input", return_value=""):
                    h.cleanup_only(self.root, ())
                self.assertEqual(store.removed, [prior])
                with mock.patch("builtins.input", return_value="DELETE hopaxis release-images"):
                    h.cleanup_only(self.root, ())
        self.assertEqual(store.removed, [prior, IMAGE])

    def test_legacy_update_source_without_title_requires_exact_local_tag(self):
        h = self.h
        store = h.local_docker = ImageStore()
        h.DOCKER_SOCKET.touch()
        for suffix in "abcdef":
            image = "sha256:" + suffix * 64
            row = store.add(image, "v2.14.0", LOCAL + image[7:])
            labels = row["Config"]["Labels"]
            del labels["org.opencontainers.image.title"]
            if suffix == "a":
                row["RepoTags"] = [ORIGIN + "2.14.0"]
            elif suffix == "b":
                row["RepoDigests"] = ["hopaxis-local-update@" + image]
            elif suffix == "c":
                row["RepoTags"] = [LOCAL + SHA]
            elif suffix == "d":
                labels["org.opencontainers.image.title"] = "Other"
            elif suffix == "e":
                row["Os"] = "windows"
            elif suffix == "f":
                del labels["org.opencontainers.image.source"]
        self.assertEqual(h.image_inventory(include_releases=True), ({IMAGE: "v2.14.0"}, {}))
        h.cleanup_only(self.root, ("check",))
        self.assertFalse(store.removed)

    def test_image_rechecks_refs_and_failure_never_forces(self):
        h = self.h
        store = ImageStore()
        detail = store.add(IMAGE, "v2.17.0", ORIGIN + "2.17.0")
        plan = h.preview_images(store, {IMAGE: "v2.17.0"})
        with contextlib.redirect_stderr(io.StringIO()) as err:
            store.users[IMAGE] = {CID}
            h.remove_images(store, plan)
            store.users.clear()
            store.volumes.add("other")
            h.remove_images(store, plan)
            store.volumes.clear()
            detail["RepoTags"].append(LOCAL + IMAGE[7:])
            h.remove_images(store, plan)
            detail["RepoTags"].pop()
            detail["RepoDigests"] = ["other/repo@sha256:" + SHA]
            h.remove_images(store, plan)
            self.assertFalse(store.removed)
            detail["RepoDigests"] = []
            def failing(*args):
                if args[1] == "rm":
                    self.assertEqual(args, ("image", "rm", "--no-prune", IMAGE))
                    raise SystemExit("busy")
                return store(*args)
            h.remove_images(failing, plan)
        for condition in ("已停止的容器", "其他受管数据卷", "标签在预检后", "其他仓库引用", "busy"):
            self.assertIn(condition, err.getvalue())
        self.assertFalse(store.removed)
        detail["RepoTags"] = []
        h.remove_images(store, h.preview_images(store, {IMAGE: "v2.17.0"}))
        self.assertEqual(store.removed, [IMAGE])

    def test_local_command_docker_running(self):
        self.docker_setup("controller")
        self.state = "running"
        self.h.lifecycle("controller", str(self.folder), "purge", "check")
        self.assertEqual(self.state,"running")
        with contextlib.redirect_stderr(io.StringIO()):
            self.h.lifecycle("controller", str(self.folder), "purge", "yes")
        self.assertEqual(self.deleted, ["hopaxis-panel-data","hopaxis-panel-packages"])
        self.assertFalse(self.folder.exists())

    def check_node_command(self, compose):
        self.docker_setup("node",compose)
        # A standalone node stores the updater cache in its own /data volume,
        # never in the sibling host-side Compose supervisor directory.
        other = self.h.UPDATE_DIR / "hopaxis-panel/controller/private/update-cache/v2.8.0"
        other.mkdir(parents=True)
        (other / "SHA256SUMS").write_text("other role")
        self.state = "running"
        with contextlib.redirect_stderr(io.StringIO()):
            self.h.lifecycle("node", str(self.root), "purge", "yes")
        self.assertEqual(self.deleted, ["hopaxis-node-data"])
        self.assertEqual((other / "SHA256SUMS").read_text(),"other role")
        self.assertFalse(self.h.JOURNAL.exists())

    def test_local_command_standalone(self):
        self.check_node_command(False)

    def test_local_command_compose(self):
        self.check_node_command(True)

    def test_native_purge_stop_link_mount_confirmation(self):
        h = self.h
        self.native("controller")
        other = h.STATE / "node"
        other.mkdir()
        (other / "node.db").write_text("must remain")
        self.state = "active"
        with self.assertRaises(SystemExit):
            h.native("controller", "purge")
        self.state = "inactive"
        self.mounts.write_text(f"1 0 1:2 / {self.data}/backup rw - none local rw\n")
        with self.assertRaises(SystemExit):
            h.native("controller", "purge")
        self.mounts.write_text("1 0 1:2 / / rw - none local rw\n")
        with mock.patch.object(sys.stdin, "isatty", return_value=True), mock.patch.object(sys.stderr, "isatty", return_value=True), \
                mock.patch("builtins.input", return_value="yes"), self.assertRaises(SystemExit):
            h.native("controller", "purge")
        self.assertTrue((self.data / "controller.db").exists())
        h.confirm = lambda phrase: self.assertEqual(phrase, f"DELETE controller {self.data} BACKUP-VERIFIED")
        with h.lock(self.data / "controller.db.lock"), self.assertRaises(BlockingIOError):
            h.native("controller", "purge")
        self.assertTrue(self.service.exists())
        (self.data / "elsewhere").symlink_to(other, target_is_directory=True)
        h.native("controller", "purge")
        self.assertFalse(self.data.exists())
        self.assertFalse((h.STATE / "controller").is_symlink())
        self.assertFalse(self.service.exists())
        self.assertEqual((other / "node.db").read_text(), "must remain")
        self.assertTrue(h.PROGRAM.exists())

    def test_node_keep_and_data(self):
        h = self.h
        self.native("node")
        h.confirm = lambda message: self.assertEqual(message, "uninstall hopaxis-node")
        h.native("node", "uninstall")
        self.assertFalse(self.service.exists())
        self.assertEqual((self.data / "node.db").read_bytes(), b"test")
        self.assertTrue((h.CONFIG / "node.env").is_file())

    def test_native_bbr_unit_must_be_managed_and_stopped(self):
        h = self.h
        self.native("node")
        helper = h.SYSTEM / "hopaxis-bbr.service"
        self.install(helper, "original")
        h.confirm = lambda message: None
        helper.write_text("edited")
        with self.assertRaises(SystemExit):
            h.native("node", "uninstall")
        self.assertTrue(self.service.exists())
        helper.write_text("original")
        h.native("node", "uninstall")
        self.assertFalse(helper.exists())
        self.assertFalse(self.service.exists())
        self.assertTrue((self.data / "node.db").exists())

    def test_panel_purge_removes_verified_legacy_and_receipts(self):
        self.docker_setup("controller")
        h = self.h
        old = h.PROGRAM.with_name("hopaxis-cli")
        old.write_bytes(b"legacy release")
        h.LEGACY_CLI = frozenset([h.digest(old)])
        self.install(h.PROGRAM, "primary")
        marker = h.CONFIG / ".installed-hopaxis-manage"
        marker.write_text(SHA)
        for name in ("hopaxis-controller.lock", "hopaxis-clock.lock"):
            (h.RUN / name).touch()
        h.lifecycle("controller", str(self.folder), "purge", "check")
        self.assertTrue(old.exists() and marker.exists() and h.PROGRAM.exists())
        h.lifecycle("controller", str(self.folder), "purge", "yes")
        for target in (h.PROGRAM, old, marker, h.CONFIG, h.LIB, self.folder, h.STATE, h.PRIVATE):
            self.assertFalse(target.exists(), target)
        self.assertFalse(list(h.RUN.glob("hopaxis*.lock")))
        self.assertEqual(self.deleted, ["hopaxis-panel-data","hopaxis-panel-packages"])

    def test_lone_legacy_cli_and_safe_retry(self):
        h = self.h
        old = h.PROGRAM.with_name("hopaxis-cli")
        self.install(old, "recorded")
        h.cleanup_only(self.root, ("check",))
        self.assertTrue(old.exists())
        h.cleanup_only(self.root, ("yes",))
        self.assertFalse(old.exists())
        h.cleanup_only(self.root, ("yes",))
        self.assertFalse(h.CONFIG.exists())

    def test_cleanup_does_not_remove_unknown_or_running_programs(self):
        h = self.h
        old = h.PROGRAM.with_name("hopaxis-cli")
        old.write_text("unrelated")
        self.install(h.PROGRAM, "main")
        pid = h.PROC / "999999"
        pid.mkdir()
        (pid / "exe").symlink_to(h.PROGRAM)
        with self.assertRaises(SystemExit):
            h.cleanup_only(self.root, ("yes",))
        self.assertTrue(h.PROGRAM.exists())
        (pid / "exe").unlink()
        with contextlib.redirect_stderr(io.StringIO()):
            h.cleanup_only(self.root, ("yes",))
        self.assertFalse(h.PROGRAM.exists())
        self.assertEqual(old.read_text(), "unrelated")

    def test_cleanup_refuses_changed_installation_after_preview(self):
        h = self.h
        self.install(h.PROGRAM, "before")
        h.confirm = lambda phrase: self.install(h.PROGRAM, "replaced")
        with self.assertRaises(SystemExit):
            h.cleanup_only(self.root, ())
        self.assertEqual(h.PROGRAM.read_text(), "replaced")

    def test_interactive_menu_preserves_default(self):
        self.docker_setup("controller")
        h = self.h
        with mock.patch.object(sys.stdin,"isatty",return_value=True), mock.patch.object(sys.stderr,"isatty",return_value=True):
            with mock.patch("builtins.input", return_value="0"), self.assertRaises(SystemExit):
                h.lifecycle("",str(self.folder))
            self.assertTrue(self.cid)
            with mock.patch("builtins.input",return_value="1"):
                h.lifecycle("",str(self.folder))
            self.assertFalse(self.deleted)
            self.assertTrue(self.folder.exists())
            with mock.patch("builtins.input",return_value="2"):
                h.lifecycle("",str(self.folder))
            self.assertFalse(self.folder.exists())

    def test_shared_cleanup_requires_no_roles_and_owned_files(self):
        h = self.h
        self.install(h.PROGRAM, "official")
        self.install(h.LIB / "realm", "recorded")
        (h.LIB / "unknown").touch()
        h.confirm = lambda msg: self.assertIn("shared-programs BACKUP-VERIFIED", msg)
        (h.STATE / "node").mkdir()
        with self.assertRaises(SystemExit):
            h.cleanup_shared()
        (h.STATE / "node").rmdir()
        (h.LIB / "realm").write_text("modified")
        with self.assertRaises(SystemExit):
            h.cleanup_shared()
        self.assertTrue(h.PROGRAM.exists())
        (h.LIB / "realm").write_text("recorded")
        h.cleanup_shared()
        self.assertTrue((h.LIB / "unknown").exists())
        self.assertFalse(h.PROGRAM.exists())

    def test_password_hidden_and_stopped(self):
        h = self.h
        self.native("controller")
        h.confirm = lambda msg: self.assertEqual(msg, f"passwd {self.data}")
        h.password = lambda: b"temporary-test-credential"
        h.native("controller", "passwd")
        self.assertEqual(self.calls[-1], (h.PROGRAM, "passwd", "--data", self.data))
        (self.data / "controller.db.external").touch()
        with self.assertRaises(SystemExit):
            h.native("controller", "passwd")

    def test_alternative_init_render_and_environment(self):
        h = self.h
        for manager in ("openrc", "sysv"):
            rendered = h.render("node", manager)
            self.assertIn("# HopAxis " + manager, rendered)
            self.assertIn("init node", rendered)
            subprocess.run(["/bin/sh", "-n"], input=rendered, text=True, check=True)
            self.assertNotIn("source", rendered)
        path = h.CONFIG / "node.env"
        path.write_text('HOPAXIS_NODE_NAME="literal $(uname)"\nHOPAXIS_NODE_ID=edge\n')
        self.assertEqual(h.service_env("node")["HOPAXIS_NODE_NAME"], "literal $(uname)")
        path.write_text("LD_PRELOAD=/invalid")
        with self.assertRaises(SystemExit):
            h.service_env("node")
        self.install(h.INIT / "hopaxis-node", h.render("node", "openrc"))
        with self.assertRaises(SystemExit):
            h.render("node", "sysv")

    def test_service_credentials_and_unprivileged_start(self):
        h = self.h
        self.install(h.INIT / "hopaxis-node", h.render("node", "openrc"))
        self.install(h.PROGRAM, "test")
        (h.CONFIG / "node.env").write_text("HOPAXIS_NODE_ID=edge")
        (h.CONFIG / "enrollment-token").write_text("test-token")
        user = types.SimpleNamespace(pw_uid=32021, pw_gid=32022)
        h.account = lambda role: user
        h.ensure_data = lambda role, owner: self.assertEqual(owner, user)
        pid = h.PROC / "741"
        pid.mkdir()
        (pid / "stat").write_text("0 " * 22)
        h.pid_status = mock.Mock(side_effect=[None, 741])
        with mock.patch.object(h.os, "chown"), mock.patch.object(h.ctypes, "CDLL") as libc, \
                mock.patch.object(h.subprocess, "Popen") as popen, mock.patch.object(h.time, "sleep"):
            libc.return_value.prctl.return_value = 0
            popen.return_value.pid = 741
            popen.return_value.poll.return_value = None
            h.init_service("node", "start")
            self.assertEqual(popen.call_args.kwargs["env"]["HOPAXIS_ALLOW_BBR"], "1")
            self.assertEqual(popen.call_args.kwargs["env"]["HOPAXIS_ALLOW_BBR_PERSIST"], "1")
            self.assertEqual(popen.call_args.kwargs["user"], 32021)
            self.assertEqual(popen.call_args.kwargs["extra_groups"], [])
            self.assertNotIn("test-token", str(popen.call_args))
            self.assertEqual((h.RUN / "hopaxis-node/enrollment-token").stat().st_mode & 0o777, 0o400)
            libc.return_value.prctl.assert_called_once_with(38, 1, 0, 0, 0)

    def test_bbr_root_child_uses_only_fixed_arguments(self):
        h = self.h
        self.install(h.PROGRAM, "binary")
        h.start_child = mock.Mock()
        h.bbr_service(True)
        name, args, env, pidfile, user, role = h.start_child.call_args.args
        self.assertEqual((name, pidfile, user.pw_uid, role), ("hopaxis-bbr", h.RUN / "hopaxis-bbr.pid", 0, "bbr-host"))
        self.assertEqual(args, [h.PROGRAM, "bbr-host", "--mode", "native", "--from-config", "--network"])
        self.assertEqual(set(env), {"PATH", "LC_ALL"})

    def docker_setup(self, role, compose=True, *, version="dev", image=IMAGE, cid=CID):
        h = self.h
        self.project = "hopaxis-panel" if role == "controller" else "hopaxis-node"
        self.cid = cid
        self.state = "exited"
        self.changed = ""
        self.deleted = []
        marker = "a" * 32
        if role == "controller":
            folder = self.root / "panel"
            folder.mkdir(mode=0o700)
            config = folder / "compose.yaml"
            config.write_text('    command: ["controller", "--listen", ":9800"]\n')
            (folder / ".install").write_text(f"{marker} {version} light 127.0.0.1 9800 - {SHA} 1 {image} {h.digest(config)}\n")
            (folder / ".ready").touch()
            (folder / "admin-password").write_text("synthetic")
        else:
            h.JOURNAL.mkdir(mode=0o700)
            for key, value in dict(request=f"docker\n{int(compose)}\n{version}\namd64\nedge\nhttps://controller\n{SHA}\n\n\n0\n0\n",
                                   marker=marker, image=image, ready="", online="", cid=cid, proxy="system").items():
                (h.JOURNAL / key).write_text(value)
            secrets = h.CONFIG / ("compose-node" if compose else "docker-node." + marker)
            secrets.mkdir(mode=0o700)
            (secrets / "proxy").write_text("system")
            (secrets / "token").touch()
            folder = secrets if compose else h.CONFIG
            if compose:
                config = secrets / "compose.yaml"
                config.write_text("verified compose")
                (h.JOURNAL / "compose.sha256").write_text(h.digest(config))
        self.folder = folder
        self.target = lambda: h.DockerInstall(role, folder, self.project, str(self.root))
        self.site = self.target()
        h.run = self.docker
        self.h.confirm = lambda msg: self.calls.append(msg)

    def docker(self, *args, **kw):
        self.assertEqual(args[0], "docker")
        self.assertEqual(kw["env"]["DOCKER_HOST"], "unix:///var/run/docker.sock")
        self.assertNotIn("--force", args)
        self.calls.append(args)
        d = self.site
        if args[1:3] == ("container", "ls"):
            if self.changed == "shared" and args[-1].startswith("volume="):
                return self.cid + "\n" + SHA
            return self.cid
        if args[1:3] == ("network", "ls"):
            return ""
        if args[1:3] == ("volume", "inspect"):
            return json.dumps(dict(Name=args[-1], Driver="local", Scope="local", Options={},
                                   Labels={"io.hopaxis.install": "unknown" if self.changed == "owner" else d.marker}))
        if args[1:3] == ("image", "inspect"):
            return json.dumps({"Id": "other" if self.changed == "tag" else IMAGE})
        if args[1:3] == ("container", "inspect"):
            labels = {"io.hopaxis.install": d.marker}
            if d.compose:
                labels.update({"com.docker.compose." + k: v for k, v in [
                    ("project", d.project), ("service", d.role), ("oneoff", "False"), ("project.config_files", str(d.yaml)),
                    ("project.working_dir", "/other" if self.changed == "dir" else str(d.folder))]})
            mounts = [dict(Destination=dst, Type="volume", Name=name, RW=True) for dst, name in d.volumes.items()]
            mounts.extend(dict(Destination=dst, Type="bind", Source=src, RW=False) for dst, src in d.binds.items())
            if d.update_root:
                mounts.append(dict(Destination="/run/hopaxis-update", Type="bind",
                                   Source=str(d.update_root / "mailbox"), RW=True))
            if self.changed == "mount":
                mounts[-1]["RW"] = not mounts[-1]["RW"]
            return json.dumps(dict(Id=self.cid, Image=d.image, State={"Status": self.state}, Mounts=mounts,
                                   Config=dict(User="65532:65532", Entrypoint=["/usr/local/bin/hopaxis"], Cmd=d.cmd, Labels=labels,
                                               Env=getattr(self, "bbr_flags", [])),
                                   HostConfig=dict(Privileged=False, ReadonlyRootfs=True, CapDrop=["ALL"],
                                                   RestartPolicy={"Name": "unless-stopped"}, SecurityOpt=["no-new-privileges:true"], NetworkMode="host")))
        if args[1:3] in (("container", "stop"), ("container", "start")):
            self.assertEqual(args[-1], self.cid)
            self.state = "running" if args[2] == "start" else "exited"
            return ""
        if args[1:3] == ("container", "rm"):
            self.assertEqual(args[-1], self.cid)
            self.cid = ""
            return ""
        if args[1] == "compose" and "config" in args:
            return ""
        if args[1] == "compose" or args[1:3] == ("container", "create"):
            self.assertIn("never", args)
            self.cid = "d" * 64
            self.state = "created"
            return ""
        if args[1:3] == ("volume", "rm"):
            self.assertFalse(self.cid)
            self.deleted.append(args[-1])
            return ""
        self.fail(args)

    def test_controller_listener_ports(self):
        self.docker_setup("controller")
        self.assertEqual(self.site.cmd, ["controller", "--listen", ":9800"])
        config = self.folder / "compose.yaml"
        marker = self.folder / ".install"
        for port in (9810, 9980):
            raw = marker.read_text()
            previous = self.h.digest(config)
            config.write_text(f'    command: ["controller", "--listen", ":{port}"]\n')
            marker.write_text(raw.replace(previous, self.h.digest(config)))
            if port == 9810:
                self.assertEqual(self.target().cmd, ["controller", "--listen", ":9810"])
            else:
                with self.assertRaises(SystemExit):
                    self.target()

    def test_compose_binding_refusals(self):
        self.docker_setup("controller")
        for reason in ("shared", "mount", "owner", "tag", "dir"):
            self.changed = reason
            with self.assertRaises(SystemExit):
                self.target().operate("reinstall")
            self.assertEqual(self.cid, CID)
        self.changed = ""
        self.h.confirm = lambda msg: setattr(self, "state", "running")
        with self.assertRaises(SystemExit):
            self.target().operate("purge")
        self.assertEqual(self.cid, CID)
        self.assertFalse(self.deleted)
        self.site.yaml.write_text("tamper")
        with self.assertRaises(SystemExit):
            self.target().operate("purge")

    def test_running_panel_one_action_preserves_volume_and_resumes(self):
        self.docker_setup("controller")
        self.state = "running"
        self.target().operate("status", panel=True)
        self.assertEqual(self.state, "running")
        self.assertFalse(any(isinstance(cmd, str) for cmd in self.calls))
        self.target().operate("uninstall", panel=True)
        self.assertIn("uninstall hopaxis-panel controller", self.calls)
        self.assertIn(("docker", "container", "stop", "--time", "35", CID), self.calls)
        self.assertFalse(self.deleted or self.cid)
        self.target().operate("reinstall", panel=True)
        self.assertNotEqual(self.cid, CID)
        self.assertEqual(self.state, "running")
        self.assertFalse(self.deleted)
        self.target().operate("purge", panel=True)
        self.assertIn("DELETE hopaxis-panel hopaxis-panel-data hopaxis-panel-packages BACKUP-VERIFIED", self.calls)
        self.assertEqual(self.deleted, ["hopaxis-panel-data", "hopaxis-panel-packages"])

    def test_panel_must_be_unchanged_between_confirmation_and_stop(self):
        self.docker_setup("controller")
        self.state = "running"
        self.h.confirm = lambda msg: setattr(self, "changed", "owner")
        with self.assertRaises(SystemExit):
            self.target().operate("purge", panel=True)
        self.assertEqual(self.state, "running")
        self.assertEqual(self.cid, CID)
        self.assertFalse(self.deleted)

    def test_compose_controller_keep_reinstall_purge(self):
        self.docker_setup("controller")
        self.target().operate("uninstall")
        self.assertTrue((self.folder / ".removed").is_file())
        self.assertFalse(self.deleted)
        self.target().operate("reinstall")
        self.assertNotEqual(self.cid, CID)
        self.target().operate("purge")
        self.assertEqual(self.deleted, ["hopaxis-panel-data", "hopaxis-panel-packages"])
        self.assertIn("DELETE hopaxis-panel hopaxis-panel-data hopaxis-panel-packages BACKUP-VERIFIED", self.calls)
        self.assertFalse(self.folder.exists())

    def test_docker_bbr_reinstall_preserves_grants(self):
        h = self.h
        self.docker_setup("node", False)
        (h.JOURNAL / "bbr").write_text("1:0")
        self.bbr_flags = ["HOPAXIS_BBR_HOST=1", "HOPAXIS_ALLOW_BBR=1", "HOPAXIS_ALLOW_BBR_PERSIST=1"]
        with self.assertRaises(SystemExit):
            self.target().operate("reinstall")
        self.bbr_flags[-1] = "HOPAXIS_ALLOW_BBR_PERSIST=0"
        self.target().operate("reinstall")
        self.assertTrue(any("HOPAXIS_ALLOW_BBR_PERSIST=0" in call for call in self.calls))
        self.install(h.LIB / "setup-bbr.sh", "verified script")
        self.install(h.CONFIG / "bbr-docker.env", "HOPAXIS_NODE_ID=other\nHOPAXIS_FINGERPRINT=" + SHA)
        with self.assertRaises(SystemExit):
            self.target().bbr_service("remove")

    def test_docker_node_compose_and_standalone(self):
        for compose in (True, False):
            self.docker_setup("node", compose)
            self.changed = "mount"
            with self.assertRaises(SystemExit):
                self.target().operate("purge")
            self.changed = ""
            self.target().operate("reinstall")
            self.assertEqual(self.h.read(self.h.JOURNAL / "cid"), self.cid)
            self.target().operate("purge")
            self.assertEqual(self.deleted, ["hopaxis-node-data"])
            self.assertFalse(self.h.JOURNAL.exists())


if __name__ == "__main__":
    unittest.main(verbosity=2)

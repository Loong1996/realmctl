#!/usr/bin/env python3
"""PTY tests for private, relocated installer copies. No root, network, Docker or systemd."""
import fcntl
import hashlib
import json
import os
from pathlib import Path
import pty
import re
import select
import shutil
import subprocess
import tempfile
import termios
import time
import unittest

REPO = Path(__file__).resolve().parents[1]
TOKEN = "SYNTHETICFAKETOKENFORTEST"
PROXY = "socks5h://proxy.example.org:1080"
PUBLIC = ["--controller", "https://[::1]:9810", "--id", "edge", "--fingerprint", "a"*64]
CHOOSE = ("末 8 位", "a"*8)
SECRET = ("隐藏输入）", TOKEN)
CONFIRM = ("容器已运行", "")
COMPOSE = ["docker", "--compose", *PUBLIC]
VERSION = "v2.18.1"

NODE = r'''
printf 'hopaxis %s\n' "$*" >> "$ROOT/trace"
fault=$(cat "$ROOT/fault")
case "$*" in
    version) cat "$ROOT/version" ;;
    'node --help')
        if [ "$fault" != legacy ]; then echo '-kernel-actions -kernel-manifest -allow-management-relays'; fi ;;
    'node-status '*)
        case "$*" in
            *' --id '*' --fingerprint '*' --version '*' --since '*) ;;
            *) exit 9 ;;
        esac
        case "$*" in
            *' --retry-token')
                [ ! -t 0 ]
                IFS= read -r incoming
                [ -n "$incoming" ]
                case "$(env)" in *"$incoming"*) exit 9 ;; esac
                printf '%s\n' "$incoming" > "$ROOT/captured"
                echo pending ;;
            *)
                if [ "$fault" = incompatible ]; then echo incompatible; exit 1; fi
                if [ "$fault" = offline ]; then echo offline; exit 1; fi
                if [ "$fault" = enrolled ]; then echo enrolled; exit 1; fi
                if [ "$fault" = false-positive ]; then echo offline; exit 0; fi
                if [ ! -f "$ROOT/captured" ]; then echo pending; exit 1; fi
                if grep -q '^EXPIRED' "$ROOT/captured"; then echo rejected; exit 1; fi
                echo online ;;
        esac ;;
    *) exit 9 ;;
esac'''

SYSTEMCTL = r'''
unit=$ROOT/etc/systemd/system/hopaxis-node.service
case "$*" in *hopaxis-controller.service*) unit=$ROOT/etc/systemd/system/hopaxis-controller.service ;; esac
fault=$(cat "$ROOT/fault")
case "$*" in
 --version) echo 'systemd 253';;
 *LoadState*)
   if [ "$fault" = masked ]; then echo masked
   elif [ -f "$unit" ] || [ "$fault" = custom-unit ]; then echo loaded
   else echo not-found; fi ;;
 *ActiveState*) cat "$ROOT/state";;
 *DropInPaths*)
   if [ "$fault" = drop ]; then echo foreign
   else
       for path in "$unit.d"/*.conf; do if [ -f "$path" ]; then echo "$path"; fi; done
   fi ;;
 *FragmentPath*)
   if [ "$fault" = custom-unit ]; then echo "$ROOT/vendor/service"
   elif [ -f "$unit" ]; then echo "$unit"; fi ;;
 *is-active*) grep -q '^active' "$ROOT/state";;
 *is-enabled*) [ "$fault" != disabled ] && [ -e "$ROOT/enabled" ] && echo enabled ;;
 *disable*|*daemon-reload*) : ;;
 *enable*) : >"$ROOT/enabled" ;;
 *start*)
   [ ! -s "$ROOT/etc/hopaxis/enrollment-token" ]
   [ "$fault" != systemd-start ]
   echo active > "$ROOT/state";;
 *) exit 9;;
esac'''

# The simulated Docker CLI is also invoked via env -i. Fail closed for every
# unknown operation and validate project, path, options and call order.
DOCKER = r'''
[ "$DOCKER_HOST" = "unix://$ROOT/var/run/docker.sock" ]
[ -z "${DOCKER_CONTEXT:-}${DOCKER_TLS_VERIFY:-}${DOCKER_CERT_PATH:-}" ]
fault=$(cat "$ROOT/fault")
version=$(cat "$ROOT/version")
image=sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
cid=cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc
folder=$ROOT/etc/hopaxis/compose-node
file=$folder/compose.yaml
volume=hopaxis-node-data
bin=$ROOT/usr/local/bin/hopaxis
role=node
case "$*" in
    info*) echo amd64 ;;
    load*) : ;;
    'image inspect --format '*org.opencontainers*)
        if [ "$fault" = source ]; then echo wrong; exit 0; fi
        echo "linux/amd64 65532:65532 1 $bin https://github.com/Loong1996/HopAxis $version" ;;
    'image inspect --format '*.Config.Env*)
        echo HOPAXIS_DATA=/data
        if [ "$fault" = update ]; then echo HOPAXIS_ALLOW_UPDATES=1; fi ;;
    'image inspect '*) echo "$image" ;;
    'run --pull never --rm --network none '*" $image node --help")
        if [ "$fault" != legacy ]; then echo '-kernel-actions -kernel-manifest -allow-management-relays'; fi ;;
    'run --pull never --rm --network none '*" $image version")
        if [ "$fault" = version ]; then echo wrong; else echo "$version"; fi ;;
    'run --pull never -d '*)
        [ ! -s "$ROOT"/etc/hopaxis/docker-node.*/token ]
        echo running > "$ROOT/status"
        echo "$cid" ;;
    "container ls --all --quiet --no-trunc --filter name=^/hopaxis-node$")
        if [ -f "$ROOT/status" ]; then echo "$cid"; fi ;;
    "container ls --all --quiet --filter name=^/hopaxis-node$")
        if [ "$fault" = container ]; then echo old; fi ;;
    "container ls --all --quiet --filter label=com.docker.compose.project=hopaxis-node")
        if [ "$fault" = project ]; then echo old; fi ;;
    "container ls --all --quiet --no-trunc --filter volume=$volume")
        echo "$cid"
        if [ "$fault" = shared ]; then echo old; fi ;;
    "network ls --quiet --filter label=com.docker.compose.project=hopaxis-node")
        if [ "$fault" = network ]; then echo old; fi ;;
    "volume ls --quiet --filter label=com.docker.compose.project=hopaxis-node")
        if [ "$fault" = orphan ]; then echo old; fi ;;
    "volume ls --quiet --filter name=^$volume$")
        if [ "$fault" = old ]; then echo "$volume"; fi ;;
    "volume create --driver local --label io.hopaxis.install="*" $volume")
        [ ! -e "$ROOT/marker" ]
        echo "${6#*=}" >"$ROOT/marker"
        echo "$volume" ;;
    'volume inspect --format '*io.hopaxis.install*" $volume")
        marker=$(cat "$ROOT/marker")
        if [ "$fault" = race ]; then marker=foreign; fi
        echo "$volume local local default $marker" ;;
    'compose version')
        [ "$fault" != plugin ]
        [ "$PWD" != "$ROOT" ]
        [ "$COMPOSE_DISABLE_ENV_FILE" = 1 ]
        [ "$DOCKER_CONFIG" = "$HOME/docker" ] ;;
    "compose -p hopaxis-node -f $file "*)
        [ "$PWD" = "$folder" ]
        [ -z "${COMPOSE_FILE:-}${COMPOSE_ENV_FILES:-}${COMPOSE_PROJECT_NAME:-}${COMPOSE_PROFILES:-}" ]
        shift 5
        case "$*" in
            'config -q') [ "$fault" != config ] ;;
            'create --no-recreate --no-build --pull never node')
                [ ! -s "$folder/token" ] && [ -s "$ROOT/marker" ] || exit 9
                if [ "$fault" = edit ]; then echo ' ' >>"$file"; fi
                echo created > "$ROOT/status" ;;
            'ps --all -q node')
                echo "$cid"
                if [ "$fault" = many ]; then echo "$cid"; fi ;;
            'ps -q node')
                [ "$(cat "$ROOT/status")" = running ]
                if [ "$fault" = replaced ]; then echo unknown; else echo "$cid"; fi ;;
            *) exit 9 ;;
        esac ;;
    "container inspect $cid --format {{.State.Status}}") cat "$ROOT/status" ;;
    "exec -i $cid $bin node-status "*) shift 4; exec "$ROOT/tools/test-node" "$@" ;;
    "exec $cid $bin node-status "*) shift 3; exec "$ROOT/tools/test-node" "$@" ;;
    'container inspect --format '*.Config.Env*" $cid")
        echo HOPAXIS_DATA=/data
        if [ "$fault" = bridge ]; then echo HOPAXIS_UPDATE_BRIDGE=/other; fi ;;
    'container inspect --format '*com.docker.compose.project.config_files*" $cid")
        status=$(cat "$ROOT/status")
        if [ "$status" = created ]; then [ ! -s "$folder/token" ]; fi
        case "$fault" in
            role) role=controller ;;
            mount) volume=other ;;
            image) image=other ;;
            file) file="$file,extra.yaml" ;;
            restart) if [ "$status" = running ]; then status=restarting; fi ;;
        esac
        owner="hopaxis-node node $folder $file"
        if [ ! -d "$folder" ]; then
            owner=$(cat "$ROOT/marker")
            folder=$ROOT/etc/hopaxis/docker-node.$owner
        fi
        extra= count=13
        if [ -f "$ROOT/expected-extra" ]; then
            extra=" $(cat "$ROOT/expected-extra")"
            set -- $extra
            count=$((13+$#))
        fi
        printf '%s\n' "$cid $status $image 65532:65532" "$owner" \
            "false true host unless-stopped" \
            "1 $bin $count $role --data /data --id edge --controller https://[::1]:9810 --fingerprint aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa --token-file /run/secrets/token --proxy-file /run/secrets/proxy$extra" \
            "3 volume $volume true" "bind $folder/token false" "bind $folder/proxy false" ;;
    "container start $cid")
        [ "$(cat "$ROOT/status")" = created ]
        [ ! -s "$folder/token" ]
        [ "$fault" != start ]
        echo running > "$ROOT/status" ;;
    'inspect --format '*com.docker.compose.project.config_files*" $cid") echo "$file" ;;
    "exec $cid $bin node --help") echo '-update-bridge' ;;
    *) exit 9 ;;
esac
'''

CURL = r'''
case "$*" in *"--max-redirs 0"*) ;; *) exit 9;; esac
for item in "$@"; do
    case "$item" in
        https://download.example.cn/hopaxis/"$HOPAXIS_VERSION"/*) src="$ROOT/release/${item##*/}" ;;
        http:*|https:*) exit 5 ;;
    esac
done
while [ "$1" != -o ]; do shift; done
cp "$src" "$2"
'''


def write(path, src):
    path.write_text("#!/bin/sh\nset -eu\n" + src + "\n")
    path.chmod(0o700)


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


class TestJoinNode(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = self.root = Path(temp.name).resolve()
        release = self.release = root / "release"
        self.tools = root / "tools"
        for name in ("tools", "release", "etc/systemd/system", "usr/local/bin", "tmp",
                     "var/lib", "var/run", "run/systemd/system", "proc/self"):
            (root / name).mkdir(parents=True)
        for name in "cut grep dirname awk cat chmod cmp cp ln mktemp mkdir rm rmdir sha256sum sh stty tr mv env date sed wc tar gzip timeout".split():
            (self.tools / name).symlink_to(shutil.which(name))
        (root / "var/run/docker.sock").touch()  # regular file in place of the socket type test
        for name, src in {
            "id": "echo 0",
            "uname": 'case "$1" in -s) echo Linux;; -m) echo x86_64;; esac',
            "flock": '[ "$*" = "-n 9" ] && [ "$(cat "$ROOT/fault")" != locked ]',
            "sleep": ':',
            "df": 'echo "Filesystem 1024-blocks Used Available Capacity Mounted"\necho "fixture 1234567 12 1234555 1% /"',
            "od": 'echo "127 69 76 70 2 1 1 0 0 0 0 0 0 0 0 0 2 0 62 0"',
            "stat": 'case "$2" in %u) echo 0;; %a) echo 700;; %u:%a) echo 0:700;; *) exit 9;; esac',
            "install": 'case "$*" in *" -o 65532 -g 65532 "*) m=$2; shift 6; set -- -m "$m" "$@";; esac\n'
                       'for arg in "$@"; do case "$arg" in "$ROOT"/*|-d|-m|0[0-7][0-7][0-7]) ;; *) exit 9;; esac; done\n'
                       'exec /usr/bin/install "$@"',
            "systemctl": SYSTEMCTL, "docker": DOCKER, "curl": CURL
        }.items():
            write(self.tools / name, 'ROOT=${0%/tools/*}\nprintf "%s %s\\n" "${0##*/}" "$*" >> "$ROOT/trace"\n' + src)
        for src in ("scripts/join-node.sh", "scripts/hopaxis-manage.sh", "install.sh",
                    "deploy/docker/load-image.sh", "scripts/setup-updates.sh"):
            self.relocate(src)
        write(release / "hopaxis-linux-amd64", NODE)
        write(self.tools / "test-node", NODE)
        (release / "hopaxis-node.service").write_text("[Service]\nType=exec\n")
        (release / "hopaxis-docker-linux-amd64.tar.gz").write_bytes(b"test-image")
        manifest = release / "SHA256SUMS"
        manifest.write_text("".join(sha(p) + "  " + p.name + "\n" for p in sorted(release.iterdir())))
        self.mirror = dict(HOPAXIS_MIRRORS="https://download.example.cn/hopaxis",
                           HOPAXIS_MIRROR_ONLY="1", HOPAXIS_SUMS_SHA256=sha(manifest))
        self.cfg = root / "etc/hopaxis"
        self.folder = self.cfg / "compose-node"
        self.state = root / "state"
        self.state.write_text("inactive\n")
        self.unit = root / "etc/systemd/system/hopaxis-node.service"
        self.offline = ["--offline", str(release)]

    def relocate(self, src):
        raw = (REPO / src).read_text()
        for path in ("PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin", "PATH=/usr/sbin:/usr/bin:/sbin:/bin"):
            raw = raw.replace(path, 'PATH="$ROOT/tools"')
        if not src.endswith("load-image.sh"):
            self.assertIn('PATH="$ROOT/tools"', raw)
        raw = raw.replace("work=$(mktemp -d)", 'work=$(mktemp -d "$ROOT/tmp/load.XXXXXXXX")')
        raw = raw.replace("[ -S /var/run/docker.sock ]", "[ -f /var/run/docker.sock ]")
        raw = raw.replace('[ "$check" != / ]', '[ "$check" != "$ROOT" ]')
        roots = ("/usr/local/lib/hopaxis", "/etc/hopaxis", "/etc/systemd/system", "/var/lib",
                 "/usr/local/bin", "/tmp/hopaxis", "/run/systemd", "/run/hopaxis-join", "/proc/",
                 "/var/run/docker.sock", "/usr/lib/systemd/system", "/usr/local/lib/systemd/system",
                 "/lib/systemd/system", "/etc/init.d")
        raw = re.sub("|".join(map(re.escape, roots)), lambda m: str(self.root) + m[0], raw)
        (self.release / Path(src).name).write_text(raw)

    def invoke(self, args, answers=(), ok=True, script="join-node.sh", fault="", version=VERSION, **extra):
        trace = self.root / "trace"
        trace.write_text("")
        (self.root / "fault").write_text(fault)
        (self.root / "version").write_text(version)
        env = dict(ROOT=str(self.root), PATH=str(self.tools), TMPDIR=str(self.root / "tmp"),
                   HOPAXIS_VERSION=version, **extra)
        if script == "join-node.sh":
            env.update(DOCKER_HOST="tcp://foreign", DOCKER_CONTEXT="other",
                       DOCKER_CERT_PATH="wrong", DOCKER_TLS_VERIFY="1", DOCKER_CONFIG="untrusted",
                       COMPOSE_FILE="other.yaml", COMPOSE_PROJECT_NAME="other", COMPOSE_PROFILES="bad",
                       COMPOSE_ENV_FILES="wrong.env")
        master, slave = pty.openpty()
        def terminal():
            os.setsid()
            fcntl.ioctl(0, termios.TIOCSCTTY, 0)

        pipeline = script == "install-node.sh"
        cmd = ["/bin/sh", self.release / script, *args]
        if pipeline:
            cmd = ["/bin/sh", "-c", 'cat "$0" | sh -s -- "$@"', self.release / script, *args]
        p = subprocess.Popen(cmd, cwd=self.root, env=env, stdin=slave, stdout=slave, stderr=slave,
                             preexec_fn=terminal if pipeline else None)
        os.close(slave)
        out = b""
        pending = list(answers)
        cursor = 0
        start = time.monotonic()
        try:
            while time.monotonic() - start < 10:
                if select.select([master], [], [], .05)[0]:
                    try:
                        part = os.read(master, 8192)
                    except OSError:
                        break
                    if not part:
                        break
                    out += part
                    if pending and pending[0][0].encode() in out[cursor:]:
                        label, value = pending.pop(0)
                        cursor = out.index(label.encode(), cursor) + len(label.encode())
                        if callable(value):
                            value = value()
                        os.write(master, b"\x04" if value is None else (value + "\n").encode())
                elif p.poll() is not None:
                    break
            rc = p.wait(timeout=1)
        finally:
            os.close(master)
            if p.poll() is None:
                p.kill()
                p.wait()
        self.out = out.decode(errors="replace")
        log = trace.read_text()
        self.assertNotIn(TOKEN, self.out + log)
        self.assertNotIn(PROXY, self.out + log)
        self.assertEqual(rc == 0, ok, (args, fault, self.out, log))
        self.assertFalse(pending, self.out)
        self.assertFalse(list((self.root / "tmp").iterdir()))
        self.assertNotIn(" up ", log)
        if not ok and fault not in ("disabled", "systemd-start", "incompatible", "offline", "enrolled",
                                    "false-positive", "cancelled", "invalid"):
            for action in (" start hopaxis-", "run --pull never -d"):
                self.assertNotIn(action, log)
            if fault not in ("start", "replaced", "restart", "eof"):
                self.assertNotIn("docker container start", log)
        return log

    def unattended(self, args, inputs, ok=True):
        (self.root / "trace").write_text("")
        (self.root / "fault").write_text("")
        (self.root / "version").write_text(VERSION)
        env = dict(ROOT=str(self.root), PATH=str(self.tools), TMPDIR=str(self.root / "tmp"),
                   HOPAXIS_VERSION=VERSION, **self.mirror)
        result = subprocess.run(["/bin/sh", self.release / "join-node.sh", *args, "--automated"],
                                cwd=self.root, env=env, input="\n".join(inputs) + "\n",
                                text=True, capture_output=True, timeout=15)
        trace = (self.root / "trace").read_text()
        self.assertEqual(result.returncode == 0, ok, (result.stdout, result.stderr, trace))
        for secret in inputs[1:]:
            self.assertNotIn(secret, result.stdout + result.stderr + trace)
        self.assertFalse(list((self.root / "tmp").iterdir()))
        return [line for line in result.stdout.splitlines() if line.startswith("HOPAXIS_")]

    def github(self):
        self.relocate("scripts/install-node.sh")
        write(self.tools / "curl", r'''
ROOT=${0%/tools/*}
printf '%s\n' "$*" >> "$ROOT/trace"
[ "$1" = "-q" ] || exit 9
for item in "$@"; do
    case "$item" in
        https://raw.githubusercontent.com/Loong1996/HopAxis/main/scripts/release-pins/"$HOPAXIS_VERSION".sha256)
            src="$ROOT/pin" ;;
        https://github.com/Loong1996/HopAxis/releases/download/"$HOPAXIS_VERSION"/*)
            src="$ROOT/release/${item##*/}" ;;
        http:*|https:*) exit 5 ;;
    esac
done
while [ "$1" != -o ]; do shift; done
cp "$src" "$2"
''')
        (self.root / "pin").write_text(self.mirror["HOPAXIS_SUMS_SHA256"] + "\n")

    def test_non_destructive_install_inspection(self):
        self.relocate("scripts/check-node-install.sh")
        (self.tools / "head").symlink_to(shutil.which("head"))
        write(self.tools / "systemctl", 'test "$1 $2" = "--system show" && echo active')
        write(self.tools / "docker", r'''case "$*" in
            *"ps -aq"*|*"network ls -q"*) ;;
            *"volume ls -q"*) test ! -e "$ROOT/found" || echo hopaxis-node-data ;;
            *) exit 1;;
        esac''')
        self.cfg.mkdir(mode=0o700)
        journal = self.cfg / ".node-install"
        journal.mkdir(mode=0o700)
        request = journal / "request"
        secret = "SENSITIVE_ENV_VALUE"
        (self.cfg / "node.env").write_text(secret)
        request.write_text("native\n0\nv2.6.3\narm64\n" + secret + "\n")

        def inspect():
            before = {p: p.read_bytes() for p in self.cfg.rglob("*") if p.is_file()}
            result = subprocess.check_output(
                ["sh", str(self.release / "check-node-install.sh")],
                env={"ROOT": str(self.root), "PATH": str(self.tools)}, text=True)
            self.assertNotIn(secret, result)
            self.assertEqual(before, {p: p.read_bytes() for p in self.cfg.rglob("*") if p.is_file()})
            return result

        self.assertIn("复制一次粘贴恢复命令", inspect())
        (journal / "online").touch()
        self.assertIn("有过认证上线", inspect())
        (journal / "online").unlink()
        (self.root / "found").touch()
        self.assertIn("容器冲突", inspect())
        request.write_text("docker\n1\nv2.18.1\n" + secret + "\n")
        self.assertIn("compose v2.18.1", inspect())
        request.write_text("docker\n1\n" + secret + "\n")
        self.assertIn("unknown unknown", inspect())
        request.unlink()
        request.symlink_to(self.cfg / "node.env")
        self.assertIn("未识别到完整向导记录", inspect())

    def test_github_pipe_native(self):
        self.github()
        log = self.invoke(["native"], [("面板地址", PUBLIC[1]), ("节点 ID", "edge"),
                                      ("完整 64 位", PUBLIC[-1]), CHOOSE, SECRET], script="install-node.sh")
        self.assertIn("/scripts/release-pins/" + VERSION + ".sha256", log)
        self.assertIn("/" + VERSION + "/hopaxis-linux-amd64", log)
        self.assertIn("已上线", self.out)

    def test_github_pipe_docker(self):
        self.github()
        log = self.invoke(["docker", *PUBLIC], [CHOOSE, SECRET], script="install-node.sh",
                          HOPAXIS_SUMS_SHA256=self.mirror["HOPAXIS_SUMS_SHA256"])
        self.assertNotIn("/release-pins/", log)
        self.assertIn("/" + VERSION + "/hopaxis-docker-linux-amd64.tar.gz", log)
        self.assertIn("docker container start", log)
        self.assertIn("已上线", self.out)

    def test_github_pipe_refusals(self):
        self.github()
        for env in (dict(HOPAXIS_MIRROR_ONLY="1"), dict(HOPAXIS_MIRRORS="https://download.example.cn"),
                    dict(HOPAXIS_SUMS_SHA256="invalid"), dict(version="dev")):
            log = self.invoke(["native", *PUBLIC], ok=False, script="install-node.sh", **env)
            self.assertNotIn("github.com", log)
        log = self.invoke(["native", *PUBLIC], ok=False, script="install-node.sh", HOPAXIS_SUMS_SHA256="0"*64)
        self.assertNotIn("/join-node.sh", log)
        (self.release / "join-node.sh").write_text("touch marker\n")
        log = self.invoke(["native", *PUBLIC], ok=False, script="install-node.sh")
        self.assertIn("接入脚本摘要不符", self.out)
        self.assertNotIn("systemctl ", log)

    def test_default_grants_preserve_original_journal(self):
        args = ["native", *PUBLIC, *self.offline]
        self.invoke(args, [CHOOSE, SECRET], HOPAXIS_ALLOW_KERNELS="1", HOPAXIS_KERNEL_ACTIONS="remove",
                    HOPAXIS_KERNEL_MANIFEST="b"*64, HOPAXIS_ALLOW_MANAGEMENT_RELAYS="1")
        request = self.cfg / ".node-install/request"
        fields = ["native", "0", VERSION, "amd64", "edge", PUBLIC[1], PUBLIC[-1], "", "", "0", "0"]
        self.assertEqual(request.read_text(), "\n".join(fields) + "\n")
        self.assertNotIn("KERNEL", (self.cfg / "node.env").read_text())
        self.assertNotIn("RELAY", (self.cfg / "node.env").read_text())
        for flag in (["--kernel-actions", "install"], ["--allow-management-relays"]):
            self.invoke([*args, *flag], ok=False, **self.mirror)
        self.assertNotIn("--retry-token", self.invoke(args, [CHOOSE]))

    def test_bbr_grants_can_be_disabled(self):
        args = ["native", *PUBLIC, *self.offline]
        self.invoke(args, [CHOOSE, SECRET], HOPAXIS_ALLOW_BBR="0", HOPAXIS_ALLOW_BBR_PERSIST="")
        env = (self.cfg / "node.env").read_text().splitlines()
        self.assertIn("HOPAXIS_ALLOW_BBR=0", env)
        self.assertIn("HOPAXIS_ALLOW_BBR_PERSIST=0", env)
        self.invoke(args, [CHOOSE])
        self.assertEqual((self.cfg / "node.env").read_text().splitlines(), env)

    def test_grant_validation_before_any_install(self):
        args = ["native", *PUBLIC, *self.offline]
        for raw in ("", "all", "install,reboot", "install,remove,", ",upgrade", "remove,remove",
                    "install,,upgrade", "install;other", "upgrade install", "install, upgrade", "install\n"):
            self.invoke([*args, "--kernel-actions", raw], ok=False, **self.mirror)
        for extra in (["--kernel-actions", "upgrade"], ["--allow-management-relays"]):
            self.invoke([*args, *extra], ok=False)
            self.invoke([*args, *extra, *extra], ok=False, **self.mirror)
            self.invoke(["retry", *extra], ok=False, **self.mirror)
            self.invoke([*args, *extra], [CHOOSE], ok=False, HOPAXIS_SUMS_SHA256="0"*64)
        self.assertFalse(self.cfg.exists())
        self.invoke([*args, "--kernel-actions", "install"], [CHOOSE], ok=False,
                    fault="legacy", **self.mirror)
        self.assertFalse((self.cfg / ".node-install").exists())
        self.assertFalse((self.cfg / "node.env").exists())

    def test_grants_signed_offline_and_recovery(self):
        args = ["native", *PUBLIC, *self.offline, "--allow-management-relays", "--kernel-actions", "remove,install"]
        trusted = self.root / "trusted list"
        shutil.copyfile(self.release / "SHA256SUMS", trusted)
        self.invoke(args, [CHOOSE, (SECRET[0], None)], HOPAXIS_SUMS_FILE=str(trusted), ok=False, fault="cancelled")
        config = (self.cfg / "node.env").read_text().splitlines()
        self.assertIn("HOPAXIS_KERNEL_ACTIONS=install,remove", config)
        self.assertIn("HOPAXIS_KERNEL_MANIFEST=" + sha(trusted), config)
        self.assertIn("HOPAXIS_ALLOW_MANAGEMENT_RELAYS=1", config)
        self.assertFalse(any("ALLOW_KERNELS" in line for line in config))
        self.assertEqual((self.cfg / ".node-install/request").read_text().splitlines()[-2:],
                         ["kernel-actions=install,remove", "allow-management-relays=1"])
        for wrong in ("install", "install,upgrade,remove"):
            self.invoke([*args[:-1], wrong], ok=False, **self.mirror)
        self.invoke(args, ok=False, HOPAXIS_SUMS_SHA256="f"*64)
        log = self.invoke([*args[:-1], "install,remove"], [CHOOSE, SECRET], **self.mirror)
        self.assertNotIn("systemctl --system start", log)
        self.assertNotIn("install ", log)

    def test_compose_grant_subset(self):
        digest = self.mirror["HOPAXIS_SUMS_SHA256"]
        extra = ["--kernel-actions", "upgrade", "--kernel-manifest", digest, "--allow-management-relays"]
        (self.root / "expected-extra").write_text(" ".join(extra))
        args = [*COMPOSE, "--kernel-actions", "upgrade", "--allow-management-relays"]
        self.unattended(args, [PUBLIC[-1], TOKEN])
        service = json.loads((self.folder / "compose.yaml").read_text())["services"]["node"]
        self.assertEqual(service["command"][-5:], extra)
        self.assertTrue(service["read_only"])
        self.assertEqual(service["cap_drop"], ["ALL"])
        self.assertNotIn("HOPAXIS_ALLOW_KERNELS", str(service))
        self.assertNotIn("docker.sock", str(service))
        self.assertNotIn("HOPAXIS_INPUT token", self.unattended(args, [PUBLIC[-1]]))
        self.unattended(args[:-1], [], ok=False)

    def test_standalone_grant_subset(self):
        digest = self.mirror["HOPAXIS_SUMS_SHA256"]
        extra = "--kernel-actions install,upgrade,remove --kernel-manifest " + digest
        (self.root / "expected-extra").write_text(extra)
        args = ["docker", *PUBLIC, "--kernel-actions", "remove,install,upgrade"]
        log = self.invoke(args, [CHOOSE, SECRET], **self.mirror)
        self.assertIn(extra, log)
        self.assertNotIn("--allow-management-relays", log)
        self.assertNotIn("--privileged", log)
        self.assertNotIn("docker container start", self.invoke(args, [CHOOSE], **self.mirror))

    def test_unattended_enrollment(self):
        args = ["native", *PUBLIC, "--proxy"]
        self.invoke([*args, "--automated"], ok=False, **self.mirror)
        self.assertEqual(self.unattended(args, ["a"*8], ok=False),
                         ["HOPAXIS_INPUT fingerprint", "HOPAXIS_STAGE failed"])
        events = self.unattended(args, ["a"*64, PROXY, TOKEN])
        self.assertEqual(events, ["HOPAXIS_INPUT fingerprint", "HOPAXIS_STAGE download",
                                  "HOPAXIS_STAGE verify", "HOPAXIS_STAGE install", "HOPAXIS_INPUT proxy",
                                  "HOPAXIS_STAGE start", "HOPAXIS_STAGE enroll", "HOPAXIS_INPUT token",
                                  "HOPAXIS_STAGE online"])
        self.assertEqual(self.unattended(args, ["a"*64]), ["HOPAXIS_INPUT fingerprint", "HOPAXIS_STAGE start",
                                                           "HOPAXIS_STAGE enroll", "HOPAXIS_STAGE online"])
        self.assertEqual((self.cfg / "enrollment-token").read_bytes(), b"")
        for path in self.cfg.rglob("*"):
            if path.is_file():
                self.assertNotIn(TOKEN.encode(), path.read_bytes())

    def test_batch_name_and_credential_boundary(self):
        label = "华北 O'Brien \"A\" \\ 路径 $(echo nope) ${NODE}"
        discovery = "join_" + "b"*52
        args = ["native", *PUBLIC, "--announce-address", "2001:db8::aa", "--name", label, *self.offline]
        self.invoke(args, [CHOOSE, SECRET], ok=False, fault="invalid")
        self.assertFalse((self.root / "captured").exists())
        log = self.invoke(args, [CHOOSE, (SECRET[0], discovery)])
        self.assertNotIn(discovery, log + self.out)
        self.assertNotIn("systemctl --system start", log)
        self.assertEqual((self.root / "captured").read_text().strip(), discovery)
        config = (self.cfg / "node.env").read_text().splitlines()
        self.assertIn("HOPAXIS_ANNOUNCE_ADDRESS=2001:db8::aa", config)
        self.assertIn("HOPAXIS_NODE_NAME=" + json.dumps(label, ensure_ascii=False), config)
        self.assertIn("HOPAXIS_ALLOW_BBR=1", config)
        self.assertIn("HOPAXIS_ALLOW_BBR_PERSIST=1", config)
        self.assertEqual(len(config), 7)

    def test_interrupted_registration_and_reissue(self):
        args = ["native", *PUBLIC, *self.offline]
        self.invoke(args, [CHOOSE, (SECRET[0], None)], ok=False, fault="cancelled")
        original = (self.cfg / "node.env").read_bytes()
        data = self.root / "var/lib/hopaxis/node/node.db"
        data.parent.mkdir(parents=True)
        data.write_text("identity before enrollment")
        for change in (["--id", "other"], ["--controller", "https://other.invalid"], ["--fingerprint", "b"*64]):
            modified = args.copy()
            modified[args.index(change[0])+1] = change[1]
            self.invoke(modified, ok=False)
        expired = "EXPIRED" + "a"*35
        log = self.invoke(args, [CHOOSE, (SECRET[0], expired), SECRET])
        self.assertNotIn(expired, self.out + log)
        self.assertIn("控制器拒绝登记", self.out)
        self.assertEqual(log.count("--retry-token"), 2)
        self.assertNotIn("systemctl --system start", log)
        self.assertNotIn("curl ", log)
        self.assertEqual((self.cfg / "node.env").read_bytes(), original)
        self.assertEqual(data.read_text(), "identity before enrollment")
        (self.cfg / "node.env").write_bytes(b"edited")
        self.invoke(args, [CHOOSE], ok=False)
        self.assertEqual((self.cfg / "node.env").read_bytes(), b"edited")

    def test_service_without_heartbeat_cannot_succeed(self):
        args = ["native", *PUBLIC, *self.offline]
        for fault in ("disabled", "incompatible", "false-positive", "enrolled", "offline"):
            with self.subTest(fault=fault):
                self.invoke(args, [CHOOSE], ok=False, fault=fault)
                self.assertFalse((self.cfg / ".node-install/online").exists())
                self.assertNotIn("已上线", self.out)
        self.invoke(args, [CHOOSE, SECRET])
        self.assertTrue((self.cfg / ".node-install/online").exists())
        (self.root / "captured").unlink()
        self.invoke(args, [CHOOSE], ok=False)
        self.assertIn("拒绝重新登记", self.out)

    def test_preflight_before_changes(self):
        args = ["native", *PUBLIC, *self.offline]
        for bad in (["--name", "bad"], ["--announce-address", "invalid/host"],
                    ["--announce-address", "10.0.0.1:22"], ["--announce-address", "2001::abc::def"],
                    ["--announce-address", "10.0.0.1", "--name", "ok\nHOPAXIS_ALLOW_UPDATES=1"]):
            self.invoke([*args, *bad], ok=False)
        self.invoke(args, ok=False, fault="locked")
        for tool, replacement in (("id", "echo 1000"), ("date", "echo 0"),
                                  ("uname", 'case "$1" in -s) echo Linux;; -m) echo i386;; esac'),
                                  ("df", "echo Header; echo 'fixture 12 11 1 99% /'")):
            path = self.tools / tool
            backup = path.rename(self.tools / (tool + ".real"))
            try:
                write(path, replacement)
                self.invoke(args, [CHOOSE] if tool == "df" else [], ok=False)
            finally:
                path.unlink()
                backup.rename(path)
        (self.root / "run/systemd/system").rmdir()
        self.invoke(args, ok=False)
        self.assertIn("systemd", self.out)
        self.assertFalse(self.cfg.exists())

    def test_standalone_recovery_and_volume_protection(self):
        args = ["docker", *PUBLIC, *self.offline]
        self.invoke(args, [CHOOSE, (SECRET[0], None)], ok=False, fault="cancelled")
        log = self.invoke(args, [CHOOSE, SECRET])
        self.assertNotIn("docker load", log)
        self.assertNotIn("docker run", log)
        self.assertIn("docker exec -i", log)
        self.assertNotIn("docker run", self.invoke(args, [CHOOSE]))
        self.invoke(args, [CHOOSE], ok=False, fault="shared")
        self.invoke(args, [CHOOSE], ok=False, fault="race")

    def test_interruption_before_first_start(self):
        args = ["native", *PUBLIC, *self.offline]
        self.invoke(args, [CHOOSE], ok=False, fault="systemd-start")
        log = self.invoke(args, [CHOOSE, SECRET])
        self.assertEqual(log.count("systemctl --system start"), 1)
        self.assertNotIn("curl ", log)
        self.assertNotIn("install ", log)

    def test_validation_and_integrity(self):
        args = ["native", *PUBLIC, *self.offline]
        self.invoke(args, [("末 8 位", "no")], ok=False)
        for bad in ("http://foo", "https://x:y@manager", "https://127.0.0.1:0", "https://host\nx"):
            self.invoke([*args[:2], bad, *args[3:]], ok=False)
        self.invoke([*args, "--token", "forbidden"], ok=False)
        for mode in ("native", "repair", "retry", "upgrade"):
            self.invoke([mode, "--compose", *args[1:]], ok=False)
        for choice in ("--compose", "--drivers"):
            self.invoke([*COMPOSE, choice, *self.offline], ok=False)
        self.invoke([*COMPOSE, "--proxy", *self.offline],
                    [CHOOSE, ("请输入管理代理", "http://user:password@proxy.invalid:1080")], ok=False)
        self.assertNotIn("password", self.out)
        self.invoke(COMPOSE, ok=False, **{**self.mirror, "HOPAXIS_MIRRORS": "https://github.com"})
        self.invoke(args, [CHOOSE], ok=False, HOPAXIS_SUMS_SHA256="5"*64)
        for bad in ("install.sh", "hopaxis-node.service", "hopaxis-linux-amd64",
                    "load-image.sh", "hopaxis-docker-linux-amd64.tar.gz"):
            path = self.release / bad
            original = path.read_bytes()
            path.write_bytes(original + b"bad")
            cmd = COMPOSE + self.offline if bad.startswith(("load-image", "hopaxis-docker")) else args
            log = self.invoke(cmd, [CHOOSE], ok=False)
            self.assertNotIn("docker load", log)
            path.write_bytes(original)
        self.assertFalse(self.unit.exists())

    def test_native_maintenance(self):
        args = ["native", *PUBLIC, "--proxy", *self.offline]
        log = self.invoke(args, [CHOOSE, ("请输入管理代理", PROXY), SECRET])
        self.assertIn("systemctl --system start hopaxis-node.service", log)
        self.assertEqual((self.root / "captured").read_text().strip(), TOKEN)
        self.assertEqual((self.cfg / "enrollment-token").read_bytes(), b"")
        proxy = self.cfg / "node-proxy"
        self.assertEqual(proxy.read_text().strip(), PROXY)
        self.assertEqual(proxy.stat().st_mode & 0o777, 0o600)
        config = (self.cfg / "node.env").read_text()
        self.assertIn("HOPAXIS_FINGERPRINT=" + "a"*64, config)
        self.assertNotIn(TOKEN, config)
        repeated = self.invoke(args, [CHOOSE])
        self.assertNotIn("--retry-token", repeated)
        self.assertNotIn("systemctl --system start", repeated)
        self.invoke(COMPOSE + self.offline, ok=False)

        def manage(action, *answers, ok=True):
            self.invoke(["node", action], answers, ok=ok, script="hopaxis-manage.sh")

        manage("uninstall", ok=False)
        self.state.write_text("inactive\n")
        retry = "retry hopaxis-node.service"
        manage("menu", ("本机维护", "2"), ("管理代理", ""), (retry, retry))
        self.assertEqual((self.cfg / "enrollment-token").read_bytes(), b"")
        data = self.root / "var/lib/hopaxis/node/node.db"
        data.parent.mkdir(parents=True)
        data.write_text("SYNTHETIC")
        for action in ("repair", "upgrade"):
            self.state.write_text("inactive\n")
            answers = [("离线发布目录", ""), ("Realm", "")]
            if action == "repair":
                self.unit.unlink()
                answers.append(("管理代理", ""))
            confirm = action + " hopaxis-node.service"
            manage(action, *answers, (confirm, confirm))
            self.assertTrue(self.unit.exists())
            self.assertEqual(data.read_text(), "SYNTHETIC")
        self.state.write_text("inactive\n")
        original = self.unit.read_bytes()
        self.unit.write_bytes(b"edited")
        manage("uninstall", ok=False)
        self.unit.write_bytes(original)
        manage("uninstall", ("请输入 uninstall", "cancel"), ok=False)
        self.assertTrue(self.unit.exists())
        manage("uninstall", ("请输入 uninstall", "uninstall hopaxis-node.service"), ("remove hopaxis", ""))
        self.assertFalse(self.unit.exists())
        self.assertTrue((self.cfg / "node.env").exists())
        self.assertEqual(data.read_text(), "SYNTHETIC")

    def test_standalone_container(self):
        log = self.invoke(["docker", *PUBLIC], [CHOOSE, SECRET], version="dev", **self.mirror)
        self.assertIn("docker load -i", log)
        self.assertIn("docker run --pull never -d", log)
        self.assertIn("type=volume,dst=/data", log)
        self.assertNotIn("docker compose", log)
        self.assertNotIn("github.com", log)
        token, = self.cfg.glob("docker-node.*/token")
        self.assertEqual(token.read_bytes(), b"")
        self.invoke(COMPOSE + self.offline, ok=False)

    def test_no_shadowing_vendor_units_or_overrides(self):
        args = ["native", *PUBLIC, *self.offline]
        for where in ("usr/lib/systemd/system", "lib/systemd/system", "run/systemd/system",
                      "run/systemd/generator.late", "run/systemd/transient", "etc/systemd/system.control"):
            with self.subTest(where=where):
                directory = self.root / where
                directory.mkdir(exist_ok=True, parents=True)
                unit = directory / "hopaxis-node.service"
                unit.write_text("vendor")
                self.invoke(args, ok=False)
                self.invoke(["node", *self.offline], script="install.sh", ok=False)
                self.assertFalse(self.unit.exists())
                self.assertFalse((self.root / "usr/local/bin/hopaxis").exists())
                self.assertEqual(unit.read_text(), "vendor")
                unit.unlink()
        for fault in ("masked", "custom-unit"):
            self.invoke(args, fault=fault, ok=False)
            self.invoke(["node", *self.offline], script="install.sh", fault=fault, ok=False)
        drop = self.unit.parent / (self.unit.name + ".d")
        drop.mkdir()
        (drop / "override.conf").write_text("[Service]\n")
        self.invoke(["node", *self.offline], script="install.sh", ok=False)
        self.assertFalse(self.unit.exists())

    def test_foreign_service_prevents_maintenance_before_install(self):
        self.cfg.mkdir(mode=0o700)
        (self.cfg / "node.env").write_text("HOPAXIS_NODE_ID=edge\nHOPAXIS_CONTROLLER=" + PUBLIC[1] +
                                           "\nHOPAXIS_FINGERPRINT=" + PUBLIC[-1] + "\n")
        (self.cfg / "enrollment-token").touch()
        alt = self.root / "usr/lib/systemd/system/hopaxis-node.service"
        alt.parent.mkdir(parents=True)
        alt.write_text("foreign unit in package directory")
        for action in ("retry", "upgrade", "repair"):
            log = self.invoke([action, *self.offline], ok=False)
            self.assertNotIn("install ", log)
            self.assertNotIn("daemon-reload", log)
            self.assertFalse(self.unit.exists())
            self.assertFalse((self.root / "usr/local/bin/hopaxis").exists())
            self.assertEqual(alt.read_text(), "foreign unit in package directory")

    def test_active_service_missing_fragment_not_replaced(self):
        self.state.write_text("active\n")
        self.invoke(["node", *self.offline], script="install.sh", ok=False)
        self.assertFalse(self.unit.exists())

    def test_managed_supervisor_digest_preserved(self):
        self.invoke(["node", *self.offline], script="install.sh")
        binary = self.root / "usr/local/bin/hopaxis"
        current = binary.read_bytes()
        new = self.release / "hopaxis-linux-amd64"
        new.write_bytes(current + b"\n# candidate\n")
        manifest = self.release / "SHA256SUMS"
        manifest.write_text("".join(sha(p) + "  " + p.name + "\n" for p in sorted(self.release.iterdir()) if p != manifest))
        for path in ("var/lib/hopaxis/node/update.json", "var/lib/private/hopaxis/node/update.json",
                     "var/lib/hopaxis/controller/controller-updates/private/journal.json"):
            update = self.root / path
            update.parent.mkdir(parents=True, exist_ok=True)
            update.write_text('{"Current":"base","CurrentDigest":"' + sha(binary) + '"}')
            self.invoke(["node", "--upgrade", *self.offline], script="install.sh", ok=False)
            self.assertEqual(binary.read_bytes(), current)
            self.assertTrue(update.exists())
            update.unlink()
        self.invoke(["node", "--upgrade", *self.offline], script="install.sh")
        self.assertEqual(binary.read_bytes(), new.read_bytes())

    def test_fresh_only(self):
        for fault in ("plugin", "container", "project", "network", "orphan", "old"):
            with self.subTest(fault=fault):
                log = self.invoke(COMPOSE + self.offline, ok=False, fault=fault)
                self.assertNotIn("docker load", log)
        self.folder.mkdir(parents=True)
        env = self.folder / ".env"
        env.write_text("keep")
        self.invoke(COMPOSE + self.offline, ok=False)
        self.assertEqual(env.read_text(), "keep")
        shutil.rmtree(self.folder)
        self.folder.symlink_to(self.release)
        self.invoke(COMPOSE + self.offline, ok=False)
        self.assertFalse((self.release / "compose.yaml").exists())

    def test_compose_fail_closed(self):
        for fault in ("version", "source", "update", "config", "race", "many", "file", "role",
                      "edit", "image", "mount", "shared", "bridge", "start", "restart", "replaced", "eof"):
            with self.subTest(fault=fault):
                answers = [CHOOSE]
                if fault == "eof":
                    answers.append(("隐藏输入）", None))
                self.invoke(COMPOSE + self.offline, answers, ok=False, fault=fault)
                self.assertNotIn("setup-updates.sh", self.out)
                if self.folder.exists():
                    self.assertEqual((self.folder / "token").read_bytes(), b"")
                    shutil.rmtree(self.folder)
                shutil.rmtree(self.cfg / ".node-install", ignore_errors=True)
                (self.root / "marker").unlink(missing_ok=True)
                (self.root / "status").unlink(missing_ok=True)

    def test_compose_offline(self):
        log = self.invoke(COMPOSE + self.offline, [CHOOSE, SECRET], version="dev")
        self.assertNotIn("curl ", log)
        self.assertIn("开发版仅用于测试", self.out)
        self.assertNotIn("--apply", self.out)

    def test_compose_and_update_preflight(self):
        log = self.invoke([*COMPOSE, "--proxy"], [CHOOSE, ("请输入管理代理", PROXY), SECRET], **self.mirror)
        for action in ("docker run --pull never -d", "github.com", "systemctl ", "update-host", "--apply"):
            self.assertNotIn(action, log)
        self.assertIn("docker load -i", log)
        self.assertIn("create --no-recreate --no-build --pull never node", log)
        self.assertIn("docker container start " + "c"*64, log)
        self.assertIn("-m 0600 -o 65532 -g 65532", log)
        self.assertIn("-m 0400 -o 65532 -g 65532", log)
        self.assertEqual((self.root / "captured").read_text().strip(), TOKEN)
        self.assertEqual((self.folder / "token").read_bytes(), b"")
        self.assertEqual((self.folder / "proxy").read_text().strip(), PROXY)
        file = self.folder / "compose.yaml"
        for path, mode in ((self.folder, 0o700), (file, 0o600), (self.folder / "token", 0o600),
                           (self.folder / "proxy", 0o400)):
            self.assertEqual(path.stat().st_mode & 0o777, mode)
        for text in (TOKEN, PROXY, "docker.sock", "HOPAXIS_UPDATE", "ALLOW_UPDATES", "privileged"):
            self.assertNotIn(text, file.read_text())
        config = json.loads(file.read_text())
        self.assertEqual(list(config["services"]), ["node"])
        service = config["services"]["node"]
        self.assertEqual(service["image"], "ghcr.io/loong1996/hopaxis:2.18.1")
        self.assertEqual(service["pull_policy"], "never")
        self.assertEqual(service["network_mode"], "host")
        self.assertEqual(service["restart"], "unless-stopped")
        self.assertEqual(service["cap_drop"], ["ALL"])
        self.assertEqual(service["security_opt"], ["no-new-privileges:true"])
        self.assertTrue(service["read_only"])
        self.assertEqual(service["command"], ["node", "--data", "/data", "--id", "edge", "--controller",
                                             PUBLIC[1], "--fingerprint", PUBLIC[-1], "--token-file",
                                             "/run/secrets/token", "--proxy-file", "/run/secrets/proxy"])
        self.assertEqual(config["volumes"], {"data": dict(name="hopaxis-node-data", external=True)})
        self.assertEqual(service["volumes"], [
            dict(type="volume", source="data", target="/data"),
            *(dict(type="bind", source=str(self.folder / name), target="/run/secrets/" + name,
                   read_only=True, bind=dict(create_host_path=False)) for name in ("token", "proxy"))
        ])
        preflight = ["docker", "node", "--project", "hopaxis-node", "--file", str(file)]
        self.assertIn("sh ./setup-updates.sh " + " ".join(preflight), self.out)
        self.assertIn("--apply", self.out)
        self.invoke(COMPOSE + self.offline, ok=False)
        # Only the relocated, non-applying setup script with synthetic host and CLI.
        write(self.root / "usr/local/bin/hopaxis", """
case "$*" in
    'update-host --help') echo '-bridge' ;;
    version) echo "$HOPAXIS_VERSION" ;;
    *) exit 9 ;;
esac""")
        log = self.invoke(preflight, script="setup-updates.sh")
        self.assertIn("docker exec " + "c"*64, log)
        self.assertNotIn("systemctl ", log)


if __name__ == "__main__":
    unittest.main(verbosity=2)

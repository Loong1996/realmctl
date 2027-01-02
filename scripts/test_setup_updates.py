#!/usr/bin/env python3
"""Exercise the one-time Linux update enrollment against isolated fixtures.

Only a temporary copy is executed. All service paths are below a temporary
root. Its private PATH contains no real Docker, privilege or service commands.
"""
import hashlib
import json
import os
from pathlib import Path
import shutil
import socket
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts/setup-updates.sh"
CID = "f" * 64
STUB = r"""#!/bin/sh
set -eu
name=${0##*/}
printf '%s %s\n' "$name" "$*" >> "$TRACE"
case "$name" in
    id) echo 0 ;;
    sleep) [ "$1" = 1 ] ;;
    uname) echo Linux ;;
    stat)
        case "$2" in
            %u) echo 0 ;;
            %a) case "$4" in "$BAD_MODE") echo 775;; *) echo 700;; esac ;;
            %u:%a) echo "${MAIL_MODE:-65532:700}" ;;
            *) exit 40 ;;
        esac ;;
    chown) [ "$1" = 65532:65532 ] ;;
    hopaxis|supervisor)
        case "$*" in
            'update-host --help') echo '-bridge' ;;
            version)
                echo "${TAG:-v2.18.1}"
                if [ "${FAULT:-}" = before ]; then : >"$ROOT/changed"; fi ;;
            'update-host --check-setup '*) [ "${DRIFT:-}" != yes ] ;;
            *) exit 41 ;;
        esac ;;
    systemctl)
        bin=$ROOT/usr/local/bin/hopaxis
        service=$ROOT/etc/systemd/system/${2:-}
        case "$service" in *controller*) role=controller; pid=271;; *) role=node; pid=312;; esac
        fault=${FAULT:-}
        case "$*" in
            "is-active --quiet "*)
                [ "${STOPPED:-}" != yes ]
                if [ "$fault" = exited ] && [ -f "$ROOT/restarted" ]; then exit 3; fi ;;
            "show "*" --property=FragmentPath --value") echo "${FRAGMENT:-$service}" ;;
            "show "*" --property=LoadState --value") echo "${LOADED:-loaded}" ;;
            "show "*" --property=NeedDaemonReload --value") echo "${STALE:-no}" ;;
            "show "*" --property=InvocationID --value")
                if [ -f "$ROOT/restarted" ]; then echo cccccccccccccccccccccccccccccccc
                elif [ -f "$ROOT/changed" ]; then echo bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
                else echo aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa; fi ;;
            "show "*" --property=MainPID --value") echo "${PID_OVERRIDE:-$pid}" ;;
            "show "*" --property=ExecStart --value")
                if [ "$fault" = override ]; then bin=/bin/true; fi
                echo "{ path=$bin ; argv[]=$bin $role --data /var/lib/hopaxis/$role ; ignore_errors=no ; }" ;;
            "show "*" --property=DropInPaths --value")
                if [ "$fault" = runtime ]; then echo "$ROOT/run/systemd/system/$2.d/unknown.conf"; fi
                for config in "$service.d"/*.conf; do
                    if [ -e "$config" ] || [ -L "$config" ]; then printf '%s ' "$config"; fi
                done ;;
            "show "*" --property=KillMode --value") echo mixed ;;
            "show "*" --property=Environment --value")
                if [ "$fault" != revoked ]; then echo HOPAXIS_ALLOW_UPDATES=1; fi ;;
            daemon-reload)
                case "$fault" in
                    during) : >"$ROOT/changed" ;;
                    config) echo HOPAXIS_NODE_ID=other > "$ROOT/etc/hopaxis/node.env" ;;
                    replace)
                        grant=$ROOT/etc/systemd/system/hopaxis-node.service.d/90-hopaxis-updates.conf
                        rm -f "$grant"; echo "operator edit" >"$grant" ;;
                    reload-failed) exit 1 ;;
                esac ;;
            "try-restart hopaxis-"*)
                [ "$fault" != restart-failed ]
                if [ "$fault" != no-restart ]; then : >"$ROOT/restarted"; fi
                if [ "$fault" = missing-grant ]; then : >"$ROOT/proc/$pid/environ"
                else printf 'HOPAXIS_ALLOW_UPDATES=1\000' >"$ROOT/proc/$pid/environ"; fi ;;
            "enable --now hopaxis-update-"*) : ;;
            *) exit 42 ;;
        esac ;;
    docker)
        [ "$DOCKER_HOST" = "unix://$ROOT/var/run/docker.sock" ]
        [ -z "${DOCKER_CONTEXT:-}${DOCKER_TLS_VERIFY:-}${DOCKER_CONFIG:-}${COMPOSE_ENV_FILES:-}${COMPOSE_FILE:-}${COMPOSE_PROJECT_NAME:-}" ]
        case "$*" in
            'compose -p sample -f '*' ps -q '*|'compose -p hopaxis-panel -f '*' ps -q '*)
                echo "$CID"
                if [ "${MANY:-}" = yes ]; then echo "$CID"; fi ;;
            'inspect --format '*) echo "${EXISTING:-$BASE}" ;;
            "exec $CID "*" --help") echo '-update-bridge' ;;
            'compose -p sample -f '*' up -d --no-deps --no-build --pull never '*) : ;;
            *) exit 43 ;;
        esac ;;
    *) exit 44 ;;
esac
"""


class TestUpdateSetup(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory(prefix="update-test-")
        self.addCleanup(temp.cleanup)
        self.root = r = Path(temp.name).resolve()
        tools = r / "commands"
        self.units = r / "etc/systemd/system"
        self.base = r / "opt/hopaxis/compose.yaml"
        self.host = r / "usr/local/bin/hopaxis"
        self.trace = r / "trace"
        self.state = r / "var/lib/hopaxis-updates/sample"
        for folder in [tools, self.units, self.host.parent, self.base.parent,
                       r / "etc/hopaxis", r / "var/run"]:
            folder.mkdir(parents=True)
        self.base.write_text("services: {}")
        for role, pid in (("controller", 271), ("node", 312)):
            shutil.copyfile(ROOT / "deploy/systemd" / ("hopaxis-" + role + ".service"),
                            self.units / ("hopaxis-" + role + ".service"))
            p = self.units / ("hopaxis-" + role + ".service")
            p.write_text(p.read_text().replace("/usr/local/bin/hopaxis", str(self.host))
                         .replace("/etc/hopaxis", str(r / "etc/hopaxis")))
            proc = r / "proc" / str(pid)
            proc.mkdir(parents=True)
            (proc / "exe").symlink_to(self.host)
            (proc / "cmdline").write_bytes(f"{self.host}\0{role}\0--data\0/var/lib/hopaxis/{role}\0".encode())
        for name in "awk cat chmod cmp dirname grep ln mkdir mktemp rm sha256sum tr".split():
            (tools / name).symlink_to(shutil.which(name))
        for name in "uname stat chown id sleep systemctl docker".split():
            (tools / name).write_text(STUB)
            (tools / name).chmod(0o700)
        self.host.write_text(STUB)
        self.host.chmod(0o700)
        # Bind a local, unconnected file only to exercise the socket type check.
        sock = socket.socket(socket.AF_UNIX)
        self.addCleanup(sock.close)
        # A long checkout or TMPDIR may exceed Darwin's Unix socket limit.
        previous = os.getcwd()
        try:
            os.chdir(r)
            sock.bind("var/run/docker.sock")
        finally:
            os.chdir(previous)
        raw = SCRIPT.read_text()
        for path in ("/etc/systemd", "/etc/hopaxis", "/usr/local/bin/hopaxis",
                     "/var/lib/hopaxis-updates", "/var/run/docker.sock", "/proc/"):
            self.assertIn(path, raw)
            raw = raw.replace(path, str(r) + path)
        path = "PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"
        self.assertEqual(raw.count(path), 1)
        raw = raw.replace(path, "PATH=" + str(tools))
        raw = raw.replace('[ "$check" != / ]', '[ "$check" != "$ROOT" ]')
        self.copy = r / "setup-updates.sh"
        self.copy.write_text(raw)
        self.env = dict(ROOT=str(r), TRACE=str(self.trace), BASE=str(self.base), CID=CID,
                        BAD_MODE="", DOCKER_CONFIG="wrong", COMPOSE_ENV_FILES="wrong.env", DOCKER_CONTEXT="foreign", DOCKER_TLS_VERIFY="1",
                        COMPOSE_FILE="wrong", COMPOSE_PROJECT_NAME="wrong")

    def invoke(self, *args, success=True, **env):
        self.trace.write_text("")
        (self.root / "changed").unlink(missing_ok=True)
        (self.root / "restarted").unlink(missing_ok=True)
        p = subprocess.run(["/bin/sh", self.copy, *args], cwd=self.root,
                           text=True, capture_output=True, timeout=25,
                           env={**self.env, **env})
        log = self.trace.read_text()
        self.assertNotIn("never-log-this", p.stdout + p.stderr + log)
        self.assertEqual(p.returncode == 0, success, p.stderr + "\n" + log)
        return log

    def docker(self, role, *extras, **kwargs):
        return self.invoke("docker", role, "--project", "sample", "--file", self.base,
                           *extras, **kwargs)

    def test_native_dry_run_and_idempotent_role(self):
        for role in ("controller", "node"):
            unit = "hopaxis-" + role + ".service"
            drop = self.units / (unit + ".d/90-hopaxis-updates.conf")
            self.assertNotIn("restart", self.invoke("native", role))
            self.assertFalse(drop.exists())
            for _ in range(2):
                log = self.invoke("native", role, "--apply")
                self.assertIn("systemctl try-restart " + unit, log)
                self.assertEqual(log.count("systemctl try-restart"), 1)
                self.assertEqual(drop.read_text(), "[Service]\nEnvironment=HOPAXIS_ALLOW_UPDATES=1\nKillMode=mixed\n")
            drop.write_text("operator change\n")
            log = self.invoke("native", role, "--apply", success=False)
            self.assertNotIn("restart", log)
            self.assertEqual(drop.read_text(), "operator change\n")

    def test_refuse_unsafe_or_stopped(self):
        for opts in [dict(STOPPED="yes"), dict(TAG="dev"), dict(TAG="v2.02.0"), dict(BAD_MODE=str(self.host))]:
            self.assertNotIn("restart", self.invoke("native", "controller", "--apply", success=False, **opts))
        conf = self.root / "etc/hopaxis/node.env"
        conf.write_text("HOPAXIS_ALLOW_UPDATES=0\n")
        self.assertNotIn("restart", self.invoke("native", "node", "--apply", success=False))
        self.invoke("docker", "node", "--file", "relative.yml", "--project", "sample", success=False)
        self.invoke("native", "node", "--project", "sample", success=False)
        self.invoke("docker", "node", "--file", self.base, "--project", "-other", success=False)
        self.invoke("docker", "web", success=False)

    def test_native_rejects_foreign_unit_source_and_wrong_process(self):
        unit = self.units / "hopaxis-node.service"
        vendor = self.root / "usr/lib/systemd/system" / unit.name
        vendor.parent.mkdir(parents=True)
        vendor.write_bytes(unit.read_bytes())
        grant = self.units / (unit.name + ".d/90-hopaxis-updates.conf")
        for opts in [dict(FRAGMENT=str(vendor)), dict(LOADED="masked"), dict(STALE="yes"),
                     dict(PID_OVERRIDE="0"), dict(PID_OVERRIDE="271"), dict(FAULT="override"),
                     dict(FAULT="runtime")]:
            with self.subTest(opts=opts):
                log = self.invoke("native", "node", "--apply", success=False, **opts)
                self.assertNotIn("hopaxis update-host", log)
                self.assertNotIn("daemon-reload", log)
                self.assertNotIn("restart", log)
                self.assertFalse(grant.exists())
        exe = self.root / "proc/312/exe"
        exe.unlink()
        exe.write_bytes(self.host.read_bytes())
        self.assertNotIn("hopaxis update-host", self.invoke("native", "node", success=False))
        exe.unlink()
        exe.symlink_to(self.host)
        for text in [f"#ExecStart={self.host} node --data /other\n[Service]\nExecStart=/bin/true",
                     f"[Unit]\nExecStart={self.host} node --data /other",
                     f"[Service]\nExecStart={self.host} node-alt --data /other",
                     f"[Service]\nExecStart={self.host} node --update-bridge /other"]:
            unit.write_text(text + "\n")
            self.assertNotIn("hopaxis update-host", self.invoke("native", "node", success=False))
        unit.unlink()
        unit.symlink_to(vendor)
        self.assertNotIn("hopaxis update-host", self.invoke("native", "node", success=False))

    def test_native_installer_records_and_customizations(self):
        unit = self.units / "hopaxis-node.service"
        config = self.root / "etc/hopaxis"
        drop = self.units / (unit.name + ".d")
        drop.mkdir()
        extra = drop / "30-onboarding.conf"
        extra.write_text("[Service]\nLoadCredential=manager-proxy:/etc/hopaxis/node-proxy\n")
        (config / "node.env").write_text("HOPAXIS_NODE_NAME=never-log-this\n")
        self.invoke("native", "node")
        for file in (self.host, unit):
            record = config / (".installed-" + file.name)
            record.write_text(hashlib.sha256(file.read_bytes()).hexdigest() + "\n")
            if file == self.host:
                self.invoke("native", "node", success=False)
        self.invoke("native", "node")
        for override in [f"ExecStart={self.host} node --data /tmp/other", "Environment=HOPAXIS_ALLOW_UPDATES=0",
                         "EnvironmentFile=/etc/other/env"]:
            extra.write_text("[Service]\n" + override + "\n")
            self.assertNotIn("daemon-reload", self.invoke("native", "node", "--apply", success=False))
        extra.unlink()
        for file in (self.host, unit):
            saved = file.read_bytes()
            file.write_bytes(saved + b"\n")
            self.assertNotIn("hopaxis update-host", self.invoke("native", "node", success=False))
            file.write_bytes(saved)

    def test_native_changed_between_preflight_and_restart(self):
        grant = self.units / "hopaxis-node.service.d/90-hopaxis-updates.conf"
        after = ("restart-failed", "no-restart", "missing-grant", "exited")
        for fault in ("before", "during", "config", "revoked", "reload-failed", *after, "replace"):
            with self.subTest(fault=fault):
                log = self.invoke("native", "node", "--apply", success=False, FAULT=fault)
                if fault not in after:
                    self.assertNotIn("try-restart", log)
                if fault == "before":
                    self.assertNotIn("daemon-reload", log)
                if fault == "replace":
                    self.assertEqual(grant.read_text(), "operator edit\n")
                else:
                    self.assertFalse(grant.exists())
                self.assertFalse(list(grant.parent.glob(".hopaxis-update.*")))

    def test_native_retains_existing_grant_on_failed_recheck(self):
        grant = self.units / "hopaxis-node.service.d/90-hopaxis-updates.conf"
        self.invoke("native", "node", "--apply")
        before = (grant.stat().st_ino, grant.read_bytes())
        log = self.invoke("native", "node", "--apply", success=False, FAULT="during")
        self.assertNotIn("try-restart", log)
        self.assertEqual((grant.stat().st_ino, grant.read_bytes()), before)

    def test_docker_dry_run_and_enrollment(self):
        for role in ("controller", "node"):
            base = self.state / role
            unit = self.units / ("hopaxis-update-sample-" + role + ".service")
            log = self.docker(role)
            self.assertNotIn(" up ", log)
            self.assertFalse(base.exists() or unit.exists())
            log = self.docker(role, "--apply")
            self.assertLess(log.index("update-host --check-setup"), log.index(" up -d "))
            self.assertIn(f" up -d --no-deps --no-build --pull never {role}\n", log)
            self.assertIn("systemctl enable --now " + unit.name, log)
            self.assertIn("--service " + role + " --file " + str(self.base), unit.read_text())
            overlay = base / "bridge.json"
            self.assertEqual(json.loads(overlay.read_text()), {"services": {role: {
                "environment": {"HOPAXIS_UPDATE_BRIDGE": "/run/hopaxis-update"},
                "volumes": [str(base / "mailbox") + ":/run/hopaxis-update"]}}})
            existing = f"{self.base},{overlay},{base}/private/image.override.json"
            self.assertNotIn(" up ", self.docker(role, "--apply", EXISTING=existing))

    def test_private_panel_supervisor_does_not_replace_shared_cli(self):
        base = self.state.parent / "hopaxis-panel/controller"
        base.mkdir(parents=True)
        program = base / "supervisor"
        shutil.copy2(self.host, program)
        (base / "supervisor.sha256").write_text(hashlib.sha256(program.read_bytes()).hexdigest() + "\n")
        self.host.unlink()
        args = ("docker", "controller", "--project", "hopaxis-panel", "--file", self.base)
        existing = f"{self.base},{base}/bridge.json"
        dry = self.invoke(*args, EXISTING=existing)
        self.assertIn("supervisor update-host --help", dry)
        self.assertIn(f"exec {CID} {self.host} controller --help", dry)
        self.assertFalse(self.host.exists())
        self.invoke(*args, "--apply", EXISTING=existing)
        unit = self.units / "hopaxis-update-hopaxis-panel-controller.service"
        self.assertIn(f"ExecStart={program} update-host --project hopaxis-panel ", unit.read_text())
        program.write_bytes(b"modified")
        log = self.invoke(*args, "--apply", EXISTING=existing, success=False)
        self.assertNotIn("supervisor update-host", log)
        self.assertNotIn("systemctl enable", log)

    def test_docker_preserves_opt_in_only_with_original_backup(self):
        # With custom files, neither an enrollment nor a repeated invocation
        # may grant access to GitHub. Only recognize the exact migration.
        import panel_github
        from unittest.mock import patch
        base = self.state.parent / "hopaxis-panel/controller"
        (base / "private").mkdir(parents=True)
        saved = base / "private/bridge.before-github.json"
        overlay = base / "bridge.json"
        args = ("docker", "controller", "--project", "hopaxis-panel", "--file", self.base, "--apply")
        existing = f"{self.base},{overlay},{base}/private/image.override.json"
        with patch.object(panel_github, "MAIL", base / "mailbox"):
            original = panel_github.bridge(False)
            online = panel_github.bridge(True)
        overlay.write_bytes(online)
        self.invoke(*args, success=False, EXISTING=existing)
        saved.write_bytes(original)
        self.assertNotIn(" up ", self.invoke(*args, EXISTING=existing))
        self.assertEqual(overlay.read_bytes(), online)
        saved.write_bytes(b"wrong")
        self.invoke(*args, success=False, EXISTING=existing)
        saved.write_bytes(original)
        overlay.write_bytes(online.replace(b'"0"', b'"other"'))
        self.invoke(*args, success=False, EXISTING=existing)
        overlay.write_bytes(original)
        self.assertNotIn(" up ", self.invoke(*args, EXISTING=existing))
        self.assertEqual(overlay.read_bytes(), original)

    def test_docker_refusal_before_recreate(self):
        for change in [dict(MANY="yes"), dict(EXISTING="another-project"),
                       dict(BAD_MODE=str(self.base)), dict(MAIL_MODE="0:777"), dict(DRIFT="yes")]:
            log = self.docker("node", "--apply", success=False, **change)
            self.assertNotIn(" up ", log)
            self.assertNotIn("enable --now", log)
        (self.state / "node/bridge.json").write_text("custom overlay\n")
        self.assertNotIn(" up ", self.docker("node", "--apply", success=False))


if __name__ == "__main__":
    unittest.main(verbosity=2)

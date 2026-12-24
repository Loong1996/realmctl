"""Run an isolated arm64 systemd guest behind a local-only SSH jump host."""

import argparse
import json
import secrets
import shutil
import subprocess
import tempfile
import time
from pathlib import Path
from shlex import quote

if not __debug__:
    raise SystemExit("Assertions must be enabled")
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--image", required=True)
parser.add_argument("--candidate", type=Path, required=True)
parser.add_argument("--previous", type=Path, help="optional previous arm64 binary")
parser.add_argument(
    "--password",
    action="store_true",
    help="use isolated password accounts and test systemd management",
)
parser.add_argument(
    "--no-forward",
    action="store_true",
    help="disable AllowTcpForwarding in the disposable target, keep the jump unchanged",
)
parser.add_argument(
    "--retry-pairing",
    action="store_true",
    help="reproduce the v0.6.0 pending enrollment before upgrading the manager",
)
parser.add_argument("--realm-archive", type=Path, required=True)
parser.add_argument(
    "--adopt",
    action="store_true",
    help="start from a manually installed previous binary",
)
parser.add_argument(
    "--fail-once",
    action="store_true",
    help="force automatic rollback in the disposable guest",
)
parser.add_argument(
    "--custom-data",
    action="store_true",
    help="exercise independent custom program and data paths",
)
parser.add_argument(
    "--browser-image",
    help="optional local image with Playwright Firefox and node user to exercise actual panel",
)
parser.add_argument(
    "--guided",
    action="store_true",
    help="Use Add Server in the browser for a fresh or manual installation.",
)
args = parser.parse_args()
if args.guided and (
    not args.browser_image or args.retry_pairing or (args.previous and not args.adopt)
):
    parser.error(
        "Use --guided with --browser-image and a fresh installation or --adopt."
    )

if args.retry_pairing and not (
    args.adopt and args.password and args.no_forward and not args.fail_once
):
    parser.error("Use --retry-pairing with --adopt --password --no-forward and v0.6.0.")
if args.adopt and not args.previous:
    parser.error("--adopt requires --previous")
if not args.adopt and (
    args.fail_once or args.custom_data or (args.browser_image and not args.guided)
):
    parser.error("Use --adopt with these options.")
if args.previous and args.password and not args.adopt:
    parser.error("Test legacy upgrades and password login separately.")
if args.no_forward and args.previous and not args.adopt:
    parser.error("An old manager cannot install with forwarding disabled. Use --adopt.")
if args.realm_archive.name != "realm-aarch64-unknown-linux-musl.tar.gz":
    raise SystemExit("expected official Realm arm64 archive")
prefix = "rctl-ix-" + secrets.token_hex(6)
hub, front = prefix + "-hub", prefix + "-front"
root = Path(__file__).resolve().parent
created = []


def docker(*args, stdin=None, timeout=240, ok=True):
    p = subprocess.run(
        ["docker", *args],
        check=False,
        input=stdin,
        capture_output=True,
        text=True,
        timeout=timeout,
    )
    if ok and p.returncode != 0:
        # No raw command, headers, authentication material or service output.
        raise RuntimeError("docker " + args[0] + " failed: " + p.stderr[-880:])
    return p


def command(*args, stdin=None, ok=True, timeout=240):
    return docker("exec", "-i", hub, *args, stdin=stdin, ok=ok, timeout=timeout)


def relay(*args, stdin=None, ok=True):
    return docker("exec", "-i", front, *args, stdin=stdin, ok=ok)


def msg(text):
    print("OK", text, flush=True)


def wait_for(probe, title, timeout=120):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        if probe():
            return
        time.sleep(1)
    raise RuntimeError("Timed out: " + title)


def ssh(script, ok=True, timeout=45):
    return command(
        "ssh",
        "-oBatchMode=yes",
        "-oStrictHostKeyChecking=yes",
        "-J",
        "node@front:2222",
        "ix",
        script,
        ok=ok,
        timeout=timeout,
    )


def manager(binary):
    command(
        "sh",
        "-ec",
        f"cp /lab/{binary} /tmp/realmctl && cp /lab/realm-*.tar.gz /tmp/ && chmod 700 /tmp/realmctl",
    )
    start_manager()


def start_manager():
    docker(
        "exec",
        "-d",
        hub,
        "sh",
        "-ec",
        "echo $$ >/tmp/pid; exec /tmp/realmctl --data /tmp/ctl serve >/tmp/daemon.log 2>&1",
    )
    wait_for(
        lambda: (
            command(
                "/tmp/realmctl",
                "--data",
                "/tmp/ctl",
                "--json",
                "peer",
                "list",
                ok=False,
            ).returncode
            == 0
        ),
        "manager ready",
        20,
    )


def stop_manager():
    command("sh", "-ec", 'kill -TERM "$(cat /tmp/pid)"')
    wait_for(
        lambda: (
            command(
                "sh",
                "-ec",
                '! kill -0 "$(cat /tmp/pid)" 2>/dev/null || grep -q zombie /proc/$(cat /tmp/pid)/status',
                ok=False,
            ).returncode
            == 0
        ),
        "old manager exit",
        25,
    )


def cli(*args, ok=True, password=None):
    r = command(
        "/tmp/realmctl",
        "--data",
        "/tmp/ctl",
        "--json",
        "ssh",
        *args,
        stdin=password,
        ok=False,
        timeout=420,
    )
    if ok and r.returncode:
        print("stage", args[0], r.stderr[-310:])
        try:
            for i in json.loads(r.stdout).get("items", []):
                print("result", i["stage"], i.get("error", ""))
        except ValueError:
            pass
        raise RuntimeError("SSH job failed")
    return r


# Exercise a display alias independently from the fixture's OpenSSH host "ix".
target_name = "东京中转 · 01" if args.guided and args.password and not args.adopt else "ix"


def manage(action):
    command("python3", "/lab/manage.py", action, target_name)


def verify_mode():
    peers = json.loads(
        command("/tmp/realmctl", "--data", "/tmp/ctl", "--json", "peer", "list").stdout
    )["servers"]
    mode = "session" if args.no_forward else "forward"
    assert len(peers) == 1 and peers[0].get("ssh_mode") == mode, "wrong SSH transport"
    if target_name != "ix":
        assert peers[0]["name"] == peers[0]["ssh"] == target_name
        msg("Chinese alias preserved from SSH login to the paired server")
    msg("verified paired SSH transport: " + mode)


def sshd_state():
    if args.no_forward:
        ssh("sshd -T | grep -q '^allowtcpforwarding no$'")
    return ssh(
        "sha256sum /etc/ssh/sshd_config /etc/ssh/sshd_config.d/*; "
        "systemctl show -p MainPID ssh"
    ).stdout


def boot(path):
    for source, name in [
        (args.candidate, "new"),
        (args.realm_archive, args.realm_archive.name),
        (root / "boot.sh", "boot.sh"),
        (root / "manage.py", "manage.py"),
        (root.parents[3] / "install.sh", "install.sh"),
    ]:
        shutil.copyfile(source, path / name)
    if args.previous:
        shutil.copyfile(args.previous, path / "old")
        (path / "old").chmod(0o755)
    for node in (hub, front):
        opts = ["--cap-drop", "ALL", "-e", "REALMCTL_QEMU_FIXTURE=isolated"]
        if node == front:
            if args.no_forward:
                opts += ["-e", "REALMCTL_LAB_NO_FORWARD=1"]
            if args.password:
                opts += ["-e", "REALMCTL_LAB_PASSWORD=1"]
            for cap in [
                "CHOWN",
                "DAC_OVERRIDE",
                "FOWNER",
                "SETUID",
                "SETGID",
                "SYS_CHROOT",
                "KILL",
                "AUDIT_WRITE",
            ]:
                opts += ["--cap-add", cap]
            opts += ["--network-alias", "front-lab", "--memory", "3000m", "--cpus", "4"]
        docker(
            "run",
            "-d",
            "--name",
            node,
            "--network",
            prefix,
            *opts,
            "-v",
            f"{path}:/lab:ro",
            args.image,
            "tail",
            "-f",
            "/dev/null",
        )
        created.append(node)
    command("install", "-d", "-m", "700", "/root/.ssh")
    for alias in ["front", "ix"]:
        key = "/root/.ssh/" + alias
        command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key)
        pub = command("cat", key + ".pub").stdout
        assert pub.startswith("ssh-ed25519 ")
        relay("sh", "-ec", "cat >/tmp/" + alias + ".pub", stdin=pub)
    docker(
        "exec",
        "-d",
        front,
        "sh",
        "-ec",
        "exec /bin/sh /lab/boot.sh >/tmp/boot.log 2>&1",
    )
    wait_for(
        lambda: relay("test", "-s", "/tmp/front-host.pub", ok=False).returncode == 0,
        "front host key",
        15,
    )
    known = ""
    for name, src in [
        ("front", "/tmp/front-host.pub"),
        ("ix", "/guest/etc/ssh/ssh_host_ed25519_key.pub"),
    ]:
        public = relay("cat", src).stdout
        assert public.startswith("ssh-ed25519 ")
        known += "lab-" + name + " " + public
    command("sh", "-ec", "umask 077; cat >/root/.ssh/known_hosts", stdin=known)
    configure(False)
    assert command("ssh", "-oConnectTimeout=2", "ix", "true", ok=False).returncode != 0
    msg("no direct IX route from manager, independent keys and pinned host identities")
    wait_for(
        lambda: ssh("systemctl is-active --quiet ssh", ok=False).returncode == 0,
        "guest sshd",
        210,
    )
    msg(
        "real Debian arm64 systemd guest, access only via front SSH port 2222, IX port 2223"
    )
    assert ssh("test -d /run/systemd/system && test ! -e /opt/realmctl").returncode == 0


def configure(native):
    config = """Host front
  HostName front-lab
  HostKeyAlias lab-front
  IdentityFile ~/.ssh/front
  User node
  Port 2222
Host ix
  HostName 127.0.0.1
  Port 2223
  User root
  HostKeyAlias lab-ix
  IdentityFile ~/.ssh/ix
"""
    if native:
        config += "  ProxyJump node@front:2222\n"
    config += """
Host *
  BatchMode yes
  IdentitiesOnly yes
  StrictHostKeyChecking yes
  UpdateHostKeys no
  ConnectTimeout 5
"""
    command("sh", "-ec", "umask 077; cat >/root/.ssh/config", stdin=config)


def prepare_jump():
    cli("allow", "node@front:2222", "ix")
    assert cli("check", "ix", ok=False).returncode != 0
    cli("jump", "ix", "node@front:2222")
    check = json.loads(cli("jump").stdout)
    assert check["jumps"] == {"ix": "node@front:2222"}
    # Require both host identities. Alter only the disposable known_hosts.
    known = command("cat", "/root/.ssh/known_hosts").stdout
    for single in known.splitlines():
        command("sh", "-ec", "cat >/root/.ssh/known_hosts", stdin=single + "\n")
        assert cli("check", "ix", ok=False).returncode != 0
    command("sh", "-ec", "cat >/root/.ssh/known_hosts", stdin=known)
    msg("missing front and missing target identities both refused")
    cli("check", "ix")
    msg("managed jump appears in inventory, checks pass with explicit -J")


def echo():
    ssh("""python3 -c 'import socket
s=socket.create_connection(("127.0.0.1",19144),4)
s.sendall(b"realmctl-offline")
assert s.recv(100)==b"realmctl-offline"
s.close()'""")


def password_jump():
    def add(name, target, via=None):
        public = (
            "/tmp/front-host.pub"
            if name == "front"
            else "/guest/etc/ssh/ssh_host_ed25519_key.pub"
        )
        expected = relay("ssh-keygen", "-lf", public).stdout.split()[1]
        extra = ["--via", via] if via else []
        pin = json.loads(cli("fingerprint", *extra, target).stdout)["fingerprint"]
        assert pin == expected
        cred = relay("cat", "/tmp/" + name + "-login").stdout
        assert len(cred) == 48
        out = cli(
            "allow",
            name,
            target,
            *extra,
            "--password-stdin",
            "--fingerprint",
            pin,
            password=cred + "\n",
        )
        assert cred not in out.stdout + out.stderr
        saved = command("cat", "/tmp/ctl/ssh-profiles/profiles.json").stdout
        assert cred not in saved
        cli("test", name)

    add("front", "node@front-lab:2222")
    if args.guided and not args.adopt:
        assert json.loads(cli("list").stdout) == ["front"]
        msg("only the jump host is registered; the browser will add the fresh guest")
        return
    add("ix", "root@127.0.0.1:2223", "front")
    cli("check", "ix")
    assert sorted(json.loads(cli("list").stdout)) == ["front", "ix"]
    msg(
        "both SSH password logins verified independently, protected inventory, offline IX checked"
    )


def exercise_services():
    def on():
        return (
            ssh(
                "test -s /run/realmctl-panel/login && systemctl is-active --quiet realmctl-panel",
                ok=False,
            ).returncode
            == 0
        )

    # This guest cannot reach GitHub. Pin the exact pre-installed binary,
    # and exercise the actual release installer, service flags and re-run.
    command(
        "sh",
        "-ec",
        "ssh -oBatchMode=yes -oStrictHostKeyChecking=yes -J node@front:2222 ix 'umask 077; cat >/root/installer.sh' </lab/install.sh",
    )
    installer = """set -eu
cd /opt/realmctl
export REALMCTL_VERSION="$(./realmctl version)"
export REALMCTL_SHA256="$(sha256sum realmctl|cut -d ' ' -f1)"
export REALMCTL_INSTALL_PANEL=1 REALMCTL_PANEL_LISTEN=127.0.0.1:9866 REALMCTL_ENABLE_API=1
export REALMCTL_API_LISTEN=127.0.0.1:9943 REALMCTL_API_ORIGIN=https://gateway.example.org
export REALMCTL_COMPLETION=0 REALMCTL_HOME=/opt/realmctl
sh /root/installer.sh"""
    ssh(installer)
    assert on(), "systemd start returned before bootstrap was available"
    ssh(
        "test $(stat -c %a /run/realmctl-panel/login) = 600 && systemctl is-enabled --quiet realmctl-panel"
    )
    main_pid = "systemctl show realmctl realmctl-panel --property=MainPID"
    before = ssh(main_pid).stdout
    ssh(installer)
    assert ssh(main_pid).stdout == before
    msg(
        "one-click opt-in activated systemd panel and API, repeat retained both processes"
    )
    ssh("cd /opt/realmctl && ./realmctl api disable && ./realmctl api enable")
    ssh(
        "cd /opt/realmctl && python3 - <<'PY'\n"
        + (root / "web_service.py").read_text()
        + "\nPY",
        timeout=100,
    )
    msg(
        "managed panel bootstrap private, persistent owner, live dedicated API and full control isolation"
    )
    ssh("cd /opt/realmctl && ./realmctl panel restart")
    wait_for(
        lambda: (
            ssh(
                "systemctl is-active --quiet realmctl-panel && test ! -e /run/realmctl-panel/login && python3 -c 'import urllib.request;assert urllib.request.urlopen(\"http://127.0.0.1:9866/\").status==200'",
                ok=False,
            ).returncode
            == 0
        ),
        "persistent owner after restart",
        55,
    )
    ssh(
        "cd /opt/realmctl && ./realmctl api disable && ./realmctl panel disable && ! systemctl is-enabled --quiet realmctl-panel"
    )
    ssh(
        "cd /opt/realmctl && ./realmctl panel enable && ./realmctl panel stop && ./realmctl panel start"
    )
    ssh(
        "cd /opt/realmctl && ./realmctl panel uninstall && test ! -e /etc/systemd/system/realmctl-panel.service && systemctl is-active --quiet realmctl"
    )
    msg(
        "panel restart, boot toggle, stop/start and uninstall retained core and forwarding"
    )


def echo_service():
    ssh("""systemd-run --quiet --unit=echo-lab python3 -c 'import socketserver
class Echo(socketserver.BaseRequestHandler):
 def handle(self): self.request.sendall(self.request.recv(1024))
socketserver.TCPServer(("127.0.0.1",19145),Echo).serve_forever()'""")


def real_panel(program_dir, data_dir, mode="adopt"):
    # Avoid the command line, environment and Docker logs for all passwords.
    key = secrets.token_urlsafe(26)
    login = key + "\n"
    if mode == "fresh" and args.password:
        expected = relay(
            "ssh-keygen", "-lf", "/guest/etc/ssh/ssh_host_ed25519_key.pub"
        ).stdout.split()[1]
        secret = relay("cat", "/tmp/ix-login").stdout
        assert len(secret) == 48 and expected.startswith("SHA256:")
        login += expected + "\n" + secret + "\n"
    command(
        "/tmp/realmctl",
        "--data",
        "/tmp/ctl",
        "panel",
        "account",
        "set",
        "fixture",
        "--password-stdin",
        stdin=key + "\n",
    )
    if mode != "rollback":
        docker(
            "exec",
            "-d",
            hub,
            "/tmp/realmctl",
            "--data",
            "/tmp/ctl",
            "panel",
            "--listen",
            "127.0.0.1:9911",
            "--https",
        )
    wait_for(
        lambda: (
            command(
                "curl", "-ksf", "https://127.0.0.1:9911/api/health", ok=False
            ).returncode
            == 0
        ),
        "owner panel",
    )
    r = docker(
        "run",
        "--pull=never",
        "--rm",
        "-i",
        "--user",
        "node",
        "--cap-drop",
        "ALL",
        "--security-opt",
        "no-new-privileges",
        "--read-only",
        "--tmpfs",
        "/tmp:exec,size=600m",
        "--shm-size=512m",
        "-e",
        "HOME=/tmp",
        "-e",
        "PYTHONDONTWRITEBYTECODE=1",
        "--network",
        "container:" + hub,
        "-v",
        str(root / "adopt_panel.py") + ":/panel.py:ro",
        args.browser_image,
        "python3",
        "/panel.py",
        program_dir,
        data_dir,
        mode,
        "session" if args.no_forward else "forward",
        target_name,
        stdin=login,
        timeout=515,
    )
    assert "PASS actual web panel" in r.stdout
    msg(
        "Firefox: resumed v0.6.0 pairing with original host and permission"
        if mode == "retry"
        else "Firefox: entered guest SSH details, verified host key and installed over a nonstandard port"
        if mode == "fresh" and args.password
        else "Firefox: checked and added server from saved SSH login"
        if mode in ("guided", "fresh")
        else "Firefox: real failed preflight to preview, permission, adoption and open server"
        if mode == "adopt"
        else "Firefox: explicit rollback of adopted service"
    )


def adoption():
    if not args.password:
        configure(True)
    manager("old" if args.retry_pairing else "new")
    if args.password:
        password_jump()
    else:
        cli("allow", "node@front:2222", "ix")
    location = "/srv/old ctl" if args.custom_data else "/root/realmctl"
    data = "/var/lib/custom-data" if args.custom_data else location + "/data"
    flag = "--data " + data + " " if args.custom_data else ""
    cd = "cd " + quote(location) + " && "
    ctl = cd + "./realmctl " + flag
    command(
        "sh",
        "-ec",
        "mkdir /tmp/source && cp /lab/old /tmp/source/realmctl && cd /tmp/source && tar --no-same-owner -xzf /lab/realm-*.tar.gz realm && chmod 755 realmctl realm && tar -cf /tmp/source.tar realmctl realm",
    )
    remote = (
        "set -eu; test $(cat /etc/hostname) = realmctl-disposable-ix; umask 077; test ! -e "
        + quote(location)
        + "; mkdir -p "
        + quote(location)
        + "; cd "
        + quote(location)
        + "; tar -xf -; ./realmctl "
        + flag
        + "service install"
    )
    command(
        "sh",
        "-ec",
        "ssh -oBatchMode=yes -oStrictHostKeyChecking=yes -J node@front:2222 ix "
        + quote(remote)
        + " </tmp/source.tar",
    )
    wait_for(lambda: ssh(ctl + "status", ok=False).returncode == 0, "manual service")
    msg("existing systemd installation " + location + " with data in " + data)
    ssh(ctl + "rule add --listen 127.0.0.1:19966 --remote 127.0.0.1:19145 >/dev/null")
    if args.retry_pairing:
        assert command("/tmp/realmctl", "version").stdout.strip() == "v0.6.0"
        for port in (19967, 19968):
            ssh(
                ctl
                + f"rule add --listen 127.0.0.1:{port} --remote 127.0.0.1:19145 >/dev/null"
            )
        old = cli("adopt", "--pair", "manage", "--confirm", "ix", ok=False)
        failed = json.loads(old.stdout)["items"][0]
        assert old.returncode and failed["outcome"] == "pair_failed"
        assert "SSH 管理隧道不可用" in failed["error"]
        state = json.loads(ssh(ctl + "peer list --json").stdout)
        assert state["running"] and not state["controllers"]
        assert state["listen"] == "127.0.0.1:8688"
        msg(
            "reproduced v0.6.0 installed but unpaired, 3 rules, SSH forwarding disabled"
        )
        stop_manager()
        manager("new")
        assert json.loads(cli("status").stdout)["items"][0]["outcome"] == "pair_failed"
        msg("manager restart retained password inventory and failed pairing record")
    # The regular DNS timer refreshes last_resolve even with no domains.
    # A slow QEMU run may span that tick. Check every other field, including
    # events, rules, grants and credentials, without printing the state.
    digest = """import hashlib,json,sys
state=json.load(sys.stdin)
state.pop("last_resolve", None)
print(hashlib.sha256(json.dumps(state, sort_keys=True).encode()).hexdigest())"""
    check = (
        cd
        + "set -e; sha256sum realmctl; python3 -c "
        + quote(digest)
        + " <"
        + quote(data + "/state.json")
        + "; sha256sum realm; systemctl show -p MainPID realmctl; sha256sum "
        + quote(data + "/state.json")
    )
    before = ssh(check).stdout

    def verify_preserved():
        current = ssh(check).stdout
        assert len(current.splitlines()) == 5
        assert current.splitlines()[:4] == before.splitlines()[:4]
        if current != before:
            msg("scheduled DNS heartbeat changed, all other fields and PID preserved")

    if not args.retry_pairing:
        for op in [("install", "--manage", "ix"), ("upgrade", "--dry-run", "ix")]:
            result = cli(*op, ok=False)
            assert (
                result.returncode
                and json.loads(result.stdout)["items"][0]["needs_adoption"]
            )
        v = json.loads(cli("adopt", "--pair", "manage", "ix").stdout)
        row = v["items"][0]
        assert (
            v["preview"]
            and v["can_apply"]
            and row["directory"] == location
            and row["data_dir"] == data
        )
        assert (
            row["from"] == command("/lab/old", "version").stdout.strip()
            and row["rules"] == 1
        )
        verify_preserved()
        ssh(cd + "test ! -e .upgrades && test ! -e " + data + "/peer-identity.pem")
        msg(
            "non-managed installation identified, preview retained live files, PID and permissions"
        )
    if args.fail_once:
        # Fail *only* this disposable guest's first attempt to run a different
        # executable. systemd must be able to recover the original build.
        ssh(
            cd
            + """set -eu
test "$(cat /etc/hostname)" = realmctl-disposable-ix
sha256sum realmctl >/root/expected-old
mkdir -p /etc/systemd/system/realmctl.service.d
printf '[Service]\\nExecStartPre=/usr/bin/sha256sum -c --status /root/expected-old\\n' >/etc/systemd/system/realmctl.service.d/lab.conf
systemctl daemon-reload
"""
        )
        # An approval issued before the unit changed must make no replacement.
        command(
            "python3",
            "-c",
            """import http.client,json,sys
from pathlib import Path
assert Path("/.dockerenv").exists()
token=json.loads(Path("/tmp/ctl/state.json").read_text())["settings"]["token"]
c=http.client.HTTPConnection("127.0.0.1",8687,timeout=12)
c.request("POST","/api/ssh/updates/"+sys.argv[1],json.dumps({"adopt":True,"confirm":True,"pair":"manage"}),{"Authorization":"Bearer "+token,"Content-Type":"application/json"})
assert c.getresponse().status==202
c.close()""",
            v["id"],
        )

        def stale_finished():
            return json.loads(cli("status").stdout)["done"]

        wait_for(stale_finished, "revalidation", 150)
        rejected = json.loads(cli("status").stdout)["items"][0]
        assert (
            rejected["outcome"] == "failed" and "自预览后发生变化" in rejected["error"]
        ), rejected.get("error")
        verify_preserved()
        msg("superseded review refused before any program switch")
        r = cli("adopt", "--pair", "manage", "--confirm", "ix", ok=False)
        row = json.loads(r.stdout)["items"][0]
        assert r.returncode and row["outcome"] == "rolled_back", (
            row["stage"],
            row.get("error"),
        )
        assert before.splitlines()[0] == ssh(cd + "sha256sum realmctl").stdout.strip()
        ssh(ctl + "rule list --json | grep -q 19966")
        ssh(
            "test ! -f "
            + data
            + "/peer-identity.pem && systemctl is-active --quiet realmctl && unlink /etc/systemd/system/realmctl.service.d/lab.conf && systemctl daemon-reload"
        )
        msg(
            "systemd rejected first update; automatic rollback restored old service without granting access"
        )

    if args.browser_image:
        real_panel(
            location,
            data,
            "guided" if args.guided else "retry" if args.retry_pairing else "adopt",
        )
    else:
        row = json.loads(cli("adopt", "--pair", "manage", "--confirm", "ix").stdout)[
            "items"
        ][0]
        assert row["outcome"] == "succeeded" and row["linked"]
    ssh(ctl + "rule list --json |grep -q 19966")
    if args.retry_pairing:
        for port in (19967, 19968):
            ssh(ctl + f"rule list --json |grep -q {port}")
    ssh(
        cd
        + "test ! -e .ssh-managed && test -f "
        + data
        + "/peer-identity.pem && test -e .upgrades/previous.json && test -f /var/lib/realmctl-ssh-updates/installation.json && test $(stat -c %a .upgrades/config-*.json) = 600 && test $(stat -c %a .upgrades/unit-*.service) = 600 && test $(stat -c %a realmctl) = 755"
    )
    assert before.splitlines()[2] == ssh(cd + "sha256sum realm").stdout.strip()
    assert ssh(ctl + "version").stdout == command("/tmp/realmctl", "version").stdout
    msg(
        "upgrade paired, active rule, service paths, permissions and original Realm preserved, private backups available"
    )
    verify_mode()
    echo_service()
    manage("create")
    echo()
    assert (
        json.loads(cli("upgrade", "--dry-run", "ix").stdout)["items"][0]["outcome"]
        == "unchanged"
    )
    before_repeat = ssh("systemctl show -p MainPID realmctl").stdout
    check_pair = json.loads(cli("adopt", "--pair", "read", "--confirm", "ix").stdout)[
        "items"
    ][0]
    assert (
        check_pair["same_build"] and check_pair["linked"] and "pair" not in check_pair
    )
    assert ssh("systemctl show -p MainPID realmctl").stdout == before_repeat
    manage("read")
    msg("repeat adoption did not restart or downgrade existing grant")
    if args.retry_pairing:
        stop_manager()
        start_manager()
        manage("read")
        verify_mode()
        msg("dedicated session works after manager restart without re-pairing")
        return
    if args.browser_image:
        real_panel(location, data, "rollback")
    else:
        cli("rollback", "ix")
    assert before.splitlines()[0] == ssh(cd + "sha256sum realmctl").stdout.strip()
    if args.no_forward:
        # v0.6.0 has no dedicated session. Its policy still blocks -W.
        manage("denied")
        msg("unsupported old version remained inaccessible with forwarding disabled")
    else:
        manage("read")
    echo()
    msg(
        "manual rollback restored exact program and preserved subsequent rules, quotas, credentials and links"
    )
    cli("upgrade", "ix")
    manage("read")
    echo()
    verify_mode()
    msg("subsequent normal upgrade works for adopted instance")


def lifecycle():
    if args.adopt:
        adoption()
        return
    if args.previous:
        configure(True)
    manager("old" if args.previous else "new")
    if args.previous:
        cli("allow", "node@front:2222", "ix")
        cli("check", "ix")
    elif args.password:
        password_jump()
    else:
        prepare_jump()
    if args.guided:
        real_panel("/opt/realmctl", "/opt/realmctl/data", "fresh")
    else:
        cli("install", "--manage", "--meter", "ix")
    msg("offline install, managed role, mTLS pair, metering enabled")
    if not args.previous:
        verify_mode()
    echo_service()
    manage("create")
    echo()
    msg("management via authenticated SSH, real TCP echo through Realm and quota set")
    if args.previous:
        stop_manager()
        configure(False)
        manager("new")
        prepare_jump()
        manage("read")
        msg("old app grant, pair and rules preserved by manager upgrade")
        cli("upgrade", "--dry-run", "ix")
        cli("upgrade", "ix")
        assert (
            ssh("cd /opt/realmctl && ./realmctl version").stdout.strip()
            == command("/tmp/realmctl", "version").stdout.strip()
        )
        manage("read")
        echo()
        msg("IX upgraded offline, same identity/rules/quota, TCP live")
        cli("rollback", "--dry-run", "ix")
        cli("rollback", "ix")
        assert (
            ssh("cd /opt/realmctl && ./realmctl version").stdout.strip()
            == command("/lab/old", "version").stdout.strip()
        )
        manage("read")
        echo()
        msg("manual rollback via managed jump retained business and pairing")
    manage("disable")
    manage("enable")
    echo()
    if args.password:
        exercise_services()
        echo()
        cli("remove", "front")
        manage("denied")
        msg("jump revocation did not attempt direct IX access")
        cli("allow", "node@front:2222")
        cli("jump", target_name, "node@front:2222")
        cli("test", target_name)
        manage("read")
        msg("password target via verified OpenSSH key jump restored mTLS management")
        return
    cli("remove", "node@front:2222")
    manage("denied")
    cli("allow", "node@front:2222")
    manage("read")
    cli("direct", "ix")
    manage("denied")
    cli("jump", "ix", "node@front:2222")
    manage("read")
    msg(
        "daily enable/disable, revoke front, clear route and renew through approved front"
    )


docker("network", "create", "--internal", prefix)
try:
    with tempfile.TemporaryDirectory(prefix="realmctl-ix-") as temp:
        boot(Path(temp))
        original_sshd = sshd_state()
        lifecycle()
        assert sshd_state() == original_sshd, "sshd changed"
        msg("sshd configuration checksums, policy and PID preserved")
        print("PASS disposable jump lifecycle")
except BaseException:
    if front in created:
        # Only the guest boot status. Do not print credentials or user files.
        text = relay("tail", "-14", "/tmp/boot.log", ok=False).stdout
        print(text[-900:])
    raise
finally:
    for name in reversed(created):
        docker("rm", "-f", name, ok=False)
    docker("network", "rm", prefix)

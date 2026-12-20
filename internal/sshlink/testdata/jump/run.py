"""Run an isolated arm64 systemd guest behind a local-only SSH jump host."""

import argparse
import json
import secrets
import shutil
import subprocess
import tempfile
import time
from pathlib import Path

if not __debug__:
    raise SystemExit("Assertions must be enabled")
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--image", required=True)
parser.add_argument("--candidate", type=Path, required=True)
parser.add_argument("--previous", type=Path, help="optional v0.3.0 arm64 binary")
parser.add_argument("--realm-archive", type=Path, required=True)
args = parser.parse_args()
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


def ssh(script, ok=True):
    return command(
        "ssh",
        "-oBatchMode=yes",
        "-oStrictHostKeyChecking=yes",
        "-J",
        "node@front:2222",
        "ix",
        script,
        ok=ok,
        timeout=40,
    )


def manager(binary):
    command(
        "sh",
        "-ec",
        f"cp /lab/{binary} /tmp/realmctl && cp /lab/realm-*.tar.gz /tmp/ && chmod 700 /tmp/realmctl",
    )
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


def cli(*args, ok=True):
    r = command(
        "/tmp/realmctl",
        "--data",
        "/tmp/ctl",
        "--json",
        "ssh",
        *args,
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


def manage(action):
    command("python3", "/lab/manage.py", action)


def boot(path):
    for source, name in [
        (args.candidate, "new"),
        (args.realm_archive, args.realm_archive.name),
        (root / "boot.sh", "boot.sh"),
        (root / "manage.py", "manage.py"),
    ]:
        shutil.copyfile(source, path / name)
    if args.previous:
        shutil.copyfile(args.previous, path / "old")
    for node in (hub, front):
        opts = ["--cap-drop", "ALL", "-e", "REALMCTL_QEMU_FIXTURE=isolated"]
        if node == front:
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


def lifecycle():
    if args.previous:
        configure(True)
    manager("old" if args.previous else "new")
    if args.previous:
        cli("allow", "node@front:2222", "ix")
        cli("check", "ix")
    else:
        prepare_jump()
    cli("install", "--manage", "--meter", "ix")
    msg("offline install, managed role, mTLS pair, metering enabled")
    ssh("""systemd-run --quiet --unit=echo-lab python3 -c 'import socketserver
class Echo(socketserver.BaseRequestHandler):
 def handle(self): self.request.sendall(self.request.recv(1024))
socketserver.TCPServer(("127.0.0.1",19145),Echo).serve_forever()'""")
    manage("create")
    echo()
    msg("management via loopback tunnel, real TCP echo through Realm and quota set")
    if args.previous:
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
        assert ssh("cd /opt/realmctl && ./realmctl version").stdout.strip() == "v0.3.0"
        manage("read")
        echo()
        msg("manual rollback via managed jump retained business and pairing")
    manage("disable")
    manage("enable")
    echo()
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
        lifecycle()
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

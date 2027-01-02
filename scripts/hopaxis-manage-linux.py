#!/usr/bin/env python3
"""Local Linux lifecycle helper. Only fixed roles, paths, commands and installer records."""
import ctypes
import fcntl
import hashlib
import json
import os
from pathlib import Path
import pwd
import re
import shutil
import signal
import stat
import subprocess
import sys
import tempfile
import time
from contextlib import contextmanager, nullcontext

CONFIG = Path("/etc/hopaxis")
LIB = Path("/usr/local/lib/hopaxis")
PROGRAM = Path("/usr/local/bin/hopaxis")
INIT = Path("/etc/init.d")
SYSTEM = Path("/etc/systemd/system")
STATE = Path("/var/lib/hopaxis")
PRIVATE = Path("/var/lib/private/hopaxis")
RUN = Path("/run")
PROC = Path("/proc")
LOG = Path("/var/log")
ENV = {"PATH": "/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin", "LC_ALL": "C"}
JOURNAL = CONFIG / ".node-install"
HEX = r"[a-f0-9]{64}"
IMAGE_REPO = "ghcr.io/loong1996/hopaxis"
UPDATE_REPO = "hopaxis-local-update"


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def run(*args, env=ENV, **kw):
    result = subprocess.run(args, env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                            stdin=subprocess.DEVNULL if "input" not in kw else None,
                            timeout=120, **kw)
    require(result.returncode == 0, f"{args[0]} 操作失败，请在本机核对服务、权限或安装记录。")
    return result.stdout.decode().rstrip("\n")


def exists(path):
    return path.exists() or path.is_symlink()


def safe_dir(path, private=False):
    require(path.resolve(strict=True) == path and path.is_dir(), f"目录缺失或含链接 {path}")
    for parent in (path, *path.parents):
        info = parent.stat()
        require(info.st_uid == 0 and not info.st_mode & 0o022, f"目录属主或权限不安全 {parent}")
    if private:
        require(stat.S_IMODE(path.stat().st_mode) == 0o700, f"需要 0700 私有目录 {path}")


def regular(path):
    info = path.lstat()
    require(stat.S_ISREG(info.st_mode) and info.st_nlink == 1, f"文件类型或链接异常 {path}")
    return path


def read(path):
    require(regular(path).stat().st_size <= 1048576, f"文件过大 {path}")
    return path.read_text().rstrip("\n")


def digest(path):
    h = hashlib.sha256()
    with regular(path).open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def managed(path):
    record = CONFIG / (".installed-" + path.name)
    safe_dir(path.parent)
    require(digest(path) == read(record), f"安装摘要不符 {path}")
    return record


def write(path, value):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as tmp:
        tmp.write((value + "\n").encode())
    os.replace(tmp.name, path)


@contextmanager
def lock(path, *, existing_only=False):
    if existing_only and not exists(path):
        yield None
        return
    flags = os.O_RDWR | os.O_NOFOLLOW
    if not existing_only:
        flags |= os.O_CREAT
    with os.fdopen(os.open(path, flags, 0o600), "rb+") as fd:
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        yield fd


def confirm(phrase):
    require(sys.stdin.isatty() and sys.stderr.isatty(), "必须通过交互式 SSH 终端确认。")
    print("请核实目标，输入下列完整内容确认，回车取消。\n" + phrase, file=sys.stderr)
    require(input() == phrase, "已取消，未执行。")


def password():
    # Do not fall back to echoed input when there is no controlling terminal.
    import termios
    attrs = termios.tcgetattr(0)
    hidden = attrs.copy()
    hidden[3] &= ~termios.ECHO
    try:
        termios.tcsetattr(0, termios.TCSAFLUSH, hidden)
        print("新管理员密码（12–72 字节，隐藏输入）", file=sys.stderr)
        first = input().encode()
        print("再次输入新密码", file=sys.stderr)
        require(first == input().encode() and 12 <= len(first) <= 72, "两次密码不同或长度不符。")
        return first
    finally:
        termios.tcsetattr(0, termios.TCSAFLUSH, attrs)


def render(role, manager):
    name = "hopaxis-" + role
    require(manager in ("openrc", "sysv"), "无效的服务管理器。")
    safe_dir(INIT)
    for folder in (SYSTEM, Path("/usr/lib/systemd/system"), Path("/lib/systemd/system")):
        require(not any(exists(folder / (name + suffix)) for suffix in (".service", ".service.d")),
                "已有 systemd 服务或覆盖目录，拒绝混装。")
    require(not exists(PRIVATE / role), "已存在 systemd 私有数据，拒绝接管。")
    if exists(INIT / name):
        managed(INIT / name)
        require(f"# HopAxis {manager}\n" in read(INIT / name), "不能直接切换服务管理器。")
    command = f"/usr/bin/python3 -I -B {LIB}/hopaxis-manage-linux.py init {role}"
    if manager == "openrc":
        return f"""#!/sbin/openrc-run
# HopAxis openrc
depend() {{ need net; }}
start() {{ {command} start; }}
stop() {{ {command} stop; }}
status() {{ {command} status; }}"""
    return f"""#!/bin/sh
# HopAxis sysv
### BEGIN INIT INFO
# Provides:          {name}
# Required-Start:    $local_fs $network
# Required-Stop:     $local_fs $network
# Default-Start:     2 3 4 5
# Default-Stop:      0 1 6
# Short-Description: HopAxis {role}
### END INIT INFO
exec {command} "$1"
""".rstrip()


def account(role):
    name = "hopaxis-" + role
    user = pwd.getpwnam(name)
    require(user.pw_uid > 0 and user.pw_gid > 0 and user.pw_shell in ("/sbin/nologin", "/usr/sbin/nologin", "/bin/false")
            and read(CONFIG / (".user-" + role)) == f"{user.pw_uid}:{user.pw_gid}",
            "服务账号或安装记录不符。")
    return user


def prepare(role, manager):
    safe_dir(CONFIG, True)
    render(role, manager)
    require(Path("/usr/bin/python3").is_file(), "需要 /usr/bin/python3。")
    name = "hopaxis-" + role
    record = CONFIG / (".user-" + role)
    if not exists(record):
        require(not exists(STATE / role), "拒绝接管现有数据。")
        try:
            pwd.getpwnam(name)
        except KeyError:
            if shutil.which("useradd", path=ENV["PATH"]):
                run("useradd", "--system", "--user-group", "--no-create-home", "--home-dir", "/nonexistent",
                    "--shell", "/bin/false", name)
            else:
                run("addgroup", "-S", name)
                run("adduser", "-S", "-D", "-H", "-s", "/bin/false", "-G", name, name)
        else:
            raise SystemExit("已存在同名账号，拒绝接管。")
        user = pwd.getpwnam(name)
        write(record, f"{user.pw_uid}:{user.pw_gid}")
    user = account(role)
    if not exists(STATE):
        STATE.mkdir()
        STATE.chmod(0o755)
    safe_dir(STATE)
    require(STATE.stat().st_mode & 1, "服务账号需要遍历 /var/lib/hopaxis 的权限。")
    if exists(STATE / role):
        ensure_data(role, user)


def ensure_data(role, user):
    safe_dir(STATE)
    data = STATE / role
    if not exists(data):
        data.mkdir(mode=0o700)
        os.chown(data, user.pw_uid, user.pw_gid)
    require(data.is_dir() and not data.is_symlink() and data.stat().st_uid == user.pw_uid
            and stat.S_IMODE(data.stat().st_mode) == 0o700, "服务私有目录不符。")


def service_env(role):
    env = ENV.copy()
    if role == "node":
        env.update(HOPAXIS_REALM=str(LIB / "realm"), HOPAXIS_GOST=str(LIB / "gost"),
                   HOPAXIS_ALLOW_BBR="1", HOPAXIS_ALLOW_BBR_PERSIST="1")
    files = [CONFIG / (role + ".env")]
    if role == "node":
        for name in ("fxp.env", "forwardxwg.env"):
            if exists(CONFIG / name):
                managed(CONFIG / name)
                files.append(CONFIG / name)
    for path in files:
        if role == "controller" and not exists(path):
            continue
        for line in read(path).splitlines():
            if not line or line.startswith("#"):
                continue
            key, _, value = line.partition("=")
            require(_ and re.fullmatch(r"HOPAXIS_[A-Z0-9_]+", key) and key != "HOPAXIS_DATA",
                    "配置只接受逐行 HOPAXIS_变量=值，不能改写数据目录。")
            if value.startswith('"'):
                require(len(value) > 1 and value.endswith('"'), "配置引号未闭合。")
                value = re.sub(r'\\(["\\])', r'\1', value[1:-1])
            env[key] = value
    return env


def pid_status(pidfile, user, role):
    if not exists(pidfile):
        return None
    pid, start = read(pidfile).split()
    require(pid.isdigit() and int(pid) > 1, "PID 记录无效。")
    proc = PROC / pid
    if not proc.exists():
        return None
    fields = (proc / "stat").read_text().split()
    if fields[2] == "Z" or fields[21] != start:
        return None
    expected = ([b"bbr-host", b"--mode", b"native", b"--from-config", b"--network"] if role == "bbr-host" else
                [role.encode(), b"--data", os.fsencode(STATE / role)])
    cmd = (proc / "cmdline").read_bytes().split(b"\0")
    require(proc.stat().st_uid == user.pw_uid and (proc / "exe").samefile(PROGRAM)
            and cmd[1:1+len(expected)] == expected, "已有进程与服务身份不符。")
    return int(pid)


def stop_child(pid, pidfile, user, role):
    if hasattr(os, "pidfd_open") and hasattr(signal, "pidfd_send_signal"):
        fd = os.pidfd_open(pid)
        require(pid_status(pidfile, user, role) == pid, "服务进程已变更。")
        signal.pidfd_send_signal(fd, signal.SIGTERM)
        os.close(fd)
    else:
        require(pid_status(pidfile, user, role) == pid, "服务进程已变更。")
        os.kill(pid, signal.SIGTERM)
    for _ in range(450):
        if not pid_status(pidfile, user, role):
            break
        time.sleep(0.1)
    else:
        raise SystemExit("服务仍在停止，未强行终止。")
    pidfile.unlink()


def start_child(name, args, env, pidfile, user, role):
    log = LOG / (name + ".log")
    with os.fdopen(os.open(log, os.O_CREAT | os.O_APPEND | os.O_WRONLY | os.O_NOFOLLOW, 0o600), "ab") as out:
        require(ctypes.CDLL(None).prctl(38, 1, 0, 0, 0) == 0, "无法启用 no_new_privs。")
        child = subprocess.Popen(args, env=env, stdin=subprocess.DEVNULL, stdout=out, stderr=out,
                                 start_new_session=True, cwd="/", user=user.pw_uid, group=user.pw_gid, extra_groups=[])
        write(pidfile, f"{child.pid} " + (PROC / str(child.pid) / "stat").read_text().split()[21])
        time.sleep(0.3)
        require(child.poll() is None and pid_status(pidfile, user, role), "服务启动失败，请查看本机日志。")


def bbr_service(start):
    # Only the signed, fixed BBR protocol runs as root. No Node environment,
    # enrollment token, data directory or proxy is passed to the helper.
    role = "bbr-host"
    pidfile = RUN / "hopaxis-bbr.pid"
    root = pwd.getpwuid(0)
    pid = pid_status(pidfile, root, role)
    if pid and not start:
        stop_child(pid, pidfile, root, role)
    if not pid and start:
        managed(PROGRAM)
        args = [PROGRAM, role, "--mode", "native", "--from-config", "--network"]
        start_child("hopaxis-bbr", args, ENV, pidfile, root, role)


def init_service(role, action):
    name = "hopaxis-" + role
    managed(INIT / name)
    user = account(role)
    pidfile = RUN / (name + ".pid")
    pid = pid_status(pidfile, user, role)
    if action in ("status", "state"):
        print("active" if pid else "inactive")
        if not pid and action == "status":
            raise SystemExit(3)
        return
    require(action in ("start", "stop", "restart"), "不支持此服务操作。")
    if role == "node" and action != "start" and exists(RUN / "hopaxis-bbr.pid"):
        bbr_service(False)
    if pid and action != "start":
        stop_child(pid, pidfile, user, role)
        pid = None
    if action == "stop" or pid:
        return
    managed(PROGRAM)
    env = service_env(role)
    ensure_data(role, user)
    args = [PROGRAM, role, "--data", STATE / role]
    if role == "node":
        # The service never gets access to /etc/hopaxis. Credential copies
        # live under a root-controlled directory and are read-only to its UID.
        credentials = RUN / name
        if not exists(credentials):
            credentials.mkdir()
            os.chmod(credentials, 0o711)
        safe_dir(credentials)
        for key in ("enrollment-token", "node-proxy"):
            if key == "node-proxy" and not exists(CONFIG / key):
                continue
            dst = credentials / key
            write(dst, read(CONFIG / key))
            os.chown(dst, user.pw_uid, user.pw_gid)
            os.chmod(dst, 0o400)
            if key == "enrollment-token":
                args += ["--token-file", dst]
            else:
                env["HOPAXIS_PROXY_FILE"] = str(dst)
    if role == "node" and env.get("HOPAXIS_FINGERPRINT"):
        try:
            bbr_service(True)
        except (OSError, SystemExit) as error:
            print("BBR 辅助服务未就绪，请查看本机日志。", error, file=sys.stderr)
    try:
        start_child(name, args, env, pidfile, user, role)
    except (OSError, SystemExit):
        if role == "node" and exists(RUN / "hopaxis-bbr.pid"):
            bbr_service(False)
        raise


def no_mounts(data):
    # A bind mount can have the same device ID as its parent.
    mounts = (PROC / "self/mountinfo").read_text().splitlines()
    require(mounts, "不能核对挂载点。")
    for line in mounts:
        mount = Path(line.split()[4])
        require(data != mount and data not in mount.parents, f"发现嵌套或独立挂载，请人工处理 {data}")


def role_data(role, systemd):
    path = STATE / role
    if systemd and STATE.is_symlink():
        require(STATE.resolve(strict=True) == PRIVATE, "角色目录父链接异常。")
        safe_dir(PRIVATE)
        path = PRIVATE / role
    else:
        safe_dir(STATE)
    if path.is_symlink():
        require(systemd and path.resolve(strict=True) == PRIVATE / role, "数据目录链接不属于本角色。")
        safe_dir(PRIVATE)
        path = PRIVATE / role
    require(path.is_dir() and not path.is_symlink() and stat.S_IMODE(path.stat().st_mode) == 0o700,
            "缺少独立的 0700 角色目录。")
    if not systemd:
        require(path.stat().st_uid == account(role).pw_uid, "数据目录属主不符。")
    db = path / (role + ".db")
    if role == "controller" and exists(path / "controller.db.external"):
        db = path / "controller.db.external"
    regular(db)
    for suffix in (".lock", "-wal", "-shm", "-journal"):
        aux = path / (role + ".db" + suffix)
        if exists(aux):
            regular(aux)
    no_mounts(path)
    return path


def journal_files(mode):
    if not exists(JOURNAL):
        return []
    safe_dir(JOURNAL, True)
    require(read(JOURNAL / "request").splitlines()[0] == mode, "其他部署方式的 Node 记录，拒绝清理。")
    allowed = {"request", "manifest", "proxy", "marker", "ready", "online", "bbr","features"}
    if mode == "docker":
        allowed |= {"cid", "image", "compose.sha256", "removed"}
    files = sorted(JOURNAL.iterdir())
    for path in files:
        require(path.name in allowed, "存在未知 Node 记录，拒绝清理。")
        regular(path)
    return files


def native(role, action, *, automatic=False, preview=False, expected=None):
    name = "hopaxis-" + role
    unit = name + ".service"
    alt = INIT / name
    systemd = not exists(alt) and not (automatic and exists(CONFIG / (".installed-" + name)))
    service = SYSTEM / unit if systemd else alt
    ctl = ["systemctl", "--system", "--no-pager", "--no-ask-password"]
    drop = SYSTEM / (unit + ".d")
    bbr = SYSTEM / "hopaxis-bbr.service"

    removed = automatic and action == "purge" and not exists(service)

    def check(allow_running=False):
        if removed:
            record = CONFIG / (".installed-" + service.name)
            require(not exists(service) and re.fullmatch(HEX, read(record)), "先前卸载记录不符。")
        else:
            record = managed(service)
        extras = []
        if systemd:
            def prop(key):
                return run(*ctl, "show", "--property=" + key, "--value", unit)
            states = {"inactive", "failed"}
            if allow_running and not removed:
                states.add("active")
            require(prop("FragmentPath") == ("" if removed else str(service)) and prop("ActiveState") in states,
                    "请先停止服务并核对来源。")
            if role == "node" and exists(bbr):
                extras += [bbr, managed(bbr)]
                for key, valid in (("FragmentPath", {str(bbr)}), ("DropInPaths", {""}), ("ActiveState", states)):
                    require(run(*ctl, "show", "--property=" + key, "--value", bbr.name) in valid,
                            "请停止并核对 BBR 辅助服务和覆盖目录。")
            if exists(drop):
                safe_dir(drop)
                for path in sorted(drop.iterdir()):
                    if role == "node" and path.name == "30-onboarding.conf":
                        require(read(path) == "[Service]\nLoadCredential=manager-proxy:/etc/hopaxis/node-proxy\n"
                                "Environment=HOPAXIS_PROXY_FILE=%d/manager-proxy", "代理覆盖设置已修改。")
                    elif role == "node" and path.name == "90-hopaxis-node-exec.conf":
                        require(regular(path).read_bytes() == b"[Service]\nExecPaths=/var/lib/private/hopaxis/node\n",
                                "节点可执行目录覆盖设置已修改。")
                    elif path.name == "90-hopaxis-updates.conf":
                        require(regular(path).read_bytes() == b"[Service]\nEnvironment=HOPAXIS_ALLOW_UPDATES=1\nKillMode=mixed\n",
                                "更新授权覆盖设置已修改。")
                    elif role == "node" and path.name in ("60-fxp.conf", "61-forwardxwg.conf"):
                        extras.append(managed(path))
                    else:
                        raise SystemExit("存在手工覆盖项，拒绝清理。")
                    extras.append(path)
            require(prop("DropInPaths").split() == ([] if removed else [str(p) for p in extras if p.parent == drop]),
                    "存在外部覆盖项，拒绝清理。")
        else:
            running = pid_status(RUN / (name + ".pid"), account(role), role)
            require(not exists(SYSTEM / unit) and (not running or (allow_running and not removed)),
                    "请先停止原生服务。")
        untouched = automatic and not exists(STATE / role) and not exists(PRIVATE / role)
        data = None if untouched or (not automatic and action == "uninstall") else role_data(role, systemd)
        if data:
            for rel, pending in (("update.json", "Candidate"), ("controller-updates/private/journal.json", "Pending")):
                item = data / rel
                if exists(item):
                    require(automatic and item.parent.resolve(strict=True) == item.parent and
                            not json.loads(read(item)).get(pending), "受管更新仍在使用该目录，请先完成或撤销更新。")
        if action == "uninstall":
            return service, record, None, [bbr] if bbr in extras else [], read(record)
        if action == "passwd":
            require(role == "controller" and not exists(data / "controller.db.external")
                    and not exists(data / "controller.db.switch"),
                    "仅支持本机 SQLite。外部主库请使用绑定环境运行 hopaxis passwd。")
            managed(PROGRAM)
        else:
            names = ["controller.env"] if role == "controller" else ["node.env", "node-proxy", "enrollment-token", "fxp.env", "forwardxwg.env"]
            extras += [regular(CONFIG / n) for n in names if exists(CONFIG / n)]
            if role == "node":
                extras += journal_files("native")
                for item in ("fxp.env", "forwardxwg.env"):
                    if exists(CONFIG / item):
                        extras.append(managed(CONFIG / item))
                if not systemd and exists(RUN / name):
                    safe_dir(RUN / name)
                    for path in (RUN / name).iterdir():
                        require(path.name in ("node-proxy", "enrollment-token"), "存在未知凭据。")
                        extras.append(regular(path))
            for path in (LOG / (name + ".log"), RUN / (name + ".pid")):
                if not systemd and exists(path):
                    extras.append(regular(path))
        # A freshly created deployment at the same path must be reconfirmed.
        snapshot = [(p.stat().st_dev, p.stat().st_ino) for p in [record, data, *extras] if p]
        if not removed:
            snapshot.append((service.stat().st_dev, service.stat().st_ino))
        if removed and role == "node" and exists(CONFIG / ".installed-hopaxis-bbr.service"):
            extras.append(regular(CONFIG / ".installed-hopaxis-bbr.service"))
        return service, record, data, extras, snapshot

    plan = check(automatic)
    if expected is not None:
        require(plan == expected, "审核后原生部署已改变。")
    _, record, data, extras, _ = plan
    if not automatic:
        print("维护前先备份并验证可恢复性。保留共享程序、驱动、系统账号、外部数据库和第三方证书。", flush=True)
    if action == "passwd":
        print("仅离线更新管理员密码，保留两步验证与恢复码，旧密码文件失效。", flush=True)
        confirm(f"passwd {data}")
        secret = password()
        require(check() == plan, "部署已改变。")
        identity = {}
        if not systemd:
            user = account(role)
            identity = dict(user=user.pw_uid, group=user.pw_gid, extra_groups=[])
        run(PROGRAM, "passwd", "--data", data, input=secret, **identity)
        print("密码已更新，请启动控制器验证密码和二次验证。")
        return
    print("将移除", service, record, flush=True)
    if action == "purge":
        print("永久删除整个角色目录及下列本机文件", data, *extras, sep="\n", flush=True)
        if not automatic:
            confirm(f"DELETE {role} {data} BACKUP-VERIFIED")
    else:
        print("保留所有数据和配置。", flush=True)
        if not automatic:
            confirm(f"uninstall {name}")
    if preview:
        return plan
    require(check(automatic) == plan, "部署已改变。")
    if automatic and not removed:
        if systemd:
            run(*ctl, "stop", unit)
            if bbr in extras:
                run(*ctl, "stop", bbr.name)
        else:
            init_service(role, "stop")
        stopped = check()
        if systemd:
            require(stopped == plan, "停机期间原生部署已改变。")
        else:
            # Stopping an init service removes only its verified PID file.
            require(stopped[:3] == plan[:3] and stopped[3] == [p for p in extras if exists(p)], "服务文件已改变。")
            plan, extras = stopped, stopped[3]
    # Take the same exclusive lock as persist.Open before disabling the service.
    # A manual foreground process may still be using a stopped unit's database.
    with lock(data / (role + ".db.lock")) if data else nullcontext():
        if removed:
            pass
        elif systemd:
            run(*ctl, "disable", unit)
            if automatic and bbr in extras:
                run(*ctl, "disable", bbr.name)
        elif "# HopAxis openrc\n" in read(alt):
            if exists(Path("/etc/runlevels/default") / name):
                run("rc-update", "del", name, "default")
        else:
            run("update-rc.d", "-f", name, "remove")
        require(check() == plan, "服务状态已改变。")
        if action == "purge":
            # Never recurse through config, a symlink or an arbitrary supplied path.
            require(shutil.rmtree.avoids_symlink_attacks, "系统不支持安全目录清理。")
            if data:
                shutil.rmtree(data)
            if data == PRIVATE / role and (STATE / role).is_symlink():
                (STATE / role).unlink()
            for path in extras:
                path.unlink()
            for folder in (drop, JOURNAL, RUN / name):
                if folder.is_dir() and any(p.parent == folder for p in extras):
                    folder.rmdir()
        if action == "uninstall" and bbr in extras:
            bbr.unlink()
        if not removed:
            service.unlink()
        if action == "purge":
            record.unlink()
        if systemd:
            run(*ctl, "daemon-reload")
    print("服务已卸载。Node 身份还需在控制器单独撤销。")


class DockerInstall:
    """Only deployments created by install-panel-docker or join-node, never arbitrary YAML."""
    def __init__(self, role, folder, project, temporary):
        self.role = role
        self.project = project
        self.folder = folder
        self.env = dict(ENV, HOME=temporary, DOCKER_CONFIG=temporary, COMPOSE_DISABLE_ENV_FILE="1",
                        DOCKER_HOST="unix:///var/run/docker.sock")
        self.volumes = {"/data": project + "-data"}
        self.binds = {}
        self.compose = True
        self.files = []
        self.yaml = folder / "compose.yaml"
        self.compose_args = ["-f", self.yaml]
        self.update_root = None
        self.updated_cid = ""
        if role == "controller":
            require(project == "hopaxis-panel", "仅维护安装器创建的 hopaxis-panel 项目。")
            safe_dir(folder, True)
            require(re.fullmatch(r"/[a-zA-Z0-9_./-]+", str(folder)), "项目目录不安全。")
            self.journal = folder / ".install"
            self.removed = folder / ".removed"
            (self.marker, self.version, profile, addr, port, url, pin, cache,
             self.image, checksum) = read(self.journal).split()
            require(re.fullmatch("[0-9a-f]{32}", self.marker) and re.fullmatch(HEX, pin)
                    and cache in ("0", "1") and digest(self.yaml) == checksum, "安装记录或 Compose 摘要不符。")
            if cache == "1":
                self.volumes["/node-packages"] = project + "-packages"
            # The published port in .install can differ from the listener.
            # Compare the exact command in the hash-verified installer file.
            commands = [line.strip() for line in read(self.yaml).splitlines()
                        if line.lstrip().startswith("command:")]
            allowed = {f'command: ["controller", "--listen", ":{p}"]': f":{p}" for p in (9800, 9810)}
            require(len(commands) == 1 and commands[0] in allowed, "请核对安装器生成的控制器监听命令。")
            self.cmd = ["controller", "--listen", allowed[commands[0]]]
            self.files = [self.journal, self.yaml]
            for name in (".ready", "controller-ca.pem", "admin-password"):
                if exists(folder / name):
                    self.files.append(regular(folder / name))
            tool, sums = folder / "hopaxis-panel.py", folder / ".panel-sums"
            if exists(tool) or exists(sums):
                require(exists(sums) and digest(sums) == pin, "本机维护工具的原始清单不符。")
                self.files.append(sums)
                if exists(tool):
                    names = [row.split() for row in read(sums).splitlines()]
                    require([row for row in names if len(row) > 1 and row[1] == "hopaxis-manage-linux.py"] ==
                            [[digest(tool), "hopaxis-manage-linux.py"]], "本机维护工具内容已改变。")
                    self.files.append(tool)
        else:
            safe_dir(CONFIG, True)
            self.files = journal_files("docker")
            self.bbr_env = []
            if exists(JOURNAL / "bbr"):
                grants = read(JOURNAL / "bbr")
                require(re.fullmatch("[01]:[01]", grants), "BBR 安装记录无效。")
                self.bbr_env = ["HOPAXIS_BBR_HOST=1", "HOPAXIS_ALLOW_BBR=" + grants[0],
                                "HOPAXIS_ALLOW_BBR_PERSIST=" + grants[2]]
            if exists(JOURNAL / "features"):
                features = read(JOURNAL / "features").splitlines()
                allowed = {"HOPAXIS_ALLOW_"+name for name in ("SUPPORT","STREAM","MANAGED_WG","FORWARDXWG","MIMIC",
                            "INGRESS","KERNELS","MANAGEMENT_RELAYS")} | {"HOPAXIS_ENABLE_IPTABLES","HOPAXIS_ENABLE_NFT"}
                known = {}
                for entry in features:
                    key, eq, value = entry.partition("=")
                    require(eq and key not in known and (
                        key in allowed and value in ("0","1") or key=="HOPAXIS_ALLOW_UPDATES" and value=="0" or
                        key=="HOPAXIS_INGRESS_PORTS" and re.fullmatch("[tcpud0-9/,]{0,4096}",value) or
                        key=="HOPAXIS_MANAGED_WG_PEERS" and re.fullmatch("[0-9a-fA-F.:/,]{0,4096}",value) or
                        key=="HOPAXIS_UPDATE_BRIDGE" and value=="/run/hopaxis-update" or
                        key=="HOPAXIS_KERNEL_MANIFEST" and re.fullmatch(HEX,value) and value==read(JOURNAL / "manifest")),
                        "节点授权记录无效。")
                    known[key] = value
                require(allowed <= known.keys() and ("HOPAXIS_KERNEL_MANIFEST" in known)==(known["HOPAXIS_ALLOW_KERNELS"]=="1"),
                        "节点授权记录不完整。")
                self.bbr_env += features
            self.journal = JOURNAL / "request"
            self.removed = JOURNAL / "removed"
            req = read(self.journal).splitlines()
            require(len(req) >= 11 and req[1] in ("0", "1") and project == "hopaxis-node",
                    "未找到 Docker Node 部署记录。")
            self.compose = req[1] == "1"
            self.version = req[2]
            self.marker = read(JOURNAL / "marker")
            self.image = read(JOURNAL / "image")
            require(re.fullmatch("[A-Za-z0-9]{8,64}", self.marker), "节点标识无效。")
            secrets = CONFIG / ("compose-node" if self.compose else "docker-node." + self.marker)
            require(folder == secrets if self.compose else folder == CONFIG, "Node 目录或部署方式不符。")
            safe_dir(secrets, True)
            self.secrets = secrets
            for key in ("proxy", "token"):
                self.binds["/run/secrets/" + key] = str(secrets / key)
                self.files.append(regular(secrets / key))
            require(not read(secrets / "token") and digest(secrets / "proxy") == digest(JOURNAL / "proxy"),
                    "绑定凭据已变化。")
            if self.compose:
                require(digest(self.yaml) == read(JOURNAL / "compose.sha256"), "缺少原始 Compose 摘要或文件已修改。")
                self.files.append(self.yaml)
            self.cmd = ["node", "--data", "/data", "--id", req[4], "--controller", req[5],
                        "--fingerprint", req[6], "--token-file", "/run/secrets/token",
                        "--proxy-file", "/run/secrets/proxy"]
            if req[7]:
                self.cmd += ["--announce-address", req[7]]
            if req[8]:
                self.cmd += ["--name", req[8]]
            for option in req[11:]:
                if option == "allow-management-relays=1":
                    self.cmd.append("--allow-management-relays")
                elif option.startswith("kernel-actions="):
                    self.cmd += ["--kernel-actions", option.split("=")[1], "--kernel-manifest", read(JOURNAL / "manifest")]
                else:
                    raise SystemExit("无法辨认原授权。")
        require(re.fullmatch("sha256:" + HEX, self.image) and re.fullmatch(r"dev|v2\.\d+\.\d+", self.version),
                "安装镜像或版本无效。")
        self.tag = "hopaxis:dev" if self.version == "dev" else IMAGE_REPO + ":" + self.version[1:]
        self.images = {self.image: self.version}
        if exists(self.removed):
            require(read(self.removed) == self.marker, "卸载记录异常。")
            if self.removed not in self.files:
                self.files.append(self.removed)
        self.record_digest = digest(self.journal)
        if role=="node" and "HOPAXIS_UPDATE_BRIDGE=/run/hopaxis-update" in self.bbr_env:
            require(self.compose and "HOPAXIS_ALLOW_UPDATES=0" not in self.bbr_env, "更新授权与部署方式不符。")
            self.update_root = UPDATE_DIR / project / "node"
            self.verify_updater()
        elif role == "controller" and exists(UPDATE_DIR / project / role):
            self.update_root = UPDATE_DIR / project / role
            self.verify_updater()
        else:
            require(not exists(UPDATE_DIR / project) and
                    (role != "controller" or not exists(SYSTEM / f"hopaxis-update-{project}-controller.service")),
                    "受管更新项目请先核实宿主更新服务。")

        self.databases = self.database_plan() if role == "controller" and self.update_root else {}

    def database_plan(self):
        # Verify the install marker, exclusive use and socket subpath. Never
        # take a deletion target from a request or a panel-writable file.
        plan = {}
        names = self.docker("volume", "ls", "-q", "--filter", "label=io.hopaxis.install=" + self.marker,
                            "--filter", "label=io.hopaxis.database").splitlines()
        for name in sorted(names):
            driver = name[len(self.project) + 1:]
            require(driver in ("mysql", "postgres") and name == self.project + "-" + driver and
                    self.inspect("volume", name)["Labels"].get("io.hopaxis.database") == driver,
                    "数据库卷归属不明，已保留现场。")
            cid = self.docker("container", "ls", "--all", "--quiet", "--no-trunc", "--filter", "name=^/" + name + "$")
            stamp = self.volume(name, cid)
            if cid:
                require(re.fullmatch(HEX, cid), "同名数据库实例不唯一。")
                row = self.inspect("container", cid)
                host, labels = row["HostConfig"], row["Config"].get("Labels") or {}
                data = "/var/lib/mysql" if driver == "mysql" else "/var/lib/postgresql/data"
                mounts = {m["Target"]: m for m in host.get("Mounts", [])}
                sock = mounts.get("/run/hopaxis", {})
                store = mounts.get(data, {})
                expected = {"/run/hopaxis", data}
                if driver == "postgres":
                    init = "/docker-entrypoint-initdb.d/10-hopaxis.sql"
                    expected.add(init)
                    require(mounts.get(init, {}).get("Source") == str(self.update_root / "private/postgres-init.sql")
                            and mounts[init].get("ReadOnly"), "数据库初始化文件挂载异常。")
                require(labels.get("io.hopaxis.install") == self.marker and
                        labels.get("io.hopaxis.database") == driver and row["Id"] == cid and
                        not host["Privileged"] and not host.get("PortBindings") and host["NetworkMode"] == "none" and
                        not host.get("Binds") and set(mounts) == expected and
                        store.get("Type") == "volume" and store.get("Source") == name and
                        sock.get("Type") == "volume" and sock.get("Source") == self.volumes["/data"] and
                        (sock.get("VolumeOptions") or {}).get("Subpath") == "managed/" + driver,
                        "数据库身份、挂载或隔离方式不符，未执行。")
            plan[name] = (cid, stamp)
        return plan

    def verify_panel_updater(self):
        # A setup-updates installation adds an exact bridge and, after
        # the first upgrade, a separate immutable-image override. Never
        # feed an arbitrary Compose overlay to the Docker daemon.
        root = self.update_root
        private, mailbox = root / "private", root / "mailbox"
        bridge = root / "bridge.json"
        unit = SYSTEM / f"hopaxis-update-{self.project}-controller.service"
        safe_dir(SYSTEM)
        safe_dir(root)
        safe_dir(private, True)

        def owned(path):
            info = regular(path).stat()
            require(info.st_uid == 0 and not info.st_mode & 0o022, f"文件所有者或权限异常 {path}")
            return path

        self.update_files = [owned(unit), owned(bridge)]
        self.update_unit = unit
        program = PROGRAM
        if exists(root / "supervisor") or exists(root / "supervisor.sha256"):
            program = owned(root / "supervisor")
            stamp = owned(root / "supervisor.sha256")
            require(read(stamp) == digest(program), "面板更新程序的安装记录不一致。")
            self.update_files.extend([program, stamp])
        require(os.access(owned(program), os.X_OK), "宿主更新程序不可用。")
        safe_dir(program.parent)
        require(not exists(unit.with_name(unit.name + ".d")), "更新服务存在额外配置。")
        expected = "\n".join([
            "[Unit]", "Description=HopAxis local image update service", "After=docker.service", "Requires=docker.service",
            "[Service]", "Type=exec", "UMask=0077", "Environment=DOCKER_HOST=unix:///var/run/docker.sock",
            f"EnvironmentFile=-{root}/source.env", f"WorkingDirectory={self.folder}",
            f"ExecStart={program} update-host --project {self.project} --service controller --file {self.yaml} "
            f"--file {bridge} --state {private} --bridge {mailbox}",
            "Restart=on-failure", "RestartSec=10s", "PrivateTmp=true", "NoNewPrivileges=true",
            "[Install]", "WantedBy=multi-user.target"])
        require(read(unit) == expected, "更新服务不是此安装器创建的标准面板任务。")
        self.updater_unit()
        if exists(root / "source.env"):
            owned(root / "source.env")  # Local permissions, never evaluated or removed here.

        environment = {"HOPAXIS_UPDATE_BRIDGE": "/run/hopaxis-update"}
        def bridge_file():
            return json.dumps({"services":{"controller":{"environment":environment,
                               "volumes":[str(mailbox) + ":/run/hopaxis-update"]}}}, separators=(",", ":"))
        saved = private / "bridge.before-github.json"
        if exists(saved):
            require(self.version == "v2.6.1" and read(owned(saved)) == bridge_file(), "原始更新配置备份不符。")
            self.update_files.append(saved)
            if read(bridge) != bridge_file():
                environment.update(HOPAXIS_MIRROR_ONLY="0", HOPAXIS_SUMS_VERSION="v2.6.1")
        require(read(bridge) == bridge_file(), "通信目录、回源策略或 Compose 叠加配置已修改。")
        self.compose_args += ["-f", bridge]
        owned(private / "journal.json")
        owned(private / "lock")
        if exists(private / "image.override.json"):
            owned(private / "image.override.json")

    def updater_unit(self):
        ctl = ["systemctl","--system","--no-pager","--no-ask-password"]
        unit = self.update_unit
        require(run(*ctl, "show", unit.name, "--property=FragmentPath", "--value") == str(unit)
                and not run(*ctl,"show",unit.name,"--property=DropInPaths","--value"),
                "更新服务被覆盖，请先核实。")
        return ctl

    def verify_updater(self):
        root = self.update_root
        private, mailbox = root / "private", root / "mailbox"
        if self.role == "controller":
            self.verify_panel_updater()
        else:
            self.update_unit = SYSTEM / "hopaxis-update-hopaxis-node-node.service"
            safe_dir(root, True)
            safe_dir(private, True)
            unit_record = managed(self.update_unit)
            program_record = CONFIG / ".installed-hopaxis-update-node-supervisor"
            require(digest(root / "supervisor") == read(program_record) and
                    not exists(self.update_unit.with_name(self.update_unit.name + ".d")), "宿主更新服务已改变。")
            self.update_files = [self.update_unit, unit_record, root / "supervisor", program_record]
        require(not mailbox.is_symlink() and mailbox.is_dir() and mailbox.stat().st_uid == MAILBOX_UID and
                stat.S_IMODE(mailbox.stat().st_mode) == 0o700, "更新通信目录异常。")
        self.update_hashes = [digest(p) for p in self.update_files]
        self.update_record = digest(private / "journal.json")
        record = json.loads(read(private / "journal.json"))
        sources = "|".join(map(str, self.compose_args[1::2]))
        require(record.get("Identity") == f"docker/{self.project}/{self.role}/{self.role}/{sources}/{mailbox}"
                and record.get("DataMount") == "volume:" + self.volumes["/data"]
                and not record.get("Pending"), "更新项目、数据卷或当前任务不允许维护。")
        active = record["Active"]
        for entry in (active, record.get("Previous") or {}):
            version, sha = entry.get("Version"), entry.get("Digest")
            if version and sha and re.fullmatch(r"v2\.\d+\.\d+", version) and re.fullmatch("sha256:" + HEX, sha):
                self.images[sha] = version
        overlay = private / "image.override.json"
        if exists(overlay):
            self.version, self.image = active["Version"], active["Digest"]
            self.updated_cid = record.get("Container", "")
            require(re.fullmatch("sha256:" + HEX, self.image) and re.fullmatch(HEX, self.updated_cid)
                    and re.fullmatch(r"v2\.\d+\.\d+", self.version), "无法核实更新后的容器身份。")
            self.tag = UPDATE_REPO + ":" + self.image.split(":")[1]
            expected = {"image": self.tag, "pull_policy": "never"}
            plan = record.get("Ports")
            if plan:
                require(self.role == "controller" and isinstance(plan, dict) and
                        set(plan) <= {"tcp_port", "http_port"} and
                        all(type(v) is int and 1024 <= v <= 65535 and v not in (9800, 9810) for v in plan.values())
                        and len(set(plan.values())) == len(plan), "受管端口记录异常。")
                expected["ports"] = [f"0.0.0.0:{plan[k]}:{plan[k]}" for k in ("tcp_port", "http_port") if k in plan]
            require(json.loads(read(overlay)) == {"services":{self.role:expected}},
                    "受管镜像覆盖文件不符。")
            self.compose_args += ["-f", overlay]
        else:
            require(active == {"Version":self.version,"Digest":self.image} and not record.get("Container"),
                    "更新历史与安装镜像不符。")

    def update_cleanup_plan(self):
        """Only standard fixed-depth host state. Never traverse custom sources or bind mounts."""
        root = self.update_root
        private, mailbox = root / "private", root / "mailbox"
        require((self.project, self.role) in (("hopaxis-node", "node"), ("hopaxis-panel", "controller"))
                and root == UPDATE_DIR / self.project / self.role, "无法核对本机更新目录归属。")
        safe_dir(private, True)
        no_mounts(root)
        box = mailbox.lstat()
        require(stat.S_ISDIR(box.st_mode) and box.st_uid == MAILBOX_UID and stat.S_IMODE(box.st_mode) == 0o700,
                "更新通信目录权限已变更。")
        # The container may write to the mailbox. Inspect file types only;
        # never read its bytes, follow a link or remove a non-regular entry.
        messages = {"status.json", "request.json", "proof.json", "ports.json"}
        if self.role == "controller":
            messages |= {"database-request.json", "database-result.json", "reinstalled"}
        if self.role == "node":
            messages |= {"package-protocol.json", "package-request.json", "package-offer.json",
                         "package-progress.json", "package-body"}
        temporary = r"\.(?:pending|panel)-[A-Z2-7]{26}"
        files, folders = [], []
        for path in mailbox.iterdir():
            if path.name in messages or re.fullmatch(temporary, path.name):
                files.append(regular(path))
        version = r"v2\.(?:0|[1-9][0-9]{0,3})\.(?:0|[1-9][0-9]{0,3})"
        host = {"lock", "journal.json", "image.override.json", "image.check.json"}
        if self.role == "controller" and exists(private / "postgres-init.sql"):
            host.add("postgres-init.sql")
        for path in private.iterdir():
            if (path.name in host or re.fullmatch(r"\.pending-[A-Z2-7]{26}|\.release-[0-9]{1,10}", path.name)
                    or re.fullmatch("hopaxis-" + version + r"\.tar\.gz", path.name)):
                files.append(regular(path))
        # Both roles cache Docker archives. Only a Node can acquire per-version
        # trust anchors over its authenticated management connection.
        trust = private / "update-trust"
        if self.role == "node" and exists(trust):
            safe_dir(trust, True)
            for path in trust.iterdir():
                if (re.fullmatch(version, path.name) and regular(path).stat().st_size == 64 and
                        re.fullmatch(HEX.encode(), path.read_bytes())):
                    files.append(path)
            folders.append(trust)
        cache = private / "update-cache"
        # An operator source file can point at a shared or offline cache.
        # Never parse its environment as root or assume the default is private.
        if exists(cache) and not exists(root / "source.env"):
            safe_dir(cache, True)
            for directory in cache.iterdir():
                if not re.fullmatch(version, directory.name):
                    continue
                safe_dir(directory, True)
                for path in directory.iterdir():
                    if path.name in {"SHA256SUMS", "SHA256SUMS.sig"} or re.fullmatch(
                            r"hopaxis-docker-linux-(?:amd64|arm64|armv7)\.tar\.gz|\.cache-[A-Z2-7]{26}", path.name):
                        files.append(regular(path))
                folders.append(directory)
            folders.append(cache)
        return files, folders

    def updater(self, action):
        if not self.update_root:
            return
        unit = self.update_unit
        root = self.update_root
        ctl = self.updater_unit()
        if action == "start":
            run(*ctl, "enable", "--now", unit.name)
            return
        if action == "enable":
            run(*ctl, "enable", unit.name)
            return
        run(*ctl, "disable", "--now", unit.name)
        # Do not follow, open or recursively remove files in the node-writable
        # mailbox. Unlink known regular records only after stopping the owner.
        with lock(root / "private" / "lock"):
            require(not json.loads(read(root / "private" / "journal.json")).get("Pending"),
                    "存在未结束的更新任务，已暂停宿主更新服务。")
            if action != "remove":
                return
            require(digest(root / "private" / "journal.json") == self.update_record,
                    "更新角色或版本记录已改变，请重新核实。")
            files, folders = self.update_cleanup_plan()
            for path, stamp in zip(self.update_files, self.update_hashes):
                require(digest(path) == stamp, "更新服务配置在操作期间发生变化。")
            for path in self.update_files + files:
                path.unlink()
            for folder in folders:
                if not any(folder.iterdir()):
                    folder.rmdir()
        run(*ctl, "daemon-reload")
        for path in [root / "private",root / "mailbox",root,root.parent,UPDATE_DIR]:
            if not any(path.iterdir()):
                path.rmdir()
        if exists(root):
            print("保留了自定义更新源或未识别的更新文件，请自行核实。", root)

    def docker(self, *args, **kw):
        return run("docker", *args, env=self.env, **kw)

    def inspect(self, kind, key):
        import json
        return json.loads(self.docker(kind, "inspect", "--format", "{{json .}}", key))

    def volume(self, name, expected):
        data = self.inspect("volume", name)
        require(data["Name"] == name and data["Driver"] == data["Scope"] == "local" and not data.get("Options")
                and (data.get("Labels") or {}).get("io.hopaxis.install") == self.marker,
                f"卷名、驱动、选项或归属异常 {name}")
        users = self.docker("container", "ls", "--all", "--quiet", "--no-trunc", "--filter", "volume=" + name)
        allowed = {expected} if expected else set()
        if name == self.volumes["/data"]:
            allowed.update(cid for cid, _ in self.databases.values() if cid)
        require(set(users.splitlines()) == allowed, f"卷被其他容器占用或引用不符 {name}")
        return data.get("CreatedAt"), data.get("Mountpoint")

    def check(self, stopped=True, new=False):
        selector = ("label=com.docker.compose.project=" + self.project if self.compose
                    else "name=^/hopaxis-node$")
        cid = self.docker("container", "ls", "--all", "--quiet", "--no-trunc", "--filter", selector)
        removed = exists(self.removed) and not new
        require(not cid if removed else re.fullmatch(HEX, cid), "未找到唯一原容器，或有同名项目。")
        if self.compose:
            require(not exists(self.folder / ".env"), "请先核查项目中的 .env，拒绝自动装载。")
        volumes = [self.volume(v, cid) for v in self.volumes.values()]
        if removed:
            return "", "removed", volumes
        if self.role == "node" and not new:
            require(cid in (read(JOURNAL / "cid"), self.updated_cid), "Node 容器 ID 已变化。")
        data = self.inspect("container", cid)
        config, host = data["Config"], data["HostConfig"]
        labels = config.get("Labels") or {}
        state = data["State"]["Status"]
        require(data["Id"] == cid and data["Image"] == self.image and config["User"] == "65532:65532"
                and config["Entrypoint"] == ["/usr/local/bin/hopaxis"] and config["Cmd"] == self.cmd
                and not host["Privileged"] and host["ReadonlyRootfs"] and host["CapDrop"] == ["ALL"]
                and not host.get("CapAdd") and host["RestartPolicy"]["Name"] == "unless-stopped"
                and any(opt in ("no-new-privileges", "no-new-privileges:true", "no-new-privileges=true")
                        for opt in (host.get("SecurityOpt") or []))
                and (self.role != "node" or host["NetworkMode"] == "host"),
                "容器身份、入口、授权或隔离选项发生变化。")
        if self.compose:
            for key, value in (("project", self.project), ("project.working_dir", str(self.folder)),
                               ("project.config_files", ",".join(map(str,self.compose_args[1::2]))), ("service", self.role), ("oneoff", "False")):
                require(labels.get("com.docker.compose." + key) == value, f"Compose 标签不符 {key}")
        if self.role == "node":
            flags = [v for v in config.get("Env", []) if v.startswith("HOPAXIS_") and v != "HOPAXIS_DATA=/data"]
            require(sorted(flags) == sorted(self.bbr_env), "容器 BBR 授权与安装记录不符。")
        if self.role == "controller" or not self.compose:
            require(labels.get("io.hopaxis.install") == self.marker, "容器归属标记不符。")
        expected = {dest: ("volume", name, True) for dest, name in self.volumes.items()}
        expected.update({dest: ("bind", src, False) for dest, src in self.binds.items()})
        if self.update_root:
            expected["/run/hopaxis-update"] = ("bind", str(self.update_root / "mailbox"), True)
        actual = {m["Destination"]: (m["Type"], m.get("Name") if m["Type"] == "volume" else m["Source"], m["RW"])
                  for m in data["Mounts"]}
        require(len(data["Mounts"]) == len(expected) and actual == expected, "实际挂载、读写模式或绑定路径不符。")
        if stopped:
            require(state in ("created", "exited"), "请先停止目标容器。")
        return cid, state, volumes

    def remove_empty_network(self):
        # Do not use compose down or prune. A new installation of this project
        # must not inherit an old project network.
        if self.role != "controller":
            return
        name = self.project + "_default"
        network = self.docker("network", "ls", "--no-trunc", "--quiet", "--filter", "name=^" + name + "$")
        if not network:
            return
        require(re.fullmatch(HEX, network), "同名网络不唯一。")
        data = self.inspect("network", network)
        labels = data.get("Labels") or {}
        require(data["Name"] == name and data["Id"] == network and data["Driver"] == "bridge"
                and not data.get("Containers") and labels.get("com.docker.compose.project") == self.project
                and labels.get("com.docker.compose.network") == "default", "项目网络仍在使用或归属不符，保留数据。")
        self.docker("network", "rm", network)

    def recreate(self, announce=True):
        if self.compose:
            self.docker("compose", "--project-directory", self.folder, "-p", self.project, *self.compose_args,
                        "create", "--pull", "never", "--no-build", "--no-recreate", self.role)
        else:
            args = ["container", "create", "--pull", "never", "--name", self.project, "--restart", "unless-stopped",
                    "--network", "host", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
                    "--mount", "type=volume,dst=/data,src=" + self.volumes["/data"]]
            for dst, src in self.binds.items():
                args += ["--mount", f"type=bind,src={src},dst={dst},readonly"]
            for setting in self.bbr_env:
                args.extend(["--env", setting])
            self.docker(*args, "--label", "io.hopaxis.install=" + self.marker, self.image, *self.cmd)
        cid, _, _ = self.check(new=True)
        if self.role == "node":
            write(JOURNAL / "cid", cid)
        self.removed.unlink()
        if announce:
            print("原镜像、容器和数据挂载已重建并核对。请显式启动，再检查 HTTPS 或节点心跳。")

    def bbr_service(self, operation):
        if self.role != "node" or not self.bbr_env:
            return
        script, binding = LIB / "setup-bbr.sh", CONFIG / "bbr-docker.env"
        if not exists(binding) and not exists(script):
            return  # No helper on unsupported init systems, or already removed.
        managed(script)
        managed(binding)
        req = read(self.journal).splitlines()
        config = read(binding).splitlines()
        require("HOPAXIS_NODE_ID=" + req[4] in config and "HOPAXIS_FINGERPRINT=" + req[6].lower() in config,
                "BBR 宿主机绑定已改变，请先人工核对。")
        run("sh", str(script), operation)

    def operate(self, action, panel=False, *, automatic=False, preview=False, expected=None):
        # The dedicated panel command confirms one plan, including any stop,
        # and re-reads the installation binding before making a change.
        require(not panel or self.role == "controller", "一键维护只支持面板。")
        panel = panel or automatic
        stopped = not panel and action not in ("identify", "resume-updates")
        plan = self.check(stopped=stopped)
        if action == "purge" and self.update_root:
            self.update_cleanup_plan()  # Catch links/mounts before stopping either service.
        cid, state, volumes = plan
        if expected is not None:
            require(expected == (self.__dict__, plan), "审核后容器部署已改变。")
        if panel:
            require(state in ("running", "exited", "created", "removed"), "容器状态正在变化，请稍后再试。")
            print("面板" if self.role=="controller" else "节点", self.version, "宿主更新服务" if self.update_root else "容器", flush=True)
        if action == "resume-updates":
            require(self.update_root and cid and state == "running","请先核对受管节点容器。")
            self.updater("start")
            return
        if action == "identify":
            require(cid, "容器已卸载。")
            print(cid)
            return
        print("目标", self.project, self.role, self.folder, cid, state)
        print("已核对实际挂载", *self.volumes.values(), *self.binds.values(), *self.databases)
        if action == "purge":
            print("请先停写并验证备份可恢复。保留通用数据库镜像和外部主库。", flush=True)
            if not automatic:
                images = preview_images(self.docker, self.images, [*self.volumes.values(), *self.databases], [cid])
        elif action == "uninstall":
            print("保留原镜像供离线重装。要删除受管数据及闲置镜像，请先核对备份和彻底卸载范围。", flush=True)
        else:
            print("建议先停写并验证备份可恢复。保留镜像、共享工具和外部主库。", flush=True)
        if action == "status":
            return
        if panel and state == "running":
            print("确认后将停止此面板，已接入的节点继续独立运行。" if self.role=="controller" else
                  "确认后将停止此节点，现有转发会中断。", flush=True)
        secret = None
        if action == "purge":
            if self.role == "controller" and self.update_root:
                print("同时移除本项目的更新服务和版本记录，保留自定义更新源。", flush=True)
            print("永久删除上述专属卷、面板空项目网络及以下安装文件", *self.files, sep="\n", flush=True)
            if not automatic:
                confirm("DELETE " + self.project + " " + " ".join([*self.volumes.values(), *self.databases]) + " BACKUP-VERIFIED")
        elif action == "passwd":
            require(self.role == "controller" and cid, "仅支持已停机的控制器。")
            print("更新管理员密码，保留两步验证和恢复码。", flush=True)
            confirm("passwd " + self.project)
            secret = password()
        else:
            require(cid or action == "reinstall", "已保留数据卸载。")
            print("保留所有配置和数据卷，移除服务容器。" if action == "uninstall" else
                  "使用已核验的原有本地镜像和数据卷重建服务。", flush=True)
            if not automatic:
                confirm(action + " " + self.project + " " + self.role)
        if preview:
            return self.__dict__, plan
        other = DockerInstall(self.role, self.folder, self.project, self.env["HOME"])
        require(self.__dict__ == other.__dict__ and other.check(stopped=stopped) == plan, "安装绑定或目标已变更。")
        if action == "passwd":
            self.docker("run", "--rm", "-i", "--pull", "never", "--network", "none", "--read-only",
                        "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--mount",
                        "type=volume,dst=/data,src=" + self.volumes["/data"], self.image, "passwd", "--data",
                        "/data", input=secret)
            print("密码已更新，初始密码文件不再有效。")
            return
        if action == "reinstall":
            require(self.inspect("image", self.tag if self.compose else self.image)["Id"] == self.image,
                    "已安装的镜像身份不符，拒绝重建。")
            if self.compose:
                self.docker("compose", "--project-directory", self.folder, "-p", self.project, *self.compose_args,
                            "config", "--quiet")
        if action in ("uninstall","purge","reinstall"):
            self.updater("pause")
        if panel:
            # An update can finish between the review and the systemd stop.
            if self.update_root:
                paused = DockerInstall(self.role, self.folder, self.project, self.env["HOME"])
                require(self.__dict__ == paused.__dict__, "停更期间版本或部署已变动，请复核。")
            if cid and state == "running":
                require(self.check(stopped=False) == plan, "待停止的容器或挂载已变更。")
                self.docker("container", "stop", "--time", "35", cid)
                plan = self.check()
                require((plan[0], plan[2]) == (cid, volumes), "停机期间容器或卷已变更。")
        if action in ("uninstall", "purge"):
            self.bbr_service("remove" if action == "purge" else "pause")
        if cid:
            require(self.check() == plan, "停止状态或绑定已改变。")
            self.docker("container", "rm", cid)
            write(self.removed, self.marker)
        require(self.check() == ("", "removed", volumes), "容器移除后卷绑定发生变化。")
        if self.databases:
            require(self.database_plan() == self.databases, "托管数据库发生变化，已停止维护。")
            for dbname, (dbid, stamp) in self.databases.items():
                if dbid and action == "reinstall":
                    self.docker("container", "start", dbid)
                    # Start the controller only after the database has opened
                    # the socket. Docker's running state alone is too early.
                    for attempt in range(90):
                        state = self.inspect("container", dbid)["State"]
                        if (state.get("Health") or {}).get("Status") == "healthy":
                            break
                        time.sleep(1)
                    else:
                        raise SystemExit("数据库尚未就绪，已保留数据。请检查 " + dbname + " 后再重装。")
                if dbid and action in ("purge", "uninstall"):
                    self.docker("container", "stop", "--time", "60", dbid)
                if action == "purge":
                    if dbid:
                        self.docker("container", "rm", dbid)
                    require(self.volume(dbname, "") == stamp, "数据库卷已更换。")
                    self.docker("volume", "rm", dbname)
            if action == "purge":
                self.databases = {}
        if action == "reinstall":
            if self.role == "controller" and self.update_root and not cid:
                # Exclusive create in the stopped controller's mailbox. Do
                # not follow or truncate anything written by the container.
                flag = self.update_root / "mailbox/reinstalled"
                if not exists(flag):
                    flag.touch(mode=0o600, exist_ok=False)
                else:
                    require(regular(flag).stat().st_size == 0, "重装状态异常。")
            self.recreate(announce=not panel)
            self.bbr_service("resume")
            if panel:
                replacement, _, attached = self.check()
                require(replacement and attached == volumes, "新容器挂载的卷已变更。")
                self.docker("container", "start", replacement)
                require(self.check(stopped=False) == (replacement, "running", volumes), "重建后容器未启动。")
                self.updater("start")
                print("已使用原版本和原数据启动，请检查面板 HTTPS 与更新中心。")
            else:
                self.updater("enable")
        elif action == "purge":
            self.updater("remove")
            self.remove_empty_network()
            for name, stamp in zip(self.volumes.values(), volumes):
                require(self.volume(name, "") == stamp, "卷身份已更换。")
                self.docker("volume", "rm", name)
            for path in set(self.files + [self.removed]):
                path.unlink()
            for path in ([self.folder] if self.role == "controller" else [self.secrets, JOURNAL]):
                if not list(path.iterdir()):
                    path.rmdir()
            if not automatic:
                remove_images(self.docker, images)
            print("面板专属卷和安装文件已删除。其他项目的镜像、外部数据库和节点均保留。" if self.role == "controller"
                  else "数据卷及安装文件已删除。Node 身份还需在控制器撤销。")
        else:
            print("已保留配置和卷卸载，使用 reinstall 重建。")


DOCKER_SOCKET = Path("/var/run/docker.sock")
UPDATE_DIR = Path("/var/lib/hopaxis-updates")
MAILBOX_UID = 65532


# Official Linux binaries issued before unified installs. Only exact releases
# from the checked-in manifest pins qualify for a missing-receipt repair.
LEGACY_CLI = frozenset({
    "acc0645221ea330a53048821f140f08ccf887ce32cfc05783122143cb01a9586",  # v2.3.0 amd64
    "3ae2f481d6f1a045e3495a9c16ecf6daa019cdd70fe4c2a86d6ad780c2e1df32",  # v2.3.0 arm64
    "06a384d3576999b050e70566b0d409d9666a96ba4cca34ab7847688771832692",  # v2.3.0 armv7
    "6d3ba74996deacae617e7c8854b761c15122fd09839cfeaba64b4157778002fb",  # v2.4.0 amd64
    "bf8b116ec44b5a3e96f8b1943f1bb52c8826f1f9f857be8206179a2baa056ba1",  # v2.4.0 arm64
    "67a57790566a7c0d4bfbd2148a4f148fb0095eb55bc2832aad5598c39e620c4f",  # v2.4.0 armv7
    "8b2fad22488b2653988ba58e6581713983de263e5ed6717b2d25476ad9c1d6ae",  # v2.5.1 amd64
    "f7b44006229f83b1e7f6e86bab47004dfc78815801d74a989892e3ed390c6117",  # v2.5.1 arm64
    "818672801c0f49781b13db672eacd86e0053183145066ff65c226d92e4f277e5",  # v2.5.1 armv7
    "b7c94489cc4e79245e27970718254dfe43489ce213681f9da5ec97a805679466",  # v2.6.0 amd64
    "f2383f545db040e4d3874a85fd6e6a0895ed2d88c971587f3f976f4bcfb8a19b",  # v2.6.0 arm64
    "25d2f5c293840372b77cb7b500ab0c22370b74693f84d02837f8547c252a9096",  # v2.6.0 armv7
    "0727afe263d2c95dffc05e311f92ac01294841d8ad0cf3f1575a32c8037b24e0",  # v2.6.1 amd64
    "76f690f2d6d103f564f2d251776cf568cd817462a0315cb34b3edb556230b460",  # v2.6.1 arm64
    "91294dce146c7d92929c225638a1a605a50064508af721a531d6f3b96f13f09e",  # v2.6.1 armv7
    "cd2123dc6205e90aa515209dd57f229c4d417182e87c613f39b3de50e2b481bf",  # v2.6.3 amd64
    "ebd0452ca11403045cf3bfea154d553aa1a037cc1d11facf583d301bcce292bf",  # v2.6.3 arm64
    "f02ce4e44491fe14c55ac9d587b8229cc189b617cbcb737f169262d7d2c33e44",  # v2.6.3 armv7
    "066c5d9e84454ceb6eb312c5aa5777660b5c5488f3636bd6dc4aac6a1226135a",  # v2.7.0 amd64
    "e8cfcd80760d895b0a18f25391893a8d30e77141749ab0a54405e18d7ad22454",  # v2.7.0 arm64
    "6067d18ce33b11598a889b179b2e619ede764a2177a8df421f842e4d408c8d5e",  # v2.7.0 armv7
    "91de4369b08a4be5599b7087a2fe17c4c63f2e8bc0c828835e45ec215c12589d",  # v2.7.1 amd64
    "713030701668802cc490fbacafadfb438c96d54df92c2f8253744b2781848006",  # v2.7.1 arm64
    "cb962a8464c49dd69139720f7ef979896e6bd441fe3e2d2b01101b19feb84503",  # v2.7.1 armv7
    "b7d993d17ba6ea6c24878928a0e4f37fcaa632cfb2457c89dfaff43f71fe97a6",  # v2.8.0 amd64
    "85119ba875334ac2cccc45685ab02686cc7826214ce641ea7ea98394580aeae4",  # v2.8.0 arm64
    "7a69b6155da713d3a8b84d119aea41861a5e0a94914a90daf1a3b53492486ce3",  # v2.8.0 armv7
    "328c42c0e8bd214b77e217a2a93571149ffc610d24a88d821ea95eecd70db047",  # v2.9.1 amd64
    "d5aa766fca5f988bee44288a89e4799882c96c53abc332afd03a02f6a7209766",  # v2.9.1 arm64
    "dd46b7698cdfea42b8dfcc0c1faae3e6664b9b136d0c11b3ffe27e54b5cdf6bb",  # v2.9.1 armv7
    "23a02be32b29e64514e2bdcc00681e0be62914e72e0793a8d673acf4c134b647",  # v2.10.0 amd64
    "421b37216f8e5f15e8ae8f4a2d7417b82ef04f7fb297a3fdc9c84c5e4afb260b",  # v2.10.0 arm64
    "ec06a715cbb707d73b4c0dab87e5cd1caeda7b2bdbc39db01024bb284aabd36d",  # v2.10.0 armv7
    "65fb65fbecba0c99c6e3f6fc2878c198c314072017883020dc331922a28772ea",  # v2.11.0 amd64
    "c96903b3fd62a00413d4bfba6a8ccd5bc98a008462ecddcee3d71248cda5ef5a",  # v2.11.0 arm64
    "7db96696ff9e967a0a735950f35baf7a11aa7a2fd16be3a694bfa6119e24a419",  # v2.11.0 armv7
    "e5dd5c205d96c488d12234f509d76517371d9befd25bbf8474225675321d964b",  # v2.12.0 amd64
    "3ba5a86a013bf554582b756ad3118e651c77ceef3123f4bfae5ad4ea26e06752",  # v2.12.0 arm64
    "3306a84affe8492460b23b7821ddc484c9a7727c137f2bfd85e23ac9dcdb07c6",  # v2.12.0 armv7
    "0181e23b968cca7c4952efad7f40028e9468770fce04de53439e205d1be5b634",  # v2.13.0 amd64
    "281cb62c4951a2295e3e2acc972d1a9747854dbb2fb7cb3628be19cf870099d0",  # v2.13.0 arm64
    "9d7c3bc102a6737a8184e897ccfbab7bf4fc587cda9291b125cb9eebb672951d",  # v2.13.0 armv7
    "75648ff7577737e3fbc3a6ee7c08e67883d3561a99fa8e7834626afacdf1e547",  # v2.14.0 amd64
    "a035d8b0f8ca8205bc3549c61a194bfb4338c027dd9cf25ef762fdc2a7b94645",  # v2.14.0 arm64
    "881467225add0e91b81590158b986170f7fe8dfc1217e1b607f4721f008e3088",  # v2.14.0 armv7
})


def register_legacy_command(name):
    """Repair a missing receipt for an exact official host build only."""
    require(name in ("hopaxis","hopaxis-cli"), "命令名无效。")
    path = PROGRAM.with_name(name)
    safe_dir(path.parent)
    before = file_identity(path)
    require(before[2] < 256 << 20 and path.stat().st_uid == 0 and not path.stat().st_mode & 0o022,
            "旧版命令权限异常。")
    sha = digest(path)
    require(sha in LEGACY_CLI and before == file_identity(path), "不属于可核验的旧版，保留原命令。")
    safe_dir(CONFIG.parent)
    CONFIG.mkdir(mode=0o700, exist_ok=True)
    safe_dir(CONFIG, True)
    with (CONFIG / (".installed-" + name)).open("x") as out:
        out.write(sha + "\n")


def local_docker(*args):
    with tempfile.TemporaryDirectory(prefix="hopaxis-cli-", dir="/tmp") as tmp:
        env = dict(ENV, HOME=tmp, DOCKER_CONFIG=tmp, DOCKER_HOST="unix:///var/run/docker.sock")
        return run("docker", *args, env=env)


def image_info(docker, ref):
    return json.loads(docker("image", "inspect", "--format", "{{json .}}", ref))


IMAGE_ERRORS = (OSError, ValueError, TypeError, AttributeError, SystemExit, subprocess.SubprocessError)


def release_version(detail, *, update=False):
    config = detail.get("Config") or {}
    labels = config.get("Labels") or {}
    version = labels.get("org.opencontainers.image.version", "")
    title = labels.get("org.opencontainers.image.title")
    # The supervisor accepts Linux images with source and version but no
    # title. Only accept that legacy form with its full ID-derived update tag.
    if (detail.get("Os") == "linux"
            and labels.get("org.opencontainers.image.source") == "https://github.com/Loong1996/HopAxis"
            and (title == "HopAxis" or (update and title is None))
            and config.get("User") == "65532:65532" and config.get("Entrypoint") == ["/usr/local/bin/hopaxis"]
            and re.fullmatch(r"v2[.]\d{1,4}[.]\d{1,4}", version)):
        return version


def image_inventory(*, include_releases=False):
    # The supervisor's tag includes the immutable ID. An official version tag
    # alone does not prove installation, so only an explicit cleanup may select
    # old releases with no remaining receipt. Never scan arbitrary dangling IDs.
    updates, releases = {}, {}
    if not exists(DOCKER_SOCKET):
        return updates, releases
    filters = ["--filter", "reference=" + UPDATE_REPO + ":*"]
    if include_releases:
        filters.extend(["--filter", "reference=" + IMAGE_REPO + ":2.*"])
    try:
        ids = local_docker("image", "ls", "--no-trunc", "--quiet", *filters).splitlines()
    except IMAGE_ERRORS:
        print("无法列出历史镜像，已跳过镜像扫描。", file=sys.stderr)
        return updates, releases
    for image in sorted(set(ids)):
        if not re.fullmatch("sha256:" + HEX, image):
            continue
        try:
            detail = image_info(local_docker, image)
            tags = set(detail.get("RepoTags") or [])
            update = UPDATE_REPO + ":" + image[7:] in tags
            version = release_version(detail, update=update)
            if detail.get("Id") != image or not version:
                continue
            if update:
                updates[image] = version
            elif include_releases and IMAGE_REPO + ":" + version[1:] in tags:
                releases[image] = version
        except IMAGE_ERRORS:
            print("无法核实历史镜像，已保留。", image, file=sys.stderr)
    return updates, releases


def image_references(docker, image, version, volumes=(), containers=()):
    # During preview subtract only exact volumes and full container IDs in the
    # confirmed batch. At deletion time both sets must really be empty.
    require(re.fullmatch(r"v2[.]\d{1,4}[.]\d{1,4}", version) and re.fullmatch("sha256:" + HEX, image),
            "不是可核实的正式版本")
    remaining = docker("volume", "ls", "--quiet", "--filter", "label=io.hopaxis.install").splitlines()
    require(not set(remaining).difference(volumes), "仍有其他受管数据卷")
    detail = image_info(docker, image)
    require(detail.get("Id") == image, "镜像 ID 不符")
    tags = set(detail.get("RepoTags") or [])
    require(tags <= {IMAGE_REPO + ":" + version[1:], UPDATE_REPO + ":" + image[7:]}, "存在其他标签")
    digests = detail.get("RepoDigests") or []
    require(all(ref.partition("@")[0] in (IMAGE_REPO, UPDATE_REPO, "docker.io/library/" + UPDATE_REPO)
                and re.fullmatch("sha256:" + HEX, ref.partition("@")[2]) for ref in digests),
            "存在其他仓库引用")
    # Only the installation or update journal can name an untagged image.
    require(tags or (not digests and release_version(detail) == version), "无法核实无标签镜像")
    used = docker("container", "ls", "--all", "--quiet", "--no-trunc", "--filter", "ancestor=" + image)
    require(not set(used.splitlines()).difference(containers), "仍有其他运行中或已停止的容器引用")
    return tags


def preview_images(docker, images, volumes=(), containers=(), *, optional=False):
    approved = {}
    for image, version in sorted(images.items()):
        try:
            tags = image_references(docker, image, version, volumes, containers)
            print("可另行确认清理的镜像" if optional else "复查无引用后清理镜像",
                  version, image, ", ".join(sorted(tags)) or "无标签")
            approved[image] = (version, tags)
        except IMAGE_ERRORS as error:
            print("保留镜像", version, image, str(error) if isinstance(error, SystemExit) else "无法核实引用")
    return approved


def remove_images(docker, images):
    for image, (version, tags) in images.items():
        try:
            require(image_references(docker, image, version) == tags, "镜像标签在预检后发生变化")
            if len(tags) == 2:
                # Docker refuses to remove a multiply tagged image by ID.
                # Keep the recovery tag until the last reference is removed.
                origin = IMAGE_REPO + ":" + version[1:]
                require(image_info(docker, origin).get("Id") == image, "正式标签已更换")
                docker("image", "rm", "--no-prune", origin)
                require(image_references(docker, image, version) == {UPDATE_REPO + ":" + image[7:]},
                        "镜像引用已改变")
            docker("image", "rm", "--no-prune", image)
            print("已删除本机未引用的 HopAxis 镜像", image)
        except IMAGE_ERRORS as error:
            reason = str(error) if isinstance(error, SystemExit) else "无法核实镜像状态"
            print("未能清理镜像，未强制删除。", image, reason, file=sys.stderr)


def shared_paths():
    return ([PROGRAM, PROGRAM.with_name("hopaxis-cli"), PROGRAM.with_name("hopaxis-manage")]
            + [LIB / "runtime" / name for name in ("ha-musl", "ha-nginx", "ha-forwardxwg", "libcrypto.so.3",
               "libpcre2-8.so.0", "libssl.so.3", "libz.so.1", "NOTICE-runtime", "runtime.sha256")]
            + [LIB / name for name in ("realm", "gost", "LICENSE.realm", "LICENSE.gost", "fxp",
               "forwardxwg", "hopaxis-forwardxwg-linux.tar.gz", "hopaxis-manage-linux.py",
               "join-node.sh", "install.sh", "install-panel-docker.sh")])


def file_identity(path):
    info = regular(path).stat()
    return info.st_dev, info.st_ino, info.st_size, info.st_mtime_ns


def shared_inventory():
    """Only installer paths. Never execute a legacy file to identify it."""
    if exists(CONFIG):
        safe_dir(CONFIG, True)
    items, kept = {}, {}
    for path in shared_paths():
        record = CONFIG / (".installed-" + path.name)
        try:
            present, registered = exists(path), exists(record)
            if not present and not registered:
                continue
            expected = read(record) if registered else None
            if registered:
                require(re.fullmatch(HEX, expected), "安装记录无效")
            if present:
                safe_dir(path.parent)
                before = file_identity(path)
                require(before[2] <= 512 << 20, "程序大小异常")
                if registered:
                    require(digest(path) == expected, "与安装记录不符")
                else:
                    require(path.name in ("hopaxis", "hopaxis-cli") and digest(path) in LEGACY_CLI,
                            "未登记或无法确认旧版来源")
                require(file_identity(path) == before, "核验期间文件改变")
                items[path] = before
            if registered:
                items[record] = file_identity(record)
        except (SystemExit, OSError, ValueError) as e:
            kept[path] = str(e)
    return items, kept


def remaining_roles(panel):
    for service in ("hopaxis-bbr.service","hopaxis-bbr-docker.service"):
        if exists(SYSTEM / service):
            return SYSTEM / service
    for directory in {panel, Path("/opt/hopaxis")}:
        if exists(directory / ".install"):
            return directory / ".install"
    for role in ("node", "controller"):
        name = "hopaxis-" + role
        for path in (SYSTEM / (name + ".service"), SYSTEM / (name + ".service.d"), INIT / name,
                     STATE / role, PRIVATE / role, CONFIG / (role + ".env"), JOURNAL,
                     CONFIG / "compose-node", SYSTEM / f"hopaxis-update-hopaxis-{'panel' if role=='controller' else 'node'}-{role}.service",
                     CONFIG / (".installed-" + name), CONFIG / (".installed-" + name + ".service")):
            if exists(path):
                return path
    if exists(UPDATE_DIR):
        safe_dir(UPDATE_DIR)
        if any(UPDATE_DIR.iterdir()):
            return UPDATE_DIR
    if exists(DOCKER_SOCKET):
        if local_docker("volume", "ls", "--quiet", "--filter", "label=io.hopaxis.install"):
            return "其他受管数据卷"
    paths = shared_paths()
    for proc in PROC.glob("[0-9]*/exe"):
        try:
            target = proc.resolve(strict=True)
            if target not in paths:
                continue
            if proc.parent.name == str(os.getppid()) and target in {PROGRAM, PROGRAM.with_name("hopaxis-cli")}:
                if (proc.parent / "cmdline").read_bytes().split(b"\0")[1:2] in ([b"uninstall"], [b"cleanup"]):
                    continue
            return target
        except FileNotFoundError:
            continue
    return None


def show_shared(items, kept):
    if items:
        print("最后一个角色移除后清理以下共享文件", flush=True)
        for path in items:
            print("  ", path)
    for path, reason in kept.items():
        print("保留", path, reason, file=sys.stderr)


def storage_estimate(paths):
    # Only walk validated private data directories, never user-supplied
    # project trees or arbitrary bind mounts. Docker can hide mountpoints.
    total, unknown = 0, False
    seen = set()
    for path in paths:
        try:
            if path.is_symlink():
                continue
            if path.is_dir():
                no_mounts(path)
                def failure(error):
                    raise error
                files = (Path(root) / name for root, _, names in os.walk(path, onerror=failure) for name in names)
            else:
                files = [path]
            for entry in files:
                info = entry.lstat()
                key = info.st_dev, info.st_ino
                if stat.S_ISREG(info.st_mode) and key not in seen and info.st_nlink == 1:
                    seen.add(key)
                    total += info.st_blocks * 512
        except (SystemExit, OSError):
            unknown = True
    print(f"预计可释放约 {total / (1 << 20):.1f} MiB（不含镜像和未能计量的卷）" if total or not unknown else "卷占用无法读取，不估算释放空间。")


def purge_estimate(work, plans):
    files = []
    for (_, base), plan in zip(work, plans):
        if base is None:
            if plan[2]:
                files.append(plan[2])
            files.extend(plan[3])
        else:
            install, (_, _, volumes) = plan
            files.extend(install["files"])
            total_volumes = list(zip(install["volumes"].values(), volumes))
            total_volumes.extend((name, pair[1]) for name, pair in install.get("databases", {}).items())
            for name, (_, mount) in total_volumes:
                expected = Path("/var/lib/docker/volumes") / name / "_data"
                if mount == str(expected) and expected.resolve() == expected:
                    files.append(expected)
    return files


def remove_empty(folder):
    if not exists(folder) or folder.is_symlink() or not folder.is_dir():
        return
    try:
        safe_dir(folder)
        if not any(folder.iterdir()):
            folder.rmdir()
    except (SystemExit, OSError):
        pass


def cleanup_shared(automatic=False, *, panel=Path("/opt/hopaxis"), check=False, approved=None):
    """A separate cleanup never attempts to infer or uninstall a service."""
    other = remaining_roles(panel)
    if other:
        if automatic and approved is not None:
            print("本机仍有角色、数据或更新记录，保留共享程序。", other)
            return False
        raise SystemExit(f"仍有角色、进程或数据，请先核对 {other}")
    items, kept = shared_inventory()
    images, releases = image_inventory(include_releases=approved is None)
    if approved is None:
        images = preview_images(local_docker, images)
        releases = preview_images(local_docker, releases, optional=True)
        if releases:
            print("上述可选镜像只有正式版本标签，可能由用户手工拉取。默认保留，--yes 也不会删除。")
        show_shared(items, kept)
        storage_estimate(items)
    if check:
        print("仅预检，未删除。")
        return False
    if approved is not None:
        shared, previous = approved
        images = {ref: previous[ref] for ref, v in images.items() if ref in previous and previous[ref][0] == v}
        require(all(shared.get(p) == info for p, info in items.items()), "共享清单已变化，请重新检查。")
    if not automatic:
        if any(exists(CONFIG / (".installed-" + p.name)) for p in kept):
            raise SystemExit("已登记的文件与校验记录不符，已保留。")
        if items or images:
            confirm("DELETE hopaxis shared-programs BACKUP-VERIFIED")
        if releases:
            require(sys.stdin.isatty() and sys.stderr.isatty(), "必须通过交互式 SSH 终端确认。")
            print("另行删除无安装记录的可选镜像请输入 DELETE hopaxis release-images，直接回车保留。", file=sys.stderr)
            if input() == "DELETE hopaxis release-images":
                images.update(releases)
    require(not remaining_roles(panel) and shared_inventory() == (items, kept), "待清理内容发生变化。")
    remove_images(local_docker, images)
    for path, identity in items.items():
        require(file_identity(path) == identity, "待删除文件已改变。")
        path.unlink()
    for name in ("hopaxis-node.lock", "hopaxis-controller.lock", "hopaxis-clock.lock"):
        path = RUN / name
        if exists(path):
            try:
                before = file_identity(path)
                if before[2] == 0:
                    with lock(path):
                        if file_identity(path) == before:
                            path.unlink()
            except (SystemExit, OSError):
                pass
    if STATE.is_symlink() and os.readlink(STATE) == str(PRIVATE) and PRIVATE.is_dir() and not any(PRIVATE.iterdir()):
        STATE.unlink()
    for folder in (LIB / "runtime", LIB, CONFIG, STATE, PRIVATE, UPDATE_DIR):
        remove_empty(folder)
    print(f"已移除 {len(items)} 个受管共享文件。")
    return True


def report_remaining(panel, *, custom=False):
    updates, releases = image_inventory(include_releases=True)
    left = [*updates, *releases]
    if left:
        print("全部角色清空后可用 hopaxis cleanup --check 或安装器 --cleanup --check 复查镜像。", file=sys.stderr)
    for path in [*shared_paths(), CONFIG, LIB, STATE, PRIVATE, UPDATE_DIR, BBR_STATE, BBR_BOOT,
                 RUN / "hopaxis-node.lock", RUN / "hopaxis-controller.lock", RUN / "hopaxis-clock.lock",
                 SYSTEM / "hopaxis-bbr.service", SYSTEM / "hopaxis-bbr-docker.service"]:
        if exists(path):
            left.append(path)
    if exists(panel) and panel != Path("/") and (panel == Path("/opt/hopaxis") or exists(panel / ".install") or custom):
        left.append(panel)
    if left:
        print("本机保留项（仍在使用、外部配置或无法核验），请核实以下镜像 ID 或路径", *left, sep="\n", file=sys.stderr)
    else:
        print("复查完成，标准路径未发现剩余的 HopAxis 程序、配置或数据目录。")


def cleanup_only(panel, options):
    require(panel.is_absolute() and ".." not in panel.parts and panel != Path("/") and
            set(options) <= {"check", "yes"}, "清理参数无效。")
    with lock(RUN / "hopaxis-join.lock", existing_only="check" in options) as held:
        if cleanup_shared("yes" in options, panel=panel, check="check" in options):
            remove_join_lock(held)
            report_remaining(panel)


def remove_join_lock(held):
    path = RUN / "hopaxis-join.lock"
    info = os.fstat(held.fileno())
    if info.st_size == 0 and info.st_nlink == 1 and os.path.samestat(info, path.lstat()):
        path.unlink()


def uninstall_choice():
    print("HopAxis 卸载管理\n  1. 卸载服务，保留数据和重装镜像\n  2. 彻底卸载，删除受管数据、闲置镜像与命令\n  3. 检查并清理历史残留\n  0. 取消", flush=True)
    value = input("请选择 [0] ").strip()
    require(value in ("1", "2", "3"), "已取消，未执行。")
    return value


BBR_STATE = Path("/var/lib/hopaxis-bbr")
BBR_BOOT = Path("/etc/sysctl.d/99-hopaxis-bbr.conf")


def cleanup_host_data(binding):
    """Delete only an idle, exactly bound helper, never a recovery journal."""
    if not binding or not exists(BBR_STATE):
        return
    if exists(BBR_BOOT) or any(exists(path) for path in (
            SYSTEM / "hopaxis-bbr.service", SYSTEM / "hopaxis-bbr-docker.service",
            INIT / "hopaxis-bbr-docker", CONFIG / "bbr-docker.env", RUN / "hopaxis-bbr.pid")):
        print("保留宿主网络服务的开机配置和恢复记录。")
        return
    try:
        import sqlite3
        from contextlib import closing
        safe_dir(BBR_STATE, True)
        no_mounts(BBR_STATE)
        db = regular(BBR_STATE / "host.db")
        marker = regular(BBR_STATE / "host.db.lock")
        with lock(marker):
            # A clean SQLite close checkpoints WAL. Leave any interrupted
            # transaction, firewall state, unknown records or custom files.
            require(set(BBR_STATE.iterdir()) == {db, marker}, "还有网络服务文件。")
            with closing(sqlite3.connect(db.as_uri() + "?mode=ro&immutable=1", uri=True)) as conn:
                conn.execute("PRAGMA trusted_schema=OFF")
                rows = {k: json.loads(v) for k, v in conn.execute("SELECT k,v FROM kv LIMIT 4")}
            require(rows.keys() <= {"host.binding.v1", "host.network.v1", "plugin.bbr.journal"},
                    "还有其他网络状态。")
            actual = rows["host.binding.v1"]
            kind, node, fp = binding
            require(actual["Node"] == node and actual["Pin"] == fp.lower() and re.fullmatch(HEX, fp.lower()) and
                    re.fullmatch("bbr-host-v1-" + kind + "-[0-9a-f]{32}", actual["Instance"]),
                    "宿主辅助服务绑定不符。")
            saved = rows.get("plugin.bbr.journal", {})
            require(not any(saved.get(k) for k in ("Config", "NextConfig", "Original", "Pending")),
                    "仍有调优恢复记录。")
            net = rows.get("host.network.v1", {})
            require(not (net.get("Pending") or {}).get("Key"), "仍有网络任务。")
            require(set(BBR_STATE.iterdir()) == {db, marker}, "目录已改变。")
            db.unlink()
            marker.unlink()
            BBR_STATE.rmdir()
        print("已移除本节点闲置的宿主网络服务数据。")
    except ImportError:
        print("缺少 SQLite 读取支持，保留宿主网络服务数据。", file=sys.stderr)
    except (sqlite3.Error, OSError, KeyError, ValueError, TypeError, AttributeError, SystemExit):
        print("宿主网络服务有其他绑定、恢复记录或无法核验，已保留。", BBR_STATE, file=sys.stderr)


def lifecycle(role, folder, *options):
    require(role in ("", "node", "controller", "all") and
            set(options) <= {"yes", "check", "purge", "native", "docker"} and
            not {"native", "docker"} <= set(options), "角色或部署方式无效。")
    action = "purge" if "purge" in options else "uninstall"
    require(not (action == "purge" and "yes" in options and not role), "非交互清空必须指定角色。")
    root = Path(folder)
    require(root.is_absolute() and ".." not in root.parts and root != Path("/"), "安装目录无效。")
    menu = not role and "yes" not in options and "check" not in options and "purge" not in options and sys.stdin.isatty() and sys.stderr.isatty()
    if menu:
        choice = uninstall_choice()
        if choice == "3":
            return cleanup_only(root, ())
        action = "purge" if choice == "2" else "uninstall"
    checking = "check" in options
    with lock(RUN / "hopaxis-join.lock", existing_only=checking) as held, tempfile.TemporaryDirectory(prefix="hopaxis-cli-", dir="/tmp") as tmp:
        work = []
        for which in ("node", "controller"):
            if role not in ("", "all", which):
                continue
            name = "hopaxis-" + which
            if "docker" not in options and any(exists(p) for p in (
                    SYSTEM / (name + ".service"), INIT / name,
                    CONFIG / (".installed-" + name), CONFIG / (".installed-" + name + ".service"))):
                safe_dir(CONFIG, True)
                work.append((which, None))
            if "native" not in options:
                if which == "controller" and exists(root / ".install"):
                    work.append((which, root))
                elif which == "node" and exists(JOURNAL / "request"):
                    safe_dir(CONFIG, True)
                    safe_dir(JOURNAL, True)
                    req = read(JOURNAL / "request").splitlines()
                    if req[0] == "docker":
                        work.append((which, CONFIG / "compose-node" if req[1] == "1" else CONFIG))
        require(work, "未发现匹配的一键安装记录。请核对角色、Docker 面板 --dir 和宿主机。")
        if menu and len(work) > 1:
            choice = input("多个角色，输入 controller / node / all，回车取消 ").strip()
            require(choice in ("controller", "node", "all"), "已取消，未执行。")
            role = choice
            work = [item for item in work if role in (item[0], "all")]
            require(work, "未找到该角色。")
        require(role or len(work) == 1, "检测到多个安装，请指定 node、controller 或 all。")
        require(len({w for w, _ in work}) == len(work), "同一角色存在多套记录，请指定 --docker 或 --native。")

        def visit(item, review, expected=None):
            which, base = item
            if base is None:
                with lock(RUN / ("hopaxis-" + which + ".lock"), existing_only=checking):
                    return native(which, action, automatic=True, preview=review, expected=expected)
            safe_dir(base, True)
            project = "hopaxis-panel" if which == "controller" else "hopaxis-node"
            fd = os.open(base, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
            try:
                fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
                return DockerInstall(which, base, project, tmp).operate(action, automatic=True, preview=review,
                                                                       expected=expected)
            finally:
                os.close(fd)

        # Preflight every selected role before stopping anything. Confirm
        # once, then compare the complete plan again at each point of use.
        plans = [visit(item, True) for item in work]
        binding = None
        if action == "purge" and any(which=="node" for which,_ in work) and exists(JOURNAL / "request"):
            req = read(JOURNAL / "request").splitlines()
            if len(req) >= 11 and req[0] in ("native", "docker"):
                binding = req[0], req[4], req[6]
        if action == "purge":
            shared, kept = shared_inventory()
            # Controller and Node may have different versions. Reclaim their
            # recorded images once, after *both* sets of volumes are gone.
            recorded, volumes, containers = {}, set(), set()
            for (_, base), plan in zip(work, plans):
                if base is None:
                    continue
                install, (cid, _, _) = plan
                recorded.update(install["images"])
                volumes.update(install["volumes"].values())
                volumes.update(install["databases"])
                if cid:
                    containers.add(cid)
            history, _ = image_inventory()
            history = {ref: v for ref, v in history.items() if ref not in recorded}
            images = preview_images(local_docker, recorded, volumes, containers)
            history = preview_images(local_docker, history, volumes, containers)
            show_shared(shared, kept)
            storage_estimate(purge_estimate(work, plans) + list(shared))
            print("保留外部数据库、手工文件、其他角色依赖和宿主机调优恢复记录。", flush=True)
        if "check" in options:
            print("仅预检，未停机或卸载。")
            return
        if "yes" not in options:
            scope = role or work[0][0]
            confirm(f"DELETE {scope} BACKUP-VERIFIED" if action == "purge" else f"uninstall {scope}")
        for item, plan in zip(work, plans):
            visit(item, False, plan)
        if action == "purge":
            remove_images(local_docker, images)
            cleanup_host_data(binding)
            helper_lock = CONFIG / ".bbr-host.lock"
            if binding and binding[0] == "docker" and exists(helper_lock) and not exists(CONFIG / "bbr-docker.env"):
                try:
                    if regular(helper_lock).stat().st_size == 0:
                        with lock(helper_lock):
                            helper_lock.unlink()
                except (OSError, SystemExit):
                    print("保留占用中或无法核验的宿主机维护锁。", file=sys.stderr)
            try:
                if cleanup_shared(automatic=True, panel=root, approved=(shared, history)):
                    remove_join_lock(held)
            except SystemExit as reason:
                print("共享程序未删除。", reason, file=sys.stderr)
            report_remaining(root,custom=("controller", root) in work)


def main(args):
    os.umask(0o077)
    require(os.geteuid() == 0 and sys.platform == "linux", "需要 Linux root 权限。")
    if len(args)==2 and args[0]=="register-legacy":
        register_legacy_command(args[1])
        return
    if args[:1] == ["lifecycle"]:
        lifecycle(*args[1:])
        return
    if args[:1] == ["cleanup"]:
        cleanup_only(Path(args[1]) if len(args)>1 else Path("/opt/hopaxis"), args[2:])
        return
    # The installer also saves this verified tool next to its own journal.
    if len(args) == 2 and args[0] in ("uninstall", "purge") and args[1] == "--check":
        options = ["docker", "check"]
        if args[0] == "purge":
            options.append("purge")
        return lifecycle("controller", str(Path(__file__).resolve().parent), *options)
    if len(args) == 1 and args[0] in ("uninstall", "reinstall", "purge", "status"):
        args = ["panel", "controller", args[0], str(Path(__file__).resolve().parent), "hopaxis-panel"]
    task, role, action, *params = args
    require(role in ("controller", "node"), "无效角色。")
    if task == "render":
        print(render(role, action))
    elif task == "prepare":
        prepare(role, action)
    elif task == "init":
        safe_dir(CONFIG, True)
        with lock(RUN / ("hopaxis-" + role + ".lock")):
            init_service(role, action)
    elif task == "native" and action in ("uninstall", "purge", "passwd"):
        safe_dir(CONFIG, True)
        with lock(RUN / "hopaxis-join.lock"), lock(RUN / ("hopaxis-" + role + ".lock")):
            native(role, action)
    elif task in ("docker", "panel") and action in ("status", "uninstall", "purge", "reinstall", "passwd", "identify", "resume-updates"):
        folder, project = params
        if task == "panel":
            require(role == "controller" and action in ("status", "uninstall", "purge", "reinstall"), "无效面板操作。")
            if action != "status" and not sys.stdin.isatty():
                require(sys.stderr.isatty(), "请在交互式 SSH 终端操作。")
                sys.stdin = open("/dev/tty", encoding="utf-8")
        if task == "panel" and action == "purge":
            return lifecycle(role, folder, "docker", "purge")
        base = Path(folder)
        safe_dir(base, True)
        with lock(RUN / "hopaxis-join.lock"), tempfile.TemporaryDirectory(prefix="hopaxis-cli-", dir="/tmp") as tmp:
            fd = os.open(base, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
            try:
                fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
                DockerInstall(role, base, project, tmp).operate(action, panel=task == "panel")
            finally:
                os.close(fd)
    else:
        raise SystemExit("无效的本机管理操作。")


if __name__ == "__main__":
    try:
        main(sys.argv[1:])
    except (OSError, ValueError, KeyError, IndexError, TypeError, EOFError, subprocess.SubprocessError):
        raise SystemExit("本机维护失败，检查安装记录、权限、服务状态和锁。") from None

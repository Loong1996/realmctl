#!/usr/bin/env python3
"""用本机临时控制器、五个 Node 和双协议回显演练固定 IX 与备用中转。"""

import argparse
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
import http.cookiejar
import json
import math
import os
from pathlib import Path
import signal
import socket
import socketserver
import ssl
import subprocess
import sys
import tempfile
import threading
from time import monotonic, sleep
import urllib.error
import urllib.request

from fixture_setup import finish_installation


HOST = "127.0.0.1"
ENTRIES = ("a", "b")
NODES = (*ENTRIES, "primary", "backup", "exit")
PAYLOAD = 1024


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


class Echo(socketserver.BaseRequestHandler):
    def handle(self):
        if isinstance(self.request, tuple):
            data, sock = self.request
            sock.sendto(data, self.client_address)
        else:
            self.request.settimeout(90 if isinstance(self.server, socketserver.ThreadingTCPServer) else 3)
            while data := self.request.recv(4096):
                self.request.sendall(data)


def ports():
    # Reserve distinct numbers across both protocols during selection.
    result = {}
    with ExitStack() as stack:
        for name in (*NODES, "controller", "echo"):
            while True:
                tcp = stack.enter_context(socket.socket())
                tcp.bind((HOST, 0))
                udp = stack.enter_context(socket.socket(type=socket.SOCK_DGRAM))
                try:
                    udp.bind(tcp.getsockname())
                except OSError:
                    continue
                result[name] = tcp.getsockname()[1]
                break
    return result


class Lab:
    def __init__(self, binary, tmp):
        self.binary, self.tmp = binary, tmp
        self.durable = None
        self.password = None
        self.children = {}
        self.ports = ports()
        self.origin = "https://" + self.address("controller")
        self.env = {k: v for k, v in os.environ.items()
                    if not k.upper().startswith("HOPAXIS_") and not k.upper().endswith("_PROXY")}
        self.env.update(NO_PROXY="*", no_proxy="*")

    def address(self, name):
        return f"{HOST}:{self.ports[name]}"

    def start(self, name, binary=None):
        if name == "controller":
            cmd = ["controller", "--profile", "full", "--listen", self.address(name)]
        else:
            cmd = ["node", "--controller", self.origin, "--id", name, "--fingerprint", self.pin]
            token = self.tmp / (name + ".token")
            if token.exists():
                cmd.extend(["--token-file", token])
        self.children[name] = subprocess.Popen(
            [binary or self.binary, *cmd, "--data", self.tmp / name], cwd=self.tmp, env=self.env,
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )

    def check(self):
        for name, child in self.children.items():
            if child.poll() is not None:
                raise RuntimeError(f"{name} 意外退出，返回码 {child.returncode}")

    def stop(self, name, crash=False):
        child = self.children[name]
        if child.poll() is None:
            if crash:
                child.kill()
            else:
                child.terminate()
        try:
            child.wait(timeout=8)
        except subprocess.TimeoutExpired:
            child.kill()
            child.wait()
        del self.children[name]
        if child.returncode != (-signal.SIGKILL if crash else 0):
            raise RuntimeError(f"{name} 停止异常，返回码 {child.returncode}")

    def close(self):
        with ExitStack() as stack:
            for name in self.children:
                stack.callback(self.stop, name)

    def wait(self, test, label, timeout=45):
        deadline = monotonic() + timeout
        while True:
            self.check()
            if test():
                return
            if monotonic() >= deadline:
                raise TimeoutError(label)
            sleep(0.15)

    def api(self, path, data=None):
        body = None if data is None else json.dumps(data).encode()
        req = urllib.request.Request(self.origin + "/api/v2/" + path, body,
                                     {"Content-Type": "application/json"})
        try:
            with self.client.open(req, timeout=5) as resp:
                return json.load(resp)
        except urllib.error.HTTPError as exc:
            raise RuntimeError(f"{path} HTTP {exc.code} {exc.read(300).decode(errors='replace')}") from None

    def login(self):
        folder = self.tmp / "controller"
        ca = folder / "controller-ca.pem"
        self.wait(ca.is_file, "控制器未生成 CA")
        tls = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
        tls.load_verify_locations(cafile=str(ca))
        self.client = urllib.request.build_opener(
            NoRedirect(), urllib.request.ProxyHandler({}), urllib.request.HTTPSHandler(context=tls),
            urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()),
        )

        def ready():
            try:
                self.api("login", {"password": self.password or (folder / "admin-password").read_text().strip()})
                return True
            except urllib.error.URLError:
                return False

        self.wait(ready, "控制器登录超时")
        state = self.api("state")
        # A fresh managed controller exposes only its identity until setup
        # completes. Reuse the rotated test password across restart cycles.
        if "revision" not in state and self.api("setup/status")["defaults"]["required"]:
            self.password = finish_installation(self.api, (folder / "admin-password").read_text().strip())
            state = self.api("state")
        return state["fingerprint"]

    def online(self, before):
        nodes = self.api("state")["nodes"]
        return {n["id"] for n in nodes if n["online"] and n["last_seen"]
                and not n.get("diverged") and not n.get("error")
                and n["last_seen"] != before.get(n["id"])} == set(NODES)

    def apply(self, catalog):
        plan = self.api("plans", {"revision": self.api("state")["revision"], "catalog": catalog})
        if "services" in catalog:
            routes = plan["plan"]["routes"]
            paths = {r["entry"]: [r["via"]] + [p["via"] for p in r.get("relay_paths", [])]
                     for r in routes}
            primary = [self.address("primary"), self.address("exit")]
            backup = [self.address("backup"), self.address("exit")]
            if len(routes) != 2 or paths != {"a": [primary], "b": [primary, backup]}:
                raise RuntimeError(f"预览路径与预期不符 {paths}")
            if self.durable:
                self.durable.validate(plan["plan"])
        job = self.api("plans/" + plan["id"] + "/apply", {})["job"]

        def finished():
            state = self.api("jobs/" + job["id"])
            if state["status"] == "failed":
                raise RuntimeError("应用失败 " + state["error"])
            return state["status"] == "succeeded"

        self.wait(finished, "应用超时", 60)

    def setup(self):
        self.start("controller")
        self.pin = self.login()
        catalog = {"nodes": [{"id": n, "bind": HOST, "address": HOST, "pool": str(self.ports[n])}
                             for n in NODES]}
        self.apply(catalog)
        for name in NODES:
            token = self.api("nodes/" + name + "/enroll", {})["token"]
            (self.tmp / (name + ".token")).write_text(token)
            self.start(name)
        self.wait(lambda: self.online({}), "节点登记超时")
        for token in self.tmp.glob("*.token"):
            token.unlink()
        templates, services = [], []
        for name in ENTRIES:
            path = {"entry": name, "hops": ["primary", "exit"]}
            if name == "b":
                path["hop_candidates"] = [["backup"]]
            templates.append({"id": name, "driver": "gost", "protocol": "both",
                              "allow": [HOST], "paths": [path]})
            services.append({"id": name, "template_id": name, "port": self.ports[name],
                             "target": self.address("echo")})
        catalog.update(templates=templates, services=services)
        if self.durable:
            self.durable.configure(catalog)
        self.apply(catalog)


def probe(port, udp, timeout):
    data = os.urandom(PAYLOAD)
    started = monotonic()
    try:
        if udp is not None:
            udp.send(data)
            reply = udp.recv(PAYLOAD + 1)
        else:
            with socket.create_connection((HOST, port), timeout=timeout) as tcp:
                tcp.sendall(data)
                reply = b""
                while len(reply) < PAYLOAD:
                    part = tcp.recv(PAYLOAD - len(reply))
                    if not part:
                        raise ConnectionResetError()
                    reply += part
    except (socket.timeout, ConnectionResetError, BrokenPipeError):
        return None
    if reply != data:
        raise RuntimeError(f"端口 {port} 回显内容错误")
    return (monotonic() - started) * 1000


class Soak:
    payload = PAYLOAD

    def __init__(self, lab, args, pool):
        self.lab, self.args, self.pool = lab, args, pool
        self.stats = {n + "/" + proto: dict(ok=0, failed=0, blocked=0, bypass=0, fallback_ok=0,
                                           retry=0, total_ms=0, max_ms=0)
                      for n in ENTRIES for proto in ("tcp", "udp")}
        self.rounds = []

    def phase(self, label, blocked=(), until=0, recovering=False, steady=False):
        # Keep one UDP session per entry for steady traffic. Reopen on every
        # transition so an old tunnel cannot masquerade as a new fallback.
        lab = self.lab
        deadline = monotonic() + self.args.recovery_timeout
        with ExitStack() as stack:
            sockets = {}
            for name in ENTRIES:
                sock = stack.enter_context(socket.socket(type=socket.SOCK_DGRAM))
                sock.settimeout(self.args.timeout)
                sock.connect((HOST, lab.ports[name]))
                sockets[name] = sock
            while True:
                lab.check()
                probes = {(n, proto): self.pool.submit(probe, lab.ports[n], sock, self.args.timeout)
                          for n in ENTRIES for proto, sock in (("tcp", None), ("udp", sockets[n]))}
                errors = []
                for (name, proto), future in probes.items():
                    elapsed = future.result()
                    key = name + "/" + proto
                    row = self.stats[key]
                    if name in blocked:
                        row["blocked" if elapsed is None else "bypass"] += 1
                        if elapsed is not None:
                            errors.append(key + " 意外绕行")
                    elif elapsed is None:
                        row["retry" if recovering else "failed"] += 1
                        errors.append(key + " 未回显")
                    else:
                        row["ok"] += 1
                        if blocked:
                            row["fallback_ok"] += 1
                        row["total_ms"] += elapsed
                        row["max_ms"] = max(row["max_ms"], elapsed)
                if steady and lab.durable:
                    lab.durable.observe(self, len(errors), monotonic() >= until)
                if errors and (not recovering or monotonic() >= deadline):
                    raise RuntimeError(label + " " + ", ".join(errors))
                if not errors and monotonic() >= until:
                    return
                sleep(0.05 if recovering else min(self.args.interval, max(0, until - monotonic())))

    def run(self):
        lab, args = self.lab, self.args
        self.started = monotonic()
        for cycle in range(1, args.cycles + 1):
            self.phase("基线")
            lab.stop("controller")
            self.phase("管理离线")
            lab.stop("primary", crash=True)
            self.phase("主 IX 断开", ("a",), monotonic() + args.outage)
            lab.stop("backup")
            self.phase("主备均断开", ENTRIES)
            start = monotonic()
            lab.start("primary")
            self.phase("离线重启主 IX", recovering=True)
            primary = monotonic() - start
            lab.start("backup")
            start = monotonic()
            lab.start("controller")
            if lab.login() != lab.pin:
                raise RuntimeError("重启后控制器身份变化")
            # Stored online flags may be valid for 25 seconds. Require a new report.
            before = {n["id"]: n["last_seen"] for n in lab.api("state")["nodes"]}
            lab.wait(lambda: lab.online(before), "节点回连超时", args.recovery_timeout)
            reconnect = monotonic() - start
            self.phase("恢复后", until=self.started + args.seconds * cycle / args.cycles, steady=True)
            self.rounds.append(dict(cycle=cycle, primary_s=round(primary, 3),
                                    reconnect_s=round(reconnect, 3)))
            print(f"第 {cycle}/{args.cycles} 轮通过，主 IX 恢复 {primary:.3f}s，"
                  f"管理回连 {reconnect:.3f}s", file=sys.stderr, flush=True)

    def report(self, error):
        duration = monotonic() - self.started
        for row in self.stats.values():
            ok = row["ok"]
            attempts = ok + row["failed"] + row["retry"]
            row["failure_pct"] = round(100 * (attempts - ok) / attempts, 4) if attempts else None
            row["mbps"] = round(8 * PAYLOAD * ok / duration / 1e6, 6)
            total = row.pop("total_ms")
            row["mean_ms"] = round(total / ok, 3) if ok else None
            row["max_ms"] = round(row["max_ms"], 3) if ok else None
        settings = {key: value for key, value in vars(self.args).items()
                    if key not in ("binary", "rollback")}
        if not self.lab.durable:
            settings.pop("durable")
        return dict(passed=not error, error=error, elapsed_s=round(duration, 3), settings=settings,
                    rounds=self.rounds, stats=self.stats)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path, help="本机可信 hopaxis 程序")
    parser.add_argument("--cycles", type=int, default=2, help="故障轮数")
    parser.add_argument("--seconds", "--duration", type=float, default=60, help="最短实测秒数")
    parser.add_argument("--interval", type=float, default=0.5, help="回显轮间隔秒数")
    parser.add_argument("--outage", type=float, default=1, help="主 IX 单独断开至少多少秒")
    parser.add_argument("--timeout", type=float, default=0.5, help="回显超时秒数")
    parser.add_argument("--recovery-timeout", type=float, default=45, help="恢复等待秒数")
    parser.add_argument("--durable", action="store_true", help="开启计量、限速、资源采样和线路重启回归")
    parser.add_argument("--rollback", type=Path, help="启用耐久检查，并在结束后用本机 v2.1.0 程序演练回滚")
    args = parser.parse_args()
    if args.rollback:
        args.durable = True
    if args.cycles < 1 or not all(math.isfinite(v) and v > 0 for v in (
        args.seconds, args.interval, args.outage, args.timeout, args.recovery_timeout
    )):
        parser.error("轮数和时间均须为有限正数")
    with ExitStack() as stack:
        tmp = Path(stack.enter_context(tempfile.TemporaryDirectory(prefix="hopaxis-soak-")))
        lab = Lab(args.binary.resolve(), tmp)
        if args.durable:
            from test_durable_next import Durability
            lab.durable = Durability(lab, args.rollback)
        tcp = socketserver.ThreadingTCPServer if lab.durable else socketserver.TCPServer
        for server in (tcp, socketserver.UDPServer):
            srv = stack.enter_context(server((HOST, lab.ports["echo"]), Echo))
            threading.Thread(target=srv.serve_forever, args=(0.1,), daemon=True).start()
            stack.callback(srv.shutdown)
        stack.callback(lab.close)
        lab.setup()
        soak = Soak(lab, args, stack.enter_context(ThreadPoolExecutor(max_workers=4)))
        error = ""
        try:
            soak.run()
        except Exception as exc:
            error = str(exc) or type(exc).__name__
        report = soak.report(error)
        if lab.durable:
            report["durable"] = lab.durable.results
            if not error:
                try:
                    lab.durable.finish(soak)
                except Exception as exc:
                    error = str(exc) or type(exc).__name__
                    report.update(passed=False, error=error)
    print(json.dumps(report, ensure_ascii=False, indent=2))
    return int(bool(error))


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, signal.default_int_handler)
    sys.exit(main())

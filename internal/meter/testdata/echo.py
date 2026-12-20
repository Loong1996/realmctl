"""Private TCP/UDP echo endpoint and traffic generator for the isolated Docker test."""

import os
import socket
import socketserver
import sys
import threading
import time


class TCP(socketserver.BaseRequestHandler):
    def handle(self):
        while True:
            buf = self.request.recv(65536)
            if not buf:
                return
            self.request.sendall(buf)


class UDP(socketserver.BaseRequestHandler):
    def handle(self):
        data, conn = self.request
        conn.sendto(data, self.client_address)


if __name__ == "__main__":
    if len(sys.argv) == 1:
        bind = "0.0.0.0"
        if os.environ.get("IPV6") == "1":
            bind = "::"
            socketserver.ThreadingTCPServer.address_family = socket.AF_INET6
            socketserver.UDPServer.address_family = socket.AF_INET6
        servers = [
            socketserver.ThreadingTCPServer((bind, 19313), TCP),
            socketserver.UDPServer((bind, 19314), UDP),
        ]
        for srv in servers:
            threading.Thread(target=srv.serve_forever, daemon=True).start()
        threading.Event().wait()
    address, proto, count = sys.argv[1:]
    if proto == "udp":
        with socket.socket(
            socket.AF_INET6 if ":" in address else socket.AF_INET, socket.SOCK_DGRAM
        ) as conn:
            conn.settimeout(3)
            conn.connect((address, 18314))
            for _ in range(int(count)):
                data = os.urandom(1024)
                conn.send(data)
                assert conn.recv(2048) == data
    elif proto == "during-edits":
        # A Realm restart can interrupt individual datagrams. Compare TX with
        # replies actually received rather than assuming every packet returned.
        with socket.socket(
            socket.AF_INET6 if ":" in address else socket.AF_INET, socket.SOCK_DGRAM
        ) as conn:
            pending = set()
            conn.setblocking(False)

            def drain():
                while True:
                    try:
                        msg, _ = conn.recvfrom(2048)
                    except BlockingIOError:
                        return
                    pending.remove(msg)

            for _ in range(int(count)):
                data = os.urandom(1024)
                conn.sendto(data, (address, 18314))
                pending.add(data)
                time.sleep(0.001)
                drain()
            time.sleep(0.5)
            drain()
            print(int(count) - len(pending))
    elif proto == "hold":
        # One socket for the entire scenario, with no reconnect or retry.
        with socket.create_connection((address, 18313), timeout=5) as conn:
            for _ in sys.stdin:
                data = os.urandom(512)
                conn.sendall(data)
                assert conn.recv(len(data), socket.MSG_WAITALL) == data
                print("ok", flush=True)
    elif proto == "tcp":
        with socket.create_connection((address, 18313), timeout=4) as conn:
            for _ in range(int(count)):
                data = os.urandom(65536)
                conn.sendall(data)
                back = b""
                while len(back) < len(data):
                    part = conn.recv(len(data) - len(back))
                    assert part
                    back += part
                assert back == data

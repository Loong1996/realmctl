#!/usr/bin/env python3
"""Run with Python Playwright, Chromium, WebKit and Node. No router or privileges required."""
import io
import json
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest
from openwrt import FILES, build, check_elf


def unpack(data):
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as tar:
        for m in tar:
            assert m.uid == 0 and m.gid == 0 and m.mtime == 0
            assert m.name.startswith("./") and ".." not in Path(m.name).parts
        return {m.name[2:]: (tar.extractfile(m).read(), m.mode) for m in tar if m.isfile()}


class OpenWrtTests(unittest.TestCase):
    def test_package(self):
        for kind, arch in [("node", "x86_64"), ("luci", "all")]:
            args = kind, "2.18.0-1", arch, 0, b"mock"
            name, raw = build(*args)
            self.assertEqual(build(*args)[1], raw)
            package = unpack(raw)
            self.assertEqual(package["debian-binary"][0], b"2.0\n")
            ctrl = unpack(package["control.tar.gz"][0])
            files = unpack(package["data.tar.gz"][0])
            self.assertIn(("Architecture: " + arch).encode(), ctrl["control"][0])
            for path, (body, mode) in {**files, **ctrl}.items():
                if body.startswith(b"#!/bin/sh"):
                    self.assertEqual(mode, 0o755)
                    subprocess.run(["sh", "-n"], input=body, check=True)
                if path.endswith(".js"):
                    subprocess.run(["node", "--check"], input=body, check=True)
                if path.endswith(".json"):
                    json.loads(body)
            if kind == "node":
                self.assertNotIn(b"/etc/init.d/hopaxis", ctrl["postinst"][0])
                self.assertNotIn(b"token", files["etc/config/hopaxis"][0])
                self.assertEqual(files["usr/bin/hopaxis"], (b"mock", 0o755))
                self.assertIn(b"chmod 0700 /etc/hopaxis/events", ctrl["postinst"][0])
                self.assertIn(b"[ ! -L /etc/hopaxis/events ]", ctrl["postinst"][0])
            else:
                acl = json.loads(files["usr/share/rpcd/acl.d/luci-app-hopaxis.json"][0])["luci-app-hopaxis"]
                self.assertEqual(acl["read"]["ubus"], {"hopaxis": ["status", "days", "read"]})
                self.assertEqual(acl["write"]["ubus"], {"hopaxis": ["start", "stop", "restart", "enable", "disable"]})
                self.assertNotIn("file", json.dumps(acl))
                menu = json.loads(files["usr/share/luci/menu.d/luci-app-hopaxis.json"][0])
                route = menu["admin/hopaxis-actions"]
                self.assertEqual(route["auth"]["methods"], ["cookie:sysauth_https"])
                self.assertEqual(route["depends"]["acl"], ["luci-app-hopaxis"])
                self.assertIs(route["action"]["post"], True)
                self.assertIn(b"ucode-mod-fs", ctrl["control"][0])
                uc = files["usr/share/ucode/" + route["action"]["module"].replace(".", "/") + ".uc"][0]
                view = files["www/luci-static/resources/view/hopaxis.js"][0]
                from test_openwrt_view import check_view
                packets = check_view(view.decode())
                subprocess.run(["node", Path(__file__).with_name("openwrt_luci_test.cjs")],
                               input=json.dumps([uc.decode(), view.decode(), packets]), text=True, check=True)
                plugin = files["usr/libexec/rpcd/hopaxis"][0]
                methods = json.loads(subprocess.check_output(["sh", "-c", plugin, "rpc", "list"]))
                self.assertEqual(set(methods), set(acl["read"]["ubus"]["hopaxis"] + acl["write"]["ubus"]["hopaxis"]))
                for blocked in ["other", "enroll", "clear", "start; stop"]:
                    p = subprocess.run(["sh", "-c", plugin, "rpc", "call", blocked])
                    self.assertNotEqual(p.returncode, 0)
        self.assertRaises(ValueError, check_elf, b"invalid", "arm64", "x86_64")

    def test_service(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "node").mkdir()
            token = root / "enrollment-token"
            script = (FILES / "node/etc/init.d/hopaxis").read_text().replace("/usr/bin/hopaxis", "binary")
            harness = """
extra_command() { :; }
config_load() { :; }
binary() {
  [ "$1 $2" = "openwrt check" ] && { [ -s enrollment-token ] || [ -s node/node.db ]; }
}
config_get() {
  case "$1" in
    controller) controller="$ctl";;
    node_id) node_id="$nid";;
    fingerprint) fingerprint="$pin";;
  esac
}
logger() { :; }
procd_open_instance() { :; }
procd_set_param() { echo "$@"; }
procd_close_instance() { :; }
"""
            def simulate(ctl="https://[::1]:9800", nid="test-01", pin="a"*64):
                return subprocess.run(["sh", "-c", harness+script+"\nstart_service"], cwd=tmp,
                    env={"ctl":ctl, "nid":nid, "pin":pin,"PATH":"/usr/bin:/bin"}, capture_output=True)
            self.assertNotEqual(simulate().returncode, 0)
            token.write_text("demo-private-token")
            r = simulate()
            self.assertEqual(r.returncode, 0)
            self.assertIn(b"binary openwrt run https://[::1]:9800 test-01", r.stdout)
            self.assertIn(b"user hopaxis", r.stdout)
            self.assertIn(b"group hopaxis", r.stdout)
            self.assertIn(b"stderr 0", r.stdout)
            self.assertIn(b"stdout 0", r.stdout)
            self.assertNotIn(b"demo-private-token", r.stdout)
            for bad in ["http://example.org:9800","https://u:p@example.org:9800","https://example.org:0"]:
                self.assertNotEqual(simulate(ctl=bad).returncode,0)
            self.assertNotEqual(simulate(nid="bad id").returncode,0)
            self.assertNotEqual(simulate(pin="abcd").returncode,0)
            token.unlink()
            (root / "node/node.db").write_bytes(b"mock")
            self.assertEqual(simulate().returncode,0)

    def test_rpc_commands(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            service = root / "service"
            service.write_text("""#!/bin/sh
echo "$@" >>calls
case "$1" in
    enabled) exit 1 ;;
    check) test -f ready ;;
    health) printf '{"running":%s,"enabled":%s}\\n' "$2" "$3" ;;
esac
""")
            binary = root / "binary"
            binary.write_text('#!/bin/sh\necho "$@" >>calls\ncat >input\necho "{}"\n')
            for file in [service, binary]:
                file.chmod(0o700)
            plugin = (FILES / "luci/usr/libexec/rpcd/hopaxis").read_text()
            plugin = plugin.replace("/etc/init.d/hopaxis", "./service").replace("/usr/bin/hopaxis", "./binary")

            def call(op, data="{}"):
                return json.loads(subprocess.check_output(["sh", "-c", plugin, "rpc", "call", op],
                                                         cwd=tmp, input=data, text=True))

            self.assertEqual(call("status"), {"running": True, "enabled": False})
            for op in ["start", "restart", "enable"]:
                self.assertFalse(call(op)["check"])
            self.assertEqual((root / "calls").read_text().splitlines()[-3:], ["check"] * 3)
            (root / "ready").touch()
            for op in ["start", "stop", "restart", "enable", "disable"]:
                self.assertTrue(call(op)["ok"])
                self.assertEqual((root / "calls").read_text().splitlines()[-1], op)
            body = '{"day":"$(false)"}'
            call("read", body)
            self.assertEqual((root / "input").read_text(), body)
            self.assertEqual((root / "calls").read_text().splitlines()[-1], "openwrt read")


if __name__ == "__main__":
    unittest.main()


"""Local installer integration tests. No network, systemd, privileges or Docker."""
import hashlib
import io
import os
from pathlib import Path
import re
import subprocess
import tarfile
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
INSTALL = ROOT / "install.sh"
IMAGE = ROOT / "deploy/docker/load-image.sh"
DRIVERS = ROOT / "scripts/fetch-drivers.sh"
JOIN = ROOT / "scripts/join-node.sh"
GH = "github.com/Loong1996/HopAxis/releases/download"
MIRROR = "https://mirror.test:443/cache"
VERSION = "v2.18.1"
REALM = "github.com/zhboner/realm/releases/download/v2.9.6/realm-x86_64-unknown-linux-musl.tar.gz"
GOST = "github.com/go-gost/gost/releases/download/v3.3.3/gost_3.3.3_linux_amd64.tar.gz"
BUNDLE = "hopaxis-offline-linux.tar.gz"
DOCKER = "hopaxis-docker-linux-arm64.tar.gz"
BINARY = "hopaxis-linux-amd64"
WORKERS = {f"drivers/amd64/{name}": name.encode()
           for name in ("realm", "gost", "LICENSE.gost", "LICENSE.realm")}


def digest(data):
    return hashlib.sha256(data).hexdigest()


def archive(files):
    out = io.BytesIO()
    with tarfile.open(mode="w:gz", fileobj=out) as bundle:
        for name, data in files.items():
            item = tarfile.TarInfo(name)
            item.size = len(data)
            bundle.addfile(item, io.BytesIO(data))
    return out.getvalue()


def manifest(files):
    return "".join(f"{digest(data)}  {name}\n" for name, data in files.items()).encode()


class Downloads(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.commands = self.root / "commands"
        self.commands.mkdir()
        self.urls = self.root / "requests"
        self.loaded = self.root / "loaded"
        self.program = self.root / "usr/local/bin/hopaxis"
        self.trusted = self.root / "trusted list"
        self.staged = self.root / "drivers"
        self.release = self.root / "offline release"
        self.release.mkdir()
        self.files = {BINARY: b"binary", DOCKER: b"image", "hopaxis-node.service": b"node",
                      "hopaxis-controller.service": b"controller"}
        self.local_install = self.root / "install.sh"
        # Exercise the installation and upgrade checks under a temporary test root.
        script = INSTALL.read_text()
        path = "PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"
        self.assertIn(path, script)
        script = script.replace(path, 'PATH="$ROOT/commands":/usr/bin:/bin')
        roots = ("/etc/hopaxis", "/etc/systemd/", "/usr/local/", "/run/", "/tmp/", "/proc/",
                 "/var/lib/", "/usr/lib/systemd/", "/lib/systemd/")
        script = re.sub("|".join(map(re.escape, roots)), lambda m: '"$ROOT"' + m[0], script)
        (self.root / "tmp").mkdir()
        self.local_install.write_text(script)
        self.stub("uname", 'case "$1" in -s) echo Linux;; -m) echo x86_64;; esac')
        self.stub("id", "echo 0")
        # The fixtures intentionally use synthetic byte strings instead of
        # executables. The ELF header validation has a separate real-od test.
        self.stub("od", """
case "${MACHINE:-amd64}" in
    aarch64|arm64) class=2 machine=183 ;;
    armv7l|armv7) class=1 machine=40 ;;
    *) class=2 machine=62 ;;
esac
echo "127 69 76 70 $class 1 1 0 0 0 0 0 0 0 0 0 2 0 $machine 0"
""")
        self.stub("stat", "echo 0:700")
        self.stub("systemctl", 'test "$1" = --version && echo "systemd 252"')
        self.stub("docker", '''
case "$1" in
    info) echo aarch64 ;;
    load) [ "$2" = -i ] && cp "$3" "$ROOT/loaded" ;;
    image) echo "$3" >"$ROOT/tag" ;;
    *) exit 1 ;;
esac
''')
        self.stub("curl", r'''
# Only local fixture files are accessible. Assert TLS, retry and redirect policy.
[ "$1" = -q ] && [ "$2" = -fsSL ] || exit 90
shift 2
protocol= redir= redirects= total=
while [ "$#" -gt 1 ]; do
    case "$1" in
        --proto) protocol=$2; shift ;;
        --proto-redir) redir=$2; shift ;;
        --max-redirs) redirects=$2; shift ;;
        --max-time) total=$2; shift ;;
        --max-filesize|--connect-timeout) shift ;;
        --globoff|--retry-connrefused) ;;
        -o) target=$2; shift ;;
        *) exit 91 ;;
    esac
    shift
done
printf '%s\n' "$1" >>"$ROOT/requests"
[ "$protocol" = '=https' ] && [ "$redir" = '=https' ] && [ "$total" -gt 0 ] || exit 92
[ "${HOPAXIS_MIRROR_ONLY:-0}" != 1 ] || [ "$redirects" = 0 ] || exit 93
file=$ROOT/server/${1#https://}
[ -f "$file" ] || exit 22
cp "$file" "$target"
''')

    def stub(self, name, body):
        exe = self.commands / name
        exe.write_text("#!/bin/sh\nset -eu\n" + body + "\n")
        exe.chmod(0o755)

    def serve(self, prefix, files):
        for name, data in files.items():
            target = self.root / "server" / prefix.removeprefix("https://") / name
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)

    def run_script(self, script, *args, ok=True, **opts):
        self.urls.write_text("")
        self.loaded.unlink(missing_ok=True)
        env = {"ROOT": str(self.root), "PATH": f"{self.commands}:/usr/bin:/bin",
               "TMPDIR": str(self.root / "tmp"), "HOME": str(self.root), **opts}
        run = subprocess.run(["/bin/sh", script, *args], cwd=self.root, env=env,
                             capture_output=True, text=True, timeout=30)
        requests = self.urls.read_text().splitlines()
        self.assertEqual(run.returncode == 0, ok, (run.stdout, run.stderr, requests))
        if not ok:
            self.assertFalse(self.loaded.exists())
        if "--offline" in args:
            self.assertFalse(requests)
        if opts.get("HOPAXIS_MIRROR_ONLY") == "1":
            self.assertFalse(any(url.startswith("https://github.com/") for url in requests))
        return requests

    def test_shared_policy(self):
        # Release scripts also ship individually. Keep their trust logic identical.
        def block(script, name):
            return script.read_text().split("# Shared " + name, 1)[1].split("# End shared " + name)[0]

        self.assertEqual(block(INSTALL, "systemd ownership check"), block(JOIN, "systemd ownership check"))
        for script in IMAGE, DRIVERS, JOIN:
            self.assertEqual(block(INSTALL, "download policy"), block(script, "download policy"))
        for script in IMAGE, JOIN:
            self.assertEqual(block(INSTALL, "release verification"), block(script, "release verification"))

    def test_docker_mirrors_reject_stale_and_tampered_files(self):
        version = "v2.4.1"
        sums = manifest(self.files)
        self.serve("bad.test/" + version, {"SHA256SUMS": b"untrusted", DOCKER: b"bad"})
        self.serve(f"{MIRROR}/{version}", {"SHA256SUMS": sums, DOCKER: self.files[DOCKER]})
        urls = self.run_script(IMAGE, HOPAXIS_VERSION=version, HOPAXIS_MIRROR_ONLY="1",
                               HOPAXIS_MIRRORS=f"https://bad.test/, {MIRROR}/",
                               HOPAXIS_SUMS_SHA256=digest(sums).upper())
        self.assertEqual(urls, [f"{root}/{version}/{name}" for name in ("SHA256SUMS", DOCKER)
                                for root in ("https://bad.test", MIRROR)])
        self.assertEqual(self.loaded.read_bytes(), self.files[DOCKER])
        self.assertEqual((self.root / "tag").read_text().strip(), "ghcr.io/loong1996/hopaxis:2.4.1")

    def test_official_manifest_and_fallback(self):
        origin = f"https://{GH}/{VERSION}"
        self.serve(origin, {"SHA256SUMS": manifest(self.files), DOCKER: self.files[DOCKER]})
        self.serve(f"{MIRROR}/{VERSION}", {"SHA256SUMS": manifest({DOCKER: b"bad"}), DOCKER: b"bad"})
        urls = self.run_script(IMAGE, HOPAXIS_MIRRORS=MIRROR, HOPAXIS_MIRROR_ONLY="0")
        self.assertEqual(urls, [origin + "/SHA256SUMS", f"{MIRROR}/{VERSION}/{DOCKER}", origin + "/" + DOCKER])
        self.assertEqual(self.loaded.read_bytes(), self.files[DOCKER])
        self.assertEqual(self.run_script(IMAGE), [origin + "/SHA256SUMS", origin + "/" + DOCKER])

    def test_strict_trust_and_inputs(self):
        self.serve(f"{MIRROR}/{VERSION}", {"SHA256SUMS": manifest(self.files), **self.files})
        strict = dict(HOPAXIS_MIRROR_ONLY="1", HOPAXIS_MIRRORS=MIRROR)
        for script in IMAGE, self.local_install:
            self.assertEqual(self.run_script(script, ok=False, **strict), [])
            self.assertEqual(self.run_script(script, ok=False, **strict, HOPAXIS_SUMS_SHA256="0" * 64),
                             [f"{MIRROR}/{VERSION}/SHA256SUMS"])
            self.assertEqual(self.run_script(script, ok=False, **strict, HOPAXIS_SUMS_FILE="missing"), [])
        for bad in ("", "http://bad.test", "https://name@host", MIRROR + ",", MIRROR + "\n",
                    "https://GitHub.COM.:443", "https://x.githubusercontent.com", MIRROR + "?q=1",
                    "https://ghcr.io", "https://registry-1.docker.io", "https://hub.docker.com",
                    MIRROR + "/../run", "https://bad.test:0", "https://bad.test:65536",
                    ",".join([MIRROR] * 17)):
            self.assertEqual(self.run_script(IMAGE, ok=False, HOPAXIS_MIRRORS=bad,
                                             HOPAXIS_MIRROR_ONLY="1", HOPAXIS_SUMS_SHA256="0" * 64), [])
        for key, value in (("HOPAXIS_VERSION", "v2.1.2/.."), ("HOPAXIS_MIRROR_ONLY", "true"),
                           ("HOPAXIS_SUMS_SHA256", "xyz")):
            self.assertEqual(self.run_script(IMAGE, ok=False, **{key: value}), [])
        self.assertFalse(self.program.exists())

    def test_mirror_selection_never_enables_an_implicit_fallback(self):
        sums = manifest(self.files)
        self.serve(f"https://{GH}/{VERSION}", {**self.files, "SHA256SUMS": sums})
        self.assertEqual(self.run_script(IMAGE, ok=False, HOPAXIS_MIRRORS=MIRROR), [])
        urls = self.run_script(IMAGE, ok=False, HOPAXIS_MIRRORS=MIRROR,
                               HOPAXIS_SUMS_SHA256=digest(sums))
        self.assertEqual(urls, [f"{MIRROR}/{VERSION}/SHA256SUMS"])

    def test_actual_elf_headers_before_installing(self):
        (self.commands / "od").unlink()

        def elf(machine, elf_class=2):
            return bytes([127, 69, 76, 70, elf_class, 1, 1] + [0] * 9 + [2, 0, machine, 0])

        for binary in (b"not an executable", elf(183), elf(40, 1), elf(62, 1)):
            (self.release / BINARY).write_bytes(binary)
            (self.release / "SHA256SUMS").write_bytes(manifest({BINARY: binary}))
            self.run_script(self.local_install, "--offline", self.release, ok=False)
            self.assertFalse(self.program.exists())
        name = "hopaxis-drivers-linux-amd64.tar.gz"
        for machine in (183, 62):
            drivers = archive({"realm": elf(62), "gost": elf(machine),
                               "LICENSE.gost": b"MIT", "LICENSE.realm": b"MIT"})
            files = {BINARY: elf(62), name: drivers}
            for item, content in files.items():
                (self.release / item).write_bytes(content)
            (self.release / "SHA256SUMS").write_bytes(manifest(files))
            self.run_script(self.local_install, "--offline", self.release, "--drivers", ok=machine == 62)
            self.assertEqual(self.program.exists(), machine == 62)

    def test_docker_offline_and_manifest_errors(self):
        image = self.release / DOCKER
        image.write_bytes(self.files[DOCKER])
        sums = self.release / "SHA256SUMS"
        sums.write_bytes(manifest(self.files))
        self.run_script(IMAGE, "--offline", self.release)
        self.assertEqual(self.loaded.read_bytes(), self.files[DOCKER])
        self.trusted.write_bytes(manifest(self.files))
        sums.unlink()
        env = dict(HOPAXIS_SUMS_FILE=str(self.trusted))
        self.run_script(IMAGE, "--offline", self.release, **env)
        self.run_script(IMAGE, "--offline", self.release, **env, ok=False, HOPAXIS_SUMS_SHA256="0" * 64)
        image.write_bytes(b"corrupt")
        self.run_script(IMAGE, "--offline", self.release, **env, ok=False)
        image.write_bytes(self.files[DOCKER])
        for contents in (b"", b"garbage  " + DOCKER.encode(),
                         manifest(self.files) + manifest({"*./" + DOCKER: self.files[DOCKER]})):
            sums.write_bytes(contents)
            self.run_script(IMAGE, "--offline", self.release, ok=False)

    def test_native_prepacked_and_legacy_offline(self):
        files = {**self.files, **WORKERS}
        self.trusted.write_bytes(manifest({"*./" + k: v for k, v in files.items()}))
        self.serve(f"{MIRROR}/{VERSION}", files)
        urls = self.run_script(self.local_install, "both", "--drivers", HOPAXIS_MIRRORS=MIRROR,
                               HOPAXIS_MIRROR_ONLY="1", HOPAXIS_SUMS_FILE=str(self.trusted))
        self.assertEqual(len(urls), 7)
        self.assertFalse(any("SHA256SUMS" in url for url in urls))
        self.assertEqual(self.program.read_bytes(), files[BINARY])
        for name, data in WORKERS.items():
            self.assertEqual((self.root / "usr/local/lib/hopaxis" / Path(name).name).read_bytes(), data)
        for name, data in files.items():
            (self.release / name).parent.mkdir(exist_ok=True, parents=True)
            (self.release / name).write_bytes(data)
        (self.release / "SHA256SUMS").write_bytes(manifest(files))
        self.run_script(self.local_install, "--offline", self.release, "node", "--drivers")
        self.program.write_bytes(b"edited")
        self.run_script(self.local_install, "--offline", self.release, "--upgrade", ok=False)
        self.assertEqual(self.program.read_bytes(), b"edited")

    def test_native_release_archive(self):
        files = {**self.files, BUNDLE: archive({"hopaxis/" + k: v for k, v in WORKERS.items()})}
        sums = manifest(files)
        self.serve(f"{MIRROR}/{VERSION}", {**files, "SHA256SUMS": sums})
        urls = self.run_script(self.local_install, "--drivers", HOPAXIS_MIRRORS=MIRROR,
                               HOPAXIS_MIRROR_ONLY="1", HOPAXIS_SUMS_SHA256=digest(sums))
        self.assertEqual(urls, [f"{MIRROR}/{VERSION}/{file}" for file in ("SHA256SUMS", BINARY, BUNDLE)])
        self.assertEqual((self.root / "usr/local/lib/hopaxis/realm").read_bytes(), b"realm")
        for name, data in {**files, "SHA256SUMS": sums}.items():
            (self.release / name).write_bytes(data)
        self.run_script(self.local_install, "--offline", self.release, "--drivers")
        (self.release / BUNDLE).write_bytes(b"corrupt")
        self.run_script(self.local_install, "--offline", self.release, "--drivers", ok=False)

    def test_native_no_unverified_execution_or_legacy_origin(self):
        legacy = b'touch "$ROOT/ran"\n[ "$#" = 2 ] || exit 2\ncurl https://github.com/legacy\n'
        script = "fetch-drivers.sh"
        self.trusted.write_bytes(manifest({**self.files, script: legacy}))
        strict = dict(HOPAXIS_MIRRORS=MIRROR, HOPAXIS_MIRROR_ONLY="1",
                      HOPAXIS_SUMS_FILE=str(self.trusted))
        for data in (b'# --mirror-only\ntouch "$ROOT/ran"\n', legacy):
            self.serve(f"{MIRROR}/{VERSION}", {**self.files, script: data})
            urls = self.run_script(self.local_install, "--drivers", ok=False, **strict)
            self.assertEqual(urls, [f"{MIRROR}/{VERSION}/{name}" for name in (BINARY, script)])
            self.assertFalse((self.root / "ran").exists())
            self.assertFalse(self.program.exists())

    def test_native_default_direct_with_legacy_helper(self):
        origin = f"https://{GH}/{VERSION}"
        legacy = b'''set -eu
test "$#" = 2
test "$1" = amd64
for name in realm gost LICENSE.realm LICENSE.gost; do echo "$name" >"$2/$name"; done
'''
        files = {**self.files, "fetch-drivers.sh": legacy}
        self.serve(origin, {**files, "SHA256SUMS": manifest(files)})
        urls = self.run_script(self.local_install, "--drivers")
        self.assertEqual(urls, [f"{origin}/{name}" for name in ("SHA256SUMS", BINARY, "fetch-drivers.sh")])
        self.assertEqual((self.root / "usr/local/lib/hopaxis/gost").read_bytes(), b"gost\n")

    def test_driver_archives_and_install_integration(self):
        # Only the temporary copy uses the fixture archives' hashes.
        archives = {REALM: archive({"realm": b"Realm"}),
                    GOST: archive({"gost": b"GOST", "LICENSE": b"MIT"})}
        source = DRIVERS.read_text()
        for name, data in zip(("realm", "gost"), archives.values()):
            source = re.sub(name + "_sha=[0-9a-f]{64}", name + "_sha=" + digest(data), source, count=1)
        driver_script = self.root / "fetch-drivers.sh"
        driver_script.write_text(source)
        self.serve(MIRROR, archives)
        self.serve("bad.test", {REALM: b"corrupt"})
        self.serve(f"{MIRROR}/{VERSION}", {**self.files, driver_script.name: source.encode()})
        self.trusted.write_bytes(manifest({**self.files, driver_script.name: source.encode()}))
        urls = self.run_script(self.local_install, "--drivers", HOPAXIS_MIRRORS=f"https://bad.test,{MIRROR}",
                               HOPAXIS_MIRROR_ONLY="1", HOPAXIS_SUMS_FILE=str(self.trusted))
        self.assertEqual(urls[-8:], [f"{root}/{path}" for name in archives
                                     for root in ("https://bad.test", MIRROR)
                                     for path in (f"{VERSION}/{Path(name).name}", name)])
        self.serve(f"{MIRROR}/{VERSION}", {Path(k).name: v for k, v in archives.items()})
        urls = self.run_script(driver_script, "amd64", self.root / "flat", "--mirror-only",
                               HOPAXIS_MIRRORS=MIRROR)
        self.assertEqual(urls, [f"{MIRROR}/{VERSION}/{Path(name).name}" for name in archives])
        self.assertEqual((self.root / "usr/local/lib/hopaxis/gost").read_bytes(), b"GOST")
        for name, data in archives.items():
            (self.release / Path(name).name).write_bytes(data)
        self.run_script(driver_script, "amd64", self.staged, "--offline", self.release)
        self.assertEqual((self.staged / "LICENSE.gost").read_bytes(), b"MIT")
        self.run_script(driver_script, "amd64", self.staged, "--offline", self.release, ok=False)
        (self.release / Path(GOST).name).write_bytes(b"wrong")
        self.run_script(driver_script, "amd64", self.root / "fail", "--offline", self.release, ok=False)
        self.assertFalse((self.root / "fail/realm").exists())
        self.serve("", archives)
        urls = self.run_script(driver_script, "amd64", self.root / "fallback", HOPAXIS_MIRRORS="https://bad.test",
                               HOPAXIS_MIRROR_ONLY="0")
        self.assertEqual(urls, [url for name in archives for url in
                                (f"https://bad.test/{VERSION}/{Path(name).name}",
                                 "https://bad.test/" + name, "https://" + name)])


if __name__ == "__main__":
    unittest.main(verbosity=2)

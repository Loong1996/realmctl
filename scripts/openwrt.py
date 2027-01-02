#!/usr/bin/env python3
"""Build OpenWrt 24.10 opkg archives from local static HopAxis binaries."""
import argparse
import gzip
import hashlib
import io
import os
from pathlib import Path
import re
import struct
import tarfile

ROOT = Path(__file__).resolve().parents[1]
FILES = ROOT / "deploy/openwrt"
ARCH = {"amd64": (2, 62, r"x86_64"), "arm64": (2, 183, r"aarch64_[a-z0-9_-]+"),
        "armv7": (1, 40, r"arm_(?:cortex-a|armv7)[a-z0-9_-]+")}


def check_elf(data, arch, target):
    cls, machine, pattern = ARCH[arch]
    if not re.fullmatch(pattern, target):
        raise ValueError(f"unsupported opkg architecture {target!r} for {arch}")
    if len(data) < 128 or data[:6] != b"\x7fELF" + bytes((cls, 1)) or struct.unpack_from("<H", data, 18)[0] != machine:
        raise ValueError(f"expected a little-endian Linux {arch} executable")
    phoff = struct.unpack_from("<Q" if cls == 2 else "<I", data, 32 if cls == 2 else 28)[0]
    size, count = struct.unpack_from("<HH", data, 54 if cls == 2 else 42)
    if not count or size < 4 or phoff + size * count > len(data):
        raise ValueError("invalid ELF header table")
    if any(struct.unpack_from("<I", data, phoff + i * size)[0] == 3 for i in range(count)):
        raise ValueError("expected a static binary, build with CGO_ENABLED=0")


def archive(entries, epoch):
    raw = io.BytesIO()
    dirs = {p.as_posix() for name in entries for p in Path(name).parents if p.as_posix() != "."}
    with tarfile.open(fileobj=raw, mode="w", format=tarfile.GNU_FORMAT) as tar:
        for path in sorted(dirs | set(entries)):
            info = tarfile.TarInfo("./" + path)
            info.mtime = epoch
            if path in dirs:
                info.type = tarfile.DIRTYPE
                info.mode = 0o755
                tar.addfile(info)
            else:
                content, info.mode = entries[path]
                info.size = len(content)
                tar.addfile(info, io.BytesIO(content))
    return gzip.compress(raw.getvalue(), compresslevel=6, mtime=0), raw.tell()


def build(kind, version, target, epoch, binary=None):
    node = kind == "node"
    name = "hopaxis-node" if node else "luci-app-hopaxis"
    base = FILES / kind
    executables = {"etc/init.d/hopaxis", "usr/libexec/rpcd/hopaxis"}
    data = {}
    for path in base.rglob("*"):
        if path.is_symlink():
            raise ValueError(f"unexpected symlink {path}")
        if path.is_file() and not path.name.startswith("."):
            rel = path.relative_to(base).as_posix()
            data[rel] = (path.read_bytes(), 0o755 if rel in executables else 0o644)
    scripts = FILES / "control"
    ctrl = {"postinst": ((scripts / f"{kind}.postinst").read_bytes(), 0o755)}
    if node:
        data["usr/bin/hopaxis"] = (binary, 0o755)
        for f in sorted((ROOT / "licenses").glob("*")):
            if f.is_file() and not f.name.startswith("."):
                data["usr/share/licenses/hopaxis/" + f.name] = (f.read_bytes(), 0o644)
        ctrl["prerm"] = ((scripts / "node.prerm").read_bytes(), 0o755)
        ctrl["conffiles"] = (b"/etc/config/hopaxis\n", 0o644)
    dgz, total = archive(data, epoch)
    metadata = [
        f"Package: {name}", f"Version: {version}", f"Architecture: {target}",
        "Section: net" if node else "Section: luci", "Priority: optional",
        "Maintainer: HopAxis contributors", f"Installed-Size: {total}",
        f"SourceDateEpoch: {epoch}",
        "Depends: base-files, procd, uci, ca-bundle" if node else
        f"Depends: luci-base, rpcd, ucode-mod-fs, hopaxis-node (= {version})",
    ]
    if node:
        metadata.append("Require-User: hopaxis:hopaxis")
    metadata.append("Description: HopAxis " + ("managed forwarding node" if node else "LuCI Node settings and service controls"))
    ctrl["control"] = (("\n".join(metadata) + "\n").encode(), 0o644)
    cgz, _ = archive(ctrl, epoch)
    package, _ = archive({"debian-binary": (b"2.0\n", 0o644), "control.tar.gz": (cgz, 0o644),
                          "data.tar.gz": (dgz, 0o644)}, epoch)
    return f"{name}_{version}_{target}.ipk", package


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--arch", action="append", metavar="GOARCH=OPKG_ARCH", required=True)
    p.add_argument("--version", required=True, help="opkg version including numeric revision")
    p.add_argument("--bin", type=Path, default=ROOT / "bin")
    p.add_argument("--out", type=Path, default=ROOT / "bin/openwrt")
    args = p.parse_args()
    if not re.fullmatch(r"[0-9][0-9a-zA-Z.+~]*-[0-9]+", args.version):
        p.error("use an opkg version such as 2.18.1-1")
    epoch = int(os.environ.get("SOURCE_DATE_EPOCH", "0"))
    if epoch < 0 or epoch > 0xffffffff:
        p.error("SOURCE_DATE_EPOCH out of range")
    packages = [build("luci", args.version, "all", epoch)]
    for choice in args.arch:
        arch, _, target = choice.partition("=")
        if arch not in ARCH or not target:
            p.error("--arch expects amd64, arm64 or armv7 and the precise opkg architecture")
        binary = (args.bin / ("hopaxis-linux-" + arch)).read_bytes()
        check_elf(binary, arch, target)
        packages.append(build("node", args.version, target, epoch, binary))
    if len({name for name, data in packages}) != len(packages):
        p.error("duplicate target architecture")
    args.out.mkdir(parents=True, exist_ok=True)
    checks = []
    for name, data in packages:
        (args.out / name).write_bytes(data)
        checks.append(hashlib.sha256(data).hexdigest() + "  " + name + "\n")
        print(name)
    (args.out / "SHA256SUMS").write_text("".join(checks))


if __name__ == "__main__":
    main()

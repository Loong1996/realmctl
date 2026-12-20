"""Prepare public Linux binaries, verified upstream bundles and SDK from a clean checkout."""

import argparse
import hashlib
import io
import os
import re
import subprocess
import tarfile
import tempfile
import zipfile
from pathlib import Path

ARCHES = {"amd64": 62, "arm64": 183, "armv7": 40}
ROOT = Path(__file__).resolve().parents[1]
BUNDLE = "realmctl-offline"
SDK = "realmctl-sdk"
SOURCES = (
    "README.md",
    "Makefile",
    "go.mod",
    "go.sum",
    "install.sh",
    "cmd",
    "docs",
    "internal",
    "sdk",
)
SDK_FOLDERS = ("docs/", "sdk/", "internal/api/testdata/integrations/")


def sha(data):
    return hashlib.sha256(data).hexdigest()


def require(check, reason):
    if not check:
        raise ValueError(reason)


def run(*args):
    return subprocess.check_output(args, cwd=ROOT, timeout=180)


def upstream(source, cache):
    text = source["internal/install/install.go"].decode()
    version = re.search(r'const RealmVersion = "(v[0-9]+\.[0-9]+\.[0-9]+)"', text)[1]
    pins = dict(
        re.findall(
            r'"(realm-[\w-]+-linux-musl[\w-]*\.tar\.gz)":\s+"([a-f0-9]{64})"', text
        )
    )
    require(len(pins) == 3, "Expected three pinned Linux Realm archives")
    for name, pin in pins.items():
        file = cache / name
        if not file.exists():
            url = f"https://github.com/zhboner/realm/releases/download/{version}/{name}"
            run(
                "curl",
                "-q",
                "-fsSL",
                "--proto",
                "=https",
                "--proto-redir",
                "=https",
                "--retry",
                "3",
                "--max-time",
                "120",
                "--max-filesize",
                str(20 << 20),
                "-o",
                str(file),
                url,
            )
        raw = file.read_bytes()
        require(sha(raw) == pin, "Invalid upstream archive " + name)
        source[name] = raw


def source_files():
    paths = (
        run("git", "ls-files", "-z", "--", *SOURCES)
        .decode()
        .strip("\x00")
        .split("\x00")
    )
    source = {}
    for name in paths:
        p = ROOT / name
        require(
            p.is_file() and not p.is_symlink(),
            "Expected a tracked regular file " + name,
        )
        source[name] = p.read_bytes()
    return source


def tarball(file, entries, stamp):
    with tarfile.open(file, "w:gz", compresslevel=6) as tar:
        for name, data in sorted(entries.items()):
            header = tarfile.TarInfo(f"{BUNDLE}/{name}")
            header.size = len(data)
            header.mtime = stamp
            if name in {"prepare.sh", "install.sh"} or name.startswith(
                "realmctl-linux-"
            ):
                header.mode = 0o755
            tar.addfile(header, io.BytesIO(data))


def sdk_zip(file, entries):
    with zipfile.ZipFile(file, "w", zipfile.ZIP_DEFLATED) as z:
        for name, data in sorted(entries.items()):
            if name.startswith(SDK_FOLDERS) or name in (
                "README.md",
                "VERSION",
                "COMMIT",
                "internal/web/openapi.yaml",
                "internal/meter/testdata/README.md",
                "internal/sshlink/testdata/jump/README.md",
            ):
                z.writestr(f"{SDK}/{name}", data)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("version")
    cli.add_argument(
        "--archive-dir",
        type=Path,
        help="Existing trusted Realm cache, rechecked against install.go",
    )
    cli.add_argument("--out", type=Path, default=ROOT / "dist")
    cli.add_argument("--bin", type=Path, default=ROOT / "bin")
    args = cli.parse_args()
    require(re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", args.version), "Expected vX.Y.Z")
    commit = run("git", "rev-parse", "HEAD").decode().strip()
    stamp = int(run("git", "show", "-s", "--format=%ct", "HEAD"))
    if os.getenv("GITHUB_ACTIONS") == "true":
        require(
            os.getenv("GITHUB_SHA") == commit
            and os.getenv("GITHUB_REF_NAME") == args.version,
            "Unexpected workflow revision",
        )
    require(
        not run("git", "status", "--porcelain", "--untracked-files=no"),
        "Use a clean checkout",
    )
    out = args.out
    out.mkdir(parents=True, exist_ok=True)
    require(not any(out.iterdir()), "Release directory must be empty")
    entries = source_files()
    entries["COMMIT"] = (commit + "\n").encode()
    entries["VERSION"] = (args.version + "\n").encode()
    (out / "install.sh").write_bytes(entries["install.sh"])
    sdk_zip(out / "realmctl-sdk.zip", entries)
    for arch, machine in ARCHES.items():
        name = "realmctl-linux-" + arch
        raw = (args.bin / name).read_bytes()
        require(
            raw[:4] == b"\x7fELF" and int.from_bytes(raw[18:20], "little") == machine,
            "Invalid binary " + name,
        )
        require(args.version.encode() in raw, "Version missing from " + name)
        entries[name] = raw
        (out / name).write_bytes(raw)
    for name in ("LICENSE.realm", "prepare.sh", "使用说明.md"):
        entries[name] = (ROOT / "scripts" / "offline" / name).read_bytes()
    with tempfile.TemporaryDirectory() as tmp:
        upstream(entries, args.archive_dir or Path(tmp))
    entries["SHA256SUMS"] = (
        f"# realmctl {args.version}\n".encode()
        + "".join(
            f"{sha(data)}  {name}\n" for name, data in sorted(entries.items())
        ).encode()
    )
    tarball(out / "realmctl-offline-linux.tar.gz", entries, stamp)
    manifest = f"# realmctl {args.version}\n"
    for f in sorted(out.iterdir()):
        manifest += f"{sha(f.read_bytes())}  {f.name}\n"
    (out / "SHA256SUMS").write_text(manifest, encoding="utf8")
    print(manifest, end="")


if __name__ == "__main__":
    main()

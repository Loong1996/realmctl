#!/usr/bin/env python3
"""Build an unsigned APK, isolated development APK or verify an externally signed release."""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import secrets
import struct
import subprocess
import tempfile
import xml.etree.ElementTree as ET
import zipfile

ROOT = Path(__file__).resolve().parents[2]
SRC = ROOT / "mobile/android/src/main"
MANIFEST = SRC / "AndroidManifest.xml"
DEFAULT_TAG = "v" + ET.parse(MANIFEST).getroot().attrib["{http://schemas.android.com/apk/res/android}versionName"]
DASHBOARD = ROOT / "internal/dashboard"
GOOGLE = "https://dl.google.com/dl/android/maven2/com/android/tools"
PLATFORM = "https://android.googlesource.com/platform/prebuilts/sdk/+/refs/tags/android-15.0.0_r1"
AAPT = "8.9.1-12782657"
OS, DIGEST = {
    "Darwin": ("osx", "5973b799faa2ba3ff3b20cd93c4af43c09db2aa98ae6407eef9724690b2c3197"),
    "Linux": ("linux", "8cedaf4d9166beac9074d96eda54792158507f9e7aa65b0e4daa0e86aa511ded"),
}[platform.system()]


def run(*args):
    subprocess.run(args, check=True)


def artifact(cache, name, digest, url, offline=False):
    path = cache / name
    if not path.exists():
        if offline:
            raise FileNotFoundError(f"Offline build requires cached {path}")
        with tempfile.TemporaryDirectory(dir=cache) as scratch:
            target = Path(scratch) / name
            run("curl", "--proto", "=https", "-fsSL", "--retry", "2", "--max-time", "300",
                url, "-o", target)
            if url.endswith("?format=TEXT"):
                target.write_bytes(base64.b64decode(target.read_bytes(), validate=True))
            if hashlib.sha256(target.read_bytes()).hexdigest() != digest:
                raise ValueError(f"Invalid download for {name}")
            target.replace(path)
    if hashlib.sha256(path.read_bytes()).hexdigest() != digest:
        raise ValueError(f"Invalid SHA-256 for {path}")
    return path


def signing_tool(cache, offline=False):
    cache.mkdir(parents=True, exist_ok=True)
    return artifact(cache, "apksig.jar",
                    "c070ed1394629d74641aa0906f60b2ffa1ee77e6366a1f93437f59717b1aeb89",
                    f"{GOOGLE}/build/apksig/8.9.1/apksig-8.9.1.jar", offline)


def sign_debug(work, cache, offline=False):
    tool = signing_tool(cache, offline)
    # Never search for or reuse any keystore, including Android Studio's debug key.
    env = dict(os.environ, HOPAXIS_TEMP_PASSWORD=secrets.token_hex(32))
    with tempfile.TemporaryDirectory(prefix="local-test-", dir=work) as scratch:
        key = Path(scratch) / "dev.p12"
        subprocess.run(["keytool", "-genkeypair", "-storetype", "PKCS12", "-keystore", key,
                        "-storepass:env", "HOPAXIS_TEMP_PASSWORD", "-keyalg", "RSA", "-keysize", "3072",
                        "-validity", "365", "-alias", "hopaxis-local", "-dname", "CN=HopAxis Local Debug"],
                       env=env, check=True)
        with key.open("rb") as stream:
            subprocess.run(["java", "-cp", tool, SRC.parents[1] / "DebugApk.java",
                            work / "debug.apk", work / "app.apk"], stdin=stream, env=env, check=True)
    return work / "debug.apk"


def version_code(tag):
    if not re.fullmatch(r"v2\.(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})", tag):
        raise ValueError("Expected v2.MINOR.PATCH, each component 0 through 9999")
    _, minor, patch = tag.split(".")
    return 200_000_000 + int(minor) * 10_000 + int(patch)


def verify_release(work, cache, offline, signed_apk, pin):
    # Snapshot before verification. Never reopen a caller-controlled path for export.
    candidate = work / "signed.apk"
    candidate.write_bytes(signed_apk.read_bytes())
    run("java", "-cp", signing_tool(cache, offline), SRC.parents[1] / "ReleaseCheck.java", candidate, pin)
    # Signatures authenticate the producer. Also bind the delivered payload to this
    # build, including the manifest, compiled client, resources and bundled dashboard.
    with zipfile.ZipFile(candidate) as signed, zipfile.ZipFile(work / "app.apk") as built:
        if signed.namelist() != built.namelist():
            raise ValueError("Signed APK entries differ from this build")
        for item in signed.infolist():
            if (item.compress_type != zipfile.ZIP_STORED or
                    item.file_size != built.getinfo(item.filename).file_size or
                    signed.read(item) != built.read(item.filename)):
                raise ValueError(f"Signed APK differs from this build: {item.filename}")
            # Alignment depends on the local header, not the central directory extra data.
            signed.fp.seek(item.header_offset + 26)
            name_size, extra_size = struct.unpack("<HH", signed.fp.read(4))
            if (item.header_offset + 30 + name_size + extra_size) % 4:
                raise ValueError(f"Unaligned signed APK entry: {item.filename}")
    return candidate


def dashboard():
    # Never package an API response, a developer dotfile, or a link outside the tree.
    files = {"index.html": DASHBOARD / "index.html"}
    for path in (DASHBOARD / "assets").rglob("*"):
        if path.suffix in (".js", ".css", ".svg"):
            files[path.relative_to(DASHBOARD).as_posix()] = path
    entries, digest = {}, hashlib.sha256()
    for name, path in sorted(files.items()):
        if path.resolve() != path or not re.fullmatch(r"[a-zA-Z0-9_-]+(?:/[a-zA-Z0-9_-]+)*\.[a-z]+", name):
            raise ValueError(f"Invalid dashboard path: {name}")
        data = path.read_bytes()
        entries["assets/panel/" + name] = data
        digest.update(f"{hashlib.sha256(data).hexdigest()}  {name}\n".encode("ascii"))
    # The admin sign-in template renders before the authenticated app
    # loads React DOM. Neither phase may borrow missing modules online.
    required = {"theme-start.js", "app.js", "admin-login.js", "console.js", "modules.js", "apps.js", "state.js",
                "react.js", "react-root.js", "react-dom.js", "renderer.js"}
    missing = sorted(name for name in required if "assets/" + name not in files)
    if missing:
        raise ValueError("Incomplete control console: " + ", ".join(missing))
    shell = entries["assets/panel/index.html"]
    if b'<template id="admin-sign-in"' not in shell or b'data-login-host' not in shell:
        raise ValueError("Missing pre-rendered control console sign-in")
    return entries, digest.hexdigest()


def build(work, cache, debug=False, output=ROOT / "bin/mobile", offline=False,
          version=DEFAULT_TAG, signed_apk=None, cert_sha256=None):
    code = version_code(version)
    if signed_apk is not None:
        if debug or not re.fullmatch(r"[0-9a-fA-F]{64}", cert_sha256 or ""):
            raise ValueError("External signing requires a pinned SHA-256 certificate and a production package")
    elif cert_sha256 is not None:
        raise ValueError("--cert-sha256 requires --signed-apk")
    cache.mkdir(parents=True, exist_ok=True)
    android = artifact(cache, "android.jar",
                       "ee568219aa3754977207a8fd849fdbf3a299658dd26dd0907d39ca830587f8aa",
                       f"{PLATFORM}/35/public/android.jar?format=TEXT", offline)
    r8 = artifact(cache, "r8.jar",
                  "204b2fc2b0f4e888dc0ef748b58090def1bf4185068d36abbb94841dbc7107a8",
                  f"{GOOGLE}/r8/8.9.35/r8-8.9.35.jar", offline)
    archive = artifact(cache, f"aapt-{OS}.jar", DIGEST,
                       f"{GOOGLE}/build/aapt2/{AAPT}/aapt2-{AAPT}-{OS}.jar", offline)
    with zipfile.ZipFile(archive) as z:
        aapt = Path(z.extract("aapt2", work))
    aapt.chmod(0o700)
    gen, classes = work / "generated", work / "classes"
    gen.mkdir()
    classes.mkdir()
    assets, fingerprint = dashboard()
    script = (ROOT / "mobile/portal-summary.js").read_text(encoding="utf-8")
    (gen / "PortalScript.java").write_text(
        'package io.hopaxis.mobile; final class PortalScript { static final String QUERY = '
        + json.dumps(script) + '; }\n', encoding="ascii")
    (gen / "PanelVersion.java").write_text(
        'package io.hopaxis.mobile; final class PanelVersion { static final String SHA256 = "'
        + fingerprint + '"; }\n', encoding="ascii")
    (gen / "AppVersion.java").write_text(
        'package io.hopaxis.mobile; final class AppVersion { static final String TAG = "'
        + version + '"; static final boolean DEV = ' + str(debug).lower() + '; }\n', encoding="ascii")
    run(aapt, "compile", "--dir", SRC / "res", "-o", work / "resources.zip")
    manifest = MANIFEST
    options = []
    if debug:
        options = ["--rename-manifest-package", "io.hopaxis.mobile.debug"]
        label = manifest.read_text(encoding="utf-8").replace('android:label="HopAxis"', 'android:label="HopAxis Dev"')
        manifest = work / "AndroidManifest.xml"
        manifest.write_text(label, encoding="utf-8")
    run(aapt, "link", "-I", android, "--manifest", manifest, "--java", gen, *options,
        "--replace-version", "--version-name", version[1:], "--version-code", str(code),
        "-o", work / "base.apk", work / "resources.zip")
    run("javac", "--release", "8", "-Xlint:-options", "-encoding", "UTF-8", "-g:none",
        "-classpath", android, "-d", classes, *sorted(SRC.rglob("*.java")), *sorted(gen.rglob("*.java")))
    run("java", "-cp", r8, "com.android.tools.r8.D8", "--release", "--min-api", "28",
        "--lib", android, "--output", work, *sorted(classes.rglob("*.class")))
    dest = output / ("HopAxis-debug.apk" if debug else "HopAxis-unsigned.apk")
    if signed_apk is not None:
        dest = output / "HopAxis-android.apk"
    dest.parent.mkdir(parents=True, exist_ok=True)
    # Fixed timestamps, stable order and four-byte alignment for uncompressed resources.
    with zipfile.ZipFile(work / "base.apk") as base, zipfile.ZipFile(work / "app.apk", "w") as apk:
        entries = {name: base.read(name) for name in base.namelist()}
        entries.update(assets)
        entries["classes.dex"] = (work / "classes.dex").read_bytes()
        for name, content in sorted(entries.items()):
            item = zipfile.ZipInfo(name)
            padding = -(apk.fp.tell() + 30 + len(name.encode())) % 4
            if padding:
                item.extra = struct.pack("<HH", 0xFFFF, padding) + bytes(padding)
            apk.writestr(item, content)
    if signed_apk is not None:
        result = verify_release(work, cache, offline, signed_apk, cert_sha256)
    else:
        result = sign_debug(work, cache, offline) if debug else work / "app.apk"
    run(aapt, "dump", "badging", result)
    with tempfile.NamedTemporaryFile(dir=output, delete=False) as tmp:
        tmp.write(result.read_bytes())
    Path(tmp.name).replace(dest)
    print(f"Dashboard {fingerprint} ({len(assets)} assets)")
    print(hashlib.sha256(dest.read_bytes()).hexdigest(), dest)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--debug", action="store_true", help="build isolated app with a fresh test signature")
    mode.add_argument("--signed-apk", type=Path, help="verify an external signature on this build and export HopAxis-android.apk")
    parser.add_argument("--cert-sha256", help="independently pinned release certificate SHA-256 (64 hex digits)")
    parser.add_argument("--version", default=DEFAULT_TAG, help="release tag v2.MINOR.PATCH (default %(default)s)")
    parser.add_argument("--offline", action="store_true", help="use only verified HOPAXIS_ANDROID_CACHE tools")
    parser.add_argument("--output", type=Path, default=ROOT / "bin/mobile")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as directory:
        build(Path(directory), Path(os.environ.get("HOPAXIS_ANDROID_CACHE", directory)),
              args.debug, args.output, args.offline, args.version, args.signed_apk, args.cert_sha256)

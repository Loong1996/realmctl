#!/usr/bin/env python3
"""Validate unsigned application packages and platform security defaults."""
from pathlib import Path
import hashlib
import os
import plistlib
import struct
import sys
import xml.etree.ElementTree as ET
import zipfile

mobile = Path(__file__).resolve().parents[1]
out = mobile.parent / "bin/mobile"
which = sys.argv[1] if len(sys.argv) > 1 else "all"
assert which in ("android", "ios", "all")

if which != "ios":
    with zipfile.ZipFile(Path(os.environ.get("HOPAXIS_ANDROID_OUT", out)) / "HopAxis-unsigned.apk") as apk:
        assert apk.testzip() is None
        assert apk.read("classes.dex").startswith(b"dex\n")
        assert b"Lio/hopaxis/mobile/MainActivity;" in apk.read("classes.dex")
        assert b"Lio/hopaxis/mobile/Reminder;" in apk.read("classes.dex")
        assert b"Lio/hopaxis/mobile/SubscriptionAlarm;" in apk.read("classes.dex")
        assert b"/api/v2/portal/mobile" in apk.read("classes.dex")
        assert b"addJavascriptInterface" not in apk.read("classes.dex")
        assets = "assets/panel/"
        names = sorted(n for n in apk.namelist() if n.startswith(assets))
        shell = apk.read(assets + "index.html")
        assert b'<template id="admin-sign-in"' in shell and b'data-login-host' in shell
        for entry in ("theme-start", "admin-login", "app", "react", "react-dom", "react-root", "renderer", "console"):
            assert assets + "assets/" + entry + ".js" in names
        digest = hashlib.sha256()
        for name in names:
            path = name.removeprefix(assets)
            assert path == "index.html" or path.startswith("assets/") and path.endswith((".js", ".css", ".svg"))
            digest.update((hashlib.sha256(apk.read(name)).hexdigest() + "  " + path + "\n").encode("ascii"))
        assert digest.hexdigest().encode("ascii") in apk.read("classes.dex")
        assert not any(name.upper().startswith("META-INF/") for name in apk.namelist())
        apk.fp.seek(apk.start_dir - 16)
        assert apk.fp.read(16) != b"APK Sig Block 42"
        assert apk.read("AndroidManifest.xml")[:2] == b"\x03\0"
        resources = apk.getinfo("resources.arsc")
        assert resources.compress_type == zipfile.ZIP_STORED
        assert (resources.header_offset + 30 + len(resources.filename) + len(resources.extra)) % 4 == 0
    manifest = ET.parse(mobile / "android/src/main/AndroidManifest.xml")
    app = manifest.find("application")
    ns = "{http://schemas.android.com/apk/res/android}"
    for name in ["allowBackup", "usesCleartextTraffic"]:
        assert app.attrib[ns + name] == "false"
    assert all(item.attrib[ns + "exported"] == "false" for item in app.findall("receiver"))
    assert {item.attrib[ns + "name"] for item in manifest.findall("uses-permission")} == {
        "android.permission.INTERNET", "android.permission.POST_NOTIFICATIONS"}
    print("Android package passed")

if which != "android":
    with zipfile.ZipFile(Path(os.environ.get("HOPAXIS_IOS_OUT", out)) / "HopAxis-unsigned.ipa") as ipa:
        assert ipa.testzip() is None
        prefix = "Payload/HopAxis.app/"
        info = plistlib.loads(ipa.read(prefix + "Info.plist"))
        assert info["CFBundleIdentifier"] == "io.hopaxis.mobile"
        assert ipa.read(prefix + "portal-summary.js") == (mobile / "portal-summary.js").read_bytes()
        assert "NSAppTransportSecurity" not in info
        assert info["DTPlatformName"] == "iphoneos"
        executable = ipa.read(prefix + info["CFBundleExecutable"])
        assert executable[:4] == b"\xcf\xfa\xed\xfe"
        offset = 32  # mach_header_64
        for _ in range(struct.unpack_from("<I", executable, 16)[0]):
            command, size = struct.unpack_from("<II", executable, offset)
            assert command != 0x1d and size >= 8  # LC_CODE_SIGNATURE
            offset += size
        assert not any("_CodeSignature" in path or "mobileprovision" in path for path in ipa.namelist())
        assert not plistlib.loads(ipa.read(prefix + "PrivacyInfo.xcprivacy"))["NSPrivacyTracking"]
    print("iOS package passed")

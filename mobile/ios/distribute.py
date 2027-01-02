#!/usr/bin/env python3
"""Manual signing with preinstalled assets. The default mode only prints the export plan."""
import argparse
from datetime import datetime, timezone
import hashlib
from pathlib import Path
import plistlib
import re
import shutil
import subprocess
import tempfile


def options(args):
    formats = {
        "team": r"[A-Z0-9]{10}",
        "bundle": r"[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+",
        "profile": r"[0-9A-F]{8}(?:-[0-9A-F]{4}){3}-[0-9A-F]{12}",
        "certificate": r"[0-9A-F]{40}",
        "version": r"(?:0|[1-9][0-9]{0,3})(?:\.(?:0|[1-9][0-9]{0,3})){1,2}",
        "build": r"[1-9][0-9]*",
    }
    for field, pattern in formats.items():
        if not re.fullmatch(pattern, getattr(args, field)):
            raise SystemExit("格式无效，请检查 --" + field)
    return dict(destination="export", method=args.method, signingStyle="manual",
                signingCertificate=args.certificate, teamID=args.team,
                provisioningProfiles={args.bundle: args.profile}, uploadSymbols=False,
                manageAppVersionAndBuildNumber=False)


def verify_rights(args, rights):
    if (rights.get("com.apple.developer.team-identifier") != args.team
            or rights.get("application-identifier") != args.team + "." + args.bundle
            or rights.get("get-task-allow", False) is not False):
        raise SystemExit("签名权限、团队或应用标识不符")


def verify_metadata(args, info, rights):
    expected = {"CFBundleIdentifier": args.bundle, "CFBundleShortVersionString": args.version,
                "CFBundleVersion": args.build, "DTPlatformName": "iphoneos"}
    if any(info.get(k) != v for k, v in expected.items()) or "NSAppTransportSecurity" in info:
        raise SystemExit("归档的标识、版本、平台或网络策略不符")
    verify_rights(args, rights)


def verify_profile(args, profile, certificate):
    verify_rights(args, profile.get("Entitlements", {}))
    # plistlib decodes Apple property list dates as naive UTC.
    now = datetime.now(timezone.utc).replace(tzinfo=None)
    if (profile.get("UUID", "").upper() != args.profile
            or profile.get("TeamIdentifier") != [args.team]
            or certificate not in profile.get("DeveloperCertificates", [])
            or profile.get("ExpirationDate", datetime.min) <= now
            or bool(profile.get("ProvisionedDevices")) != (args.method == "release-testing")
            or profile.get("ProvisionsAllDevices")):
        raise SystemExit("描述文件、证书、有效期或分发方式不符")


def verify(args, ipa, work):
    unpacked = work / "unpacked"
    subprocess.run(["ditto", "-x", "-k", ipa, unpacked], check=True)
    app, = (unpacked / "Payload").glob("*.app")
    subprocess.run(["codesign", "--verify", "--deep", "--strict", app], check=True)
    rights = plistlib.loads(subprocess.check_output(["codesign", "-d", "--xml", "--entitlements", "-", app]))
    verify_metadata(args, plistlib.loads((app / "Info.plist").read_bytes()), rights)
    subprocess.run(["codesign", "-d", "--extract-certificates", app], cwd=work, check=True)
    # Match Xcode's identity selector, not a content-integrity checksum.
    certificate = (work / "codesign0").read_bytes()
    if hashlib.sha1(certificate).hexdigest().upper() != args.certificate:
        raise SystemExit("分发证书指纹不符")
    profile = plistlib.loads(subprocess.check_output(
        ["security", "cms", "-D", "-i", app / "embedded.mobileprovision"]))
    verify_profile(args, profile, certificate)


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--method", choices=["release-testing", "app-store-connect"], required=True)
    parser.add_argument("--team", required=True)
    parser.add_argument("--bundle", required=True)
    parser.add_argument("--profile", required=True, type=str.upper, help="已安装的分发描述文件 UUID")
    parser.add_argument("--certificate", required=True, type=str.upper, help="分发证书 SHA-1 指纹，40 位十六进制")
    parser.add_argument("--version", required=True, type=lambda value: value.removeprefix("v"),
                        help="应用版本号，可直接传入发布标签，如 v2.18.0")
    parser.add_argument("--build", required=True)
    parser.add_argument("--export-to", type=Path, help="显式执行本地签名并导出到新目录")
    args = parser.parse_args()
    plan = plistlib.dumps(options(args))
    if args.export_to is None:
        print(plan.decode())
        return

    dest = args.export_to.resolve()
    if dest.exists():
        raise SystemExit("导出目录已存在，请指定新目录")
    project = Path(__file__).resolve().with_name("HopAxis.xcodeproj")
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp)
        archive = work / "HopAxis.xcarchive"
        config = work / "ExportOptions.plist"
        config.write_bytes(plan)
        subprocess.run(["xcodebuild", "-project", project, "-scheme", "HopAxis", "-configuration",
                        "Release", "-destination", "generic/platform=iOS", "-archivePath", archive,
                        "-derivedDataPath", work / "build", "CODE_SIGN_STYLE=Manual",
                        "CODE_SIGN_IDENTITY=" + args.certificate, "DEVELOPMENT_TEAM=" + args.team,
                        "PROVISIONING_PROFILE=" + args.profile, "PRODUCT_BUNDLE_IDENTIFIER=" + args.bundle,
                        "MARKETING_VERSION=" + args.version, "CURRENT_PROJECT_VERSION=" + args.build,
                        "archive"], check=True)
        subprocess.run(["xcodebuild", "-exportArchive", "-archivePath", archive,
                        "-exportOptionsPlist", config, "-exportPath", work / "export"], check=True)
        ipa, = (work / "export").glob("*.ipa")
        verify(args, ipa, work)
        dest.mkdir(parents=True, mode=0o700)
        shutil.copy2(ipa, dest)
        shutil.copy2(config, dest)
        shutil.copytree(archive, dest / archive.name, symlinks=True)
        (dest / "SHA256SUMS").write_text(hashlib.sha256(ipa.read_bytes()).hexdigest() + "  " + ipa.name + "\n")
        print("已验签并导出至", dest)


if __name__ == "__main__":
    main()

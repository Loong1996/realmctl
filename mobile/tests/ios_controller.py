#!/usr/bin/env python3
"""A/B test real panel TLS with one freshly created iOS simulator.

No external device or address argument is accepted. Both the certificate and
its signing authority exist only in the fixture directory and the disposable
simulator. Never install a CA on macOS or in an existing simulator.
"""
import argparse
import os
from pathlib import Path
import platform
import plistlib
import re
import secrets
import subprocess
import tempfile
import time
import uuid

IOS = Path(__file__).resolve().parents[1] / "ios"


def run(*args, timeout=120, **kwargs):
    return subprocess.run(args, check=True, timeout=timeout, text=True, **kwargs)


def sim(*args, **kwargs):
    return run("xcrun", "simctl", *args, **kwargs)


def compile_check(root, bundle):
    app = root / "ControllerCheck.app"
    app.mkdir()
    (app / "portal-summary.js").write_bytes((IOS.parent / "portal-summary.js").read_bytes())
    info = plistlib.loads((IOS / "Info.plist").read_bytes())
    info.update(CFBundleIdentifier=bundle, CFBundleExecutable="Check", CFBundleName="Check",
                CFBundleVersion="1", CFBundleShortVersionString="2.18.1")
    scenes = info["UIApplicationSceneManifest"]["UISceneConfigurations"]
    scenes["UIWindowSceneSessionRoleApplication"][0]["UISceneDelegateClassName"] = "Check.ControllerCheck"
    (app / "Info.plist").write_bytes(plistlib.dumps(info))
    sdk = run("xcrun", "--sdk", "iphonesimulator", "--show-sdk-path", capture_output=True).stdout.strip()
    run("xcrun", "--sdk", "iphonesimulator", "swiftc", "-sdk", sdk,
        "-target", platform.machine() + "-apple-ios15.4-simulator", "-module-name", "Check",
        "-module-cache-path", root / "modules", IOS / "App.swift", IOS / "Controller.swift",
        IOS / "Mobile.swift", Path(__file__).with_suffix(".swift"), "-o", app / "Check")
    return app


def exercise(root, binary, device, app, bundle, portal):
    password = secrets.token_urlsafe(24)
    work = root / "data"
    log = root / "controller.log"
    with log.open("w") as stream:
        flags = ["--profile", "full"] if portal else []
        ctl = subprocess.Popen([binary, "controller", "--listen", "127.0.0.1:0", "--data", work, *flags],
                               env=dict(PATH="/usr/bin:/bin", HOME=str(root), TMPDIR=str(root),
                                        HOPAXIS_ADMIN_PASSWORD=password, GOMAXPROCS="2"),
                               cwd=root, stdout=stream, stderr=stream)
    try:
        for _ in range(120):
            found = re.search(r"Controller (https://127\.0\.0\.1:[0-9]+) ", log.read_text())
            if found:
                break
            if ctl.poll() is not None:
                raise RuntimeError("Temporary controller exited")
            time.sleep(0.1)
        else:
            raise TimeoutError("Temporary controller not ready")
        origin = found[1]
        sim("install", device, app)
        for mode in ("untrusted", "trusted"):
            env = dict(os.environ, SIMCTL_CHILD_HOPAXIS_TEST_MODE=mode, SIMCTL_CHILD_HOPAXIS_TEST_ORIGIN=origin)
            if mode == "trusted":
                run("openssl", "x509", "-in", work / "controller-ca.pem", "-outform", "DER", "-out", root / "local.cer")
                sim("keychain", device, "add-root-cert", root / "local.cer")
                env["SIMCTL_CHILD_HOPAXIS_TEST_PASSWORD"] = password
                if portal:
                    env["SIMCTL_CHILD_HOPAXIS_CUSTOMER_PASSWORD"] = secrets.token_urlsafe(24)
            result = sim("launch", "--console", "--terminate-running-process", device, bundle, env=env,
                         timeout=85, stdout=subprocess.PIPE)
            if "PASS " + mode + ":" not in result.stdout:
                messages = [s for s in result.stdout.splitlines() if s.startswith(
                    ("Unexpected ", "Missing ", "Session ", "Invalid ", "Timed out", "Page failure",
                     "Rejected ", "Untrusted ", "Persistent "))]
                details = "; ".join(messages)
                for line in log.read_text().splitlines():
                    if "TLS handshake error" in line:
                        print("Controller TLS:", line.split("TLS handshake error")[-1], flush=True)
                raise RuntimeError("Missing " + mode + " result: " + details)
            print(result.stdout.strip(), flush=True)
            if ctl.poll() is not None:
                raise RuntimeError("Temporary controller exited")
    finally:
        ctl.terminate()
        try:
            ctl.wait(timeout=12)
        except subprocess.TimeoutExpired:
            ctl.kill()
            ctl.wait(timeout=5)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--runtime", choices=["17-4", "27-2"], required=True)
    parser.add_argument("--portal", action="store_true", help="also switch to an isolated temporary customer")
    args = parser.parse_args()
    os.umask(0o077)
    binary = args.binary.resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix="hopaxis-sim-") as temp:
        root = Path(temp).resolve()
        bundle = "io.hopaxis.test.tls." + uuid.uuid4().hex
        app = compile_check(root, bundle)
        hw = "15" if args.runtime == "17-4" else "16"
        raw = sim("create", "HopAxis-TLS-" + uuid.uuid4().hex[:10],
                  "com.apple.CoreSimulator.SimDeviceType.iPhone-" + hw,
                  "com.apple.CoreSimulator.SimRuntime.iOS-" + args.runtime, capture_output=True)
        device = str(uuid.UUID(raw.stdout.strip())).upper()
        print("Created temporary simulator", args.runtime, device, flush=True)
        try:
            sim("bootstatus", device, "-b", stdout=subprocess.DEVNULL, timeout=240)
            exercise(root, binary, device, app, bundle, args.portal)
        finally:
            try:
                sim("shutdown", device, timeout=90)
            finally:
                sim("delete", device)
                print("Deleted temporary simulator", device, flush=True)


if __name__ == "__main__":
    main()

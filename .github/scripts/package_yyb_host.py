"""Build a native Mac launcher with the same verification run's Windows Host."""

from pathlib import Path
import hashlib
import json
import os
import plistlib
import shutil
import subprocess
import xml.etree.ElementTree as ET
import zipfile

ROOT = Path(__file__).resolve().parents[2]
INPUT = ROOT / "build/verified-host"
OUTPUT = ROOT / "build/verified-yyb-host"
manifest = ET.parse(ROOT / "viewer/assets/windows.manifest")
VERSION = manifest.find("{urn:schemas-microsoft-com:asm.v1}assemblyIdentity").attrib["version"].removesuffix(".0")
commit = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
report = json.loads((INPUT / "verification-host-Windows.json").read_text())
host_zip = INPUT / "release.zip"
if report["commit"] != commit or hashlib.sha256(host_zip.read_bytes()).hexdigest() != report["sha256"][host_zip.name]:
    raise RuntimeError("Host artifact does not match the verified commit or checksum")

staging = ROOT / "build/yyb-host-staging"
if staging.exists():
    shutil.rmtree(staging)
contents = staging / "CS2 YYB Host.app/Contents"
(contents / "MacOS").mkdir(parents=True)
(contents / "Resources/host").mkdir(parents=True)
executable = contents / "MacOS/cs2-yyb-host"
subprocess.run([
    "swiftc", "-O", "-target", "arm64-apple-macos13.0",
    str(ROOT / "host/macos/Launcher.swift"),
    str(ROOT / "host/macos/SetupAssistant.swift"),
    str(ROOT / "host/macos/main.swift"),
    "-o", str(executable)
], check=True)
subprocess.run([str(executable), "--launcher-self-test"], check=True)
with zipfile.ZipFile(host_zip) as archive:
    for name in ["cs2-external-esp.exe", "scripts/themes.sl", "LICENSE"]:
        destination = contents / "Resources/host" / name
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_bytes(archive.read(name))
shutil.copy2(ROOT / "host/default-config.json", contents / "Resources/host/default-config.json")
json.loads((ROOT / "host/default-config.json").read_text())
plist = {
    "CFBundleIdentifier": "local.research.cs2-yyb-host",
    "CFBundleName": "CS2 YYB Host",
    "CFBundleDisplayName": "CS2 应用宝 Host",
    "CFBundleExecutable": executable.name,
    "CFBundlePackageType": "APPL",
    "CFBundleShortVersionString": VERSION,
    "CFBundleVersion": os.environ.get("GITHUB_RUN_NUMBER", "1"),
    "CFBundleIconFile": "AppIcon.icns",
    "LSMinimumSystemVersion": "13.0",
    "LSUIElement": True,
    "NSHighResolutionCapable": True,
}
(contents / "Info.plist").write_bytes(plistlib.dumps(plist))
icon = ROOT / "host/assets/AppIcon.icns"
if not icon.exists():
    icon = ROOT / "viewer/assets/AppIcon.icns"
shutil.copy2(icon, contents / "Resources/AppIcon.icns")
shutil.copy2(ROOT / "host/README.md", staging / "使用说明.md")
shutil.copy2(ROOT / "LICENSE", staging / "LICENSE.txt")
(staging / "Applications").symlink_to("/Applications", target_is_directory=True)
subprocess.run(["codesign", "--force", "--sign", "-", str(contents.parent)], check=True)
subprocess.run(["codesign", "--verify", "--deep", "--strict", str(contents.parent)], check=True)
OUTPUT.mkdir(parents=True, exist_ok=True)
package = OUTPUT / f"CS2-YYB-Host-arm64-{VERSION}.dmg"
subprocess.run(["hdiutil", "create", "-volname", f"CS2 YYB Host {VERSION}", "-srcfolder", str(staging),
                "-format", "UDZO", "-ov", str(package)], check=True)
subprocess.run(["hdiutil", "verify", str(package)], check=True)
package_root = ROOT / "build/yyb-host-pkg-root"
if package_root.exists():
    shutil.rmtree(package_root)
package_root.mkdir(parents=True)
shutil.copytree(staging / "CS2 YYB Host.app", package_root / "CS2 YYB Host.app", symlinks=True)
installer = OUTPUT / f"CS2-YYB-Host-arm64-{VERSION}.pkg"
subprocess.run([
    "pkgbuild", "--root", str(package_root),
    "--identifier", "local.research.cs2-yyb-host",
    "--version", VERSION,
    "--install-location", "/Applications",
    str(installer)
], check=True)
checksums = {
    package.name: hashlib.sha256(package.read_bytes()).hexdigest(),
    installer.name: hashlib.sha256(installer.read_bytes()).hexdigest(),
}
report = {
    "version": VERSION,
    "commit": commit,
    "run_id": os.environ.get("GITHUB_RUN_ID"),
    "tests": report["tests"] + [
        "Swift arm64 build",
        "Launcher runtime parser self-test",
        "Overlay damage regression test",
        "Default profile schema validation",
        "Ad-hoc signature, DMG verification and PKG build",
    ],
    "remaining_validation": [
        "One-click setup assistant with live Tencent YYB/Steam/CS2",
        "Native Right Shift and Command+P in Tencent YYB",
        "In-game flicker and fullscreen transitions",
    ],
    "signing": "ad-hoc, not notarized",
    "sha256": checksums,
}
(OUTPUT / "verification-yyb-host-Darwin.json").write_text(json.dumps(report, indent=2) + "\n")
(OUTPUT / "SHA256SUMS-yyb-host-Darwin.txt").write_text(
    "".join(f"{digest}  {name}\n" for name, digest in checksums.items()))

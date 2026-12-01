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
viewer_input = ROOT / "build/verified-viewer-Darwin"
viewer_report = json.loads((viewer_input / "verification-Darwin.json").read_text())
viewer_name = f"CS2-Remote-Viewer-GeForceNOW-arm64-{VERSION}.dmg"
viewer_image = viewer_input / viewer_name
if viewer_report["commit"] != commit or hashlib.sha256(viewer_image.read_bytes()).hexdigest() != viewer_report["sha256"][viewer_name]:
    raise RuntimeError("Mac Viewer artifact does not match the verified commit or checksum")

staging = ROOT / "build/yyb-host-staging"
if staging.exists():
    shutil.rmtree(staging)
contents = staging / "CS2 YYB Host.app/Contents"
(contents / "MacOS").mkdir(parents=True)
(contents / "Resources/host").mkdir(parents=True)
mount_info = plistlib.loads(subprocess.check_output(["hdiutil", "attach", "-readonly", "-nobrowse", "-plist", str(viewer_image)]))
mounts = [Path(entity["mount-point"]) for entity in mount_info["system-entities"] if "mount-point" in entity]
try:
    shutil.copytree(mounts[0] / "CS2 Remote Viewer.app", contents / "Resources/CS2 Remote Viewer.app", symlinks=True)
finally:
    for mount in mounts:
        subprocess.run(["hdiutil", "detach", str(mount)], check=True)
executable = contents / "MacOS/cs2-yyb-host"
subprocess.run(["swiftc", "-O", "-target", "arm64-apple-macos13.0", str(ROOT / "host/macos/Launcher.swift"),
                "-o", str(executable)], check=True)
subprocess.run([str(executable), "--launcher-self-test"], check=True)
with zipfile.ZipFile(host_zip) as archive:
    for name in ["cs2-external-esp.exe", "scripts/themes.sl", "LICENSE"]:
        destination = contents / "Resources/host" / name
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_bytes(archive.read(name))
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
shutil.copy2(ROOT / "viewer/assets/AppIcon.icns", contents / "Resources/AppIcon.icns")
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
checksums = {package.name: hashlib.sha256(package.read_bytes()).hexdigest()}
report = {
    "version": VERSION,
    "commit": commit,
    "run_id": os.environ.get("GITHUB_RUN_ID"),
    "tests": report["tests"] + ["Swift arm64 build", "Launcher runtime parser self-test", "Ad-hoc signature and DMG verification"],
    "remaining_validation": ["Tencent YYB Wine game data and overlay runtime"],
    "signing": "ad-hoc, not notarized",
    "sha256": checksums,
}
(OUTPUT / "verification-yyb-host-Darwin.json").write_text(json.dumps(report, indent=2) + "\n")
(OUTPUT / "SHA256SUMS-yyb-host-Darwin.txt").write_text(
    "".join(f"{digest}  {name}\n" for name, digest in checksums.items()))

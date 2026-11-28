#!/usr/bin/env bash
# Reproducible standalone .app builder for CS2 Virtual HID Mouse Lab (macOS 15+ CoreHID).
#
# Default build (ad-hoc signed, launches cleanly without unprovisioned AMFI crash):
#   ./macos-vhid-mouse/build.sh
#
# Provisioned Virtual HID build (once Apple approves com.apple.developer.hid.virtual.device):
#   SIGN_IDENTITY="Apple Development: <Your Name> (<TeamID>)" \
#   PROVISIONING_PROFILE="/path/to/VirtualHID.mobileprovision" \
#   ./macos-vhid-mouse/build.sh

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

OUTPUT_DIR="${OUTPUT_DIR:-$ROOT_DIR/build/macos-vhid-mouse}"
APP_NAME="${APP_NAME:-CS2 Virtual HID Mouse Lab}"
EXECUTABLE_NAME="${EXECUTABLE_NAME:-cs2-vhid-mouse-lab}"
VERSION="${VERSION:-0.1.0}"
BUILD_NUMBER="${BUILD_NUMBER:-1}"
SIGN_IDENTITY="${SIGN_IDENTITY:--}"
PROVISIONING_PROFILE="${PROVISIONING_PROFILE:-}"
SKIP_SELF_TEST="${SKIP_SELF_TEST:-0}"
HARDENED_RUNTIME="${HARDENED_RUNTIME:-0}"

ARCH="${ARCH:-$(uname -m)}"
TARGET_TRIPLE="${ARCH}-apple-macos15.0"

APP_BUNDLE="$OUTPUT_DIR/${APP_NAME}.app"
CONTENTS_DIR="$APP_BUNDLE/Contents"
MACOS_DIR="$CONTENTS_DIR/MacOS"
RESOURCES_DIR="$CONTENTS_DIR/Resources"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

ENTITLEMENTS_FILE="$SCRIPT_DIR/Config/Base.entitlements"
EFFECTIVE_BUNDLE_ID="${BUNDLE_ID:-local.research.cs2-virtual-hid-mouse-lab}"

if [[ -n "$PROVISIONING_PROFILE" ]]; then
    if [[ ! -f "$PROVISIONING_PROFILE" ]]; then
        echo "错误: 找不到指定的 PROVISIONING_PROFILE 文件: $PROVISIONING_PROFILE" >&2
        exit 1
    fi
    if [[ "$SIGN_IDENTITY" == "-" ]]; then
        echo "错误: 使用 PROVISIONING_PROFILE 时必须通过 SIGN_IDENTITY 指定匹配的 Apple 签名证书（不能为 '-'）。" >&2
        exit 1
    fi

    DECODED_PROFILE="$TMP_DIR/decoded_profile.plist"
    security cms -D -i "$PROVISIONING_PROFILE" > "$DECODED_PROFILE"

    PROFILE_INFO="$(python3 - "$DECODED_PROFILE" "${BUNDLE_ID:-}" "$TMP_DIR/Resolved.entitlements" <<'PY'
import plistlib
import sys
from pathlib import Path

profile_path = Path(sys.argv[1])
override_bundle_id = sys.argv[2]
resolved_ent_path = Path(sys.argv[3])

profile = plistlib.loads(profile_path.read_bytes())
ent = profile.get("Entitlements", {})
if ent.get("com.apple.developer.hid.virtual.device") is not True:
    sys.stderr.write(
        "错误: 该 Provisioning Profile 未包含 com.apple.developer.hid.virtual.device = true 授权。\n"
        "请先由 Apple 开通该受限 Entitlement 并在 Developer Portal 重新生成描述文件。\n"
    )
    sys.exit(1)

team_ids = profile.get("TeamIdentifier") or []
team_id = ent.get("com.apple.developer.team-identifier") or (team_ids[0] if team_ids else "")
app_id = ent.get("com.apple.application-identifier") or ent.get("application-identifier") or ""

derived_bundle_id = override_bundle_id
if not derived_bundle_id and app_id:
    prefix = f"{team_id}." if team_id else ""
    if prefix and app_id.startswith(prefix):
        suffix = app_id[len(prefix):]
        if suffix and suffix != "*":
            derived_bundle_id = suffix

if not derived_bundle_id:
    derived_bundle_id = "local.research.cs2-virtual-hid-mouse-lab"

signing_entitlements = {
    "com.apple.developer.hid.virtual.device": True,
}
if team_id:
    signing_entitlements["com.apple.developer.team-identifier"] = team_id
    signing_entitlements["com.apple.application-identifier"] = f"{team_id}.{derived_bundle_id}"
if ent.get("get-task-allow") is True:
    signing_entitlements["com.apple.security.get-task-allow"] = True

resolved_ent_path.write_bytes(plistlib.dumps(signing_entitlements))
print(derived_bundle_id)
PY
)"
    EFFECTIVE_BUNDLE_ID="$PROFILE_INFO"
    ENTITLEMENTS_FILE="$TMP_DIR/Resolved.entitlements"
fi

rm -rf "$APP_BUNDLE"
mkdir -p "$MACOS_DIR" "$RESOURCES_DIR"

echo "== 编译 Swift 源码 (target: $TARGET_TRIPLE) =="
SWIFT_SOURCES=("$SCRIPT_DIR"/Sources/*.swift)
swiftc \
    -swift-version 6 \
    -warnings-as-errors \
    -O \
    -target "$TARGET_TRIPLE" \
    "${SWIFT_SOURCES[@]}" \
    -o "$MACOS_DIR/$EXECUTABLE_NAME"

if [[ -f "$ROOT_DIR/viewer/assets/AppIcon.icns" ]]; then
    cp "$ROOT_DIR/viewer/assets/AppIcon.icns" "$RESOURCES_DIR/AppIcon.icns"
    HAS_ICON="1"
else
    HAS_ICON="0"
fi

python3 - "$CONTENTS_DIR/Info.plist" "$EFFECTIVE_BUNDLE_ID" "$APP_NAME" "$EXECUTABLE_NAME" "$VERSION" "$BUILD_NUMBER" "$HAS_ICON" <<'PY'
import plistlib
import sys
from pathlib import Path

plist_path = Path(sys.argv[1])
bundle_id, app_name, exec_name, version, build_num, has_icon = sys.argv[2:8]

info = {
    "CFBundleIdentifier": bundle_id,
    "CFBundleName": app_name,
    "CFBundleDisplayName": app_name,
    "CFBundleExecutable": exec_name,
    "CFBundlePackageType": "APPL",
    "CFBundleShortVersionString": version,
    "CFBundleVersion": build_num,
    "LSMinimumSystemVersion": "15.0",
    "NSHighResolutionCapable": True,
    "NSPrincipalClass": "NSApplication",
}
if has_icon == "1":
    info["CFBundleIconFile"] = "AppIcon.icns"

plist_path.write_bytes(plistlib.dumps(info))
PY

if [[ -n "$PROVISIONING_PROFILE" ]]; then
    cp "$PROVISIONING_PROFILE" "$CONTENTS_DIR/embedded.provisionprofile"
fi

echo "== 代码签名 (identity: $SIGN_IDENTITY) =="
CODESIGN_ARGS=(--force --entitlements "$ENTITLEMENTS_FILE" --sign "$SIGN_IDENTITY")
if [[ "$HARDENED_RUNTIME" == "1" || "$SIGN_IDENTITY" == Developer\ ID\ Application* ]]; then
    CODESIGN_ARGS+=(--options runtime)
fi
codesign "${CODESIGN_ARGS[@]}" "$APP_BUNDLE"
codesign --verify --deep --strict "$APP_BUNDLE"

if [[ "$SKIP_SELF_TEST" != "1" ]]; then
    echo "== 运行无输入自测 (--self-test) =="
    "$MACOS_DIR/$EXECUTABLE_NAME" --self-test
fi

echo "== 构建完成 =="
echo "应用包路径: $APP_BUNDLE"
echo "Bundle ID:  $EFFECTIVE_BUNDLE_ID"

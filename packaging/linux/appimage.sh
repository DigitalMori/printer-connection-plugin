#!/usr/bin/env bash
# Builds the bridge AppImage into dist/: packaging/linux/appimage.sh <amd64|arm64> <version> <binary>
# Needs appimagetool (x86_64 host) in $APPIMAGETOOL; it picks the AppImage runtime matching the
# target architecture from the binaries in the AppDir.
set -euo pipefail
cd "$(dirname "$0")/../.."
arch="${1:?usage: appimage.sh <amd64|arm64> <version> <binary>}"
version="${2:?version}"
binary="${3:?binary}"
tool="${APPIMAGETOOL:?set APPIMAGETOOL to the appimagetool executable}"
case "$arch" in
  amd64) target=x86_64 ;;
  arm64) target=aarch64 ;;
  *) echo "unknown arch $arch" >&2; exit 1 ;;
esac
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

appdir="$work/AppDir"
install -Dm755 "$binary" "$appdir/usr/bin/zenshop-printbridge"
install -Dm644 packaging/linux/zenshop-printbridge.desktop "$appdir/usr/share/applications/zenshop-printbridge.desktop"
install -Dm644 bridge/assets/icon.png "$appdir/usr/share/icons/hicolor/512x512/apps/zenshop-printbridge.png"
cp packaging/linux/zenshop-printbridge.desktop "$appdir/"
cp bridge/assets/icon.png "$appdir/zenshop-printbridge.png"
ln -s usr/bin/zenshop-printbridge "$appdir/AppRun"

mkdir -p dist
out="dist/ZenShopPrintBridge-$version-linux-$target.AppImage"
# Extract-and-run: no FUSE needed on CI runners.
ARCH="$target" APPIMAGE_EXTRACT_AND_RUN=1 "$tool" --no-appstream "$appdir" "$out"
echo "built $out"

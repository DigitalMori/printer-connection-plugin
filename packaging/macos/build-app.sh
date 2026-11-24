#!/usr/bin/env bash
# Builds "ZenShop Print Bridge.app" (universal: Apple Silicon + Intel) and its .dmg into dist/.
# Runs on macOS only: the status bar icon needs cgo (Cocoa). Usage: packaging/macos/build-app.sh 1.2.0
set -euo pipefail
cd "$(dirname "$0")/../.."
version="${1:?usage: build-app.sh <version>}"
out="$PWD/dist"
app="$out/ZenShop Print Bridge.app"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$out"
rm -rf "$app"

for arch in arm64 amd64; do
  clang_arch="$arch"; [ "$arch" = amd64 ] && clang_arch=x86_64
  (cd bridge && CGO_ENABLED=1 GOOS=darwin GOARCH="$arch" CC="clang -arch $clang_arch" CXX="clang++ -arch $clang_arch" \
    CGO_CFLAGS="-mmacosx-version-min=11.0" CGO_CXXFLAGS="-mmacosx-version-min=11.0" CGO_LDFLAGS="-mmacosx-version-min=11.0" \
    go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$work/printbridge-$arch" .)
done

mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
lipo -create -output "$app/Contents/MacOS/printbridge" "$work/printbridge-arm64" "$work/printbridge-amd64"
sed "s/@VERSION@/$version/g" packaging/macos/Info.plist > "$app/Contents/Info.plist"

iconset="$work/icon.iconset"
mkdir -p "$iconset"
for size in 16 32 128 256; do
  sips -z "$size" "$size" bridge/assets/icon.png --out "$iconset/icon_${size}x${size}.png" >/dev/null
  double=$((size * 2))
  sips -z "$double" "$double" bridge/assets/icon.png --out "$iconset/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$iconset" -o "$app/Contents/Resources/icon.icns"

# Ad-hoc signature (no Apple Developer certificate yet): required to run on Apple Silicon.
codesign --force --deep --sign - "$app"

stage="$work/dmg"
mkdir -p "$stage"
cp -R "$app" "$stage/"
ln -s /Applications "$stage/Applications"
dmg="$out/ZenShopPrintBridge-$version-macos-universal.dmg"
rm -f "$dmg"
hdiutil create -volname "ZenShop Print Bridge" -srcfolder "$stage" -ov -format UDZO "$dmg" >/dev/null
rm -rf "$app"
echo "built $dmg"

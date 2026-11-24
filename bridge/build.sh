#!/usr/bin/env bash
# Local build of the bridge binaries for Linux and Windows (x86_64 and ARM64) into ../dist/.
# The macOS app and all the installers are built by the release workflow (.github/workflows/release.yml):
# the macOS status bar icon needs cgo, so it is built on a macOS runner (packaging/macos/build-app.sh).
set -euo pipefail
cd "$(dirname "$0")"
version="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
out=../dist
mkdir -p "$out"
for target in linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  os="${target%/*}"; arch="${target#*/}"
  ext=""; ldflags="-s -w -X main.version=${version}"
  # Windows: GUI subsystem, so no console window opens next to the tray icon.
  [ "$os" = windows ] && ext=".exe" && ldflags="$ldflags -H=windowsgui"
  name="printbridge-${os}-${arch}${ext}"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "$ldflags" -o "$out/$name" .
  echo "built $out/$name"
done

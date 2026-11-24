#!/usr/bin/env bash
# Local build of the bridge into ../dist/:
#   - Windows x86_64 and ARM64 (pure Go, cross-compiled);
#   - Linux for this machine's architecture (needs gcc, GTK 3 and WebKitGTK 4.1 development files).
# The release builds (Linux in an Ubuntu 22.04 container, macOS on a Mac, all installers) are done by
# .github/workflows/release.yml: see packaging/.
set -euo pipefail
cd "$(dirname "$0")"
version="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
out=../dist
mkdir -p "$out"
for arch in amd64 arm64; do
  # Windows: GUI subsystem, so no console window opens next to the tray icon.
  CGO_ENABLED=0 GOOS=windows GOARCH="$arch" go build -trimpath \
    -ldflags "-s -w -H=windowsgui -X main.version=${version}" -o "$out/printbridge-windows-${arch}.exe" .
  echo "built $out/printbridge-windows-${arch}.exe"
done
arch="$(go env GOARCH)"
CGO_ENABLED=1 go build -trimpath -ldflags "-s -w -X main.version=${version}" -o "$out/printbridge-linux-${arch}" .
echo "built $out/printbridge-linux-${arch}"

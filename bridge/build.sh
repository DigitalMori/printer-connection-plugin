#!/usr/bin/env bash
# Builds the bridge for Linux, macOS and Windows on x86_64 and ARM64 into ../dist/.
set -euo pipefail
cd "$(dirname "$0")"
version="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
out=../dist
rm -rf "$out"; mkdir -p "$out"
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os="${target%/*}"; arch="${target#*/}"
  ext=""; [ "$os" = windows ] && ext=".exe"
  name="printbridge-${os}-${arch}${ext}"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "-s -w -X main.version=${version}" -o "$out/$name" .
  echo "built $out/$name"
done
cp service/* "$out/"
(cd "$out" && sha256sum printbridge-* > SHA256SUMS)

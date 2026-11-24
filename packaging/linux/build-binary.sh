#!/usr/bin/env bash
# Builds the Linux bridge into dist/printbridge-linux-<arch>: packaging/linux/build-binary.sh <amd64|arm64> <version>
# The settings window uses GTK 3 + WebKitGTK 4.1 (cgo), so the build runs in an Ubuntu 22.04 container:
# the binary then needs glibc >= 2.35 and runs on any current distribution. arm64 runs emulated (QEMU).
set -euo pipefail
cd "$(dirname "$0")/../.."
arch="${1:?usage: build-binary.sh <amd64|arm64> <version>}"
version="${2:?version}"
gover="$(sed -n 's/^go \([0-9.]*\)$/\1/p' bridge/go.mod)"
mkdir -p dist
docker run --rm --platform "linux/$arch" -v "$PWD:/src" -w /src/bridge \
  -e VERSION="$version" -e GOVER="$gover" -e ARCH="$arch" -e OWNER="$(id -u):$(id -g)" \
  ubuntu:22.04 bash -euo pipefail -c '
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -qq
    apt-get install -y -qq --no-install-recommends ca-certificates curl gcc g++ libc6-dev pkg-config \
      libgtk-3-dev libwebkit2gtk-4.1-dev >/dev/null
    curl -fsSL "https://go.dev/dl/go${GOVER}.linux-${ARCH}.tar.gz" | tar -C /usr/local -xz
    export PATH="/usr/local/go/bin:$PATH" GOFLAGS=-buildvcs=false
    out="../dist/printbridge-linux-${ARCH}"
    CGO_ENABLED=1 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o "$out" .
    chown "$OWNER" "$out"
  '
echo "built dist/printbridge-linux-$arch"

#!/usr/bin/env bash
# Builds the Linux bridge into dist/printbridge-linux-<arch>: packaging/linux/build-binary.sh <amd64|arm64> <version>
# The settings window uses GTK 3 + WebKitGTK 4.1 (cgo), so the build runs in an Ubuntu 22.04 container:
# the binary then needs glibc >= 2.35 and runs on any current distribution. arm64 runs emulated (QEMU).
set -euo pipefail
cd "$(dirname "$0")/../.."
arch="${1:?usage: build-binary.sh <amd64|arm64> <version>}"
version="${2:?version}"
gover="$(sed -n 's/^go \([0-9.]*\)$/\1/p' bridge/go.mod)"
case "${gover}:${arch}" in
  1.26.0:amd64) go_sha256="aac1b08a0fb0c4e0a7c1555beb7b59180b05dfc5a3d62e40e9de90cd42f88235" ;;
  1.26.0:arm64) go_sha256="bd03b743eb6eb4193ea3c3fd3956546bf0e3ca5b7076c8226334afe6b75704cd" ;;
  *)
    echo "error: no pinned SHA-256 for Go ${gover} (${arch}) in packaging/linux/build-binary.sh" >&2
    exit 1
    ;;
esac
mkdir -p dist
docker run --rm --platform "linux/$arch" -v "$PWD:/src" -w /src/bridge \
  -e VERSION="$version" -e GOVER="$gover" -e GO_SHA256="$go_sha256" -e ARCH="$arch" -e OWNER="$(id -u):$(id -g)" \
  ubuntu:22.04 bash -euo pipefail -c '
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -qq
    apt-get install -y -qq --no-install-recommends ca-certificates curl gcc g++ libc6-dev pkg-config \
      libgtk-3-dev libwebkit2gtk-4.1-dev >/dev/null
    tarball="/tmp/go${GOVER}.linux-${ARCH}.tar.gz"
    curl -fsSL -o "$tarball" "https://go.dev/dl/go${GOVER}.linux-${ARCH}.tar.gz"
    printf "%s  %s\n" "$GO_SHA256" "$tarball" | sha256sum -c -
    tar -C /usr/local -xzf "$tarball"
    rm -f "$tarball"
    export PATH="/usr/local/go/bin:$PATH" GOFLAGS=-buildvcs=false
    out="../dist/printbridge-linux-${ARCH}"
    CGO_ENABLED=1 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o "$out" .
    chown "$OWNER" "$out"
  '
echo "built dist/printbridge-linux-$arch"

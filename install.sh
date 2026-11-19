#!/usr/bin/env bash
# Copies the plugin into a ZenShop checkout: ./install.sh /path/to/ZenShop
# (copy, not symlink: the ZenShop plugin loader rejects folders that resolve outside app/plugins)
set -euo pipefail
target="${1:?usage: install.sh /path/to/ZenShop}/app/plugins/label_printer"
here="$(cd "$(dirname "$0")" && pwd)"
rm -rf "$target"
mkdir -p "$target"
cp -r "$here/label_printer/." "$target/"
find "$target" -name __pycache__ -prune -exec rm -rf {} +
echo "Installed to $target - restart ZenShop."

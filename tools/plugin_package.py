#!/usr/bin/env python3
"""Sign and package the ZenShop plugin without a ZenShop checkout.

    python3 tools/plugin_package.py sign label_printer --key ~/plugin_signing_key.pem
    python3 tools/plugin_package.py pack label_printer dist/label_printer.zip

The signature MUST match ZenShop's `manage.py plugins sign` (PluginSignatureVerifier,
legacy format): Ed25519 over "<plugin_id>:<manifest digest>", where the digest is the SHA-256 of
the sorted "<relative path>:<sha256>" lines of every file except the signature and __pycache__.
"""

import argparse
import getpass
import hashlib
import os
import sys
import zipfile
from pathlib import Path

SIGNATURE_FILES = ("signature.json", "signature.sig")


def plugin_files(directory: Path):
    return [p for p in sorted(directory.rglob("*")) if p.is_file() and "__pycache__" not in p.parts]


def manifest_digest(directory: Path) -> str:
    entries = [
        f"{p.relative_to(directory).as_posix()}:{hashlib.sha256(p.read_bytes()).hexdigest()}"
        for p in plugin_files(directory)
        if p.name not in SIGNATURE_FILES
    ]
    return hashlib.sha256("\n".join(entries).encode("utf-8")).hexdigest()


def _load_private_key(key_path: Path, password_env: str | None):
    from cryptography.hazmat.primitives import serialization
    from cryptography.hazmat.primitives.asymmetric import ed25519

    pem = key_path.read_bytes()
    pwd_str = os.environ.get(password_env) if password_env else os.environ.get("PLUGIN_SIGNING_KEY_PASSWORD")
    pwd = pwd_str.encode("utf-8") if pwd_str is not None else None
    try:
        key = serialization.load_pem_private_key(pem, password=pwd)
    except TypeError:
        if pwd is None and sys.stdin.isatty():
            pwd = getpass.getpass("Passphrase for signing key: ").encode("utf-8")
            key = serialization.load_pem_private_key(pem, password=pwd)
        else:
            sys.exit("error: signing key is encrypted; set PLUGIN_SIGNING_KEY_PASSWORD or pass --password-env")
    if not isinstance(key, ed25519.Ed25519PrivateKey):
        sys.exit("error: the signing key must be an Ed25519 private key (PEM)")
    return key


def sign(directory: Path, key_path: Path, plugin_id: str, password_env: str | None = None) -> None:
    from cryptography.hazmat.primitives import serialization

    key = _load_private_key(key_path, password_env)
    data = f"{plugin_id.lower().strip()}:{manifest_digest(directory)}".encode("utf-8")
    (directory / "signature.sig").write_text(key.sign(data).hex(), encoding="utf-8")
    public_hex = key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw).hex()
    print(f"signed '{plugin_id}' (public key {public_hex})")


def pack(directory: Path, output: Path) -> None:
    if not (directory / "signature.sig").is_file():
        sys.exit("error: the plugin is not signed (run 'sign' first)")
    output.parent.mkdir(parents=True, exist_ok=True)
    base = directory.parent
    with zipfile.ZipFile(output, "w", zipfile.ZIP_DEFLATED) as z:
        for p in plugin_files(directory):  # entries are "<plugin_id>/...", as ZenShop expects
            z.write(p, p.relative_to(base).as_posix())
    print(f"packed {output}")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="command", required=True)
    s = sub.add_parser("sign", help="write <plugin>/signature.sig")
    s.add_argument("plugin_dir", type=Path)
    s.add_argument("--key", type=Path, required=True, help="Ed25519 private key (PEM)")
    s.add_argument("--password-env", help="env var holding the PEM passphrase (defaults to PLUGIN_SIGNING_KEY_PASSWORD)")
    s.add_argument("--plugin-id", help="defaults to the directory name")
    p = sub.add_parser("pack", help="zip a signed plugin")
    p.add_argument("plugin_dir", type=Path)
    p.add_argument("output", type=Path)
    args = parser.parse_args()

    directory = args.plugin_dir.resolve()
    if not directory.is_dir():
        sys.exit(f"error: {directory} is not a directory")
    if args.command == "sign":
        sign(directory, args.key, args.plugin_id or directory.name, args.password_env)
    else:
        pack(directory, args.output)


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Draws the print bridge icons (needs Pillow): python3 tools/make_icons.py

bridge/assets/icon.png           512 px app icon (installers, Linux menus, macOS .icns source)
bridge/assets/icon.ico           Windows tray/app icon (16-256 px)
bridge/assets/tray-template.png  macOS menu bar template (black on transparent, tinted by the OS)
"""
from pathlib import Path

from PIL import Image, ImageDraw

OUT = Path(__file__).resolve().parent.parent / "bridge" / "assets"
GREEN, WHITE, BLACK = (16, 185, 129, 255), (255, 255, 255, 255), (0, 0, 0, 255)


def printer(size: int, fg, bg=None) -> Image.Image:
    """A printer glyph: paper in, body, label coming out. Drawn at 4x and downscaled for smooth edges."""
    s = size * 4
    img = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    u = s / 32  # design grid: 32 x 32
    if bg:
        d.rounded_rectangle([0, 0, s - 1, s - 1], radius=7 * u, fill=bg)
    stroke = round(2.2 * u)
    d.rounded_rectangle([9 * u, 5 * u, 23 * u, 12 * u], radius=1.2 * u, outline=fg, width=stroke)       # paper in
    d.rounded_rectangle([5 * u, 11 * u, 27 * u, 22 * u], radius=2.5 * u, fill=fg)                       # body
    d.rectangle([9 * u, 18 * u, 23 * u, 27 * u], fill=bg or (0, 0, 0, 0))                                # slot
    d.rounded_rectangle([9 * u, 18 * u, 23 * u, 27 * u], radius=1.2 * u, outline=fg, width=stroke)      # label out
    for y in (21.5, 24):                                                                                 # barcode-ish lines
        d.line([12 * u, y * u, 20 * u, y * u], fill=fg, width=round(1.4 * u))
    d.ellipse([22 * u, 14 * u, 24.4 * u, 16.4 * u], fill=bg or (0, 0, 0, 0))                             # status led
    return img.resize((size, size), Image.LANCZOS)


def main() -> None:
    OUT.mkdir(parents=True, exist_ok=True)
    app = printer(512, WHITE, GREEN)
    app.save(OUT / "icon.png")
    app.save(OUT / "icon.ico", sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)])
    printer(44, BLACK).save(OUT / "tray-template.png")  # 22 pt @2x
    print(f"icons written to {OUT}")


if __name__ == "__main__":
    main()

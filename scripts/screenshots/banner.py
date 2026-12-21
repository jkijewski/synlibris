#!/usr/bin/env python3
"""Draws the README banner: icon, name, one line, and a shelf of demo covers.
Usage: banner.py COVERS_DIR ICON_PNG OUT_PNG"""
import sys
from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter, ImageFont

sys.path.insert(0, str(Path(__file__).parent))
from covers import font  # noqa: E402

W, H = 1600, 520
BOOKS = ["atlas", "glass1", "salt", "tram", "fox", "ferry", "rain", "pomorze"]


def main():
    covers, icon_path, out = Path(sys.argv[1]), Path(sys.argv[2]), Path(sys.argv[3])
    img = Image.new("RGB", (W, H), "#1f4e79")
    grad = Image.linear_gradient("L").rotate(90).resize((W, H))
    img.paste(Image.new("RGB", (W, H), "#12304a"), (0, 0), grad)
    d = ImageDraw.Draw(img, "RGBA")
    # a shelf of covers on the right
    x, base = 820, 430
    for i, key in enumerate(BOOKS):
        f = covers / f"{key}.jpg"
        if not f.exists():
            continue
        c = Image.open(f).convert("RGB")
        h = 300 if c.width < c.height else 210
        c = c.resize((round(c.width * h / c.height), h), Image.LANCZOS)
        shadow = Image.new("RGBA", (c.width + 30, c.height + 30), (0, 0, 0, 0))
        ImageDraw.Draw(shadow).rectangle((15, 15, c.width + 15, c.height + 15), fill=(0, 0, 0, 110))
        shadow = shadow.filter(ImageFilter.GaussianBlur(9))
        img.paste(shadow, (x - 8, base - c.height - 4), shadow)
        img.paste(c, (x, base - c.height))
        x += c.width + 14
        if x > W - 60:
            break
    d = ImageDraw.Draw(img, "RGBA")
    d.rectangle((790, base, W, base + 14), fill=(255, 255, 255, 60))
    # icon, name and line
    icon = Image.open(icon_path).convert("RGBA").resize((128, 128), Image.LANCZOS)
    img.paste(icon, (90, 110), icon)
    d.text((240, 112), "SynLibris", font=font("sans", 96), fill="#ffffff")
    lines = ["Your family's books, music and films,", "catalogued on your own Synology NAS.", "No cloud. No tracking."]
    for i, line in enumerate(lines):
        d.text((92, 280 + i * 52), line, font=font("light", 38), fill=(255, 255, 255, 235))
    img.save(out, optimize=True)


if __name__ == "__main__":
    main()

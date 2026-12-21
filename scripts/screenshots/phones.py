#!/usr/bin/env python3
"""Puts the rendered phone screens into simple phone frames, side by side:
docs/images/phone-screens.png for the README. Usage: phones.py IMAGES_DIR"""
import sys
from pathlib import Path

from PIL import Image, ImageDraw

SCREENS = ["phone-library", "phone-item", "phone-loans", "phone-wishlist"]


def framed(path, width=360):
    shot = Image.open(path).convert("RGB")
    shot = shot.resize((width, round(shot.height * width / shot.width)), Image.LANCZOS)
    bezel, radius = 14, 44
    w, h = shot.width + 2 * bezel, shot.height + 2 * bezel
    frame = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    d = ImageDraw.Draw(frame)
    d.rounded_rectangle((0, 0, w - 1, h - 1), radius, fill="#1b1f24")
    mask = Image.new("L", shot.size, 0)
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, shot.width - 1, shot.height - 1), radius - bezel, fill=255)
    frame.paste(shot, (bezel, bezel), mask)
    return frame


def main():
    d = Path(sys.argv[1])
    frames = [framed(d / f"{n}.png") for n in SCREENS if (d / f"{n}.png").exists()]
    if not frames:
        return
    gap = 36
    w = sum(f.width for f in frames) + gap * (len(frames) + 1)
    h = max(f.height for f in frames) + 2 * gap
    sheet = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    x = gap
    for f in frames:
        sheet.paste(f, (x, gap), f)
        x += f.width + gap
    sheet.save(d / "phone-screens.png", optimize=True)


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Draws the made-up covers of the demo library (README screenshots).

Usage: python3 covers.py demo.json OUT_DIR
Writes OUT_DIR/<key>.jpg for every item and wish-<n>.jpg for wishlist entries.
Needs Pillow and the DejaVu and Inter fonts (any free fonts work; see FONTS).
"""
import json
import math
import random
import sys
from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter, ImageFont

FONTS = {
    "serif": ["/usr/share/fonts/truetype/dejavu/DejaVuSerif-Bold.ttf", "/usr/share/fonts/truetype/liberation/LiberationSerif-Bold.ttf"],
    "sans": ["/usr/share/fonts/opentype/inter/Inter-Bold.otf", "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"],
    "light": ["/usr/share/fonts/opentype/inter/Inter-Regular.otf", "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"],
}
PALETTES = [  # background, foreground, accent
    ("#1d3557", "#f1faee", "#e9c46a"), ("#264653", "#fefae0", "#f4a261"), ("#f6f1e7", "#2b2d42", "#d62828"),
    ("#14121f", "#f0e6ff", "#7fd1ff"), ("#0f3d3e", "#e8f6ef", "#9ad0a6"), ("#2a0f3a", "#ffe9f1", "#ff8fab"),
    ("#fff4e0", "#5a2a0c", "#e76f51"), ("#e8f1f2", "#1b3a4b", "#3a86a8"), ("#0b0c2a", "#f8f7ff", "#ffd166"),
    ("#fde2e4", "#3d2c4a", "#ff9f1c"),
]


def font(kind, size):
    for path in FONTS[kind]:
        try:
            return ImageFont.truetype(path, size)
        except OSError:
            pass
    return ImageFont.load_default(size)


def wrap(draw, text, f, width):
    lines, line = [], ""
    for word in text.split():
        test = (line + " " + word).strip()
        if draw.textlength(test, font=f) <= width or not line:
            line = test
        else:
            lines.append(line)
            line = word
    lines.append(line)
    return lines


def text_block(draw, text, kind, size, box, fill, align="left", min_size=18):
    x, y, w, h = box
    while size > min_size:
        f = font(kind, size)
        lines = wrap(draw, text, f, w)
        lh = int(size * 1.15)
        if len(lines) * lh <= h and all(draw.textlength(l, font=f) <= w for l in lines):
            break
        size -= 2
    f = font(kind, size)
    lines = wrap(draw, text, f, w)
    lh = int(size * 1.15)
    for i, l in enumerate(lines):
        lx = x + (w - draw.textlength(l, font=f)) / 2 if align == "center" else x
        draw.text((lx, y + i * lh), l, font=f, fill=fill)
    return y + len(lines) * lh


def gradient(size, top, bottom):
    w, h = size
    img = Image.new("RGB", size, top)
    t, b = Image.new("RGB", size, top), Image.new("RGB", size, bottom)
    mask = Image.linear_gradient("L").resize(size)
    img.paste(b, (0, 0), mask)
    return img


def shade(hexcolor, k):
    c = tuple(int(hexcolor[i:i + 2], 16) for i in (1, 3, 5))
    return tuple(max(0, min(255, int(v * k))) for v in c)


def book(item, rnd):
    bg, fg, ac = PALETTES[item["palette"] % len(PALETTES)]
    W, H = 600, 900
    style = item["style"]
    img = gradient((W, H), shade(bg, 1.15), shade(bg, 0.8))
    d = ImageDraw.Draw(img, "RGBA")
    if style == 0:  # sun over the sea
        d.ellipse((150, 330, 450, 630), fill=ac)
        for i in range(9):
            y = 560 + i * 26
            d.rectangle((0, y, W, y + 12), fill=shade(bg, 0.6 + i * 0.03))
        d.polygon([(410, 520), (430, 380), (450, 520)], fill=fg)
    elif style == 1:  # diagonal bands
        for i in range(-6, 14):
            x = i * 70
            d.polygon([(x, H), (x + 35, H), (x + 35 + 500, 300), (x + 500, 300)], fill=(*shade(ac, 1), 70 if i % 2 else 140))
        for _ in range(60):
            x, y = rnd.randint(0, W), rnd.randint(0, 290)
            d.ellipse((x, y, x + 3, y + 3), fill=fg)
    elif style == 2:  # rows of small shapes
        for r in range(7):
            for c in range(6):
                x, y = 60 + c * 85, 300 + r * 70
                if (r + c) % 3 == 0:
                    d.polygon([(x, y + 40), (x + 40, y + 40), (x + 20, y)], fill=ac)
                else:
                    d.ellipse((x + 8, y + 8, x + 32, y + 32), outline=fg, width=3)
    elif style == 3:  # glass shards and the volume number
        for _ in range(16):
            cx, cy = rnd.randint(40, W - 40), rnd.randint(300, H - 120)
            pts = [(cx + rnd.randint(-90, 90), cy + rnd.randint(-90, 90)) for _ in range(3)]
            d.polygon(pts, fill=(*shade(ac, rnd.uniform(0.7, 1.3)), rnd.randint(60, 160)), outline=(*shade(fg, 1), 120))
        num = (item.get("series_number") or "3")
        f = font("serif", 220)
        d.text((W - 40 - d.textlength(num, font=f), H - 290), num, font=f, fill=(*shade(fg, 1), 60))
    elif style == 4:  # a plate and cutlery
        d.ellipse((130, 330, 470, 670), fill=fg)
        d.ellipse((175, 375, 425, 625), outline=ac, width=10)
        d.rounded_rectangle((70, 340, 92, 660), 10, fill=ac)
        d.rounded_rectangle((508, 340, 530, 660), 10, fill=ac)
    elif style == 5:  # hills and waves
        for i in range(6):
            y = 380 + i * 70
            pts = [(x, y + 30 * math.sin(x / 70 + i)) for x in range(0, W + 10, 10)] + [(W, H), (0, H)]
            d.polygon(pts, fill=shade(ac, 0.6 + i * 0.12))
    elif style == 6:  # leaves
        for _ in range(14):
            x, y = rnd.randint(0, W - 140), rnd.randint(300, H - 200)
            leaf = Image.new("RGBA", (160, 260))
            ld = ImageDraw.Draw(leaf)
            ld.ellipse((20, 0, 140, 260), fill=(*shade(ac, rnd.uniform(0.6, 1.2)), 200))
            ld.line((80, 10, 80, 250), fill=(*shade(bg, 0.7), 255), width=4)
            leaf = leaf.rotate(rnd.randint(-60, 60), expand=True)
            img.paste(leaf, (x, y), leaf)
        d = ImageDraw.Draw(img, "RGBA")
    elif style == 7:  # constellations
        stars = [(rnd.randint(40, W - 40), rnd.randint(300, H - 160)) for _ in range(14)]
        for a, b in zip(stars, stars[1:7]):
            d.line((a, b), fill=(*shade(fg, 1), 120), width=2)
        for _ in range(200):
            x, y = rnd.randint(0, W), rnd.randint(0, H)
            r = rnd.choice([1, 1, 1, 2])
            d.ellipse((x, y, x + r, y + r), fill=fg)
        for x, y in stars:
            d.ellipse((x - 6, y - 6, x + 6, y + 6), fill=ac)
    elif style == 8:  # night hills, a moon and stars for children
        d.ellipse((380, 300, 500, 420), fill=ac)
        d.ellipse((-200, 600, 500, 1100), fill=shade(ac, 0.55))
        d.ellipse((200, 650, 900, 1150), fill=shade(ac, 0.75))
        for _ in range(9):
            x, y = rnd.randint(40, 340), rnd.randint(300, 520)
            d.regular_polygon((x, y, 14), 5, rotation=rnd.randint(0, 70), fill=fg)
        d.polygon([(250, 640), (300, 560), (350, 640)], fill="#e76f51")
        d.ellipse((265, 600, 335, 680), fill="#e76f51")
    else:  # big typographic blocks
        for i, c in enumerate([ac, fg, shade(ac, 0.7)]):
            d.rectangle((60 + i * 40, 340 + i * 110, W - 60 - i * 40, 420 + i * 110), fill=c)
    # title and author
    pad = 54
    y = text_block(d, item["title"], "serif" if style in (0, 3, 4, 6) else "sans", 76, (pad, 70, W - 2 * pad, 220), fg)
    if item.get("subtitle"):
        text_block(d, item["subtitle"], "light", 30, (pad, y + 6, W - 2 * pad, 80), fg)
    author = ", ".join(item.get("people", []))
    f = font("light", 30)
    d.rectangle((0, H - 96, W, H), fill=(*shade(bg, 0.6), 210))
    d.text(((W - d.textlength(author, font=f)) / 2, H - 70), author, font=f, fill=fg)
    return img


def album(item, rnd):
    bg, fg, ac = PALETTES[item["palette"] % len(PALETTES)]
    W = H = 800
    img = gradient((W, H), shade(bg, 1.1), shade(bg, 0.75))
    d = ImageDraw.Draw(img, "RGBA")
    if item["style"] == 11:  # a record half out of its sleeve
        d.ellipse((260, 140, 860, 740), fill="#111111")
        for r in range(40, 300, 14):
            d.ellipse((560 - r, 440 - r, 560 + r, 440 + r), outline=(255, 255, 255, 25), width=2)
        d.ellipse((480, 360, 640, 520), fill=ac)
        d.rectangle((0, 0, 420, H), fill=shade(bg, 0.95))
        d.ellipse((80, 300, 340, 560), outline=ac, width=14)
    else:  # rings
        for i in range(10, 0, -1):
            r = i * 36
            d.ellipse((400 - r, 420 - r, 400 + r, 420 + r), fill=(*shade(ac if i % 2 else fg, 1), 40 + i * 12))
        for _ in range(30):
            x, y = rnd.randint(0, W), rnd.randint(0, 200)
            d.line((x, y, x, y + rnd.randint(20, 80)), fill=(*shade(fg, 1), 80), width=3)
    text_block(d, item["title"], "sans", 72, (50, 50, 560, 200), fg)
    artist = ", ".join(item.get("people", []))
    f = font("light", 34)
    d.text((50, H - 80), artist, font=f, fill=fg)
    return img


def film(item, rnd):
    bg, fg, ac = PALETTES[item["palette"] % len(PALETTES)]
    W, H = 600, 860
    img = gradient((W, H), shade(bg, 0.6), shade(ac, 0.5))
    d = ImageDraw.Draw(img, "RGBA")
    d.ellipse((150, 120, 450, 420), fill=(*shade(ac, 1.2), 150))
    img = img.filter(ImageFilter.GaussianBlur(6))
    d = ImageDraw.Draw(img, "RGBA")
    x = 0
    while x < W:  # skyline or shore
        w, h = rnd.randint(30, 80), rnd.randint(60, 260)
        d.rectangle((x, 560 - h, x + w, 560), fill=(0, 0, 0, 220))
        x += w
    d.rectangle((0, 560, W, H), fill=(0, 0, 0, 235))
    d.polygon([(260, 470), (300, 380), (340, 470)], fill=(0, 0, 0, 255))
    light = "#f4f1ea"
    d.rectangle((W / 2 - 40, 590, W / 2 + 40, 596), fill=ac)
    text_block(d, item["title"].upper(), "sans", 64, (40, 620, W - 80, 150), light, align="center")
    who = "A film by " + ", ".join(item.get("people", []))
    f = font("light", 24)
    d.text(((W - d.textlength(who, font=f)) / 2, H - 70), who, font=f, fill=light)
    return img


def draw(item, seed):
    rnd = random.Random(seed)
    mt = item["media_type"]
    if mt in ("cd", "vinyl", "cassette"):
        return album(item, rnd)
    if mt in ("dvd", "bluray", "vhs", "vcd"):
        return film(item, rnd)
    return book(item, rnd)


def main():
    data = json.loads(Path(sys.argv[1]).read_text())
    out = Path(sys.argv[2])
    out.mkdir(parents=True, exist_ok=True)
    for i, item in enumerate(data["items"]):
        draw(item, i).save(out / f"{item['key']}.jpg", quality=88)
    for i, wish in enumerate(data["wishlist"]):
        draw(wish, 100 + i).save(out / f"wish-{i}.jpg", quality=88)


if __name__ == "__main__":
    main()

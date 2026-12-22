# /// script
# dependencies = ["shapely", "pillow", "numpy"]
# ///
"""Draws the logo (a green sprout at sunrise over ploughed rows, on white) and saves it at every size the phone app
and the web app use. Run after changing it:  uv run android/stickers/logo.py
"""
import os
import numpy as np
from PIL import Image, ImageDraw
from draw import B, E, G, U, A, Polygon, mv, polys, sc

SIZE = 432 * 4  # the 108 dp canvas of an Android icon, of which phones show the middle 72
GOLD, FIELD, LEAF, WHITE = ((255, 214, 120), (214, 138, 30)), ((94, 234, 172), (10, 130, 95)), ((22, 140, 92), (8, 92, 66)), (255, 255, 255)

def mask(g):
    m = Image.new("L", (SIZE, SIZE), 0); d = ImageDraw.Draw(m); f = SIZE / 108
    for p in sorted(polys(g), key=lambda p: -p.area):
        d.polygon([(a * f, b * f) for a, b in p.exterior.coords], fill=255)
        for h in p.interiors: d.polygon([(a * f, b * f) for a, b in h.coords], fill=0)
    return m

def shade(c):
    y, x = np.mgrid[0:SIZE, 0:SIZE] / SIZE
    t = np.clip(((x + y) / 2 - .2) / .6, 0, 1)[..., None]
    return Image.fromarray((np.array(c[0]) * (1 - t) + np.array(c[1]) * t).astype("uint8"), "RGB")

sprout = mv(A.scale(G["🌱"], 29 / 24, 29 / 24, origin=(0, 0)), 54 - 14.5, 43.5 - 14.5)
hill = B("M0 60 C30 48 78 48 108 60 L108 108 L0 108Z")
rows = U(*[Polygon([(54 + k * 2.2 - .5, 50), (54 + k * 2.2 + .5, 50), (54 + k * 17 + 3.4, 108), (54 + k * 17 - 3.4, 108)]) for k in range(-7, 8)])
sun = E(54, 51, 16.5).difference(U(sprout.buffer(1.3), hill.buffer(1.5)))
field = hill.difference(U(rows, sprout.buffer(1.3)))

def colour():
    im = Image.new("RGB", (SIZE, SIZE), WHITE)
    for g, c in ((sun, GOLD), (field, FIELD), (sprout, LEAF)): im.paste(shade(c), (0, 0), mask(g))
    return im

def one_colour(g):
    im = Image.new("RGBA", (SIZE, SIZE), WHITE + (0,)); im.putalpha(mask(g)); return im

def save(im, size, *path):
    p = os.path.join(root, *path); os.makedirs(os.path.dirname(p), exist_ok=True)
    im.resize((size, size), Image.LANCZOS).save(p, optimize=True)

root = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..")
res = ("android", "app", "src", "main", "res")
logo, k = colour(), SIZE * 18 // 108
seen = logo.crop((k, k, SIZE - k, SIZE - k))
# Themed icons take one colour: fewer, wider rows, or they blur together.
wide = U(*[Polygon([(54 + n * 5 - .9, 50), (54 + n * 5 + .9, 50), (54 + n * 30 + 5, 108), (54 + n * 30 - 5, 108)]) for n in range(-3, 4)])
plain = U(sun, hill.difference(U(wide, sprout.buffer(1.8))), sprout)
themed = one_colour(sc(plain.intersection(E(54, 54, 34)), .82, (54, 54)))
notice = one_colour(mv(A.scale(G["🌱"], 4.3, 4.3, origin=(0, 0)), 54 - 51.6, 54 - 51.6))  # 24 dots wide: only the sprout stays clear
for name, f in (("mdpi", 1), ("hdpi", 1.5), ("xhdpi", 2), ("xxhdpi", 3), ("xxxhdpi", 4)):
    save(logo.convert("RGBA"), round(108 * f), *res, "mipmap-" + name, "ic_launcher_fg.png")
    save(themed, round(108 * f), *res, "mipmap-" + name, "ic_launcher_mono.png")
    save(notice, round(24 * f), *res, "drawable-" + name, "ic_notice.png")
tile = Image.new("L", (SIZE, SIZE), 0); ImageDraw.Draw(tile).rounded_rectangle((0, 0, SIZE - 1, SIZE - 1), SIZE // 5, fill=255)
rounded = seen.convert("RGBA").resize((SIZE, SIZE), Image.LANCZOS); rounded.putalpha(tile)
save(rounded, 192, "web", "static", "icon-192.png"); save(rounded, 512, "web", "static", "icon-512.png")
save(logo.crop((k * 2 // 3, k * 2 // 3, SIZE - k * 2 // 3, SIZE - k * 2 // 3)), 512, "web", "static", "icon-maskable.png")

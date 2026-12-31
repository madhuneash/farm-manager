# /// script
# dependencies = ["shapely", "fonttools", "pillow"]
# ///
"""Packs the colour stickers in colour.py and large.py as a font, so the app's text shows them in place of the device's own animal and crop
emoji, on the phone and in the laptop's web app.
A device that can't draw colour fonts gets the one-colour shapes in draw.py. Run after changing a drawing:  uv run android/stickers/build.py
"""
import os
import shutil
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
from shapely.ops import unary_union
from colour import C
from draw import G, polys
import large
from signs import S

G.update(large.G); C.update(large.C)

EM, SIZE, DROP = 2048, 2360, 440  # a sticker is a little larger than a capital letter and sits on the text's middle
f = SIZE / 24

def glyph(g, cover=None, at=None):
    """cover: Android trims a colour sticker to its one-colour shape, so specks too small to see widen that to this box."""
    pen = TTGlyphPen(None)
    def ring(coords, clockwise):
        p = [at(x, y) if at else (round(120 + x * f), round(SIZE - DROP - y * f)) for x, y in list(coords)[:-1]]
        p = [a for i, a in enumerate(p) if a != p[i - 1]]
        if len(p) < 3: return
        area = sum(a[0] * b[1] - b[0] * a[1] for a, b in zip(p, p[1:] + p[:1]))
        if (area < 0) != clockwise: p.reverse()
        pen.moveTo(p[0]); [pen.lineTo(q) for q in p[1:]]; pen.closePath()
    for p in polys(g.simplify(.012)):
        ring(p.exterior.coords, True)
        for h in p.interiors: ring(h.coords, False)
    if cover:
        x0, y0, x1, y1 = cover
        for x, y, d in ((x0, y0, 1), (x1, y1, -1)):
            X, Y = round(120 + x * f), round(SIZE - DROP - y * f)
            pen.moveTo((X, Y)); pen.lineTo((X + 2 * d, Y)); pen.lineTo((X, Y - 2 * d)); pen.closePath()
    return pen.glyph()

here = os.path.dirname(os.path.abspath(__file__))
names = {e: "s%X" % ord(e) for e in G}
signs = {e: "t%X" % ord(e) for e in S}
assert not set(S) & set(G)
TALL = 1480  # a sign is as tall as a capital letter
fb = FontBuilder(EM, isTTF=True)
assert set(C) == set(G), set(C) ^ set(G)
shades = sorted({c for layers in C.values() for c, _ in layers})
layers = {names[e]: [(f"{names[e]}.{i}", shades.index(c), g) for i, (c, g) in enumerate(l) if not g.is_empty] for e, l in C.items()}
fb.setupGlyphOrder([".notdef", *names.values(), *signs.values(), *[n for l in layers.values() for n, _, _ in l]])
cmap = {ord(e): n for e, n in names.items()}
fb.setupCharacterMap(cmap | {ord(e): n for e, n in signs.items()}, uvs=[(c, 0xFE0F, None) for c in cmap])  # with and without the "as a picture" mark
glyphs = {n: glyph(G[e], unary_union([g for _, g in C[e]]).buffer(.15).bounds) for e, n in names.items()}
glyphs.update({n: glyph(g) for l in layers.values() for n, _, g in l})
glyphs.update({n: glyph(S[e], at=lambda x, y: (round(120 + x * TALL / 20), round(TALL - y * TALL / 20))) for e, n in signs.items()})
glyphs[".notdef"] = TTGlyphPen(None).glyph()
fb.setupGlyf(glyphs)
# The true left edge of every shape, or each colour layer would slide to the left on its own.
fb.setupHorizontalMetrics({n: ((TALL if n in signs.values() else SIZE) + 240, getattr(g, "xMin", 0)) for n, g in fb.font["glyf"].glyphs.items()})
fb.setupHorizontalHeader(ascent=1900, descent=-500)  # as Roboto's, so lines keep their height
fb.setupNameTable({"familyName": "Farm Stickers", "styleName": "Regular"})
fb.setupOS2(sTypoAscender=1900, sTypoDescender=-500, usWinAscent=2100, usWinDescent=560)
fb.setupPost(keepGlyphNames=False)
fb.setupCOLR({base: [(n, i) for n, i, _ in l] for base, l in layers.items()}, version=0)
fb.setupCPAL([[tuple(int(c[i:i + 2], 16) / 255 for i in (1, 3, 5)) + (1,) for c in shades]])
out = os.path.join(here, "..", "app", "src", "main", "res", "font", "stickers.ttf")
fb.save(out)
shutil.copyfile(out, os.path.join(here, "..", "shop", "src", "main", "res", "font", "stickers.ttf"))  # and the customers' shop app
shutil.copyfile(out, os.path.join(here, "..", "..", "web", "static", "stickers.ttf"))  # the laptop's web app shows the same ones
print(len(G), "stickers,", len(S), "signs,", os.path.getsize(out) // 1024, "KB")

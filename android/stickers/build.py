# /// script
# dependencies = ["shapely", "fonttools", "pillow"]
# ///
"""Packs the stickers in draw.py as a font, so the app's text shows them in place of the device's own animal and crop
emoji, on the phone and in the laptop's web app. Run after changing a drawing:  uv run android/stickers/build.py
"""
import os
import shutil
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
from draw import G, polys

EM, SIZE, DROP = 2048, 2360, 440  # a sticker is a little larger than a capital letter and sits on the text's middle
f = SIZE / 24

def glyph(g):
    pen = TTGlyphPen(None)
    def ring(coords, clockwise):
        p = [(round(120 + x * f), round(SIZE - DROP - y * f)) for x, y in list(coords)[:-1]]
        p = [a for i, a in enumerate(p) if a != p[i - 1]]
        if len(p) < 3: return
        area = sum(a[0] * b[1] - b[0] * a[1] for a, b in zip(p, p[1:] + p[:1]))
        if (area < 0) != clockwise: p.reverse()
        pen.moveTo(p[0]); [pen.lineTo(q) for q in p[1:]]; pen.closePath()
    for p in polys(g.simplify(.012)):
        ring(p.exterior.coords, True)
        for h in p.interiors: ring(h.coords, False)
    return pen.glyph()

here = os.path.dirname(os.path.abspath(__file__))
names = {e: "s%X" % ord(e) for e in G}
fb = FontBuilder(EM, isTTF=True)
fb.setupGlyphOrder([".notdef", *names.values()])
cmap = {ord(e): n for e, n in names.items()}
fb.setupCharacterMap(cmap, uvs=[(c, 0xFE0F, None) for c in cmap])  # with and without the "as a picture" mark
glyphs = {n: glyph(G[e]) for e, n in names.items()}
glyphs[".notdef"] = TTGlyphPen(None).glyph()
fb.setupGlyf(glyphs)
fb.setupHorizontalMetrics({n: (SIZE + 240, 0) for n in glyphs})
fb.setupHorizontalHeader(ascent=1900, descent=-500)  # as Roboto's, so lines keep their height
fb.setupNameTable({"familyName": "Farm Stickers", "styleName": "Regular"})
fb.setupOS2(sTypoAscender=1900, sTypoDescender=-500, usWinAscent=2100, usWinDescent=560)
fb.setupPost()
out = os.path.join(here, "..", "app", "src", "main", "res", "font", "stickers.ttf")
fb.save(out)
shutil.copyfile(out, os.path.join(here, "..", "..", "web", "static", "stickers.ttf"))  # the laptop's web app shows the same ones
print(len(G), "stickers,", os.path.getsize(out) // 1024, "KB")

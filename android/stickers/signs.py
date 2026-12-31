"""Plain signs (arrows, ticks, crosses) in the colour of the words beside them. Phones borrow these from other fonts, and some draw the wrong
letter in their place, so the app brings its own. Each is drawn in a 20 x 20 box, y down, standing on the line the letters stand on."""
from math import cos, pi, sin
from shapely.affinity import rotate, scale, translate
from shapely.geometry import LineString, Point, Polygon, box
from shapely.ops import unary_union

W = 1.35  # half a stroke, about as heavy as the letters

def line(*p, w=W): return LineString(p).buffer(w, cap_style="round", join_style="round")
def turn(g, a): return rotate(g, a, origin=(10, 10))  # clockwise, as y runs down
def arc(a, b, r=7.2, n=40): return LineString([(10 + r * cos((a + (b - a) * i / n) * pi / 180), 10 + r * sin((a + (b - a) * i / n) * pi / 180)) for i in range(n + 1)]).buffer(W)
def outline(g): return g.difference(g.buffer(-1.9, join_style="mitre"))

right = unary_union([line((2, 10), (18, 10)), line((12, 4), (18, 10), (12, 16))])
short = lambda y: unary_union([line((2.5, y), (17.5, y)), line((13.5, y - 3.5), (17.5, y), (13.5, y + 3.5))])
both = unary_union([line((2, 10), (18, 10)), line((13, 5), (18, 10), (13, 15)), line((7, 5), (2, 10), (7, 15))])
up = Polygon([(10, 3), (18, 17), (2, 17)]); small = Polygon([(6.5, 4.5), (15, 10), (6.5, 15.5)])
cross = unary_union([line((3.5, 3.5), (16.5, 16.5)), line((16.5, 3.5), (3.5, 16.5))])
tick = line((3, 10.8), (8, 16), (17, 4.5))
round_ = unary_union([arc(-50, 250), Polygon([(10 + 7.2 * cos(-50 * pi / 180) + 4.6, .2), (10 + 7.2 * cos(-50 * pi / 180) + 3.8, 8), (10 + 7.2 * cos(-50 * pi / 180) - 3.6, 4.6)])])
flip = lambda g: scale(g, -1, 1, origin=(10, 10))
S = {
    "→": right, "↘": turn(right, 45), "↓": turn(right, 90), "↙": turn(right, 135), "←": turn(right, 180), "↖": turn(right, 225), "↑": turn(right, 270), "↗": turn(right, 315),
    "↔": both, "⇅": unary_union([translate(scale(turn(short(10), 270), 1, 1), -4.5), translate(turn(short(10), 90), 4.5)]),
    "↩": unary_union([line((2.5, 7.5), (12.5, 7.5)), line((7, 3), (2.5, 7.5), (7, 12)), LineString([(12.5 + 4.6 * sin(i * pi / 20), 12.1 - 4.6 * cos(i * pi / 20)) for i in range(21)]).buffer(W), line((12.5, 16.7), (8, 16.7))]),
    "✓": tick, "✔": tick.buffer(.5), "✕": cross, "✖": cross.buffer(.5), "＋": unary_union([line((10, 3), (10, 17)), line((3, 10), (17, 10))]),
    "⬆": turn(right, 270).buffer(.3), "⬇": turn(right, 90).buffer(.3), "─": box(0, 9, 20, 11), "╌": unary_union([box(0, 9, 8, 11), box(12, 9, 20, 11)]), "┈": unary_union([box(x, 9, x + 3, 11) for x in (0, 5.7, 11.3, 17)]),
    "☰": unary_union([line((3, y), (17, y)) for y in (4.5, 10, 15.5)]),
    "▲": up, "▼": turn(up, 180), "△": outline(up), "▸": small, "▾": turn(small, 90), "●": Point(10, 10).buffer(6.5), "◇": outline(Polygon([(10, 2), (18, 10), (10, 18), (2, 10)])),
    "▭": outline(box(1.5, 5, 18.5, 15)), "∟": line((4, 3), (4, 16.5), (17.5, 16.5)), "⟳": round_, "⟲": flip(round_),
}

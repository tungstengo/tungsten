"""Draws the Tungsten logo files into brand/.

The mark is a filament coil seen from the side, a prolate cycloid, so every
loop is the same, with lead wires and three glow rays. The wordmark is IBM
Plex Sans Bold (OFL, the panel's own typeface) turned into paths, so the logo
needs no font installed. Run from the repository root:

    python scripts/brand/make-logo.py
"""

import math
import os

from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

AMBER = "#f5a524"
INK = "#1c1b19"
PAPER = "#f7f6f3"
OUT = "brand"
FONT = os.path.join("admin", "ui", "src", "fonts", "ibm-plex-sans-latin.woff2")


def coil_path(loops, x0, base, rx, ry, pitch, lead):
    """A coil seen from the side, a stretched prolate cycloid:
    x = a*t - rx*sin(t), y = base - ry*(1 - cos(t)).

    a sets how far each loop advances (pitch / 2π); rx and ry how wide and
    tall each loop is; with rx > a every turn crosses itself into a loop.
    Smoothed into cubic curves (Catmull-Rom), starting and ending at the
    bottom, where the lead wires meet it.
    """
    a = pitch / (2 * math.pi)
    steps = 48 * loops
    pts = []
    for i in range(steps + 1):
        t = 2 * math.pi * loops * i / steps
        x = x0 + lead + a * t - rx * math.sin(t)
        y = base - ry * (1 - math.cos(t))
        pts.append((x, y))
    d = [f"M{x0:.2f},{base:.2f}", f"L{pts[0][0]:.2f},{pts[0][1]:.2f}"]
    for i in range(len(pts) - 1):
        p0 = pts[max(i - 1, 0)]
        p1, p2 = pts[i], pts[i + 1]
        p3 = pts[min(i + 2, len(pts) - 1)]
        c1 = (p1[0] + (p2[0] - p0[0]) / 6, p1[1] + (p2[1] - p0[1]) / 6)
        c2 = (p2[0] - (p3[0] - p1[0]) / 6, p2[1] - (p3[1] - p1[1]) / 6)
        d.append(f"C{c1[0]:.2f},{c1[1]:.2f} {c2[0]:.2f},{c2[1]:.2f} {p2[0]:.2f},{p2[1]:.2f}")
    end = pts[-1][0]
    d.append(f"L{end + lead:.2f},{base:.2f}")
    return " ".join(d), end + lead


def rays(cx, top, length, gap, spread):
    """Three glow rays above the coil: one straight up, two at ±spread degrees."""
    out = []
    for deg in (-spread, 0, spread):
        r = math.radians(deg)
        sx, sy = cx + math.sin(r) * gap, top - math.cos(r) * gap
        ex, ey = cx + math.sin(r) * (gap + length), top - math.cos(r) * (gap + length)
        out.append(f"M{sx:.2f},{sy:.2f} L{ex:.2f},{ey:.2f}")
    return " ".join(out)


def mark(loops=4, stroke=9.0, with_leads=True, with_rays=True, ray_count=3):
    """The mark's path data and size; the coil's bottom is at y=base."""
    rx, ry, pitch = 14.0, 30.0, 30.0
    lead = 18.0 if with_leads else 0.0
    base = 92.0
    coil, width = coil_path(loops, 0.0, base, rx, ry, pitch, lead)
    top = base - 2 * ry
    cx = width / 2
    glow = ""
    if with_rays:
        glow = rays(cx, top, 16.0, 18.0, 48 if ray_count == 3 else 0)
        if ray_count == 1:
            glow = rays(cx, top, 16.0, 15.0, 0).split(" M")[0]
    return coil, glow, width, base


def wordmark(text, size, tracking=-0.01):
    """The text as one path at the given font size, its baseline at y=0."""
    font = TTFont(FONT)
    font = instantiateVariableFont(font, {"wght": 700})
    glyphs = font.getGlyphSet()
    cmap = font.getBestCmap()
    scale = size / font["head"].unitsPerEm
    x = 0.0
    paths = []
    for ch in text:
        name = cmap[ord(ch)]
        pen = SVGPathPen(glyphs)
        glyphs[name].draw(TransformPen(pen, (scale, 0, 0, -scale, x, 0)))
        paths.append(pen.getCommands())
        x += glyphs[name].width * scale + tracking * size
    return " ".join(paths), x - tracking * size


def svg(width, height, body, title):
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {width:.0f} {height:.0f}" '
        f'width="{width:.0f}" height="{height:.0f}" role="img" aria-label="{title}">'
        f"<title>{title}</title>{body}</svg>\n"
    )


def stroke_paths(d, color, width):
    return f'<path d="{d}" fill="none" stroke="{color}" stroke-width="{width}" stroke-linecap="round" stroke-linejoin="round"/>'


def logo(word_color, background=None):
    coil, glow, mw, base = mark()
    size = 86.0
    text, tw = wordmark("tungsten", size)
    pad, gap = 12.0, 22.0
    # The coil stands on the text's baseline; its rays rise above the
    # ascenders. The mark's highest point is a ray tip, about y=4.
    shift_y = pad + 6.0
    baseline = base + shift_y
    width = pad + mw + gap + tw + pad
    height = baseline + 0.24 * size + pad
    text_x, text_y = pad + mw + gap, baseline
    body = ""
    if background:
        body += f'<rect width="{width:.0f}" height="{height:.0f}" fill="{background}"/>'
    body += f'<g transform="translate({pad},{shift_y})">{stroke_paths(coil, AMBER, 8)}{stroke_paths(glow, AMBER, 8)}</g>'
    body += f'<path transform="translate({text_x:.2f},{text_y:.2f})" d="{text}" fill="{word_color}"/>'
    return svg(width, height, body, "Tungsten")


def icon(background=INK):
    """The logo's mark with one loop fewer, so it fills the square: the same
    coil, leads and three rays, centred on a rounded square."""
    coil, glow, mw, base = mark(loops=3)
    size, pad, stroke = 128.0, 10.0, 11.0
    # The mark's outline, strokes included: rays reach about y=-2, the
    # coil's bottom is at base...
    x0, y0, x1, y1 = -stroke / 2, -2 - stroke / 2, mw + stroke / 2, base + stroke / 2
    scale = (size - 2 * pad) / max(x1 - x0, y1 - y0)
    tx = (size - (x1 - x0) * scale) / 2 - x0 * scale
    ty = (size - (y1 - y0) * scale) / 2 - y0 * scale
    body = f'<rect width="{size:.0f}" height="{size:.0f}" rx="28" fill="{background}"/>'
    body += (
        f'<g transform="translate({tx:.2f},{ty:.2f}) scale({scale:.4f})">'
        f"{stroke_paths(coil, AMBER, stroke)}{stroke_paths(glow, AMBER, stroke)}</g>"
    )
    return svg(size, size, body, "Tungsten")


def main():
    os.makedirs(OUT, exist_ok=True)
    files = {
        "logo.svg": logo(INK),
        "logo-dark.svg": logo(PAPER),
        "icon.svg": icon(),
    }
    for name, data in files.items():
        with open(os.path.join(OUT, name), "w", encoding="utf-8", newline="\n") as f:
            f.write(data)
        print("wrote", os.path.join(OUT, name))


if __name__ == "__main__":
    main()

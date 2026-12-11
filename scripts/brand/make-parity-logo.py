"""Draws Parity's logo into brand/parity/: a sibling of Tungsten's
mark, built from the same filament coil and stroke, without the glow rays.
Two identical coils make an equals sign: the old app and its port answer
the same. Run from the repository root:

    python scripts/brand/make-parity-logo.py
"""

import importlib.util
import os

spec = importlib.util.spec_from_file_location("tungsten", os.path.join("scripts", "brand", "make-logo.py"))
t = importlib.util.module_from_spec(spec)
spec.loader.exec_module(t)

OUT = os.path.join("brand", "parity")


def coils(variant):
    """Path data for the mark, its width and height (strokes not included)."""
    if variant == "a":  # two Tungsten coils, stacked
        top, _, w, _ = t.mark(loops=3, with_rays=False)
        c1, _ = t.coil_path(3, 0.0, 92.0, 14.0, 30.0, 30.0, 18.0)
        c2, _ = t.coil_path(3, 0.0, 92.0 + 78.0, 14.0, 30.0, 30.0, 18.0)
        return c1 + " " + c2, w, 92.0 + 78.0, 32.0
    if variant == "b":  # flatter loops, so the equals sign reads first
        c1, w = t.coil_path(4, 0.0, 40.0, 12.0, 16.0, 30.0, 18.0)
        c2, _ = t.coil_path(4, 0.0, 40.0 + 44.0, 12.0, 16.0, 30.0, 18.0)
        return c1 + " " + c2, w, 40.0 + 44.0, 8.0
    # c: a coil and its mirror image, facing each other across a gap
    c1, w = t.coil_path(3, 0.0, 70.0, 14.0, 26.0, 30.0, 18.0)
    return c1, w, 70.0, 18.0


def mirrored(d, axis):
    return f'<g transform="translate(0,{2 * axis:.2f}) scale(1,-1)">{t.stroke_paths(d, t.AMBER, 8)}</g>'


def logo(variant, word_color, background=None):
    d, mw, bottom, top = coils(variant)
    size = 86.0
    text, tw = t.wordmark("parity", size)
    pad, gap, half = 12.0, 22.0, 4.0
    # The mark's extent, strokes included; it stands on the text's baseline.
    ymax = bottom if variant != "c" else 2 * (bottom + 7.0) - top
    ymin = top
    baseline = pad + max(ymax - ymin + 2 * half, 0.78 * size)
    width = pad + mw + gap + tw + pad
    height = baseline + 0.24 * size + pad
    body = ""
    if background:
        body += f'<rect width="{width:.0f}" height="{height:.0f}" fill="{background}"/>'
    inner = t.stroke_paths(d, t.AMBER, 8)
    if variant == "c":
        inner += mirrored(d, bottom + 7.0)
    body += f'<g transform="translate({pad},{baseline - half - ymax:.2f})">{inner}</g>'
    body += f'<path transform="translate({pad + mw + gap:.2f},{baseline:.2f})" d="{text}" fill="{word_color}"/>'
    return t.svg(width, height, body, "Parity")


def icon(variant, background=t.INK):
    d, mw, bottom, top = coils(variant)
    size, pad, stroke = 128.0, 14.0, 11.0
    inner = t.stroke_paths(d, t.AMBER, stroke)
    y1 = bottom
    if variant == "c":
        inner += f'<g transform="translate(0,{2 * (bottom + 7.0):.2f}) scale(1,-1)">{t.stroke_paths(d, t.AMBER, stroke)}</g>'
        y1 = bottom + 14.0 + (bottom - top)
    x0, y0, x1 = -stroke / 2, top - stroke / 2, mw + stroke / 2
    y1 += stroke / 2
    scale = (size - 2 * pad) / max(x1 - x0, y1 - y0)
    tx = (size - (x1 - x0) * scale) / 2 - x0 * scale
    ty = (size - (y1 - y0) * scale) / 2 - y0 * scale
    body = f'<rect width="{size:.0f}" height="{size:.0f}" rx="28" fill="{background}"/>'
    body += f'<g transform="translate({tx:.2f},{ty:.2f}) scale({scale:.4f})">{inner}</g>'
    return t.svg(size, size, body, "Parity")


def main():
    """Parity's chosen mark is variant b: two flat coils, an equals sign."""
    os.makedirs(OUT, exist_ok=True)
    files = {"logo.svg": logo("b", t.INK), "logo-dark.svg": logo("b", t.PAPER), "icon.svg": icon("b")}
    for name, data in files.items():
        with open(os.path.join(OUT, name), "w", encoding="utf-8", newline="\n") as f:
            f.write(data)
        print("wrote", os.path.join(OUT, name))


if __name__ == "__main__":
    main()

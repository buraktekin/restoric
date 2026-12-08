#!/usr/bin/env python3
"""Generate the README banner and the assurance-level ladder as SVG.

Usage: python3 art.py OUTDIR    (writes hero.svg and levels.svg)
Standard library only; output is deterministic.
"""

import html
import pathlib
import sys

MONO = "ui-monospace,SFMono-Regular,'JetBrains Mono',Menlo,Consolas,'Liberation Mono',monospace"
BG, DIM, FG = "#0b0f14", "#6b7785", "#c9d1d9"

LOGO = [
    "██████╗ ███████╗███████╗████████╗ ██████╗ ██████╗ ██╗ ██████╗",
    "██╔══██╗██╔════╝██╔════╝╚══██╔══╝██╔═══██╗██╔══██╗██║██╔════╝",
    "██████╔╝█████╗  ███████╗   ██║   ██║   ██║██████╔╝██║██║     ",
    "██╔══██╗██╔══╝  ╚════██║   ██║   ██║   ██║██╔══██╗██║██║     ",
    "██║  ██║███████╗███████║   ██║   ╚██████╔╝██║  ██║██║╚██████╗",
    "╚═╝  ╚═╝╚══════╝╚══════╝   ╚═╝    ╚═════╝ ╚═╝  ╚═╝╚═╝ ╚═════╝",
]


def hero():
    w, h = 960, 300
    fs = 14.0
    cw, lh = fs * 0.6, fs * 1.12
    logo_w = len(LOGO[0]) * cw
    x0 = (w - logo_w) / 2
    o = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" '
        'role="img" aria-label="Restoric: can this PostgreSQL backup be restored with confidence?">',
        "<defs>",
        '<linearGradient id="g" x1="0" x2="1" y1="0" y2="0">'
        '<stop offset="0" stop-color="#5af78e"/><stop offset="1" stop-color="#57c7ff"/></linearGradient>',
        '<pattern id="scan" width="4" height="4" patternUnits="userSpaceOnUse">'
        '<rect width="4" height="1" fill="#ffffff" opacity="0.025"/></pattern>',
        '<filter id="glow" x="-10%" y="-30%" width="120%" height="160%">'
        '<feGaussianBlur stdDeviation="3" result="b"/><feMerge><feMergeNode in="b"/>'
        '<feMergeNode in="SourceGraphic"/></feMerge></filter>',
        "</defs>",
        f'<rect width="{w}" height="{h}" rx="12" fill="{BG}"/>',
        f'<rect width="{w}" height="{h}" rx="12" fill="url(#scan)"/>',
        f'<g font-family="{MONO}" font-size="{fs}" fill="url(#g)" filter="url(#glow)">',
    ]
    for i, line in enumerate(LOGO):
        o.append(f'<text x="{x0:.1f}" y="{58 + i * lh:.1f}" textLength="{logo_w:.1f}" '
                 f'lengthAdjust="spacingAndGlyphs" xml:space="preserve">{html.escape(line)}</text>')
    o.append("</g>")
    o.append(f'<text x="{w / 2}" y="190" text-anchor="middle" font-family="{MONO}" font-size="19" '
             f'fill="{FG}">Can this PostgreSQL backup be restored <tspan fill="#5af78e">with confidence</tspan>?</text>')
    chips = [("pgBackRest", "#57c7ff"), ("pg_dump", "#57c7ff"), ("snapshots", "#57c7ff"),
             ("→ evidence →", DIM), ("READY 99.5%", "#5af78e")]
    total = sum(len(t) * 8.4 + 28 for t, _ in chips) + 10 * (len(chips) - 1)
    x = (w - total) / 2
    for text, color in chips:
        cw2 = len(text) * 8.4 + 28
        if color != DIM:
            o.append(f'<rect x="{x:.1f}" y="222" width="{cw2:.1f}" height="30" rx="15" fill="none" '
                     f'stroke="{color}" stroke-opacity="0.55"/>')
        o.append(f'<text x="{x + cw2 / 2:.1f}" y="242" text-anchor="middle" font-family="{MONO}" '
                 f'font-size="14" fill="{color}">{html.escape(text)}</text>')
        x += cw2 + 10
    o.append("</svg>")
    return "\n".join(o) + "\n"


LEVELS = [
    (1, "Present", 0.50, "the backup exists and its metadata is consistent"),
    (2, "Structurally sound", 0.80, "WAL chain complete, all volumes captured, roles saved"),
    (3, "Integrity verified", 0.90, "every file and WAL segment matches its checksum"),
    (4, "Restore proven", 0.97, "a signed drill restored THIS backup to a running server"),
    (5, "Data verified", 0.995, "amcheck + full read + your own checks passed after restore"),
]


def levels():
    w, row, band = 1040, 46, 34
    h = 70 + row * len(LEVELS) + band + 44
    bar_x, bar_w = 270, 220
    o = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" '
        'role="img" aria-label="Restoric assurance levels and confidence ceilings">',
        f'<rect width="{w}" height="{h}" rx="12" fill="{BG}"/>',
        f'<g font-family="{MONO}">',
        f'<text x="28" y="40" font-size="15" fill="{FG}" font-weight="700">ASSURANCE LEVELS</text>',
        f'<text x="{w - 28}" y="40" font-size="13" fill="{DIM}" text-anchor="end">'
        "a level counts only when every check at and below it passes</text>",
    ]
    for i, (n, name, ceil, meaning) in enumerate(LEVELS):
        drill = n >= 4
        y = 70 + i * row + (band if drill else 0)
        color = "#5af78e" if n == 5 else ("#d58cff" if drill else "#57c7ff")
        o.append(f'<text x="28" y="{y + 22}" font-size="15" fill="{color}" font-weight="700">L{n}</text>')
        o.append(f'<text x="64" y="{y + 22}" font-size="14" fill="{FG}">{html.escape(name)}</text>')
        o.append(f'<rect x="{bar_x}" y="{y + 9}" width="{bar_w}" height="16" rx="3" fill="#1b232d"/>')
        o.append(f'<rect x="{bar_x}" y="{y + 9}" width="{bar_w * ceil:.1f}" height="16" rx="3" fill="{color}" opacity="0.85"/>')
        o.append(f'<text x="{bar_x + bar_w + 14}" y="{y + 22}" font-size="14" fill="{FG}" font-weight="700">'
                 f"{ceil * 100:.1f}%</text>")
        o.append(f'<text x="{bar_x + bar_w + 84}" y="{y + 22}" font-size="12.5" fill="{DIM}">'
                 f"{html.escape(meaning)}</text>")
    line_y = 70 + 3 * row + band / 2
    o.append(f'<line x1="24" x2="{w - 24}" y1="{line_y}" y2="{line_y}" stroke="#d58cff" '
             'stroke-dasharray="4 5" stroke-opacity="0.5"/>')
    label = " metadata alone stops here · below: needs a signed restore drill "
    lw = len(label) * 7.2
    o.append(f'<rect x="{(w - lw) / 2:.1f}" y="{line_y - 10}" width="{lw:.1f}" height="20" fill="{BG}"/>')
    o.append(f'<text x="{w / 2}" y="{line_y + 4}" font-size="12" fill="#d58cff" text-anchor="middle" '
             f'xml:space="preserve">{html.escape(label)}</text>')
    y = 70 + row * len(LEVELS) + band + 18
    o.append(f'<text x="28" y="{y}" font-size="12.5" fill="{DIM}">READY requires ≥ 99%, so only L5 '
             "passes the default gate. Ceilings are policy, not measured probabilities.</text>")
    o.append("</g></svg>")
    return "\n".join(o) + "\n"


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    out = pathlib.Path(sys.argv[1])
    out.mkdir(parents=True, exist_ok=True)
    (out / "hero.svg").write_text(hero(), encoding="utf-8")
    (out / "levels.svg").write_text(levels(), encoding="utf-8")
    print("wrote", out / "hero.svg", out / "levels.svg")


if __name__ == "__main__":
    main()

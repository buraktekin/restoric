#!/usr/bin/env python3
"""Render captured terminal output (.ansi) into terminal-window SVG images.

Usage: python3 ansi2svg.py INDIR OUTDIR

Every INDIR/<name>.ansi becomes OUTDIR/<name>.svg. Lines starting with "$ "
are drawn as shell prompts. Standard library only; output is deterministic.
"""

import html
import pathlib
import re
import sys

COLS = 118          # wrap width, like a real terminal
FONT = 13.5         # px
CW = FONT * 0.6     # monospace advance width
LH = FONT * 1.5     # line height
PAD_X, PAD_TOP, PAD_BOTTOM = 20, 52, 22
PROMPT = "postgres@restoric-lab:/lab$ "

BG, BAR = "#0b0f14", "#151b23"
FG, DIM, BOLD = "#c9d1d9", "#6b7785", "#f0f6fc"
COLORS = {31: "#ff5c57", 32: "#5af78e", 33: "#f3f99d", 35: "#d58cff", 36: "#57c7ff"}
PROMPT_USER, PROMPT_PATH = "#5af78e", "#57c7ff"

SGR = re.compile(r"\x1b\[([0-9;]*)m")


def parse(line):
    """Split one line into (text, style) runs; style = (color, bold, dim)."""
    runs, color, bold, dim, pos = [], None, False, False, 0
    for m in SGR.finditer(line):
        if m.start() > pos:
            runs.append((line[pos:m.start()], (color, bold, dim)))
        for code in [int(c) for c in m.group(1).split(";") if c] or [0]:
            if code == 0:
                color, bold, dim = None, False, False
            elif code == 1:
                bold = True
            elif code == 2:
                dim = True
            elif code in COLORS:
                color = code
        pos = m.end()
    if pos < len(line):
        runs.append((line[pos:], (color, bold, dim)))
    return runs


FINDING = re.compile(r"^( +(?:PASS|FAIL| \?\? ) +\S+ +)")


def split_at(runs, n):
    """Split runs into (first n columns, rest)."""
    head, tail, col = [], [], 0
    for text, style in runs:
        if col >= n:
            tail.append((text, style))
        elif col + len(text) <= n:
            head.append((text, style))
        else:
            head.append((text[:n - col], style))
            tail.append((text[n - col:], style))
        col += len(text)
    return head, tail


def wrap(runs):
    """Word-wrap runs at COLS columns with a hanging indent."""
    plain = "".join(t for t, _ in runs)
    if len(plain) <= COLS:
        return [runs]
    m = FINDING.match(plain)
    indent = len(m.group(1)) if m else len(plain) - len(plain.lstrip(" ")) + 4
    lines, first = [], True
    while True:
        plain = "".join(t for t, _ in runs)
        width = COLS if first else COLS - indent
        if len(plain) <= width:
            break
        cut = plain.rfind(" ", indent if first else 0, width + 1)
        if cut <= 0:
            cut = width
        head, runs = split_at(runs, cut)
        lines.append(head if first else [(" " * indent, (None, False, False))] + head)
        # drop the space we broke on
        runs = [(t.lstrip(" ") if i == 0 else t, st) for i, (t, st) in enumerate(runs)]
        first = False
    lines.append(runs if first else [(" " * indent, (None, False, False))] + runs)
    return lines


def to_lines(raw):
    out = []
    for line in raw.rstrip("\n").split("\n"):
        line = line.replace("\t", "    ")
        if line.startswith("$ "):
            runs = [(PROMPT[:-7], ("user", True, False)), (":/lab", ("path", True, False)),
                    ("$ ", (None, True, False)), (line[2:], ("cmd", False, False))]
        else:
            runs = parse(line)
        out.extend(wrap(runs))
    return out


def fill(style):
    color, bold, dim = style
    if color == "user":
        return PROMPT_USER
    if color == "path":
        return PROMPT_PATH
    if color == "cmd":
        return BOLD
    if color in COLORS:
        return COLORS[color]
    if dim:
        return DIM
    return BOLD if bold else FG


def render(name, raw):
    lines = to_lines(raw)
    width = int(PAD_X * 2 + COLS * CW)
    height = int(PAD_TOP + len(lines) * LH + PAD_BOTTOM)
    o = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" '
        f'viewBox="0 0 {width} {height}" role="img" aria-label="restoric terminal: {name}">',
        "<style>text{font-family:ui-monospace,SFMono-Regular,'JetBrains Mono',Menlo,"
        f"Consolas,'Liberation Mono',monospace;font-size:{FONT}px;white-space:pre}}</style>",
        f'<rect width="{width}" height="{height}" rx="10" fill="{BG}"/>',
        f'<path d="M0 10a10 10 0 0 1 10-10h{width - 20}a10 10 0 0 1 10 10v22H0z" fill="{BAR}"/>',
        '<circle cx="20" cy="16" r="6" fill="#ff5f57"/><circle cx="40" cy="16" r="6" fill="#febc2e"/>'
        '<circle cx="60" cy="16" r="6" fill="#28c840"/>',
        f'<text x="{width / 2:.0f}" y="21" fill="{DIM}" text-anchor="middle" font-size="12">'
        f"restoric-lab — {html.escape(name)}</text>",
    ]
    for i, runs in enumerate(lines):
        y = PAD_TOP + i * LH
        col = 0
        for text, style in runs:
            if text.strip():
                weight = ' font-weight="700"' if style[1] and style[0] != "cmd" else ""
                # textLength pins each run to its exact columns, whatever font renders it.
                o.append(f'<text x="{PAD_X + col * CW:.1f}" y="{y:.1f}" fill="{fill(style)}"{weight} '
                         f'textLength="{len(text) * CW:.1f}" lengthAdjust="spacingAndGlyphs">'
                         f"{html.escape(text)}</text>")
            col += len(text)
    o.append("</svg>")
    return "\n".join(o) + "\n"


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    src, dst = pathlib.Path(sys.argv[1]), pathlib.Path(sys.argv[2])
    dst.mkdir(parents=True, exist_ok=True)
    for f in sorted(src.glob("*.ansi")):
        (dst / (f.stem + ".svg")).write_text(render(f.stem, f.read_text(encoding="utf-8")), encoding="utf-8")
        print("wrote", dst / (f.stem + ".svg"))


if __name__ == "__main__":
    main()

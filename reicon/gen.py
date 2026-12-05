#!/usr/bin/env python3
"""Builds reicon/outline.idx and reicon/outline.bin from Reicon's dataset.

    git clone https://github.com/dqev/reicon /tmp/reicon
    python3 reicon/gen.py /tmp/reicon/data/icon-data.json

Every icon's Outline SVG, unchanged but for the whitespace between tags,
sorted by category and name, in chunks of 64 compressed with zlib: a
chunk is decoded only when one of its icons is drawn. outline.idx is one
line a chunk ("chunk <byte offset> <byte length>"), then one line an icon
("<name> <category> <chunk> <start> <end>", the SVG's bytes in the
decoded chunk).
"""
import json, re, sys, zlib, os

src = sys.argv[1]
here = os.path.dirname(os.path.abspath(__file__))
cats = json.load(open(src))["icons"]["categories"]
icons = []
for cat in sorted(cats):
    for name in sorted(cats[cat]):
        o = cats[cat][name].get("weights", {}).get("Outline")
        if o:
            icons.append((name, cat, re.sub(r">\s+<", "><", o["code"].strip())))
names = [n for n, _, _ in icons]
assert len(names) == len(set(names)), "icon names repeat"
CHUNK = 64
idx, blob = [], bytearray()
lines = []
for c in range(0, len(icons), CHUNK):
    raw = bytearray()
    for name, cat, svg in icons[c:c + CHUNK]:
        start = len(raw)
        raw += svg.encode()
        lines.append(f"{name} {cat} {c // CHUNK} {start} {len(raw)}")
    z = zlib.compress(bytes(raw), 9)
    idx.append(f"chunk {len(blob)} {len(z)}")
    blob += z
open(os.path.join(here, "outline.bin"), "wb").write(blob)
open(os.path.join(here, "outline.idx"), "w").write("\n".join(idx + lines) + "\n")
print(len(icons), "icons,", len(blob), "bytes compressed")

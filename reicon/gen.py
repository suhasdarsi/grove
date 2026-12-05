#!/usr/bin/env python3
"""Builds reicon/outline.idx and reicon/outline.bin from Reicon's dataset,
for the icons named in reicon/icons.txt.

    git clone https://github.com/dqev/reicon /tmp/reicon
    python3 reicon/gen.py /tmp/reicon/data/icon-data.json

icons.txt names the icons in picker order: a "## Group" line starts a
group, every other line (but "#" comments) is one icon's name. Each
icon's Outline SVG is kept unchanged but for the whitespace between tags,
in chunks of 64 compressed with zlib: a chunk is decoded only when one of
its icons is drawn. outline.idx is one line a chunk ("chunk <byte offset>
<byte length>"), then one line an icon ("<name> <group> <chunk> <start>
<end>", the group with "_" for spaces, the SVG's bytes in the decoded
chunk).
"""
import json, re, sys, zlib, os

src = sys.argv[1]
here = os.path.dirname(os.path.abspath(__file__))
outline = {}
for cat, icons in json.load(open(src))["icons"]["categories"].items():
    for name, icon in icons.items():
        o = icon.get("weights", {}).get("Outline")
        if o:
            outline[name] = re.sub(r">\s+<", "><", o["code"].strip())
icons, group = [], None
for line in open(os.path.join(here, "icons.txt")):
    line = line.strip()
    if line.startswith("## "):
        group = line[3:].strip().replace(" ", "_")
        continue
    if not line or line.startswith("#"):
        continue
    assert group, f"{line}: no group above it"
    assert line in outline, f"{line}: not a Reicon outline icon"
    icons.append((line, group, outline[line]))
names = [n for n, _, _ in icons]
assert len(names) == len(set(names)), "icon names repeat"
CHUNK = 64
idx, blob, lines = [], bytearray(), []
for c in range(0, len(icons), CHUNK):
    raw = bytearray()
    for name, grp, svg in icons[c:c + CHUNK]:
        start = len(raw)
        raw += svg.encode()
        lines.append(f"{name} {grp} {c // CHUNK} {start} {len(raw)}")
    z = zlib.compress(bytes(raw), 9)
    idx.append(f"chunk {len(blob)} {len(z)}")
    blob += z
open(os.path.join(here, "outline.bin"), "wb").write(blob)
open(os.path.join(here, "outline.idx"), "w").write("\n".join(idx + lines) + "\n")
print(len(icons), "icons,", len(blob), "bytes compressed")

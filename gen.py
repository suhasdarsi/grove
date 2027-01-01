#!/usr/bin/env python3
"""Writes the Blood sources that hold files: Blood has no way to embed one.

    python3 gen.py          writes them
    python3 gen.py --check  fails when one is out of date

cli/guide_text.blood holds cli/guide.md, core/icon_names.blood the names and groups of
reicon/outline.idx, core/letters.blood how accented letters come apart, app/icon_shapes.blood the icons, the interface's own too, drawn small, and app/start_text.blood the
page a new folder of notes begins with (app/getting_started.md).
"""
import base64, math, os, re, sys, unicodedata, zlib

ROOT = os.path.dirname(os.path.abspath(__file__))


def raw(text):
    marks = "#"
    while '"' + marks in text:
        marks += "#"
    return 'r%s"%s"%s' % (marks, text, marks)


def read(*parts):
    with open(os.path.join(ROOT, *parts), encoding="utf-8") as f:
        return f.read()


def guide():
    return ("/// What `twig help` prints. Written by gen.py from cli/guide.md.\nnamespace grove.cli\n\n"
            "pub const GUIDE: str = %s\n" % raw(read("cli", "guide.md")))


def icons():
    rows = []
    for line in read("reicon", "outline.idx").splitlines():
        f = line.split()
        if len(f) == 5:
            rows.append("%s %s" % (f[0], f[1].replace("_", " ")))
    return ("/// Every icon's name and group, in the picker's order. Written by gen.py from\n"
            "/// reicon/outline.idx.\nnamespace grove.core\n\n"
            "priv const ICON_LIST: str = %s\n" % raw("\n".join(rows)))


def letters():
    """Canonical equivalence, as Unicode 3.2 has it: what macOS's file systems go by, and the same
    from every Python. The letters macOS keeps whole in a name are left out."""
    u = unicodedata.ucd_3_2_0
    kept = lambda c: 0x2000 <= c <= 0x2FFF or 0xF900 <= c <= 0xFAFF or c > 0xFFFF
    parts, marks, whole = [], [], []
    for c in range(0x80, 0x10000):
        if 0xAC00 <= c <= 0xD7A3 or 0xD800 <= c <= 0xDFFF or kept(c):
            continue
        ch = chr(c)
        d = u.decomposition(ch)
        if d and d[0] != "<":
            two = [int(x, 16) for x in d.split()] + [0]
            parts.append((c, two[0], two[1]))
            if u.normalize("NFC", ch) != ch:
                whole.append(c)
        if u.category(ch)[0] == "M":
            marks.append((c, u.combining(ch)))
    flat = lambda rows: "\n".join("    " + ", ".join(str(n) for n in rows[i:i + 24]) for i in range(0, len(rows), 24))
    table = lambda about, name, rows: "/// %s\npriv const %s: [u32; %d] = [\n%s\n]\n" % (about, name, len(rows), flat(rows))
    return ("/// How letters with accents come apart, in Unicode 3.2, as macOS's file systems have it. Written by\n"
            "/// gen.py.\nnamespace grove.core\n\n"
            + table("The letters that come apart, in order; and, at the same place, into which two (0: only one).", "WHOLE", [p[0] for p in parts]) + "\n"
            + table("The first of the two.", "FIRST", [p[1] for p in parts]) + "\n"
            + table("The second.", "SECOND", [p[2] for p in parts]) + "\n"
            + table("The marks that go on a letter, in order, each as its number * 256 + its combining class.", "MARKS", [c * 256 + k for c, k in marks]) + "\n"
            + table("The letters of WHOLE that composing never makes.", "NEVER_MADE", whole))


# ---- the icons, drawn as SIDE x SIDE shades of 0 to 15: Blood's UI takes images, not SVG

SIDE, FINE = 40, 4


def bezier(p0, p1, p2, p3):
    for i in range(1, 9):
        t = i / 8
        u = 1 - t
        yield tuple(u * u * u * a + 3 * u * u * t * b + 3 * u * t * t * c + t * t * t * d for a, b, c, d in zip(p0, p1, p2, p3))


def arc(p0, rx, ry, turn, large, sweep, p1):
    """An elliptical arc as points, by SVG's own rule for finding its centre."""
    c, s = math.cos(math.radians(turn)), math.sin(math.radians(turn))
    dx, dy = (p0[0] - p1[0]) / 2, (p0[1] - p1[1]) / 2
    x, y = c * dx + s * dy, c * dy - s * dx
    grow = max(1.0, math.sqrt(x * x / (rx * rx) + y * y / (ry * ry)))
    rx, ry = rx * grow, ry * grow
    under = (rx * y) ** 2 + (ry * x) ** 2
    k = math.sqrt(max(0.0, ((rx * ry) ** 2 - under) / under)) * (1 if large != sweep else -1)
    cx, cy = k * rx * y / ry, -k * ry * x / rx
    a = math.atan2((y - cy) / ry, (x - cx) / rx)
    b = math.atan2((-y - cy) / ry, (-x - cx) / rx)
    if sweep and b < a:
        b += 2 * math.pi
    if not sweep and b > a:
        b -= 2 * math.pi
    for n in range(1, 17):
        t = a + (b - a) * n / 16
        px, py = cx + rx * math.cos(t), cy + ry * math.sin(t)
        yield (c * px - s * py + (p0[0] + p1[0]) / 2, s * px + c * py + (p0[1] + p1[1]) / 2)


def outline(d):
    """A path's subpaths as lists of points, and whether each is closed."""
    parts = re.findall(r"[A-Za-z]|-?(?:\d+\.\d*|\.\d+|\d+)(?:e-?\d+)?", d)
    subs, at, start, last, i, cmd = [], (0.0, 0.0), (0.0, 0.0), None, 0, ""

    def take(n):
        nonlocal i
        got = [float(v) for v in parts[i:i + n]]
        i += n
        return got
    while i < len(parts):
        if parts[i].isalpha():
            cmd = parts[i]
            i += 1
        rel, up = cmd.islower(), cmd.upper()
        ox, oy = at if rel else (0.0, 0.0)
        curve = None
        if up == "Z":
            subs[-1][1] = True
            at = start
        elif up == "M":
            x, y = take(2)
            at = start = (ox + x, oy + y)
            subs.append([[at], False])
            cmd = "l" if rel else "L"
        elif up in "LHV":
            if up == "L":
                x, y = take(2)
                at = (ox + x, oy + y)
            elif up == "H":
                at = (ox + take(1)[0], at[1])
            else:
                at = (at[0], oy + take(1)[0])
            subs[-1][0].append(at)
        elif up in "CS":
            if up == "C":
                a, b = take(2)
                p1 = (ox + a, oy + b)
            else:
                p1 = (2 * at[0] - last[0], 2 * at[1] - last[1]) if last else at
            a, b, x, y = take(4)
            curve = (ox + a, oy + b)
            end = (ox + x, oy + y)
            subs[-1][0].extend(bezier(at, p1, curve, end))
            at = end
        elif up == "A":
            # Flags may be written without a space after them, so they are read a digit at a time.
            rx, ry, turn = take(3)
            flags = []
            while len(flags) < 2:
                flags.append(int(parts[i][0]))
                parts[i] = parts[i][1:]
                if not parts[i]:
                    i += 1
            x, y = take(2)
            end = (ox + x, oy + y)
            subs[-1][0].extend(arc(at, rx, ry, turn, flags[0], flags[1], end))
            at = end
        else:
            sys.exit("an icon's path has %s, which gen.py does not draw" % cmd)
        last = curve
    return subs


def shapes(svg):
    """(subpaths, filled, stroke width or 0, even-odd) for each shape."""
    top = {}
    for around in re.findall(r"<(?:svg|g)\b([^>]*)>", svg):
        top.update(re.findall(r'([\w-]+)="([^"]*)"', around))
    for tag, attrs in re.findall(r"<(path|line|rect|circle|polyline)\b([^>]*)>", re.sub(r"<defs>.*?</defs>", "", svg)):
        a = dict(re.findall(r'([\w-]+)="([^"]*)"', attrs))
        n = lambda k: float(a.get(k, 0))
        if tag == "path":
            subs = outline(a["d"])
        elif tag == "line":
            subs = [[[(n("x1"), n("y1")), (n("x2"), n("y2"))], False]]
        elif tag == "polyline":
            v = [float(q) for q in re.findall(r"-?[\d.]+", a["points"])]
            subs = [[list(zip(v[::2], v[1::2])), False]]
        elif tag == "circle":
            k, r, x, y = 0.5523 * n("r"), n("r"), n("cx"), n("cy")
            subs = outline("M%f %fC%f %f %f %f %f %fC%f %f %f %f %f %fC%f %f %f %f %f %fC%f %f %f %f %f %fZ" % (
                x + r, y, x + r, y + k, x + k, y + r, x, y + r, x - k, y + r, x - r, y + k, x - r, y,
                x - r, y - k, x - k, y - r, x, y - r, x + k, y - r, x + r, y - k, x + r, y))
        else:
            x, y, w, h = n("x"), n("y"), n("width"), n("height")
            subs = [[[(x, y), (x + w, y), (x + w, y + h), (x, y + h)], True]]
        stroked = a.get("stroke", top.get("stroke", "none")) != "none"
        yield (subs, a.get("fill", "none" if stroked or "<g" in svg and top.get("fill") == "none" else "currentColor") != "none",
               float(a.get("stroke-width", top.get("stroke-width", 1.5))) if stroked else 0, a.get("fill-rule") == "evenodd")


def drawn(svg, turned=False):
    n = SIDE * FINE
    on = [bytearray(n) for _ in range(n)]
    scale = n / 24
    for subs, filled, stroked, evenodd in shapes(svg):
        if turned:
            subs = [[[(y, 24 - x) for x, y in pts], closed] for pts, closed in subs]
        for row in range(n) if filled else ():
            y, hits = (row + 0.5) / scale, []
            for pts, _ in subs:
                for (x0, y0), (x1, y1) in zip(pts, pts[1:] + pts[:1]):
                    if (y0 <= y) != (y1 <= y):
                        hits.append((x0 + (y - y0) * (x1 - x0) / (y1 - y0), 1 if y1 > y0 else -1))
            hits.sort()
            wind = 0
            for (a, way), (b, _) in zip(hits, hits[1:]):
                wind += 1 if evenodd else way
                if wind % 2 if evenodd else wind:
                    for c in range(max(0, round(a * scale)), min(n, round(b * scale))):
                        on[row][c] = 1
        for pts, closed in subs if stroked else ():
            for (x0, y0), (x1, y1) in zip(pts, pts[1:] + (pts[:1] if closed else [])):
                dx, dy = x1 - x0, y1 - y0
                size = dx * dx + dy * dy or 1e-9
                for row in range(max(0, int((min(y0, y1) - stroked / 2 - 0.05) * scale)), min(n, int((max(y0, y1) + stroked / 2 + 0.05) * scale) + 1)):
                    for c in range(max(0, int((min(x0, x1) - stroked / 2 - 0.05) * scale)), min(n, int((max(x0, x1) + stroked / 2 + 0.05) * scale) + 1)):
                        px, py = (c + 0.5) / scale - x0, (row + 0.5) / scale - y0
                        t = min(1, max(0, (px * dx + py * dy) / size))
                        if (px - t * dx) ** 2 + (py - t * dy) ** 2 <= (stroked / 2) ** 2:
                            on[row][c] = 1
    out = bytearray()
    for y in range(SIDE):
        shades = [sum(sum(on[y * FINE + k][x * FINE:x * FINE + FINE]) for k in range(FINE)) * 15 // (FINE * FINE) for x in range(SIDE)]
        out += bytes(a * 16 + b for a, b in zip(shades[::2], shades[1::2]))
    return bytes(out)


def icon_shapes():
    with open(os.path.join(ROOT, "reicon", "outline.bin"), "rb") as f:
        blob = f.read()
    chunks, all_of = [], bytearray()
    for line in read("reicon", "outline.idx").splitlines():
        f = line.split()
        if f[0] == "chunk":
            chunks.append(zlib.decompress(blob[int(f[1]):int(f[1]) + int(f[2])]))
        else:
            all_of += drawn(chunks[int(f[2])][int(f[3]):int(f[4])].decode())
    own = sorted(f[:-4] for f in os.listdir(os.path.join(ROOT, "app", "icons")) if f.endswith(".svg"))
    for name in own:
        all_of += drawn(read("app", "icons", name + ".svg"))
    # The ones the app turns on their side: a quarter turn back, from right to up.
    for name in ("arrow", "chevron"):
        own.append(name + "-up")
        all_of += drawn(read("app", "icons", name + "-right.svg"), turned=True)
    z = zlib.compressobj(9, zlib.DEFLATED, -15)
    text = base64.b64encode(z.compress(bytes(all_of)) + z.flush()).decode()
    return ("/// Every icon, the picker's in its order and then the interface's, as %d rows of %d shades of 0 to 15, two a byte; deflated,\n"
            "/// in base64. Written by gen.py from reicon/outline.bin\n/// and app/icons.\nnamespace grove.app\n\n"
            "const ICON_SIDE: u64 = %d\n"
            "/// The interface's own icons (app/icons), drawn after the picker's.\nconst OWN_ICONS: str = \"%s\"\npriv const ICON_SHAPES: str = \"%s\"\n" % (SIDE, SIDE, SIDE, " ".join(own), text))


def start_text():
    return ("/// The first page of a new folder of notes; %%s is the folder. Written by gen.py from\n"
            "/// app/getting_started.md.\nnamespace grove.app\n\nconst GETTING_STARTED: str = %s\n" % raw(read("app", "getting_started.md")))


def main():
    stale = []
    for path, text in (("cli/guide_text.blood", guide()), ("core/icon_names.blood", icons()), ("core/letters.blood", letters()),
                       ("app/icon_shapes.blood", icon_shapes()), ("app/start_text.blood", start_text())):
        full = os.path.join(ROOT, path)
        have = open(full, encoding="utf-8").read() if os.path.exists(full) else None
        if have == text:
            continue
        if "--check" in sys.argv:
            stale.append(path)
        else:
            with open(full, "w", encoding="utf-8") as f:
                f.write(text)
    if stale:
        sys.exit("out of date: %s; run python3 gen.py" % ", ".join(stale))


main()

"""Makes Twig's copies of Podkova (app/fonts/Podkova-*.ttf) from the font's own 400 and 600.

    python3 packaging/podkova.py FOLDER     needs fontTools; FOLDER holds Podkova-400.ttf and -600.ttf

Those two are Podkova-Regular.ttf and Podkova-SemiBold.ttf from fonts/ttf in github.com/cyrealtype/Podkova
(the files here are from its commit e321080), renamed. Web copies of the font lack most letters.

Twig measures text letter by letter, so its copies have no kerning and no joined letters: words then
measure as they draw. Podkova has no italic, so a slant of 10 degrees is made. The Open Font License
allows both, and Podkova reserves no name.
"""
import math
import os
import sys

from fontTools.pens.recordingPen import DecomposingRecordingPen
from fontTools.pens.transformPen import TransformPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont

SLANT = 10
OUT = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "app", "fonts")


def plain(font):
    for table, tag in (("GPOS", "kern"), ("GSUB", "liga")):
        if table in font:
            for record in font[table].table.FeatureList.FeatureRecord:
                if record.FeatureTag == tag:
                    record.Feature.LookupListIndex = []
                    record.Feature.LookupCount = 0


def slant(font, weight):
    glyphs, made = font.getGlyphSet(), {}
    lean = (1, 0, math.tan(math.radians(SLANT)), 1, -35, 0)
    for name in font.getGlyphOrder():
        drawn, pen = DecomposingRecordingPen(glyphs), TTGlyphPen(None)
        glyphs[name].draw(drawn)
        drawn.replay(TransformPen(pen, lean))
        made[name] = pen.glyph()
    for name, glyph in made.items():
        font["glyf"][name] = glyph
    # Hinting fits the upright shapes only.
    for table in ("fpgm", "prep", "cvt ", "gasp"):
        if table in font:
            del font[table]
    font["post"].italicAngle = -SLANT
    for record in font["name"].names:
        if record.nameID in (1, 4, 16):
            record.string = f"Podkova Slanted {weight}"
        if record.nameID == 6:
            record.string = f"Podkova-Slanted-{weight}"


for weight in ("400", "600"):
    for slanted in (False, True):
        font = TTFont(os.path.join(sys.argv[1], f"Podkova-{weight}.ttf"), recalcTimestamp=False)
        if slanted:
            slant(font, weight)
        plain(font)
        font.save(os.path.join(OUT, f"Podkova-{'Slanted-' if slanted else ''}{weight}.ttf"))

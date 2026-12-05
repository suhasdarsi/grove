# Reicon outline set (tag icons)

A curated set of [Reicon](https://reicon.dev/icons?weight=outline)'s
Outline weight, 159 of its 2,627 icons, for the icons a tag can have:
kinds of notes and things, in groups (Writing, People, Reading, …). Source:
[dqev/reicon at d18d154](https://github.com/dqev/reicon/tree/d18d154d1e53c86eda624203f32c4e5f5beeb63e),
`data/icon-data.json`. Each SVG is upstream's outline entry in its 24 × 24,
`fill="none"` SVG element, paths unchanged; Grove draws it in the tag's
colour.

- `icons.txt`: the set, in picker order: `## Group` lines, then one icon
  name a line. Change the set here and regenerate.
- `outline.bin`: the SVGs, in that order, in zlib chunks of 64 icons
  (112 KB). A chunk is decoded when one of its icons is first drawn; a
  few stay decoded.
- `outline.idx`: `chunk <offset> <length>` lines, then
  `<name> <group> <chunk> <start> <end>` per icon (`_` for a space in the
  group). Read on first use.
- `gen.py`: makes both from icons.txt and upstream's dataset:
  `python3 reicon/gen.py <reicon>/data/icon-data.json`.

Reicon is © 2025 REICON, under the [MIT License](LICENSE). Reicon credits
[Solar Icons](https://solar-icons.vercel.app/) by 480 Design
([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)) and
[Zappicon](https://zappicon.com/) ([license](https://zappicon.com/license))
for base icon elements.

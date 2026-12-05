# Reicon outline set (tag icons)

Every icon of [Reicon](https://reicon.dev/icons?weight=outline)'s Outline
weight, 2,627 of them, for the icons a tag can have. Source:
[dqev/reicon at d18d154](https://github.com/dqev/reicon/tree/d18d154d1e53c86eda624203f32c4e5f5beeb63e),
`data/icon-data.json`. Each SVG is upstream's outline entry in its 24 × 24,
`fill="none"` SVG element, paths unchanged; Grove draws it in the text
colour.

- `outline.bin`: the SVGs, by category then name, in zlib chunks of 64
  icons (1.2 MB; 4.8 MB raw). A chunk is decoded when one of its icons is
  first drawn; a few stay decoded.
- `outline.idx`: `chunk <offset> <length>` lines, then
  `<name> <category> <chunk> <start> <end>` per icon. Read on first use.
- `gen.py`: makes both: `python3 reicon/gen.py <reicon>/data/icon-data.json`.

Reicon is © 2025 REICON, under the [MIT License](LICENSE). Reicon credits
[Solar Icons](https://solar-icons.vercel.app/) by 480 Design
([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)) and
[Zappicon](https://zappicon.com/) ([license](https://zappicon.com/license))
for base icon elements.

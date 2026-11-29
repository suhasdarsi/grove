# Grove design

Written by Lens (design), 2026-11-29, from Quiet (github.com/s1dashu/quiet-md)
and Logseq. Kept by Orbit. Values here are decisions, not suggestions; a value
that MyGo cannot draw is raised, not quietly replaced.

## 1. Feeling

Grove should feel like writing in a quiet room with nothing between you and
the page: no boxes, no chrome competing for attention, one calm accent color
doing the signaling. From Quiet we take the restraint: flush surfaces, no
border-plus-shadow, one small token set, one ring-and-shadow treatment reused
wherever a popover appears, and its refusal to decorate.

What Quiet does not need and Grove must have: Quiet is one flat document;
Grove's unit is the block, nested to any depth, referenced from other pages,
carrying state (TODO, DONE), and read both forwards (a page) and backwards
(what links here). So Grove needs a small, consistent vocabulary for depth
(indent and a guide line), structure (bullet, collapse arrow) and reference
(link, tag, block reference, backlink), added with the same restraint.

## 2. Tokens

`color @ n%` is that color at that opacity over the surface beneath.

| Token | Light | Dark |
|---|---|---|
| `background` (window; the sidebar sits on it) | `#FAFAF9` | `#19191C` |
| `surface` (the note) | `#FFFFFF` | `#222226` |
| `text/primary` | `#18181B` | `#F4F4F5` |
| `text/secondary` | `#52525B` | `#B4B4BC` |
| `text/tertiary` | `#A1A1AA` | `#71717A` |
| `accent` (focus, active nav, buttons, caret) | `#4F46E5` | `#818CF8` |
| `link` (`[[links]]`) | `#2563EB` | `#60A5FA` |
| `tag` (`#tags`) | `#0D9488` | `#2DD4BF` |
| `selection` (several blocks chosen) | `accent @ 14%` | `accent @ 18%` |
| `hover` (row, bullet) | `#000000 @ 4%` | `#FFFFFF @ 8%` |
| `divider`, popover ring | `#E4E4E7` | `#38383C` |
| `highlight` (`==text==`, solid; text stays `text/primary`; radius 4, padding 2 by 4, no ring) | `#FEF3C7` | `#422006` |
| `task/doing` | `#D97706` | `#FBBF24` |
| `task/done` | `#059669` | `#34D399` |
| `task/canceled` | `#F43F5E` | `#FB7185` |

### Surfaces, rings, shadows

- **Elevated surfaces** (popovers, autocomplete, the search palette): a 0.5pt
  `divider` ring and a soft drop shadow, `0 4px 16px rgba(0,0,0,.08)` light,
  `rgba(0,0,0,.4)` dark. Radius 12. This is the one elevated treatment in the
  app; it is never redesigned per component.
- **The note**: radius 0, flush to the window's top, right and bottom, no
  gutter. Set apart from the sidebar only by a shadow on its left edge,
  `-6px 0 12px rgba(0,0,0,.06)` light. In dark a black shadow does not read:
  a 1px `divider` hairline on the note's left edge plus a faint
  `rgba(0,0,0,.5)` shadow.
- **Base radius** 8 for everything else (buttons, inputs, inline chips).
  Continuous (squircle) corners if MyGo draws them, circular otherwise.

### Type

One family for interface and content: in an outliner the block text is the
interface. Bundled, so it looks the same everywhere.

- **Inter** (OFL): Regular 400, Medium 500, Semibold 600.
- **JetBrains Mono** (OFL): code, inline code, timestamps, priorities.

| Element | Size | Weight | Line height |
|---|---|---|---|
| Block text | 15 | 400 | 1.5 |
| Page title | 28 | 600 | 1.25 |
| Journal day heading | 18 | 600 | 1.3 |
| Sidebar item, menu row | 13 | 400 (500 active) | 1.4 |
| Sidebar section label | 11, uppercase, +0.04em | 500 | 1.4 |
| Meta (breadcrumbs, counts, properties) | 12 to 13 | 400 | 1.3 |
| Inline code, mono | 13 | 400 | 1.4 |

### Spacing

Base 4. Scale: 4, 8, 12, 16, 24, 32, 48.

## 3. The outline

- **Bullet**: a 6px filled circle, `text/tertiary` at rest, `text/secondary`
  when its row is hovered, `accent` when its block is being edited. Centered
  on the first line of the block's text.
- **Collapsed with children**: the bullet gains a 1.5px `divider` ring, so a
  folded block is known even when its arrow is hidden.
- **Indent step**: 24 per level.
- **Guide line**: 1px vertical, `divider @ 40%`, from a parent's bullet down
  to its last child shown, only under an open parent with children. Faint
  enough to read as structure, not as a grid.
- **Collapse arrow**: a 10px triangle one step left of the bullet. At rest it
  shows only on a collapsed block; on an open block with children it shows
  on row hover; never on a leaf.
- **Gap**: 6px between block rows, the same at every depth.
- **Editing**: the block being edited gets a wash of `hover` across the
  content width (no box, no border) and shows its Markdown: the punctuation
  (`**`, `[[`, `]]`, `#`) in `text/tertiary`, the words in `text/primary`.
  The caret is `accent`.
- **Several blocks chosen**: one continuous band of `selection` across the
  content width, not a box per block. Bullets keep their color.
- **`[[links]]`**: brackets `text/tertiary`, the name in `link` at 500, no
  underline at rest, underlined on hover.
- **`#tags`**: `tag` at 500, with the `#`, no pill, no background.
- **Block references `((…))`**: an inline chip: the block's text in
  `text/secondary` italic on `hover`, a 0.5pt `divider` ring, radius 4,
  padding 2 by 6.
- **Styles that overlap**: MyGo does not nest inline styles. The color of a
  link or tag always wins over bold, italic, strikethrough and code.
- **Zoomed block**: its text is drawn as a title, 20/600, at the 64 inset,
  the breadcrumb above it in the 12px meta style, 32 below before its
  children.
- **Tasks**: a 14px square checkbox, radius 4. TODO: outline only, in
  `text/tertiary`. DOING: outline and text in `task/doing`. DONE: filled with
  a check, the text struck through in `text/tertiary`. CANCELED: filled with
  a cross, struck through, `task/canceled`. Priorities (`[#A]`) in JetBrains
  Mono, `text/tertiary`, before the text.

## 4. The page

- **Title**: 28/600, 48 from the note's top and 64 from its left. That 64 is
  the content column's standing margin: the outline and the properties keep
  it too.
- **Line length**: the content column is at most 760 wide, at the 64 left
  inset; it is not centered.
- **Journal**: a stack of days, today first. Each day is a small page: an
  18/600 heading (weekday in `text/secondary`, date in `text/primary`), then
  its outline. 48 between days.
- **Page properties**: a compact `key:: value` block under the title, before
  the outline: 13px rows, keys `text/tertiary`, values `text/primary` at 400 (links
  and tags keep their colors, the name at 500), 8 above and below, no border.
  At rest no `::` and no `[[ ]]` are shown; raw text only while the row is
  edited.
- **References**: after the outline, under a 12px uppercase `text/secondary`
  label ("3 linked references") and a full-width `divider @ 40%` line. Each
  shows the source page's name in `link`, then the referring block in small
  (the same bullet and indent, 14px). Unlinked references are a section of
  their own below, closed until opened.

## 5. The window

- **Sidebar**: 240 wide, directly on `background`: no fill, border or shadow.
  Sections Journal, Favorites, Recent, All pages, each with an 11px uppercase
  `text/tertiary` label; rows 28 tall at 13px; `hover` wash on hover; the
  page shown in `accent` text on a `selection` wash.
- **No top bar.** The note starts at the top of the window. The only standing
  controls are a ghost "Search ⌘K" at the top right over the note and the
  sidebar toggle, both text only.
- **Search (⌘K)**: a centered overlay 560 wide, at most 60% of the window's
  height, the elevated treatment. A 44px input row, one `divider` line, then
  results in the sidebar's row style. Matched characters bold in `accent`.
- **Right sidebar**: opens a second page; at least 420 wide, resizable; a
  stack of pages and blocks. Set apart from the note exactly as the note is
  from the sidebar. Each item has a small `text/tertiary` breadcrumb header
  with a close button shown on hover.
- **Autocomplete (`[[`, `/`)**: under the caret, 280 wide, the elevated
  treatment, rows 32 tall with a 16px glyph, the chosen row washed in
  `hover`.

## 6. Motion

| What | How |
|---|---|
| Collapse, expand | 150ms ease-out height, 100ms fade of the children |
| Opening a page | 120ms crossfade of the content column; the sidebar never moves |
| Popover, autocomplete, palette open | 120ms, scale 0.98 to 1 with a fade |
| The same closing | 80ms fade, no scale |
| Right sidebar | 200ms width, ease-in-out |
| Row and bullet hover | 80ms |

Never animated: typing, the caret, text as it is typed, a task's color when
toggled, resizing, scrolling (the system's own).

## 7. What review watches for

1. **Borders creeping back.** The sidebar, the note and block rows have none.
   Any border there is a regression.
2. **Guide lines and arrows always on.** That is how it starts to look like
   Logseq. Arrows on open blocks appear on hover only.
3. **One font size everywhere.** 13px chrome and 15px block text are two
   styles.
4. **Selection or hover drawn as a border or outline** rather than a wash.
   The editing wash and the selection band have radius 0.
5. **Dark as an inversion of light.** It is a second pass: check
   `text/secondary` in the sidebar and that the note's left edge still reads.

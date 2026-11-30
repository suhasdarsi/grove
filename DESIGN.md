# Grove design

Written by Lens (design), 2026-11-29, from Quiet (github.com/s1dashu/quiet-md)
and Logseq. Kept by Orbit. Values here are decisions, not suggestions; a value
that MyGo cannot draw is raised, not quietly replaced.

## 0. Revision 2 (2026-11-30): the owner's review. This section wins over everything below.

The owner used the app on a large screen and found it unpolished. Quiet's own
values, read from its source (`src/theme.rs`, `assets/themes/craft.css`) and
its window on the owner's Mac, replace the invented palette in section 2.
Grove stays an outliner: take Quiet's look, not its features.

**Layout**
- The content column is **centered** in the note pane, 820 wide at most
  (Quiet's page width). Title, properties, outline, references and every
  journal day share that one column and its left edge. Never left-aligned
  with empty space on the right.
- Sidebar 280 wide (min 240), on the window color.
- A slim header row over the note, no fill and no line: back and forward,
  then the breadcrumb (13px, caption color, the current page in text color)
  on the left; search and a "more" menu as icons on the right.
- Sidebar rows and menu rows carry a 16px line icon before the label.

**Type: one scale, used everywhere. No other sizes.**

| Style | Size / line | Weight | Used for |
|---|---|---|---|
| title | 34 / 44 | 700 | a page's title AND a journal day's heading, in the journal feed and on the day's own page: the same style in both places |
| h1, h2, h3 | 21/27, 19/25, 18/24 | 700, 700, 600 | `#`, `##`, `###` blocks; the zoomed block's title is h1 |
| body | 15 / 22 | 400 (bold 700) | block text |
| ui | 13 / 18 | 400 (500 selected) | sidebar rows, menus, breadcrumb, properties, palette rows |
| caption | 12 / 16 | 500 | section labels, counts, reference headers |
| mono | 13 / 20 | 400 | code |

Font: **Paper Mono** (OFL, bundled) for all interface and editor text, code
included. See 0.11, which replaces the system font, Inter and JetBrains Mono.

**Color, light** (Quiet's "Craft" look)

| Token | Value |
|---|---|
| window, sidebar | `#EFF0F1` |
| note | `#FFFFFF` |
| text | `#1F2225` |
| caption (secondary) | `#737477` |
| placeholder (tertiary: bullets, dimmed punctuation) | `#9C9FA0` |
| accent, caret, checked task | `#3A85F7` |
| link | `#105592`, hover `#144571` |
| tag | `#008658` |
| text selection | accent @ 24% |
| editing wash | black @ 4.5% |
| chosen blocks | accent @ 14% |
| row hover, menu hover | black @ 4.5% |
| sidebar row chosen | black @ 7.2%, label in text color (not accent) |
| sidebar label | text @ 85% |
| divider | black @ 6%; border black @ 8% |
| popover | `#FAFAFA`, border black @ 8%, radius 12, soft shadow |
| inline code | `#F8F8F8` with a `#E2E3E3` rim, radius 3 |
| highlight | `#FFF100` @ 35% |
| task box | 17px, radius 5, rim black @ 22%; DONE filled accent with a white check, its text at 50% struck through |
| doing / canceled | `#D97C00` / `#CB0424` |

**Color, dark**: note `#1C1C1C`, window and sidebar a step apart from it as
in Quiet's window, raised surfaces (menus, palette) `#2C2C2E`; text
`#E6E6E6`-range; every other color is the light one with its lightness
mirrored, vivid colors kept (accent stays `#3A85F7`-like). Lens sets the
exact values.

**Journal navigation**
- "Journals" in the sidebar opens the feed: today first, earlier days below,
  loading on scroll.
- A day's own page has previous-day and next-day arrows beside its title
  (keys `g p` and `g n`, as Logseq), and the date opens a small month
  calendar to jump to any day; days with notes are marked.
- "Today" (`g j` goes to journals) always returns to today.

### 0.9 Revision 2.1 (2026-11-30): measured on Quiet by Lens. Wins over the rest of Section 0 where they differ.

Dark theme, exact:

| Token | Value |
|---|---|
| window, sidebar | `#141414` |
| note | `#1C1C1C` |
| raised (menu, palette, popover) | `#2C2C2E` |
| text primary / secondary / tertiary | `#E8E8E8` / `#9A9A9D` / `#6E6E71` |
| accent, caret, checked | `#3A85F7` |
| link / link hover | `#5B9BD9` / `#7FB3E8` |
| tag | `#34C796`, weight 500 at most |
| selection | accent @ 28% |
| editing wash, hover | white @ 6% |
| chosen blocks | accent @ 18% |
| sidebar chosen row | white @ 9%, label in text colour |
| divider / border | white @ 8% / white @ 10% |
| inline code | `#262626`, rim `#3A3A3C` |
| highlight | `#4A3F00`, text stays primary |
| doing / canceled | `#E0983A` / `#E24C5E` |

Rules:
- Bullets stay one shape at every depth (a hollow ring is reserved for "collapsed").
- Previous/next day arrows, "Today" and the calendar belong to a day's own page, not to each day in the feed. The calendar opens from the date title or the header's calendar icon, anchored under what was clicked, and never covers the title.
- Cmd+K palette: centered overlay, 560 wide, raised surface, radius 12; when the query is empty it lists "Recent"; each row has a 16px icon; footer hint "↑↓ to select, Enter to open" in caption style; task markers and priorities in result rows are drawn as in the outline, never as raw text.
- Reference excerpts follow the outline's rendering rules (dimmed `[[ ]]`, tag and link colours, task boxes).
- Slash menu: two labelled groups (Basic, Common), 32px rows with icon and label.
- Breadcrumb: at most three segments shown, middle ones collapse to "…"; current segment in text colour, weight 500.
- "More" menu holds only what Grove has: Add to favorites, Rename, Copy page as Markdown, Open in sidebar, Delete page, Keyboard shortcuts, Settings. No page-width, focus-mode, export or note-type items.
- Sections 2 and 4 below still say 28/600 title, 18/600 day heading, 760 not centered, 240 sidebar, "no top bar": all void.

### 0.10 Revision 2.2 (2026-11-30): owner review of the sidebar, measured on the owner's own Quiet screenshot. Wins over everything above where they differ.

- **No title bar and no app name.** The window has no separate title strip and never draws "Grove" in it. Content runs to the top edge of the window; the close/minimise/zoom buttons sit inside the sidebar's top-left corner, as in Quiet. The top 52pt of the sidebar is an empty drag area holding only those buttons (and, at its right end, the sidebar toggle); the first row starts below it. With the sidebar hidden, the buttons sit over the header row and the header's controls start after them (left inset 80). The header row and the sidebar's top strip drag the window; double-click zooms.
- **Dark sidebar is lighter than the note, not darker.** Dark `window, sidebar` = `#242525` (was `#141414`); note stays `#1D1D1D` (was `#1C1C1C`). Raised surfaces stay `#2C2C2E`.
- **No line between sidebar and note**, in either theme: the two fills meeting is the whole seam. Remove the divider.
- Sidebar chosen row, dark: white @ 7% on the new fill. Section label and icons unchanged.
- Light theme values unchanged (`#EFF0F1` sidebar, `#FFFFFF` note), also with no divider line.
- The sidebar keeps Grove's own content (Journals, favorites, recent, all pages). Nothing from Quiet's sidebar content is copied, and no app or folder name is added at its top.

### 0.11 Revision 2.3 (2026-11-30): Paper Mono and the Getting started page, designed by Lens at the owner's request; onboarding cut back to a plain page by the owner the same day. Wins over everything above where they differ.

**Font: Paper Mono everywhere**

- One family, "Paper Mono" (SIL OFL 1.1, variable weight 100 to 800), for every piece of text Grove draws: sidebar, menus, title, blocks, code. `fontText` and `fontMono` both name it. The font file and `PaperMono-OFL.txt` ship in `app/fonts/`; Inter and JetBrains Mono are removed once nothing uses them. No system-font fallback: Grove looks the same on every machine.
- Weights used: 400, 500, 600, 700. If MyGo cannot pick weights from the variable file, bundle static instances at those four.
- Scale changes (the table in section 0 otherwise stands):

| Style | Was | Now |
|---|---|---|
| body | 15 / 22 | 15 / 24 |
| title, h1, h2, h3 | tracking 0 | tracking -0.01em, if MyGo can set it |
| caption used as an uppercase section label (JOURNAL, PAGES) | as typed | uppercase, +0.06em tracking, if MyGo can set it |

- ui stays 13 / 18, caption 12 / 16, mono 13 / 20. (Code and prose now differ only by the code fill, not by face.)
- Mono runs 10 to 12% wider than Inter. The 820 column holds about 75 to 80 characters at 15px, which is right. Sidebar labels at 280 truncate sooner: they end in an ellipsis, never wrap, never clip mid-glyph.
- Italic: Paper Mono has no italic file. `*emphasis*` is drawn with MyGo's synthetic slant if it has one; raise it if it does not.

**Getting started page (replaces Welcome.md). This is the whole of onboarding.**

- No new components. Onboarding is one ordinary page, drawn by the outline exactly as any other page: blocks, headings, TODO tasks with the existing checkbox, page links, tags and inline code. There is no welcome sheet, no progress bar or step dots, no keycaps, no demo boxes, no "Welcome tour" menu row, no `onboarded` setting and no `GROVE_ONBOARD`.
- `ensureGraph` writes `pages/Getting started.md` instead of `pages/Welcome.md`, under the same rule as before: only when the graph has no page at all. Never overwrites or re-creates over a user's page. Grove still opens on today's journal; the page waits in the sidebar.
- It is an ordinary editable page. Content, exactly (`<graph folder>` is the user's folder with home shortened to `~`):

```
- Grove is an outliner. Every line is a block, and blocks nest under each other.
	- Your pages are plain Markdown files in `<graph folder>`. Open them in any editor and sync them with any service. You can change the folder in Settings.
- ## Try it
	- TODO Click at the end of this line and press `Enter` to make a new block
	- TODO Press `Tab` to nest the new block under this one, and `⇧Tab` to bring it back out
	- TODO Type [[My first page]], then press `⌘O` to open it
	- TODO Type `/` on an empty block and pick TODO
	- TODO Press `⌘K` and search for "first"
	- TODO Click the box beside any task to tick it off. Try it on this one.
- ## Link your thinking
	- Type `[[` to link a page, or `#` for a tag, like [[My first page]] #ideas
	- A linked page is made for you if it doesn't exist yet.
	- Every page lists the blocks that link to it at the bottom.
- ## Start with today
	- Grove opens on today's journal page. Jot things there and link them out.
	- `g p` and `g n` go to the day before and the day after.
- ## Good to know
	- Click a bullet to zoom into it; `⌘,` goes back out.
	- `⌘↑` and `⌘↓` fold and unfold a block.
	- `⌘Enter` cycles a block through TODO, DOING and DONE.
	- Every shortcut is listed in the ··· menu under Keyboard shortcuts.
	- Delete this page when you're done.
```

- Key names are inline code, nothing else. The ticked TODOs are the progress.
- The text lives in `gettingStartedPage` in `app/store.go`; this block and that constant must match. Every shortcut it names is held to `app/shortcuts.go` by a test so the copy cannot drift.

### 0.12 Revision 2.4 (2026-11-30): owner review of 0.2.0. Wins over everything above where they differ.

The owner's words: the weekday in a day's title is "not very useful"; "font
sizes are all over place"; the right sidebar's "rendering is off … it should
[be the] same as center page".

**Day titles.** No weekday. A day's title is the day's name exactly as the
graph's date format writes it (`Nov 30th, 2026`), in `text/primary`, in the
journal and on the day's own page. Grove adds nothing to it. A graph whose
own format names the weekday keeps it, because that is the page's name.

**Four sizes, no more.** One monospaced face reads as a grid; many sizes
break it. The whole app draws only these:

| Style | Size/line | Weight | Used for |
|---|---|---|---|
| Title | 24/32 | 700, -0.01em | a page's title, a journal day's heading |
| Heading 1 | 18/26 | 700, -0.01em | `#`, a zoomed block's title |
| Heading 2 | 15/24 | 700 | `##` |
| Heading 3 | 15/24 | 600, `text/secondary` | `###` and deeper |
| Body | 15/24 | 400 | block text, the search field |
| Code | 15/24 | 400 | inline and fenced code: body size, `text/primary`, on a chip (light `#F8F8F8` with a `#E2E3E3` rim, dark `#262626` with a `#3A3A3C` rim, radius 3) so that colour is not the only signal |
| UI | 13/18 | 400 | sidebar, menus, breadcrumb, properties, palette rows, reference page names |
| Caption | 13/18 | 500, `text/tertiary` | section labels, counts: the UI size, told apart by weight and tint |

So: 24, 18, 15, 13 (reviewed by Lens, who merged the 12 caption into 13).
Nothing draws at 34, 21, 19, 14 or 12. A heading block has 16 above it and 4
below, so that a 15pt `##` reads as a heading and not as a bold line. Gaps that were
sized for the 34 title (above and below it, between journal days) shrink in
proportion so the title sits with its page, not above it.

**The right sidebar is the page.** Whatever opens beside the note is drawn
by the same code as the centre column: the same title, block text, headings,
task boxes, properties, bullets, collapse arrows, indent and line heights,
and the same linked references underneath. It is edited in place, exactly as
in the centre (Logseq does this). The only differences are its width, 24pt
side padding instead of the centred column, and the close button by each
entry's title. There is no second, smaller renderer.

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

- Void: see 0.11. Paper Mono (OFL) is the one family, code included.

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

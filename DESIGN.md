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
- Sidebar rows and menu rows carry a 16px Reicon outline icon before the label.
  Every page uses the same leading document icon in Favorites and All pages.
  The trailing star marks favorites. Grove embeds the SVGs and their
  [source and credits](app/icons/README.md).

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
- "Journals" in the sidebar opens today alone. Earlier days are not listed
  under it; they open one at a time.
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
| tag | `#34C796`, at the weight of the text around it |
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
- Previous/next day arrows, "Today" and the calendar sit beside the date on the journal and on a day's own page. The calendar opens from the date title or the header's calendar icon, anchored under what was clicked, and never covers the title.
- Cmd+K palette: centered overlay, 560 wide, raised surface, radius 12; when the query is empty it lists "Recent"; each row has a 16px icon; footer hint "↑↓ to select, Enter to open" in caption style; task markers and priorities in result rows are drawn as in the outline, never as raw text.
- Reference excerpts follow the outline's rendering rules (dimmed `[[ ]]`, or none when Show link brackets is off, tag and link colours, task boxes).
- Slash menu: two labelled groups (Basic, Common), 32px rows with icon and label.
- Breadcrumb: at most three segments shown, middle ones collapse to "…"; current segment in text colour, weight 500.
- A regular page's **More** menu lists Configure supertag, Add to favorites, Rename, Copy page as Markdown, Open in sidebar, Delete page, Keyboard shortcuts and Settings.
- Sections 2 and 4 below still say 28/600 title, 18/600 day heading, 760 not centered, 240 sidebar, "no top bar": all void.

### 0.10 Revision 2.2 (2026-11-30): owner review of the sidebar, measured on the owner's own Quiet screenshot. Wins over everything above where they differ.

- **No title bar and no app name.** The window has no separate title strip and never draws "Grove" in it. Content runs to the top edge of the window; the close/minimise/zoom buttons sit inside the sidebar's top-left corner, as in Quiet. The top 52pt of the sidebar is an empty drag area holding only those buttons (and, at its right end, the sidebar toggle); the first row starts below it. With the sidebar hidden, the buttons sit over the header row and the header's controls start after them (left inset 80). The header row and the sidebar's top strip drag the window; double-click zooms.
- **Dark sidebar is lighter than the note, not darker.** Dark `window, sidebar` = `#242525` (was `#141414`); note stays `#1D1D1D` (was `#1C1C1C`). Raised surfaces stay `#2C2C2E`.
- **No line between sidebar and note**, in either theme: the two fills meeting is the whole seam. Remove the divider.
- Sidebar chosen row, dark: white @ 7% on the new fill. Section label and icons unchanged.
- Light theme values unchanged (`#EFF0F1` sidebar, `#FFFFFF` note), also with no divider line.
- The left sidebar shows Journals, Favorites when populated, and All pages. Favorites is manually curated, and favorited pages also appear in All pages. Cmd+K shows Recent suggestions when its query is empty. The top strip has no app or folder name.

### 0.11 Revision 2.3 (2026-11-30): Paper Mono and the Getting started page, designed by Lens at the owner's request; onboarding cut back to a plain page by the owner the same day. Wins over everything above where they differ.

**Font: Paper Mono everywhere**

- One family, "Paper Mono" (SIL OFL 1.1, variable weight 100 to 800), for every piece of text Grove draws: sidebar, menus, title, blocks, code. `fontText` and `fontMono` both name it. The font file and `PaperMono-OFL.txt` ship in `app/fonts/`; Inter and JetBrains Mono are removed once nothing uses them. No system-font fallback: Grove looks the same on every machine.
- Rule (2026-12-07, replaces the card-only exception): every piece of interface text and every page title/heading uses the system UI sans (`faceSans`, "system-ui"): sidebar, breadcrumb, page titles (26px semibold), table headers, list and card toolbars, Settings, search, Trash. Paper Mono stays for note bodies and code. The user can still pick another UI font in Settings.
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
	- Type `[[` to link a page, or `#` for a supertag, like [[My first page]] #ideas
	- A linked page is made for you if it doesn't exist yet.
	- Every page lists the blocks that link to it at the bottom.
- ## Start with today
	- Grove opens on today's journal page. Jot things there and link them out.
	- `g p` and `g n` go to the day before and the day after.
- ## Good to know
	- Click a bullet to zoom into it; `⌥⌘,` goes back out.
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
in the centre (Logseq does this). Each entry uses 24pt side padding. A fixed
**Close sidebar** button above the scrolling stack dismisses the whole pane.
The always-visible **×** by each entry title dismisses that entry. Dismissing
the last entry closes the pane.

### 0.13 Revision 2.5 (2026-12-01): Stone (light) and Graphite (dark) neutrals, chosen by the owner, mapped by Lens. Wins over every earlier colour value in this file.

Every neutral now comes from two warm scales the owner picked. Where this table names a token, the older values for it in section 0's light table, 0.9, 0.10, 0.12's code chip and section 2 are void. Layout rules stand: the sidebar and note meet with no line (0.10), and the sidebar is a small step off the note, darker in light and lighter in dark.

Scales. Stone: 50 `#FBF6ED`, 100 `#EFEBE2`, 200 `#DAD6CD`, 300 `#C1BDB5`, 400 `#A5A199`, 500 `#89867E`, 600 `#6F6B63`, 700 `#56524B`, 800 `#3D3A33`, 900 `#27241D`. Graphite: 50 `#F8F7F4`, 100 `#ECEBE8`, 200 `#D9D7D4`, 300 `#BFBDBB`, 400 `#A3A19F`, 500 `#878683`, 600 `#6D6C69`, 700 `#535250`, 800 `#3B3A38`, 900 `#1F1E1C`.

| Token | Light (Stone) | Dark (Graphite) |
|---|---|---|
| note (main surface) | cream `#F9F6F0` | 900 `#1F1E1C` |
| window, sidebar | cream `#F1ECE2` (same on every screen) | `#252422` (900 with 20% of 800) |
| raised: menu, palette, popover, autocomplete | 50 `#FBF6ED` | `#2D2C2A` (900 with 50% of 800) |
| popover ring, border | `#E2D8C7` | 800 `#3B3A38` |
| divider (references rule, palette input line) | `#E2D8C7` | 800 `#3B3A38` |
| text/primary | 900 `#27241D` | 100 `#ECEBE8` |
| text/secondary (also captions and section labels) | 700 `#56524B` | 400 `#A3A19F` |
| text/tertiary (non-text only: bullets, `›`, dimmed `[[ ]]` `**`, glyphs) | 600 `#6F6B63` | 500 `#878683` |
| task box rim (TODO) | 600 `#6F6B63` | 500 `#878683` |
| hover, editing wash | 900 @ 6% (`#CFCBC2`) | 50 @ 6% (`#2C2B29`) |
| sidebar chosen row | 900 @ 8% on sidebar (`#C4C0B8`), label text/primary | 50 @ 7% on sidebar (`#343331`), label text/primary |
| inline/fenced code chip | `#EFE8DA`, rim `#E2D8C7`, radius 3 | `#2D2C2A`, rim 800 `#3B3A38`, radius 3 |
| text/sidebar (`sideText`, sidebar row labels) | = text/primary, 900 `#27241D` | = text/primary, 100 `#ECEBE8` |
| accent (controls only: caret, focus ring, checked box, today dot, favourite star, update icon) | `#1D63C9` (was `#3A85F7`) | `#3A85F7` (kept) |
| accentText (new: palette match text; only on raised) | `#1C60C2` | `#69A2F9` |
| selected text / chosen blocks | accent @ 24% / @ 13% | accent @ 28% / @ 18% |
| shown day in calendar | accent @ 14% | accent @ 18% |
| link / hover | `#105490` (was `#105592`) / `#144571` (kept) | `#6EA6DD` (was `#5B9BD9`) / `#7FB3E8` (kept) |
| tag | `#005F3D` (was `#008658`) | `#34C796` (kept) |
| highlight | `#FFF100` @ 35% (kept) | `#423800` (was `#4A3F00`) |
| doing (text and box rim) | `#7C4500` (was `#D97C00`) | `#E0983A` (kept) |
| canceled (box fill) | `#A3031D` (was `#CB0424`) | `#EB6676` (was `#E24C5E`) |
| canceledText (new: cancelled-task text, save-error text) | `#A3031D` (same as canceled) | `#EF818E` |
| done text | text/secondary + strikethrough | text/secondary + strikethrough |
| checked box tick | white | white |
| shadows | unchanged | unchanged |

Rules that come with it:
- **Any word a person reads uses text/primary, text/secondary or one of the text tokens above** (link, tag, doing, canceledText, accentText). Text/tertiary is only for marks that are not words: bullets, the `›` breadcrumb separator, dimmed Markdown punctuation (`[[ ]]`, `**`), suggestion glyphs and the task rim. It fails 4.5 as text: Stone 600 on the note is 3.66, Graphite 500 on the sidebar is 4.26.
- The one exception is a disabled menu item (header.go menu rows with `enabled` false). It stays text/tertiary, because WCAG exempts inactive controls.
- **These words move from text/tertiary to text/secondary.** Hovered rows that already brighten to text/secondary or text/primary keep doing so.

  | Where | What |
  |---|---|
  | window.go sidebar labels | the sidebar section labels |
  | complete.go | autocomplete group heads, the "New page " prefix |
  | palette.go | "No recent pages" / "No pages or blocks match", the hint line, group labels, the page name beside a block result |
  | settings.go | section names, the date-format string |
  | updates.go | the status line |
  | shortcuts.go | the group names |
  | refs.go | the references label |
  | pane.go | the zoomed pane's page link |
  | header.go | the calendar weekday letters |
  | view.go | the "Click to start writing" and "Untitled" placeholders |
- In a chosen row (`sideChosen` wash on raised, e.g. the date-format list), secondary words use text/primary. Graphite 400 there is 4.41.
- **Done-task text is text/secondary with a strikethrough,** not text/primary at 50% alpha. The headless render measured 50% alpha at 2.83 light and 4.47 dark on the note.
- **Cancelled-task text is canceledText** wherever a block renders: the outline, palette and autocomplete results, references. The box fill stays `canceled`. In dark the two differ, because white on `#EF818E` would be too faint for the ✕ glyph. Old dark canceled on a raised palette row was 3.73: palette block results do show cancelled tasks.
- **Palette match text is accentText at 600,** not accent. Old dark accent on the chosen palette row was 3.28. Light accentText only passes on raised (4.14 on the note), so it is never used on the note.
- **The calendar's today number is text/primary at weight 700,** also when today is the shown day. The accent marks today only through its dot. Accent on the selected cell measured 4.34 light and 3.13 dark; text/primary is 11.78 / 9.37.
- **The save-error banner keeps its `canceled` @ 12% wash,** and its text is canceledText: 4.54 light, 5.53 dark. Old light canceled on that wash was 4.09.
- The accent and semantic colours keep their hue and change only lightness. Each was solved to pass 4.5 on its worst real background, which is a selected block (note + selection) or a chosen palette row (raised + hover).

Contrast (WCAG 2.x, AA: 4.5 text, 3.0 large text and non-text). Text is measured on every background it actually appears on, in this order:
- note
- sidebar
- note + block selection
- note + highlight
- raised
- raised + chosen row (hover wash)

| Text token | Light (Stone) | Dark (Graphite) |
|---|---|---|
| text/primary | 10.68 / 9.87 / 9.09 / 11.27 / 14.38 / 12.81 | 13.97 / 13.01 / 11.04 / 9.80 / 11.70 / 9.82 |
| text/secondary (captions, done) | 5.36 / 4.95 / 4.56 / 5.65 / 7.21 / 6.43 | 6.47 / 6.02 / 5.11 / 4.54 / 5.42 / 4.55 |
| link | 5.38 / 4.97 / 4.58 / 5.68 / 7.24 / 6.45 | 6.47 / 6.03 / 5.12 / 4.54 / 5.42 / 4.55 |
| tag | 5.35 / 4.95 / 4.56 / 5.65 / 7.21 / 6.43 | 7.74 / 7.20 / 6.11 / 5.43 / 6.48 / 5.44 |
| doing | 5.35 / 4.94 / 4.55 / 5.65 / 7.20 / 6.42 | 6.92 / 6.44 / 5.47 / 4.85 / 5.79 / 4.86 |
| canceledText | 5.60 / 5.17 / 4.77 / 5.91 / 7.54 / 6.71 | 6.50 / 6.06 / 5.14 / 4.56 / 5.45 / 4.57 |
| accentText (raised only) | — / — / — / — / 5.57 / 4.96 | — / — / — / — / 5.41 / 4.54 |

| Other pairs | Light | Dark |
|---|---|---|
| today number, text/primary 700 on selected calendar cell | 11.78 | 9.37 |
| save error, canceledText on canceled @ 12% | 4.54 | 5.53 |
| text/secondary on chosen row on raised | 6.19 | 4.41: use text/primary there |
| text/tertiary, task rim (non-text, 3.0) on note / sidebar / raised | 3.66 / 3.38 / 4.93 | 4.58 / 4.26 / 3.83 |
| accent as control (3.0) on note / sidebar / raised | 3.93 / 3.64 / 5.30 | 4.66 / 4.34 / 3.90 |
| white tick on accent; white ✕ on canceled | 5.71; 8.11 | 3.57; 3.14 (glyphs, 3.0) |
| highlight against the note | (alpha wash) | 1.43 |

**Measurement scope.** The Stone chosen-block wash renders as `#C2C7CC` at 13%. Contrast against that sampled fill is 4.555:1 for Doing, the tightest selected-block pair, and 4.561:1 for both secondary text and tags. The selected Graphite palette match measured 4.538:1 in a headless render. Other pairs were calculated from the palette values and alpha compositing. The dark highlight is 1.43:1 against the note so secondary text, links and cancelled-task text inside it clear 4.5:1.

**Not measured.** Coloured text on a hovered outline row, if outline rows ever gain a hover wash, and link hover colours on selection. Both are darker (light) or lighter (dark) than their base, so they should pass, but they were not measured.

**Replaced values and why.**
- Light: accent `#3A85F7` (2.46 on note), tag `#008658` (3.18), doing `#D97C00` (2.12), canceled `#CB0424` (4.04).
- Dark: canceled `#E24C5E` (4.31).
- This round, on real backgrounds: light link `#105592` (4.45 on selected block), light doing `#814800` (4.26), light canceled `#B0031F` (4.23); dark link `#5B9BD9` (3.98 on chosen palette row), dark canceled as text (3.73), dark accent as match text (3.28), dark highlight `#4A3F00` (secondary text 4.07 on it).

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
- **`[[links]]`**: brackets `text/tertiary`, the name in `link` at the weight of
  the text around it (bold only inside `**`), no underline at rest,
  underlined on hover. With Settings › Appearance › Show link brackets off,
  a block not being edited shows the name alone. A link is told by its
  colour, never its weight.
- **`#supertags`**: `tag` at the text's weight, with the `#` and a quiet rounded fill.
  Clicking opens the supertag's page with its references. Its template fields
  live in the outline. At rest a field icon sits in the bullet position,
  with its name in text/secondary and its value aligned in a separate column.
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
  and tags keep their colors, at the text's weight), 8 above and below, no border.
  At rest no `::` and no `[[ ]]` are shown; raw text only while the row is
  edited.
- **Page supertags** (added 2026-12-05): directly under the title, the
  page's tags as the same chips the outline uses, then its fields as the
  page-property rows above (name in `text/tertiary`, value in
  `text/primary`), each edited in place by the one field editor. A chip
  keeps its words on one line. No raw `#[[ ]]` or `Name:` syntax at rest.
- **Live query results** (`#tag | Field = value`): each result is read
  once. A page is named by its title; a block by its text without the
  queried tag, with its page beside it only when that adds something. The
  tag is not repeated as a chip on every row. The tag's other fields sit in
  columns under one heading row; a long title wraps inside its own column
  and never runs under the next.
- **Result tables** (the tag's table and query results): a column heading
  sorts on click (ascending, descending, none) and shows an arrow; a Group
  control makes one section per value with its count, "No <field>" last. A
  date cell shows the day in the graph's journal format in `link`, never
  cut off; links in cells show without `[[ ]]`. Raw text only while
  editing. A value that does not fit its field's type carries a small ring
  with a tooltip saying what the field takes.
- **Typed field editors**: a choice lists its options under the input
  (arrows, type to filter, Enter); a date opens the calendar; a checkbox
  toggles on click or Space; a number refuses anything else with a notice.
- **Sidebar** (2026-12-05, replaces the page list): Journals, Favorites, a
  **Notes** heading with All pages and Untagged (each opens a page list in
  the main pane: title, tags, last changed; journals left out), then a
  **Tags** heading, itself the way into the Supertags list, over a flat
  list of every tag: icon (or `#`), name, count. Rows open on click, Enter
  or Space; right-click gives Open, Configure supertag, Change icon… and
  the page actions.
- **Cards**: a tag's view has a List / Cards switch beside Group, and in
  Cards a Sort menu. Minimum card width 220, gap 12, padding 12, radius 8,
  a 1px `divider` border; every card in a row is as tall as the row's
  tallest. Icon and title (2 lines at most), up to 3 lines of body in
  `text/secondary` with links unbracketed, then up to 6 fields that have
  values (a choice as a chip, a date in the journal format, a checkbox as
  a box) and a quiet "+N", then the page name for a block. Read-only: a
  click opens the note. No hover animation. Switching List and Cards keeps
  the same first result in view. Controls wrap under the title when the
  pane is narrow; a long field name in Sort or Group is cut at 180.
- **Icon picker**: a search box, a "No icon" row, 8 columns of 44px cells
  with 22px icons, the chosen one on `selection`; arrows, Enter, Esc.
  Enter with no match does nothing. Icons are 16px in rows, chips and
  cards, 24px by titles, in the text colour. No icons on inline `#tags`.
- **Tag view** (2026-12-05, replaces the title row; wins over the Cards
  entry above where they differ): no `#` and no page title. One toolbar
  row: New (+) on the left; on the right the view switch as two icon
  buttons (grid, list), Sort, Group, a filter button that opens a text
  field (Esc clears), and the tag's "…" menu (Configure supertag, Change
  icon, Reset view, Delete tag). The tag's icon sits by its name in the
  breadcrumb. Cards are the default; a saved List stays. Every card is
  the same height (about 240): title, a thin `divider`, the note's first
  blocks as they read in the outline (inert checkboxes, bullets, bold,
  links in `link`, headings) fading out at the bottom, then the fields
  that fit two lines and "+N", and the page for a block, pinned at the
  foot. No icon or `#` before a card's title.
- **Card, second version** (2026-12-05, owner: "ugly as hell"; wins over
  the two Cards entries above where they differ): padding 16, radius 8,
  1px `divider` border that darkens on hover, no divider inside, no fade.
  Title at body size, weight 600, 2 lines at most. Preview at 13/20 in
  `text/secondary`, at most 5 lines across the note's first blocks, one
  ellipsis at the end, plain text only. Foot: one line, pinned to the
  bottom: choice chips, then a date, then `Label value` pairs, as many as
  fit whole, then "+N"; a block's page name last. A ticked checkbox shows
  a tick and its label; an unticked one shows nothing and is not counted.
  Equal heights stay.
- **Card text** is what a reader would read: a link is its label, a bare
  URL its host, an image its alt text, `[[a]]` its name, a block
  reference the block's text or nothing, macros and HTML tags nothing,
  code without its fence, no heading or quote marks. A tagged page's
  preview starts with its prose before the first bullet. Text is cut after
  cleaning, on a word and never inside a letter with its marks, and a cut
  ends in the one ellipsis. Reference-style links stay as written.
  Text that is not a construct is shown exactly as written (`a ]] b`,
  `10://`). `<…>` is a tag only with a known element name and
  attribute-shaped contents. The reader walks at most 4 KB of a block and
  16 KB in all; a construct it cannot see the end of is left out whole,
  and any early stop ends in the ellipsis.
- **Tag colours** (2026-12-05, owner reference: a coloured outline icon
  per type). Token `tagHues`, eight in this order: blue, teal, green,
  yellow, orange, red, pink, purple; each at least 3:1 on its theme's
  background.
  Classic light `#2669B7 #107878 #187D35 #846304 #9E5109 #AA413D #A14074 #7652AC`;
  Moon light `#437EC8 #038F8F #3D914E #9D7603 #B66522 #BE5A54 #B55988 #8969BE`;
  Ink light `#3D84DB #179696 #329B4B #A57C00 #C56604 #CE5954 #C35890 #926BCF`;
  Reading light `#4A81C5 #0B9191 #469254 #A07809 #B56930 #BC605A #B35F89 #8A6DBC`;
  every dark theme `#6AA7F4 #16BBBC #67BB75 #CA9D33 #E28D4F #EB827B #E181B0 #B191EA`.
  The hue colours the tag's icon (or `#`) in the sidebar, breadcrumb,
  picker and page-header chips; a chip's fill is the hue at 12% (light)
  or 16% (dark). Names stay in the text colour. `none` uses the text
  colour. Inline `#tags` in the outline keep the theme's chip colours.
- **Icon and colour picker** (replaces the Icon picker entry): a row of
  nine swatches (None and the eight), then search, "No icon", and the
  curated icons in named groups. The menu item is "Change icon and
  colour…". Only a click, Enter on a highlighted result of a non-empty
  search or in the grid, or "No icon" chooses an icon; editing the search
  never does. An arrow chooses only if the value now differs from what
  the picker opened with; a click or Enter on a result always chooses.
  Enter with nothing chosen writes nothing.
- **Delete tag**: a confirmation bar stating the numbers ("Remove #Blog
  Post from 12 pages and 30 blocks, and delete its definition"), with a
  choice to keep the fields as text (default) or remove them. It runs the
  plan shown.
- **References**: after the outline, under a 12px uppercase `text/secondary`
  label ("3 linked references") and a full-width `divider @ 40%` line. Each
  shows the source page's name in `link`, then the referring block in small
  (the same bullet and indent, 14px). Unlinked references are a section of
  their own below, closed until opened.

## 5. The window

- **Left sidebar.** The 280pt column sits on `background` and meets the note
  without a line. It shows Journals, Favorites when populated, and All pages,
  including favorited pages. Section labels use the caption style in
  `text/secondary`. Rows are 28pt tall at 13pt. The active row uses
  `text/primary` on the `sideChosen` wash.
- **No top bar.** The note starts at the top of the window. The only standing
  controls are a ghost "Search ⌘K" at the top right over the note and the
  sidebar toggle, both text only.
- **Search (⌘K)**: a centered overlay 560 wide, at most 60% of the window's
  height, the elevated treatment. A 44px input row, one `divider` line, then
  results in the sidebar's row style. Matched characters use `accentText`
  at weight 600. An empty query lists Recent suggestions.
- **Right sidebar.** A resizable stack of pages and blocks, at least 420pt
  wide when space allows. A fixed **Close sidebar** button above the
  scrolling stack closes the pane. An always-visible **×** by each entry's
  title closes that entry. Closing the last entry also closes the pane.
- **Autocomplete (`[[`, `#`, `/`)**: under the caret, 280 wide, the elevated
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

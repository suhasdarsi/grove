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
| Caption | 13/18 | 500, `text/secondary` (0.13: no word uses `text/tertiary`) | section labels, counts: the UI size, told apart by weight and tint |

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
| note (main surface) | 200 `#DAD6CD` | 900 `#1F1E1C` |
| window, sidebar | `#D2CEC6` (200 with 30% of 300) | `#252422` (900 with 20% of 800) |
| raised: menu, palette, popover, autocomplete | 50 `#FBF6ED` | `#2D2C2A` (900 with 50% of 800) |
| popover ring, border | 300 `#C1BDB5` | 800 `#3B3A38` |
| divider (references rule, palette input line) | 300 `#C1BDB5` | 800 `#3B3A38` |
| text/primary | 900 `#27241D` | 100 `#ECEBE8` |
| text/secondary (also captions and section labels) | 700 `#56524B` | 400 `#A3A19F` |
| text/tertiary (non-text only: bullets, `›`, dimmed `[[ ]]` `**`, glyphs) | 600 `#6F6B63` | 500 `#878683` |
| task box rim (TODO) | 600 `#6F6B63` | 500 `#878683` |
| hover, editing wash | 900 @ 6% (`#CFCBC2`) | 50 @ 6% (`#2C2B29`) |
| sidebar chosen row | 900 @ 8% on sidebar (`#C4C0B8`), label text/primary | 50 @ 7% on sidebar (`#343331`), label text/primary |
| inline/fenced code chip | 100 `#EFEBE2`, rim 300 `#C1BDB5`, radius 3 | `#2D2C2A`, rim 800 `#3B3A38`, radius 3 |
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

### 0.14 Revision 2.6 (2026-12-01): Board, objectives, agent turns and tag colours. Designed by Lens, rulings by the owner. Wins over everything above where they differ.

This describes what the code draws. Where it differs from an earlier section, this wins.

**Reference.** The Board layout comes from the **Dream inbox, frame at 0.34s**: a flat, ranked inbox list. The empty-state frame of the same recording is a secondary reference, used only for the empty Needs you state.

What was taken from it:
- **Flat rows on the page surface (Needs you only).** Needs you has no cards and no lane backgrounds. Rows are 40pt tall, split by a hairline `divider`, with a `hover` wash and radius 6 on hover. All tasks keeps its lanes and cards (below).
- **An unread dot.** A 6pt `accent` dot at the start of a row the person has not opened yet. Opening the task clears it.
- **The source first.** UI 13 in `text/secondary`, 150pt wide, hidden below 760pt of Board width.
- **A bold title, then a muted preview on the same line.** The title is UI at 600 in `text/primary`. The preview is `text/secondary`: the task's reason, or else the first line of the agent's latest reply.
- **A right-aligned trailing column** holding the status word in its status colour.
- **Tabs with counts.** "Needs you" and "All tasks" are UI 13, 600 when active, with a 2pt `accent` underline. Counts are plain caption numbers in `text/secondary`, not pills.
- **A quiet outlined button at top right.** "New task" has a 1pt `taskRim` outline, radius 6, a hover wash and a plus icon.
- **Filters at the right end of the tab row.** A pill search ("Find tasks", 180pt, radius 14) and menu buttons: All pages (only with more than one source), All statuses and All agents. They show on All tasks only. While the task pane is open they move to their own line under the tabs, so they never run past the Board's edge.

What was left out on purpose:
- Dream's fonts, colours, icons and illustration. The Board uses Paper Mono (0.11), the Stone and Graphite tokens (0.13) and Grove's own icons.
- The priority bars and timestamps from the reference rows. Grove tasks have neither as a first-class field.
- The reference's single list for everything. **All tasks keeps the four lanes** (To do, In progress, Needs attention, Done).

**Buttons.** Nothing on the Board or in its task pane is a solid button. Every Board button is the New task style: 1pt `taskRim` outline, radius 6, 30pt tall, `hover` wash, label UI at 500 in `text/primary`.

**Structure.**
- **The Board opens on Needs you.** It lists the tasks waiting on the person, Run failed first and then Ready for review. When the list is empty it says "Nothing needs you" and shows the one-line new-task row.
- **New task is a single line.** A hairline row with a plus icon and the placeholder "New task — type a title and press Enter". Enter creates the task, switches to All tasks and selects it. Escape cancels.
- **All tasks cards.** Each lane is at least 216pt wide; below that the lanes scroll sideways instead of squeezing the cards. A card is a `raised` box, radius 6, 1pt `divider` rim (`taskRim` on hover, `accent` when selected), 9pt padding, 5pt gaps. Top to bottom:
  - the title, UI at 600 in `text/primary`, up to 3 lines;
  - the source page, caption in `text/secondary`, one line;
  - a row with the status chip (the status word from the one vocabulary below, in its status colour on that colour at 9%, radius 4) and the assignee handle in `text/secondary`;
  - an optional detail line, caption in `text/secondary`, up to 2 lines;
  - labels, if any, as `#label` in `tag`, one line.
- **The task pane header**, left to right: a caption `<status> · from <page>` (up to 2 lines); a `···` menu with Open in outline, Open work note, a separator and a Task settings toggle; one `×` labelled "Close task details".
- **Under the header**, one outlined action fits the state: Complete task, Reopen task or Release claim. It is the only action visible.
- **Task settings** is a compact bordered section (radius 6) behind the `···` toggle: the agent assignee menu, Start or Queue, and the hold and cancel controls. Their reasons are optional.

**The right sidebar (ruling on 5 and 0.12).** A pane stack that holds only a Board task has no "Close sidebar" bar; its header `×` is the one close control. Any other stack keeps the bar as in section 5.

**One status vocabulary.** The Board and its pane use these words, defined in one place (`board_status.go`), and no others: To do · Queued · Waiting · Running · In progress · On hold · Ready for review · Run failed · Done · Canceled. Run failed uses `canceledText`; Ready for review, In progress and On hold use `doing`; Done uses `tag`; the rest use `text/secondary`. The pane, the cards, the inbox rows and the status filter use the same word for the same state.

**Objectives.**
- **A completed objective's outcome** is a sentence followed by a link to its work note: "Completed. Add Teal to Supertags — Work".
- **Links (ruling on 3).** The outcome line under a completed objective draws its work-note link without brackets at rest; the brackets show while editing. The saved Markdown keeps `[[…]]`. This is the only exception to section 3.
- **Work notes** (pages whose first block carries `grove-work-origin`) are left out of the sidebar's All pages list. A page only named like one (ending in " — Work") is listed as usual. Work notes stay reachable from the objective's checked box ("Open completed work"), the task pane's `···` → Open work note, the link itself, and search.

**Agent turns.**
- **The request** reads as the person wrote it: an `@handle` in `link` at 500, then the text. No "To" label.
- **The reply** starts with `@handle:` in `link` at 500, then the reply. No "Reply ·" label.
- **The status row** is led by the handle, as in `@builder · Running`. The state is in `text/secondary`; an error is appended after ` — `.
- **Usage is a tooltip.** "Used: …" no longer shows inline; it is the tooltip of the status row and of its reply.
- **A finished turn shows no status row.** When the status is Ready with no error and no children, the row is hidden at render time. The saved `Grove status: Ready` line is unchanged.
- **Enter that sends a mention** keeps the caret in the request and leaves no empty bullet under it.
- **The memory receipt caption** is just the message, without the "Grove status:" prefix.

**Supertag colours.** Six named colours, in this order: teal, blue, purple, rose, amber and slate. Every pair (text on fill) is 6:1 or better.

| Name | Light text / fill | Dark text / fill |
|---|---|---|
| teal | `#005C56` / `#CEE8E4` | `#65DCD0` / `#193D3B` |
| blue | `#1A4F8B` / `#D6E3F3` | `#8DB8EE` / `#1C2E45` |
| purple | `#5B3A8C` / `#E4DCF0` | `#C3A8EE` / `#2E2440` |
| rose | `#8C2341` / `#F3D9E0` | `#F09AB2` / `#42202B` |
| amber | `#6B4500` / `#F2E2C2` | `#E8B862` / `#3D2E12` |
| slate | `#3F4650` / `#DDE0E4` | `#B7BEC8` / `#2C3036` |

The picker is the same row of buttons in the definition pane: Default, then the six names, wrapping when narrow. Storage is unchanged: `supertag-color:: <name>`. An unknown name reads as Default.

**Captions (ruling on 0.12).** Captions are `text/secondary`, as 0.13 requires; the 0.12 type table now says so.

### 0.15 Revision 2.7 (2026-12-01): Today's catch-up, tables in notes, pasted images and agent identity. Designed by Lens, image paste by Dev, at the owner's request. Wins over everything above where they differ.

#### Today's catch-up and tables

**What it is.**

A short, collapsible outline section at the top of **today's** journal page.
It lists what needs Suhas today. The day's own outline sits below it,
unchanged. It is drawn from data Grove already holds. It makes no model or
network call and writes nothing to Markdown.

**Shape.**

- An outline parent, **Catch up**, in body 15/24 at weight 600, followed by
  a caption count: "3 need you · 7 in all", or just "7" when nothing needs you.
- The section sits in a quiet frame (1px `divider` border, radius 8, no fill)
  so it reads as generated rather than typed. Its bullets and arrow line up
  with the outline's columns.
- Child rows are ordinary outline rows:
  - bullet, then the task's own checkbox
  - **lead-in:** in weight 600, then the title in `text`, then one line of
    detail in UI 13 `text2`
  - the guide line is the outline's own (1px `divider` at 40%)
- At most 5 rows, then a quiet "N more on Board" link in `link` at 500.
- Collapsing uses the parent's arrow, as anywhere in the outline: a chevron
  on hover or when collapsed, and a ringed bullet when collapsed. Collapsed
  state lasts for the session only.
- Empty state: one line, "Nothing needs you today", in UI `text2`, with no
  frame.
- Past days and zoomed views show nothing.

**Ranking (one list).**

1. **Run failed**: Board status colour (`canceledText`). Detail: the error.
2. **Ready for review**: `doing`. Detail: the agent's latest line, or else
   the page name.
3. **Overdue**, then **Due today**: ink `text`. These are open tasks from
   Today's carried list, in its existing priority and due order. Detail:
   the page name.
4. **Done**: agent work that was delivered, has a work summary, and has not
   been dismissed or opened this session. Detail: the summary line.

A block appears at most once. Lead-ins reuse the Board's status words, so
there is one vocabulary. "Overdue" and "Due today" are date phrases and are
deliberately not red, so that red still means a failed run.

**Behaviour.**

- Checkbox: completes the real task (or objective), the same as a carried
  row.
- Clicking or pressing Enter on the text opens the real block, zoomed, and
  marks it opened (the Board's `read` map).
- Reply or delegate: from the zoomed block, Enter adds a child where
  `@handle …` is typed. There is no inline composer.
- "N more on Board" opens the Board on **Needs you** when any hidden row is
  there. Otherwise it opens **All tasks**.

**Accessibility.**

- The head is a disclosure ("Catch up", expanded or collapsed) and toggles
  with Enter or Space.
- Rows are links labelled "lead: title", and the frame is a group.
- Every colour is an existing token already checked for AA in DESIGN 0.13
  and 0.14. No new colours were added.

**Not in this version.**

- "Finished since you last opened Today". This needs a stored timestamp,
  which is a data-format change.
- Persisting the collapsed state, which is a settings change.
- Typing a reply inline under a catch-up row, which is an editor change.
- Waiting and On hold rows: these wait on others or were parked by Suhas.

**Tables in notes.**

Code: `app/md_table.go`.

- A GFM table (a header row, then a `|---|` row with the same number of cells)
  is one block, and its lines are kept. Agent replies save it that way. A
  pasted table without `- ` bullets already lands in one block.
- At rest it is drawn as a quiet table:
  - the header row is at weight 600 and sits on the block's bullet;
  - each row has a 1px `divider` rule under it, and the last row has none;
  - no fills, no zebra striping, no outer frame;
  - cells have 5px above and below, and columns have a 20px gap;
  - cells use the outline's body text and its inline Markdown (bold, code,
    links), so a cell reads like any other line.
- Column widths: each column takes its natural width when the table fits.
  When it does not fit, a column that fits its fair share keeps its natural
  width, and wider columns share what is left in proportion and wrap. No
  column goes below 56px.
- Clicking a cell edits the block's raw Markdown, with the caret where you
  clicked. Leaving the block draws it as a table again.
- A line with pipes but no delimiter row stays plain text.
- Older replies were saved as one block per table line. When sibling blocks,
  each a single `|` line with no children, form a table, they are drawn as one
  table. The file is not rewritten. Clicking a cell edits that row's block,
  and all the rows show as raw lines until you leave it.
- Not in this version: column alignment (`:--:`), which is drawn left; and
  horizontal scrolling, so a table too wide even at 56px per column runs
  past the page.

#### Pasted images

- Pasting an image, a copied image file, or text that is only image paths or `file://` URLs attaches each image under the edited block as an `Image · name` child, the same as the attachment picker. Up to four at a time, 16 MB each. PNG and JPEG are kept; WebP and GIF (first frame) are stored as PNG.
- A clipboard that holds text and a picture pastes the text. The picture is used only when there is no text.
- An agent asked to change Grove itself says plainly that it cannot, and the turn ends Ready.

#### Agent settings

Every agent, including the built-in `@agent`, gets one settings form with a
name, description, avatar, model and reasoning level.

**Form.**

The form is laid out in this order: Identity, then Model, then Access.

- **Identity**
  - Avatar: a 30 px preview, an "Avatar emoji" field, "Choose image…", and "Remove avatar" (one action, shown only when an avatar is set).
  - Display name.
  - Mention handle. The built-in agent shows `@agent` as fixed text, with the reason underneath.
  - Description. This is the existing Role field, relabelled; the stored field is unchanged.
  - Instructions, or a link to the agent note.
- **Model**
  - Engine track (named agents only; the built-in agent always runs on Codex).
  - Provider status, the model list or a typed model ID, and the **Reasoning** track (`settingsSegment`).
  - The Reasoning track shows Default plus only the levels the model reports. Default's caption names the model's own default ("Default sends no level; Codex sample default uses Medium.").
  - A saved level the model no longer reports is marked "not reported for this model", with "Use default" next to it.
  - A model with no levels says so. A typed model ID shows no levels, because Grove cannot know them.
  - Changing the model clears a level the new model does not support. Changing the engine clears both the model and the level.
- **Access** (named agents only): note access, memory and apps. These are unchanged.

Buttons follow DESIGN.md 0.14:

- "Save agent" is the only solid button.
- "New agent", "Choose image…", "Remove avatar", "Archive", "Cancel" and "Connection settings" are outlined.

Every control is a labelled, focusable element. The emoji field is labelled "Avatar emoji". The avatar mark is an image labelled "Avatar".

**Where the avatar shows.**

The avatar is a small round mark before the @handle in each of these places:

- the Agents list (18 px)
- the agent note title (20 px)
- reply rows (14 px)
- the reply caption under agent actions (14 px)

With no avatar, nothing is drawn, so the layout is exactly what it was before. A missing image file keeps its place as an empty ring.

**What is saved where.**

| What | Where | Field |
|---|---|---|
| Named agent avatar and reasoning level | `actions.json` in Grove's app-support folder, in `daily/<graph sha>/` | `Agents[id].Avatar`, `Agents[id].Effort` (both omitempty) |
| Built-in agent's name, description, avatar, model and level | same file | `DefaultAgent {Name, Role, Avatar, Model, Effort}` (omitempty; removed when it matches the defaults again) |
| Picked avatar image | the graph: `assets/grove-images/<sha256>.png\|jpg` | `Avatar = "image:<file name>"` |
| Reasoning level for a run | run record | `agentRun.Effort` (omitempty) |

- **Avatar storage.** An emoji is stored as the text itself. An image is copied into the graph when it is picked (content-addressed, so the same image is stored once), so it travels with the graph and no temp path is ever stored.
- **Compatibility.** All new fields are additive. A 0.10.2 `actions.json` loads unchanged, and saving it again without edits writes no new keys (tested). Older Grove builds decode with plain `json.Unmarshal`, so they ignore the new fields.

**Reasoning level on runs.**

- **Codex.** `model/list` gives `supportedReasoningEfforts` and `defaultReasoningEffort`. Named agents send `effort` on `turn/start` from the snapshot taken when the run is submitted. The built-in agent sends it from its saved settings when the run starts.
- **Claude.** `/v1/models` gives `capabilities.effort`. The request carries `output_config: {effort}`.
- **Default** sends no field at all.
- **Rejections.** If the provider rejects the level, the run shows a fixed error: "Codex/Claude rejected the reasoning level. Choose another in Agent settings." Upstream text is still never shown.

**ContextVersion.**

`ContextVersion` is the sha256 of the context text, which includes the description (Role). Avatar, name, model and reasoning level are not part of it.

- Editing a named agent's description starts one fresh provider thread, as it already did.
- The built-in agent's context now reads its edited description, so editing that description also starts one fresh thread. Before this change, its description could not be edited.

**Choices that differ from the brief.**

- **Built-in agent's handle and engine are fixed** (`@agent`, Codex). Older notes keep resolving, and the task hand-off path stays Codex-only.
- **No Access section for the built-in agent.** Adding one would change its behaviour.
- **The built-in agent gains a model choice**, because its reasoning levels depend on the model.
- **Images are copied when picked, not when saved.** If the form is cancelled after choosing an image, the copied file stays in `assets/grove-images` as an unreferenced file.

### 0.16 Revision 2.8 (2026-12-01): Changing Grove from inside Grove. Designed by Lens, rulings by Orbit, at the owner's request. Wins over everything above where they differ.

This describes what is built in commits a8c692a and d2f2a02 on branch `self-build`. Code: `app/grove_frames.go`.

**Principle.** Changing and publishing Grove happens in the outline, under the request that asked for it. There are no modals, no scrim and no filled buttons. Every action is a caption-size link. The words are plain: never "commit", "checkout", "origin/main" or "gh auth".

#### Where things sit
- Every Grove surface is drawn under the request's last row: the reply if there is one, otherwise the status row. It is indented to the row's text column (gutter + 24 × depth + bullet + gap).
- In order:
  1. The publish confirm, or the publish progress, or the "Not published" frame.
  2. The "What changed" frame, if it is open for this change.
  3. The result line.
- **Frame:** 1px `divider` border, radius 8, padding 10/12, gap 6, role group with a label. The frame has no fill.
- **Result line:** tsCaption in `text2`, padded `rowGap` below. Links are `link` colour. A " · " in `text3` separates the parts.

#### Status row (saved text unchanged: "Grove status: …")
- The row reads `@handle · words`, with " — reason" after it when there is one. When the run failed, the words are in `canceledText`.
- While a publish frame shows under the row (confirm, progress or Not published), the row keeps only the state: `@grove · Run failed`, `@grove · Publishing Grove V`. The frame carries the detail, so no sentence is printed twice. A failed change with no frame keeps its reason on the row.
- The request row shows no status label of its own while its status row is showing; when the request is folded, the label beside it stays.

| State | Words |
|---|---|
| Running | Working in Grove's code |
| Preparing | Getting Grove's code from GitHub… (only while it is fetching; otherwise Working) |
| Checking | Checking the change… |
| Release ready | Waiting for you to publish |
| Publishing | Publishing Grove V (the stage line goes in the frame) |
| Failed | Run failed — reason |

#### Result line
| Case | Line |
|---|---|
| Saved, not released | Saved in Grove's code · not published |
| Saved and released | Saved in Grove's code · Published in **Grove V** (a link to the release) |
| Unfinished or failed | Not saved in Grove's code · **Try again** |
| Discarded | Discarded · nothing was saved in Grove's code |
| Reverted | Removed from Grove's code |
| A publish request, done | Published Grove V · **Open release** |

- The tooltip on "Saved in Grove's code" is "Saved as <short id>".

#### Publish confirm (inline, replaces the old dialog)
- **Title:** "Publish Grove V" (body, 600).
- **Warning:** one line in `text2`.
- **Change note:**
  - A caption label, then a one-line field that takes focus when the confirm opens.
  - Enter in the note does **not** publish. It moves focus to "Publish V".
  - Escape cancels.
- **Count line:** "N changes go out" (or "1 change goes out").
- **Change list:**
  - Scrolls past 200pt.
  - Each row is a bullet, then the change's request as a link to its block, then the date ("Dec 1").
  - A change with no request reads "Change made outside Grove · subject".
- **Actions, as links:**
  - **Publish V** (600). Its accessible label is "Publish Grove V to GitHub, can't be undone".
  - · Use X instead
  - · Cancel (`text2`)
- **Publishing:** the frame shows the stage line (body, 500, role status), e.g. "Building Grove V…", then the caption "Step N of 4 · you can keep working". Its title is on the status row, not repeated in the frame.
  - While the plan is still being made, there is only the caption "Checking the changes…".

#### Not published
- **Title:** "Not published" (`canceledText`, 600).
- **Reason:** the reason, followed by " Nothing was sent." The exception is when the changes already reached GitHub, or might have.
- **The step to take**, when there is a one-line fix, is a visible line: "Open Terminal and run: " then the command on the inline code chip (mono, codeBg, rim). Not signed in: `gh auth login`. GitHub tool missing: `brew install gh`. Go missing: `brew install go`. The command is shown because it is the step only the person can take.
- **Actions:**

| Failure | Actions |
|---|---|
| Not signed in, Go or GitHub tool missing | (the step line above) then Try again |
| Release left unmade | Make the release |
| No permission, offline, unknown push, local failure | Try again |
| Anything else | no action |

- **Nothing new:** "Nothing new to publish. Grove has every saved change."

#### What changed (inline, replaces the old dialog)
- **Header:** "What changed" (600), with **Close** at the right (`text2`). Escape also closes it.
- **Files** are listed in plain words: Added, Removed, Changed, Renamed X to Y.
- **Show the code changes / Hide the code changes:** a disclosure link.
  - Inside is a code panel that scrolls past 360pt, mono at the UI step (13/18).
  - Line colours: + lines in `tag`, − lines in `canceledText`, and headers in `text2`.
  - When the diff is cut short, the panel ends with "Only the first part is shown."

#### Change menu
- The menu items are:
  - Try again
  - Discard this change (needs a second click)
  - Publish new version…
  - Show what changed
  - (separator)
  - Remove from Grove's code
- A blocked change keeps the link "Go to the unfinished change".

#### Settings: Grove's code
- The row shows where the code lives, shortened, with the full path in the tooltip, or "Not downloaded yet". The action is a plain button: "Choose folder…" or "Change…".
- When no folder is set, the caption reads: "Grove gets its code from GitHub the first time you ask an agent to change Grove. It goes in <path>." The default path is "Grove Source/grove", beside the settings.
- Once a folder is set, the caption reads "Everything is published" or "N changes not published yet · last published Grove V".

#### Messages (selected)
- GitHub is not signed in on this Mac.
- Couldn't reach GitHub.
- GitHub has changes this Mac doesn't have yet.
- Couldn't tell whether the changes reached GitHub. Try again to finish.
- The changes are on GitHub, but the release wasn't made. …
- A check fails: <step>.
- Checks need Go, and it isn't installed.
- Grove's code has unsaved edits. Discard them or finish that change first.
- Grove V didn't build.
- Grove is already publishing. Wait for that to finish.
- Couldn't make a separate copy of Grove's code to publish from.
- Published Grove V. Grove's code on this Mac doesn't include the published version yet.
- Couldn't remove the change: later changes touch the same code.

### 0.17 Revision 2.9 (2026-12-02): Agents that work on this Mac. Designed by Lens, rulings by Orbit, at the owner's request. Wins over everything above where they differ.

Code: `app/agent_power_view.go`, with the access row in `app/agent_access.go`. Renders: `TestAgentPowerShots` (set `GROVE_AGENT_POWER_SHOTS` to an output folder; `GROVE_AGENT_POWER_DARK=1` for dark).

**Principle.** An agent's power is shown in the outline, under the request that used it. It follows 0.16: no modal, no scrim, no filled buttons. Actions are caption-size links separated by " · " in `text3`, and lists sit in the quiet frame. The words are plain: never "commit", "branch", "sandbox" or "MCP". Raw output never shows. It is reachable only from a tooltip.

#### 1. Access ("Works on")
- **Three levels**, in this order in every menu:
  - **Notes only**: "Reads and writes your notes. Nothing else on this Mac."
  - **One folder…**: "Works inside {folder}: runs commands there and uses the web."
  - **This Mac**: "Runs any command and opens any file, as you. Uses the web."
- Each item has its caption as a subtitle and a check beside the current level.
- When a folder is set, the menu adds a separator, then "Use a different folder…" and "Show folder in Finder".
- Access is saved per Mac.
- This Mac never asks before each command. One folder asks before changing anything outside the folder.
- **Agent note**: a drawn line under the title, never written to the Markdown. It reads "Works on: {level} · Change", where Change is a menu-button link that opens the menu above. A level chosen there saves straight away.
  - This Mac and One folder add an always-visible warning in `text2`:
    - This Mac: "Can change or delete any file on this Mac, and follows what it reads in your notes."
    - One folder: "Can change anything inside {folder}."
  - Picking a folder from the agent note opens Agent settings and then the system folder chooser.
- **Agent settings**: the first row of Access is "Works on", then the level as a `link` tsUI 500 value with a chevron (role menu button). Below it come the caption and the warning.
  - This Mac adds "Starts in {folder or your home folder} · Choose a folder…/Change".
  - These changes save with "Save agent".
- If access changes while one of the agent's runs is going, this line shows: "This run keeps its old access. The change applies to the next run."
- On a run's first This Mac use, a line under the status row reads "@handle can change any file on this Mac · Change access".
- The tooltip on the reply handle starts with "Worked on: This Mac", "Worked on: {folder} (~/path)" or "Worked on: notes only".

#### 2. Run in progress
- **Status row** `@handle · {state}`. While the run is live, the row stays on one line (no wrap). It is followed by " · {elapsed} · Stop" in tsUI `text2`, and Stop turns `link` on hover.
  - Elapsed appears from 10 s as "{n} s", and from one minute as "{n} min".
  - Stop is labelled "Stop @handle's run" and answers Enter.
- **Current step**: one line under the status row at the child text column, in tsUI `text2`, max one line.
  - Commands sit on the code chip. A failed step adds " — failed" in `canceledText`.
  - The command and the failure tail go in the tooltip only.
- Step words:

| Kind | Words |
|---|---|
| command | Running `cmd` |
| readFile / writeFile | Reading {file} / Changing {file} |
| webSearch / webOpen | Looking up "…" / Reading {page} |
| searchNotes | Searching notes for "…" |
| readPage / writePage / makePage / makeTask | Reading {page} / Adding to {page} / Making page {page} / Adding a task to {page} |
| reply | Writing a reply |
| anything else | Thinking |

- **Earlier steps**: the link "Show N earlier steps" or "Hide earlier steps" (role button, expanded state) lists the previous steps in the same style.
- There is no progress bar.
- Screen readers hear the current step as a polite status, at most once every 5 s.

#### 3. Waiting for you
- **"Waiting for you"** is a status of its own. It sorts first wherever runs are listed.
- The question is the agent's reply block. Under it are the choices as links (at most 4), each option's description in its tooltip, then "Something else, type below" in `text2`.
- An answer row follows: an empty child bullet with the placeholder "Type your answer and press Enter". Enter sends the answer and Escape clears it.
- Choosing a link answers straight away. A chosen choice is weight 600.
- Approval questions get the links "Yes, this once · No · No, and stop the run". After a restart, Yes reads "Resume and ask again".
- The status row keeps " · Stop" while waiting.

#### 4. Today's catch-up and Board
- **Catch up** header: "{n} need you · {n} in all". Waiting runs come first, as "**Waiting for you:** @handle {request} {question…}", with the status words in the waiting colour.
- **Board**: "Needs you" is the first tab and holds waiting runs first. Each row ends with "Waiting for you" in the same colour.

#### 5. Finished run
- **Result line** under the request's last row: tsCaption `text2` with " · " separators, built in this order:
  1. "Ran {n} commands on this Mac" (or "in {folder}").
  2. "Looked up {n} pages on the web".
  3. "Added {n} blocks on {Page link}" and "Edited {n}".
     - "Made page {Page link}".
     - More than 3 pages collapses to "Changed {n} pages · {n} blocks".
  4. "Added a task" / "Added {n} tasks".
  5. "Changed {n} pages outside Grove".
  6. "Show" / "Hide". This link's accessible name is "Show/Hide what this run changed".
  7. "Undo", which reads "Undo note changes" when the run ran commands.
- **Undo covers note changes only.**
  - The first click turns the link into "Click again to undo {n} changes" for 4 s.
  - The tooltip says "Files and commands on this Mac are not undone."
  - After undoing, the line reads "Undone · {n} changes removed · Redo". If some blocks were changed since the run, it reads "Undone, except {n} blocks you changed since · Show".
- **"What this run changed"** frame (0.16 frame):
  - One row per page: the page link, then "Added n · Edited n · 1 task".
  - Then "Commands", one per line on the code chip, with " — failed" in `canceledText`.
  - Then anything changed outside Grove.
- Blocks the agent wrote show the agent's avatar and handle as their byline.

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
- **`#supertags`**: `tag` at 500, with the `#` and a quiet rounded fill.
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
  and tags keep their colors, the name at 500), 8 above and below, no border.
  At rest no `::` and no `[[ ]]` are shown; raw text only while the row is
  edited.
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

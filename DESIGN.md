# Twig design

Written by Lens (design), 2026-11-29, from Quiet (github.com/s1dashu/quiet-md)
and Logseq. Kept by Orbit. Values here are decisions, not suggestions; a value
that the toolkit cannot draw is raised, not quietly replaced.

## 0. Revision 2 (2026-11-30): the owner's review. This section wins over everything below.

The owner used the app on a large screen and found it unpolished. Quiet's own
values, read from its source (`src/theme.rs`, `assets/themes/craft.css`) and
its window on the owner's Mac, replace the invented palette in section 2.
Twig stays an outliner: take Quiet's look, not its features.

**Layout**
- The content column is **centered** in the note pane, 820 wide at most
  (Quiet's page width). Title, properties, outline, references and every
  journal day share that one column and its left edge. Never left-aligned
  with empty space on the right.
- Sidebar 226 wide, on the window color.
- A slim header row over the note, no fill and no line: back and forward,
  then the breadcrumb (13px, caption color, the current page in text color)
  on the left; search and a "more" menu as icons on the right.
- Sidebar rows and menu rows carry a 16px Reicon outline icon before the label.
  Every page uses the same leading document icon in Favorites and All pages.
  The trailing star marks favorites. Twig embeds the SVGs and their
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
| hover | white @ 6% |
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
- A regular page's **More** menu lists Add tag to page, Configure supertag, Add to favorites, Rename, Copy page as Markdown, Open in sidebar, Delete page, Keyboard shortcuts and Settings.
- Sections 2 and 4 below still say 28/600 title, 18/600 day heading, 760 not centered, 240 sidebar, "no top bar": all void.

### 0.10 Revision 2.2 (2026-11-30): owner review of the sidebar, measured on the owner's own Quiet screenshot. Wins over everything above where they differ.

- **No title bar and no app name.** The window has no separate title strip and never draws "Twig" in it. Content runs to the top edge of the window; the close/minimise/zoom buttons sit inside the sidebar's top-left corner, as in Quiet. The top 52pt of the sidebar is an empty drag area holding only those buttons (and, at its right end, the sidebar toggle); the first row starts below it. With the sidebar hidden, the buttons sit over the header row and the header's controls start after them (left inset 80). The header row and the sidebar's top strip drag the window; double-click zooms.
- **Dark sidebar is lighter than the note, not darker.** Dark `window, sidebar` = `#242525` (was `#141414`); note stays `#1D1D1D` (was `#1C1C1C`). Raised surfaces stay `#2C2C2E`.
- **No line between sidebar and note**, in either theme: the two fills meeting is the whole seam. Remove the divider.
- Sidebar chosen row, dark: white @ 7% on the new fill. Section label and icons unchanged.
- Light theme values unchanged (`#EFF0F1` sidebar, `#FFFFFF` note), also with no divider line.
- The left sidebar shows Journals, Favorites when populated, All pages and the tags (section 4, Sidebar). Favorites is manually curated, and favorited pages also appear in All pages. Cmd+K shows Recent suggestions when its query is empty. The top strip has no app or folder name.

### 0.11 Revision 2.3 (2026-11-30): Paper Mono and the Getting started page, designed by Lens at the owner's request; onboarding cut back to a plain page by the owner the same day. Wins over everything above where they differ.

**Font: Paper Mono everywhere**

- One family, "Paper Mono" (SIL OFL 1.1, variable weight 100 to 800), for every piece of text Twig draws: sidebar, menus, title, blocks, code. `fontText` and `fontMono` both name it. The font file and `PaperMono-OFL.txt` ship in `app/fonts/`; Inter and JetBrains Mono are removed once nothing uses them. No system-font fallback: Twig looks the same on every machine.
- Rule (2026-12-07, replaces the card-only exception): every piece of interface text and every page title/heading uses the system UI sans (`faceSans`, "system-ui"): sidebar, breadcrumb, page titles (26px semibold), table headers, list and card toolbars, Settings, search, Trash. Paper Mono stays for note bodies and code. Settings › Appearance picks the note font and text size; the interface font has no setting.
- Weights used: 400, 500, 600, 700. If the toolkit cannot pick weights from the variable file, bundle static instances at those four.
- Scale changes (the table in section 0 otherwise stands):

| Style | Was | Now |
|---|---|---|
| body | 15 / 22 | 15 / 24 |
| title, h1, h2, h3 | tracking 0 | tracking -0.01em, if the toolkit can set it |
| caption used as an uppercase section label (JOURNAL, PAGES) | as typed | uppercase, +0.06em tracking, if the toolkit can set it |

- ui stays 13 / 18, caption 12 / 16, mono 13 / 20. (Code and prose now differ only by the code fill, not by face.)
- Mono runs 10 to 12% wider than Inter. The 820 column holds about 75 to 80 characters at 15px, which is right. Long sidebar labels truncate: they end in an ellipsis, never wrap, never clip mid-glyph.
- Italic: Paper Mono has no italic file. `*emphasis*` is drawn with the toolkit's synthetic slant if it has one; raise it if it does not.

**Getting started page (replaces Welcome.md). This is the whole of onboarding.**

- No new components. Onboarding is one ordinary page, drawn by the outline exactly as any other page: blocks, headings, TODO tasks with the existing checkbox, page links, tags and inline code. There is no welcome sheet, no progress bar or step dots, no keycaps, no demo boxes, no "Welcome tour" menu row, no `onboarded` setting and no `GROVE_ONBOARD`.
- `ensureGraph` writes `pages/Getting started.md` instead of `pages/Welcome.md`, under the same rule as before: only when the graph has no page at all. Never overwrites or re-creates over a user's page. Twig still opens on today's journal; the page waits in the sidebar.
- It is an ordinary editable page. Content, exactly (`<graph folder>` is the user's folder with home shortened to `~`):

```
- Twig is an outliner. Every line is a block, and blocks nest under each other.
	- Your pages are plain Markdown files in `<graph folder>`. Open them in any editor and sync them with any service. You can change the folder in Settings.
- ## Try it
	- TODO Click at the end of this line and press `Enter` to make a new block
	- TODO Press `Tab` to nest the new block under this one, and `⇧Tab` to bring it back out
	- TODO Type `[[My first page]]`, then press `⌘O` to open it
	- TODO Type `/` on an empty block and pick TODO
	- TODO Press `⌘K` and search for "first"
	- TODO Click the box beside any task to tick it off. Try it on this one.
- ## Link your thinking
	- Type `[[` to link a page, or `#` for a supertag, like [[My first page]] #ideas
	- A linked page is made for you if it doesn't exist yet.
	- Every page lists the blocks that link to it at the bottom.
- ## Start with today
	- Twig opens on today's journal page. Jot things there and link them out.
	- `g p` and `g n` go to the day before and the day after.
- ## Good to know
	- Click a bullet to zoom into it; `⌥⌘,` goes back out.
	- `⌘↑` and `⌘↓` fold and unfold a block.
	- `⌘Enter` cycles a block through TODO, DOING and DONE.
	- Every shortcut is listed in the ··· menu under Keyboard shortcuts.
	- Delete this page when you're done.
```

- Key names are inline code, nothing else. The ticked TODOs are the progress.
- The text lives in `app/getting_started.md`; this block and that file must match, and every shortcut it names must be the command's own.

### 0.12 Revision 2.4 (2026-11-30): owner review of 0.2.0. Wins over everything above where they differ.

The owner's words: the weekday in a day's title is "not very useful"; "font
sizes are all over place"; the right sidebar's "rendering is off … it should
[be the] same as center page".

**Day titles.** No weekday. A day's title is the day's name exactly as the
graph's date format writes it (`Nov 30th, 2026`), in `text/primary`, in the
journal and on the day's own page. Twig adds nothing to it. A graph whose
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
| hover | 900 @ 6% (`#CFCBC2`) | 50 @ 6% (`#2C2B29`) |
| primary words of the other blocks while one is written | text/secondary | text/secondary |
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
- The one exception is a disabled menu item (menu rows that cannot be pressed). It stays text/tertiary, because WCAG exempts inactive controls.
- **These words move from text/tertiary to text/secondary.** Hovered rows that already brighten to text/secondary or text/primary keep doing so.

  | Where | What |
  |---|---|
  | Sidebar | the section labels |
  | Autocomplete | group heads, the "New page " prefix |
  | Search palette | "No recent pages" / "No pages or blocks match", the hint line, group labels, the page name beside a block result |
  | Settings | section names, the date-format string |
  | Updates | the status line |
  | Shortcuts | the group names |
  | References | the references label |
  | Right sidebar | the zoomed pane's page link |
  | Calendar | the weekday letters |
  | Note | the "Click to start writing" and "Untitled" placeholders |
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

### 0.14 Revision 2.6 (2026-12-25): a calmer page, at the owner's request. Wins over everything else in this file where they differ.

**Type**
- Notes default to the system sans. Code is Paper Mono. Settings › Appearance offers Paper Mono and other families for notes; a font chosen there is kept.
- The scale: title 26/34 600; h1 22/30 700; h2 18/26 700; h3 15/26 600 in `text/secondary`; body and code 15/26; UI and caption 13/18. List rows stay 14. The text size setting moves the title and the notes' styles in proportion.
- A heading block has 28 above and 8 below.

**The column**
- At most 680 wide. A depth-0 block's bullet starts on the title's left edge, and its text follows the bullet; the fold arrow hangs left of it. The icons of linked and unlinked references start on that edge too. This holds in every pane, the right sidebar included.
- All pages uses the same column and title size. Its tag labels are grey words without icons.

**Fields and tables**
- Field rows are 28 (44 on iPhone and iPad). A type's icon is bare, `text/tertiary`, in a 20 column on the title's left edge; the tag chip's icon and the fold's chevron stand in that column too, and their names in the column of field names. Names get up to 180 before they are cut. "Empty" is fainter than a name. A text value that is a web address is a link.
- A wide table's bar lies under its last row (or at the window's foot), there whenever the table is wider than its room.
- A page's empty fields fold into one "N empty fields" row under the others, pressed by click, tap, Enter or Space. Opened, every field shows in its own place and the row reads "Hide empty fields". A checkbox never folds. A field that has had a value stays when cleared, until the fields are folded again or the note goes elsewhere. Adding a type opens them. A tagged block's empty fields in an outline are unchanged.
- A tag's table has no vertical rules. It leaves out a column empty in every row, with the same button in its toolbar. Checkboxes, the sorted or grouped field, a field just added and one that has had a value stay.
- The table's title column is 360 wide where the other columns leave room, and never under 220.

**Quieter marks**
- A link to a typed page is in the link colour with its icon, underlined only on hover.
- Fold arrows show on hover and when folded (the carried heading's also on focus). In Journals on iPhone and iPad they always show.
- The breadcrumb's current segment is `text/secondary`, weight 500.
- Search names a journal day as its title does.

### 0.15 Colour, 0.35.0 (replaces the Stone and Graphite values above)

| Role | Light | Dark |
| --- | --- | --- |
| window, sidebar | `#FDFDFD` | `#222222` |
| note | `#F9F9F9` | `#1A1A1A` |
| raised | `#FFFFFF` | `#242424` |
| text primary / secondary / tertiary | `#1C1C1C` / `#636363` / `#767676` | `#CCCCCC` / `#A4A4A4` / `#707070` |
| border, divider | `#E0E0E0` | `#3A3A3A` |
| accent, caret | `#007DB3` | `#00B5FF` |
| link / hover | `#2B69A3` / `#1F5282` | `#7EA9CA` / `#93BCDB` |
| tag | `#A03F90` | `#C795BB` |
| doing / done / canceled | `#B63E12` / `#007DB3` / `#B3261E` | `#DC9279` / `#0086BF` / `#E07070` |
| chosen option: fill / words | `#007DB3` / `#FFFFFF` | `#00B5FF` / `#1A1A1A` |

### 0.16 Tooltips, nested menus, options and search rows

- **Tooltips**: icon-only controls, and words that are cut off. `raised`, radius 6, after 500 ms, with the command's own key. Text buttons have none. A tip gives way to a control under it.
- **Nested menus**: one panel per level, 2 apart, opened by hover, click, → or ↩; ← and ⎋ go back one level.
- **Options**: each is a chip that renames on click and removes with ×. Renaming one that notes use asks whether they follow.
- **Search rows** draw blocks as the outline does at rest, and always show the match.

### 0.17 Keyboard focus, web links and open tasks

- **Keyboard focus**: one mark, a 2pt `accent` line, 2 outside a control and inside the edge of a row, cell or block. It shows when a key moved the focus, never after a click. Fields being typed show their border and caret instead. The chosen line of a menu keeps its wash and has a 3 × 16 `accent` bar. What shows on hover shows with focus. This is not selection: selection stays a wash.
- **Web links** carry a thin underline at rest (`link` at 50%), full on hover: they leave Twig. Page links have none.
- **Open tasks** sits under Journals. A ticked task stays, struck through, until the list is left.

### 0.18 Pictures

Pictures stand on their own line in a block: fitted to the column, at most 480 tall, never enlarged, radius 6, a 1pt `border` rim, white behind clear parts. While the block is edited the picture stays under its Markdown. One that can't be shown is a quiet panel that says why. Pictures on the web are never fetched. One-line places show the `image` icon and its name.

## 1. Feeling

Twig should feel like writing in a quiet room with nothing between you and
the page: no boxes, no chrome competing for attention, one calm accent color
doing the signaling. From Quiet we take the restraint: flush surfaces, no
border-plus-shadow, one small token set, one ring-and-shadow treatment reused
wherever a popover appears, and its refusal to decorate.

What Quiet does not need and Twig must have: Quiet is one flat document;
Twig's unit is the block, nested to any depth, referenced from other pages,
carrying state (TODO, DONE), and read both forwards (a page) and backwards
(what links here). So Twig needs a small, consistent vocabulary for depth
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
  Continuous (squircle) corners if the toolkit draws them, circular otherwise.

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
- **Editing**: nothing lies behind the block being edited. The rest of its
  note steps back instead: words in `text/primary` take `text/secondary`, so
  the block alone is at full strength. Secondary words, links and marked tasks
  keep their colours: every word outside the block still reads at 4.5:1 or
  better in both themes (`app/fade_tests.blood` measures it on the drawn
  pixels). Sidebar and top bar stay as they are. It shows its Markdown: the punctuation (`**`, `[[`, `]]`,
  `#`) in `text/tertiary`, the words in `text/primary`. The caret is `accent`.
  Block focus (`⇧⌘P`) turns this off and on.
- **Several blocks chosen**: one continuous band of `selection` across the
  content width, not a box per block. Bullets keep their color.
- **`[[links]]`**: brackets `text/tertiary`, the name in `link` at the weight of
  the text around it (bold only inside `**`), no underline at rest,
  underlined on hover. With Settings › Appearance › Show link brackets off,
  a block not being edited shows the name alone. A link is told by its
  colour, never its weight.
- **`#supertags`**: `tag` at the text's weight, with the `#` and a quiet rounded fill.
  Clicking opens the tag's table. Its fields live in the outline. At rest a
  field icon sits in the bullet position, with its name in text/secondary and
  its value aligned in a separate column.
- **Tagged blocks** are blocks like any other: the same arrow, fold, zoom and
  bullet, with the fields as rows under them. There is no forced fold and no
  "Open note" control.
- **Empty fields**: a defined field with no line is a row drawn like a
  written one (field icon, name, value column), its value reading "Empty".
  It sits after the written field rows, or first. Click or Tab reaches it;
  the arrow keys pass over it.
- **Links in values and cells**: a click on a link follows it; a click beside
  it edits.
- **Block references `((…))`**: an inline chip: the block's text in
  `text/secondary` italic on `hover`, a 0.5pt `divider` ring, radius 4,
  padding 2 by 6.
- **Styles that overlap**: the toolkit does not nest inline styles. The color of a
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
- A notes folder that is gone or can't be read shows "Reconnect your folder",
  with Choose folder… and Try again. Nothing is made until one is used.
- The notice after a page goes to Trash has Undo, for 12 seconds.
- A second page with a day's name shows as "<name> (page)", and its day links
  to it under "Also named for this day, in a file of its own:".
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
  A hovered chip shows a `×` that removes that tag; a page can carry
  several types. A regular page with no type shows a quiet **+ Add type**
  button, whose menu lists the types with their icons and ends in "New
  type…".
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
  A text field takes `[[`, `((` and `@` with the outline's lists. It opens
  with its value selected, and typing replaces it.
- **From type** (a field that takes one type): the field type menu has a
  "From type" submenu of the types, the current one ticked, "No types yet"
  when there are none. The definition and the column heading read "From
  #Type". Its list is the autocomplete popover under the value: each thing
  by the type's icon, then "New <Type> <name>". Nothing is washed until
  Enter would take it: none as the editor opens, none while plain text is
  being edited, and never "New" alone.
- **Sidebar**: Journals, Favorites, a **Notes** heading with All pages, then
  a **Tags** heading over a flat list of every tag: icon (or `#`), name,
  count. Rows open on click, Enter or Space. A tag's right-click gives Open,
  Configure supertag, Colour, Delete tag…, then its page's actions. All
  pages (title, tags, last changed; journals left out) has one segmented
  control, **All / Untagged**.
- **Tag view** (a tag's table): the tag's icon, name in title style and count
  ("3 of 10" while filtered). One toolbar row under it, at the right: Sort,
  Group (when the tag has fields), a filter button that opens a text field
  (Esc clears), the "…" menu (Edit definition, Rename…, Colour, Reset view,
  Delete tag…) and New in accent. Then the table: Title, a column per field,
  "From page" when a result is a block, and "+" to add a field. A page's
  title links to it; in a block's title a link follows itself and anywhere
  else opens the block. The breadcrumb reads Tags › icon and name. There is
  no other layout and no view switch.
- **Definition pane**: in the right sidebar: the tag's icon (a button for its
  colours) and name, one row per field, the add-field action, and a quiet
  **Edit starter content** that opens the definition in the note.
- **Tag colours** (2026-12-05, owner reference: a coloured outline icon
  per type). Token `tagHues`, eight in this order: blue, teal, green,
  yellow, orange, red, pink, purple; each at least 3:1 on its theme's
  background. Light `#2669B7 #107878 #187D35 #846304 #9E5109 #AA413D #A14074
  #7652AC`; dark `#6AA7F4 #16BBBC #67BB75 #CA9D33 #E28D4F #EB827B #E181B0
  #B191EA`. The hue colours the tag's icon (or `#`) in the sidebar,
  breadcrumb, menus and page-header chips; a chip's fill is the hue at 12%
  (light) or 16% (dark). Names stay in the text colour. `none` uses the text
  colour. Inline `#tags` in the outline keep the theme's chip colours.
- **Colour menu** (there is no icon picker): a "Colour" submenu of None and
  the eight, each with its dot, the current one ticked. A tag's icon is set
  from the command line or by hand; `#` when it has none.
- **Delete tag**: a confirmation bar stating the numbers ("Remove #Blog
  Post from 12 pages and 30 blocks, and delete its definition"), with a
  choice to keep the fields as text (default) or remove them. It runs the
  plan shown.
- **References**: after the outline, under a 12px uppercase `text/secondary`
  label ("3 linked references") and a full-width `divider @ 40%` line. Each
  shows the source page's name in `link`, then the referring block in small
  (the same bullet and indent, 14px). Unlinked references are a section of
  their own below, closed until opened. A page header's field that links
  here shows as that field, name and value; a link in a block's field shows
  the block that has it. A zoomed block that is referred to lists those
  references the same way under its children.
- **Carried tasks** (today only): an "Action Item" heading in
  `text/secondary` with a bullet and a fold arrow (a button, reached by Tab),
  the tasks under it as ordinary rows. A day's own `[[Action Item]]` block
  serves as the heading. Settings › General has the switch "Show due tasks on
  Today".

## 5. The window

- **Left sidebar.** The 226pt column sits on `background` and meets the note
  without a line. It shows Journals, Favorites when populated, All pages
  (including favorited pages) and the tags. Section labels use the caption style in
  `text/secondary`. Rows are 34pt tall with 14pt labels. The active row uses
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
- **Autocomplete (`[[`, `#`, `((`, `@`, `/`, and `>` under a typed block)**:
  under the caret, in the outline and in field editors, 280 wide, the
  elevated treatment, rows 32 tall with a 16px glyph, the chosen row washed
  in `hover`. `@` shows a page's icon or a tagged block's type icon; `>`
  shows each field's type icon and a last row "New field … on #Type".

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
   The selection band has radius 0.
5. **Dark as an inversion of light.** It is a second pass: check
   `text/secondary` in the sidebar and that the note's left edge still reads.

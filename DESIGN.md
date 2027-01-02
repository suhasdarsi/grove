# Twig design

The current rules for how Twig looks. Change a rule here by replacing it, never by adding a revision that overrides it.
The look comes from the owner's portfolio site; the colours and sizes live in `app/theme.blood`.

## 1. The idea

Twig is a quiet place to write in all day: no boxes round the page, nothing decorating it, nothing moving while you write.
Its unit is the block, nested to any depth, so it needs a small vocabulary for depth, state and links:

- Pages and words are **ink**.
- A **thread** is a line that joins things: a parent to its children, a link to its page, a heading to its table.
- A **bead** is a point on a thread: a bullet, the slash in the header, a switch.
- **Violet** marks where you are and what is done. **Orange** is under way. **Red** is failure or care, and nothing else.

Left out on purpose: the site's hub (it is the site's own mark), its moving net, a bead shape for each tag (shapes would run
out), and its reading sizes.

## 2. Colour

`n%` is that colour at that opacity over what is under it.

| Role in `theme.blood` | For | Light | Dark |
| --- | --- | --- | --- |
| `surface` | the note, fields | `#FFFFFF` | `#1D1426` |
| `background`, `code_bg`, `tag_bg`, `panel()` | sidebar, code, cards, diagrams | `#F6F2F8` | `#281C33` |
| `raised` | menus, search, notices, tooltips | `#FFFFFF` | `#2A1E36` |
| `text`, `side_text`, `link`, `link_hover`, `chosen_fill()` | words, links, main buttons | `#241A2E` | `#F6EEFB` |
| `text2` | captions, counts, done words, the rest of a note while one block is written | `#665B70` | `#BFB0CB` |
| `text3`, `bullet`, `task_rim`, `border`, `thread` | beads, threads, the edges of controls | `#8D8298` | `#87769A` |
| `divider`, `guide`, `code_rim` | lines that only separate | `#E4DEE8` | `#3F324B` |
| `accent`, `accent_text`, `tag`, `done`, `lit` | where you are, what is done, search matches | `#7A47C9` | `#B794FF` |
| `focus` | the keyboard's ring and the caret | `#7A47C9` | `#FFB347` |
| `doing` / `doing_shape` | words / box of a task under way, or of a habit still to do today | `#945100` / `#C26A00` | `#FFB347` |
| `canceled`, `canceled_text` | failure, late, deleting | `#C8264B` | `#FF7A96` |
| `highlight` | `==marked==`, the match at hand in find | `#FFB347` 32% | `#4A2D12` |
| `selection` / `text_sel` / `calendar_day` | chosen blocks / chosen words / the day shown | `#7A47C9` 12 / 18 / 16% | `#B794FF` 16 / 25 / 22% |
| `hover` / `side_chosen` | under the pointer / the chosen row | ink 5 / 8% | ink 6 / 10% |
| `check_ink`, `chosen_ink()` | a tick, words on ink | `#FFFFFF` | `#1D1426` |
| `shadow` | under raised panels | `#241A2E` 10% | black 45% |

**Tag colours**, in the core's order (blue, teal, green, yellow, orange, red, pink, purple):

- light `#2B62C0 #0B7285 #0A765C #7A6400 #9A5500 #A3452C #AD3A86 #7A47C9`
- dark `#8AB4FF #4CC7D9 #4FD0AC #D9C04A #FFB347 #F0977A #F08CC8 #B794FF`

"Red" is a brick, so a tag never looks like an error. The colour is on the tag's icon or `#`; its name stays ink. An option's
chip is filled with its colour at 12% light, 16% dark. No colour uses the ink.

**Contrast.** Words are at least 4.5:1 on every ground they are written on, and shapes that carry meaning at least 3:1.
`app/text_tests.blood` holds the palette to this and `app/fade_tests.blood` measures drawn pixels. `text3` is never for words
to read; a disabled menu row is the one exception. `divider` and `guide` only separate, and are fainter on purpose.

## 3. Type

Two fonts are chosen in Settings, and code is always in Paper Mono. Podkova and Paper Mono ship in `app/fonts/` with their
licences.

- The **note font** draws what is written: titles of pages, days, tags and zoomed blocks, and the outline with its diagrams, in every
  pane and under references. Podkova unless another is chosen.
- The **interface font** draws everything else: sidebar, header, menus, search, Settings, lists, tables, fields, tooltips,
  notices, and the titles of Open tasks, All pages and "Reconnect your folder". It is **Same as notes** unless one is chosen.
- Both offer Podkova, System (SF Pro), Paper Mono, Charter, Georgia and Iowan Old Style. A chosen font is kept. A saved name that
  is not offered is left in the file and drawn as if nothing had been chosen.

Each style takes the sizes of the font that draws it:

| Style | Font | Podkova: size / line, weight | Any other: size / line, weight |
| --- | --- | --- | --- |
| Title: a page, a day, a tag, a zoomed block | note | 31 / 40, 400 | 26 / 34, 600 |
| Title: Open tasks, All pages, "Reconnect your folder" | interface | 31 / 40, 400 | 26 / 34, 600 |
| A Settings section's title | interface | 23 / 30, 400 | 18 / 24, 600 |
| Heading 1 / 2 / 3 in a note (3 in `text2`) | note | 24/30, 20/27, 17/26, 600 | 21/30, 18/27, 15/26, 600 |
| Note text | note | 17 / 26, 400, strong 600 | 15 / 26, 400, strong 600 |
| A field's name on a line of the outline | interface | 17 / 26, 400 | 15 / 26, 400 |
| Lists, sidebar, field names | interface | 16 / 22, 400, a section's heading 600 | 14 / 20, the same |
| Interface, captions, counts, tooltips | interface | 15 / 20, 400, strong 600 | 13 / 18, the same; System's captions 500 |
| Code, inline and fenced | Paper Mono | 15 / 26, 400 | 15 / 26, 400 |

- At the default text size nothing is drawn under 15 in Podkova or 13 in another font, except the words of a diagram shrunk to
  fit.
- Podkova looks small for its size, so it alone is drawn larger: note styles at 17/15 of the size asked for, on the same lines.
  Other fonts, and the saved text size, are as asked.
- The text size moves both kinds of title, the note's styles and the field names among them together. It does not move the rest of the interface.
- The height of fixed rows, buttons and fields does not depend on the font. Words sit in the middle of them.
- Podkova has two weights here, 400 and 600. It has no italic, so a 10° slant is made. Its kerning and joined letters are
  removed, because Twig measures letter by letter. `packaging/podkova.py` makes the files. Charter, Georgia and Iowan Old Style
  use their bold for 600.
- Podkova's files are the whole font, with accented Latin and Cyrillic. What it lacks (Greek, Japanese, Arabic, Hindi, arrows,
  key symbols, emoji) is drawn in the system's fonts.
- **Podkova missing**: with any of its four files gone, whichever part is set in Podkova is in the system font, with its own bold
  and italic and the sizes of any other font. The choice is kept. A notice names the part: Twig, your notes or the interface.
  Nothing is said while neither part uses Podkova.
- Words that do not fit end in an ellipsis; they never wrap into the next row or stop mid-letter.

## 4. Parts

- **Corners** are 4 everywhere, except pills and beads. Chosen blocks are one band with square corners, not a box each.
- **Buttons** are pills, 26 to 28 tall. Quiet: a `thread` edge, `text2` words, both ink on hover. Main (New, Choose folder…, a
  question's main answer): ink fill. Danger words are red, except on an ink fill. Icon buttons have a round wash on hover.
- **Choices** side by side sit in a pill with a `thread` edge; the chosen one is filled with ink. A **switch** that is on is ink
  with a paper bead; off, an outline with a `thread` bead.
- **Fields**: `surface` with a `thread` edge; `accent`, 2 thick, while typed in.
- **Menus, calendar, notices, tooltips**: `raised`, a 1 `thread` edge and a soft shadow. The chosen row has a wash and a 3 × 16
  `accent` bar. A nested menu is one panel for each level, 2 apart, opened by hover, click, → or ↩; ← and ⎋ go back a level.
- **Due calendar**: over the month Today, Tomorrow, Next week and No date, each with its day at the right; under it Repeat with
  its value, which opens the repeats beside it.
- **Search and questions** stand over everything, so they are pinned cards: a 1.5 ink edge and a 9 ink pin in the middle of the
  top edge.
- **Tooltips** are for icon-only controls and words that are cut off, after 500 ms, with the command's own key.
- **Keyboard focus** is one mark: a 2 `focus` line, 2 outside a control or inside the edge of a row, cell or block, with the
  corners of what it is round, so a pill's ring is a pill. It shows when a key moved the focus, never after a click. A field
  typed in shows its edge and caret instead. What shows on hover shows with focus.
- **Icons** are Reicon outlines, bare. See `app/icons/README.md`.

## 5. The outline

- **Column**: at most 680, centred in the note. A top block's bullet starts on the title's left edge, and so do the icons of
  fields and references. This holds in every pane.
- **Spacing**: 24 for each level, 6 between rows at every depth, 22 above and 8 below a heading.
- **Bullet**: a 6 bead in `bullet`; 8 in `text2` when its row is hovered; 8 in `accent` while its block is written. Folded: a 5
  bead in a 13 ring, 1.5 thick. In the outline a ring always means folded; in Habits it is today.
- **Guides**: a 1.5 `guide` line from an open parent's bead down to its last child.
- **Lit thread**: while a block is written, the thread from it up to its top parent is `lit`: down from under each parent's bead
  and along to the next. Only in the pane being written in, and none for a block with no parent.
- **Fold arrow**: left of the bullet, on hover and when folded. Never on a leaf.
- **Writing**: nothing lies behind the block. The rest of the note steps back: ink words take `text2`, and words in a colour of
  their own stay. The block shows its Markdown, the marks in `text3`. Block focus (⇧⌘P) turns the stepping back off and on.
- **Links** are ink words on a `thread`, 1.5 thick; ink and 2 thick on hover. A link to the web has a small arrow before it, as
  it leaves Twig. A link to a tagged page has the tag's icon. Brackets show in `text3` if Settings asks for them. Rows of search
  and Open tasks show a link's words alone, as the row opens its block.
- **Tags**: the icon or `#` in the tag's colour, then the name in ink. A name stays on one line. While written, `tag`.
- **Block references**: the block's words in `text2` on a `hover` wash.
- **Tasks**: a 17 box. To do: `thread`, 1.5. Doing: `doing_shape`, 2, and the words in `doing`. Done: `done` with a tick.
  Canceled: `task_rim` with a cross. Done and canceled words are `text2`, struck through, and so are their links. A priority is
  its letter on a wash.
- **Quotes** have a 1.5 `thread` at their left. **Code** is on `code_bg`; inline code has a `code_rim` edge.
- **Pictures** stand on their own line: fitted to the column, at most 480 tall, never enlarged, a 1 `thread` edge while they
  load. While the block is written the picture stays under its Markdown. One that cannot be shown is a quiet panel that says why.
  Pictures on the web are never fetched. One-line places show the picture icon and its name.
- **Diagrams** are on a `panel()`: `surface` boxes with `thread` edges and lines, ink words.
- **Chosen blocks**: one band of `selection` across the column. **Find**: `highlight` behind the match at hand, `hover` behind
  the others.

## 6. The page

- **Title**: a day's title is its name as the notes folder's date format writes it, with nothing added. The days beside it and
  Today follow it.
- **Tags and fields** come under the title: the page's tags with their icons, or **+ Add type**; then a row for each field, its
  type's icon in `text3`, its name, its value. Empty fields fold into one "N empty fields" row; a checkbox never folds. A page's
  raw `#[[ ]]` or `Name:` shows only while it is written.
- **A tagged block's fields** are rows under it: the field's icon where a bullet would be, its name in `text2`, its value in a
  column. A field with no value reads "Empty".
- **References** come after the outline, under a full-width `thread`. Each is its page's name on a wash, then its blocks drawn as
  the outline draws them. Unlinked references are closed until opened.
- **Tag table**: icon, name and count; a toolbar at the right with Sort, Group, a filter, "…" and New; headings over a 1.5
  `thread`; `divider` between rows, and no vertical lines. A heading sorts on click. A column empty in every row is left out. A
  table wider than its room has a bar under its last row.
- **Live query results**: each result once, named by its title or its text without the tag asked for, its other fields in
  columns.
- **Definition**, in the right sidebar: icon and name, a row for each field, options as chips, and **Edit starter content**.
- **Open tasks**: days on a thread. Wide (the column 554 or more), a day stands in the 100 left of a 1.5 `guide` thread, level
  with its first task: Today 23 / 30 with a 9 `accent` bead and the date under it, other days 15 / 20 `text2` with a 6 `bullet`
  bead. Boxes start at 124. Today's tasks are 17 / 26 over a 15 / 20 second line, 56 tall; the others one line, 34, with the rest
  at the right edge. 26 under Today, 14 between other days. Narrow, there is no thread: Today, Tomorrow, Next 7 days, Later, No
  date, every task on two lines. The second line: priority, how late (`danger`) or the day, the repeat, Doing or Waiting, the
  page. These sizes are Podkova's; another font has its own (§3) in the same rows. A ticked task keeps its place, struck through, until the list is left. One
  given another day goes to that day at once, chosen still, and what is in view stays where it is; gone out of sight, a notice
  says "Moved to January 9" with Undo. The row pointed at or chosen has a 26 round calendar button. What can be pressed is larger
  than what is drawn: the last 44 of the row, over its full height, and the day, how late it is and the repeat open the calendar;
  all of the row left of its words is the box; the words and the page open the page.
- **Habits**: a thread of days for each habit, ending in today's ring. Four marks, the same in the list, a habit's month and its
  12 months, and a mark alone is one day: **done** an 8 `accent` bead, joined by a 2 line; **missed** a 9 cross in `text2`, the
  thread cut on both sides; **not needed** the 1.5 `thread` going on; **paused or a rest day** two `text2` bars on it. More than 3
  days missed or paused are one mark with words that say how many ("20 days missed"), and a short week is one cross and "2 of 3"
  under it. The key at the foot names the marks. A miss is never red.
  - The list: Today 23 / 30, rows 60 tall, name 17 / 26 over a 15 / 20 `text2` line, the ring 26 (22 narrow), the number in a row
    31 / 40 at the right edge. Not today: rows 50, name 16 / 22, number 20, ring 16. A ticked row keeps its place, its name
    `text2` and not struck through. With no run, "was 23". Wide from a column of 480: 5 to 13 days, 18 apart; narrow: 5, 14 apart.
  - The line under the name is the longest that fits, and is never cut: each has a short form for the widest font.
  - Still needed today: the ring is 2 thick in `doing_shape`, and the line has an hourglass and is `doing`. From 18:00 for a
    plan by days; for a number of times a week, once every day left is needed.
  - A habit's page: three numbers 31 / 40, **Mark today done**, what happened last, then the month with days 36 apart and the last
    12 months. **History** is a closed fold after the notes.
  - Today's habits on Today: "Habits 2 of 5" and a fold, then a 20 ring, a name and its run for each, wrapping.
- **Carried tasks** on Today are under "Action Item" in `text2`, with a bullet and a fold arrow.
- **Getting started** is an ordinary page and the whole of onboarding. Its words are `app/getting_started.md`, written only into
  a folder with no pages.
- **Missing folder**: "Reconnect your folder", why, and Choose folder… and Try again. Nothing is made until one is used.

## 7. The window

- No title bar and no app name. The top 52 holds the window's buttons and the header: back and forward, then where this is, then
  search and "…". Places are parted by `/` in `text3` with a 5 `accent` bead. At most three show; the middle ones become "…".
- **Left sidebar**: 226 wide, on its own tint, with no line and no shade at its edge. Journals, Open tasks, Habits (with what is left today), Favorites, All pages,
  Tags; Settings at the foot. Rows are 34 tall with an icon. The chosen row has a wash and keeps its ink.
- **Right sidebar**: pages and blocks drawn by the same code as the note, at least 420 wide where there is room, a `divider` line
  at its left, 24 at the sides. **Close sidebar** shuts it; the × by a title shuts that one.
- **Search** (⌘K): 560 wide at most. Matches are in `accent_text`, 600. Blocks are drawn as the outline draws them, on one line,
  and always show the match.
- **Settings**: the sections at the left in the sidebar's place; rows on `panel()` cards.
- **Notices** stand at the foot of the note. One about a page in Trash has Undo.
- **Narrow**: under 540, or with a right sidebar in under 906, the left sidebar becomes a drawer over a dimmed note.

## 8. Movement

A page fades in over 120 ms and a menu over 110 ms, readable from its first moment. In Open tasks a tick
takes 260 ms, easing out: a bead fills the box, the tick is drawn, and a line runs through the words. It holds up no key, no
row moves for it, and it is taken off at once. A task given another day goes there over 220 ms, easing out, over the rows that
make room for it; what is pressed meanwhile is what is seen there, and the keys have it at its new place from the start. In Habits it takes 420 ms: the thread
runs to the ring, the ring fills, the tick is drawn and the number turns over; at a milestone one swell follows along the
beads, until 800 ms. Nothing else moves: not typing, the caret, folding or the lit thread.
"Animations" off stops the fades, both ticks, that move and the caret's blinking.

## 9. What review watches for

1. Boxes and borders round the note, its rows or the sidebar.
2. Violet as decoration, or red for anything but failure and care.
3. A size, corner or colour that is not above.
4. Selection or hover drawn as an outline. An outline is the keyboard's.
5. Dark treated as light turned round. Look at each screen in both.

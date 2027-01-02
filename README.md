# Twig

A fast, quiet outliner for the Mac. Every page is an outline of blocks,
pages link to each other with `[[double brackets]]`, and each day has its own
journal page. Your notes are plain Markdown files in a folder. Twig keeps
its own housekeeping in that folder's `grove/`.

Twig was formerly Grove. Notes, settings and shortcuts stay where they are,
and the command is now `twig`.

Twig is written in [Blood](https://github.com/anomalyco/blood). There is no
iPhone or iPad build at present.

![A page in Twig: properties, headings, nested blocks and tasks](docs/screenshots/page.png)

## Capture

Write in Today and use Tab or Shift-Tab to nest thoughts. Link pages and tag
blocks as you go; nothing is filed for you, and a typed `#tag` is an ordinary
tag.

Mac builds are unsigned. Keep an independent backup before connecting a library.

## Use one library with iCloud Drive

1. On the device with your notes, open **Settings → Library → iCloud Drive**.
   If the library is already in iCloud Drive, choose **Open shared folder…**.
   Otherwise choose **Copy to iCloud…**, select an empty folder inside iCloud
   Drive and confirm **Copy and switch**. The picker also allows local folders.
   Only a folder in a sync service will transfer between devices.
2. Wait for Finder to finish transferring the folder. Use **Keep
   Downloaded** on each Mac where available.
3. On each other device, choose **Open shared folder…** and select the same
   folder containing both `pages/` and `journals/`. Verify a test note appears
   before switching devices.

The initial copy includes pages, journals, assets and `grove/config.json`.
The original folder, existing backups and Trash stay in place. Future backups
and Trash live in the active folder and may sync too. Preferences stay on each
Mac. Twig uses one active library. If the
saved folder is unavailable on launch, download it and retry or reselect it.

iCloud Drive transfers the files. Twig watches for changes and does not merge
simultaneous edits. Wait for a change to reach the other device before editing
the same page there. Check Finder for transfer status. Keep a separate
backup since deletions can also sync.

## Features

### Outline

- Every line is a block. `Enter` makes a new one, `Tab` and `⇧Tab` nest and
  un-nest it, `⌥⇧↑` and `⌥⇧↓` move it.
- Fold a block with `⌘↑` (and open it with `⌘↓`) or its arrow. Click a bullet
  to zoom into the block; `⌥⌘,` zooms back out.
- `Esc` chooses the block you are editing. Then `↑`/`↓` move, `⇧↑`/`⇧↓`
  choose more, and `⌘C`, `⌘X`, `⌘V` copy, cut and paste them as Markdown.
  `Delete` removes them. Dragging across blocks also chooses them.
- Undo and redo with `⌘Z` and `⇧⌘Z`.
- Inline Markdown is drawn as you would read it, and shown raw only in the
  block you are editing: `**bold**`, `*italic*`, `~~strikethrough~~`,
  `==highlight==`, `^^highlight^^`, `` `code` ``, fenced code blocks, quotes,
  and `#`, `##` and `###` headings.
- Several plain lines pasted become a block each; `⇧⌘V` keeps them in one
  block. An outline pastes as an outline.
- Type `/` in a block for the command menu: TODO, DOING, DONE, due date, priorities A to C,
  headings 1 to 3, code block, quote, page reference, block reference, and
  today's, tomorrow's or yesterday's date.

### Links and references

- `[[Page]]` links a page, and a linked page is made when you need it.
  `#tag` and `#[[two words]]` link too. `((block id))` embeds another
  block's text. Completion opens as you type `[[`, `#` or `((`.
- `@`, at the start of a line or after a space, picks a page or a tagged
  block, by its type's icon; a block is given an `id::` line so it can be
  referred to. `[[` and `@` work in field editors too.
- Web links, `[text](https://…)` or a bare address, open in the browser
  (`http`, `https` and `mailto` only). Click beside one to edit it.
- Click a link to follow it, or `⌘O` with the caret on it. `⌘[` and `⌘]` go
  back and forward.
- Every page, today's journal and every zoomed block lists its **linked
  references** underneath, grouped by page and editable in place; links in
  fields count. **Unlinked references**, the blocks that mention the page's
  name without linking it, are one click away.

![Linked references under a page](docs/screenshots/references.png)

![Completion for a page link while typing](docs/screenshots/editing.png)

### Journal

- Twig opens on today's journal: no other day's notes, and under them the
  day's linked references, as under any page. The arrows beside the date, or
  `g p` and `g n`, step to the day before and after; `g j` comes back to
  today from anywhere.
- A day is one page however you write it: search for or link to `2026-12-04`,
  `Dec 4, 2026` or any format Settings offers and you reach its journal, there
  yet or not. An older page in a file of its own that has a day's name stays
  as it is, and is listed on that day as "Dec 4, 2026 (page)".
- A calendar in the header marks the days that have notes.
- **Today carries your due tasks.** An open task from any page shows on
  Today when its due date has come or it was added today, under an
  Action Item heading. The task stays on its own page and ticking it there
  or here is the same task. Showing the list writes nothing to today's file,
  and **Settings › General** turns it off. See
  [Daily actions](docs/daily-actions.md).
- The journal date format (`Dec 4th, 2026`, `2026-12-04` and others) is set
  in Settings and written to the graph's `grove/config.json`.

![Today's journal](docs/screenshots/today.png)

### Tasks

- `TODO`, `DOING` and `DONE` (Logseq's `LATER`, `NOW`, `WAITING` and
  `CANCELED` are read too), each with a checkbox. `⌘Enter` cycles a block
  through TODO, DOING and DONE; clicking the box ticks it.
- Priorities `[#A]`, `[#B]` and `[#C]`.
- `/due` opens a calendar and writes the day as the task's `Due:` line; it
  changes or clears one already there, and makes a plain block a task. Under
  the month, **Repeat** makes the task come round again.
- A task with a `Repeat:` line (`every day`, `every weekday`, `every 2 weeks`,
  `every Mon, Thu`, `every month on the 31st`, `every year`) is not done for good
  when it is ticked: its `Due:` moves to the next day, and `Last done:` says when.
- **Open tasks**, in the sidebar, lists every task not done on any page or
  journal, by day: today with what is late, each later day, then no date. Tick
  one there and it is ticked on its own page; it stays on the list, struck
  through, until you leave it. `D`, or the calendar on its row, changes its day. A `Due:` Twig cannot read as a day puts its task under No date.

### Habits

- **Habits**, in the sidebar (`g h`), shows what is left today. Press the ring,
  or Space, to tick one; the number beside it is how many days in a row.
- **New habit** (`N`) takes a name and how often: every day, some weekdays, or
  a number of times a week. Only a planned day you missed ends a run. Pausing a
  habit, or a rest day, keeps it.
- The thread before the ring is its last days: a bead is done, a cross is
  missed, a plain line is not needed, two bars are paused or a rest day.
- Open a habit for its month and its last 12 months. Press a day to fill it in
  or clear it. Forgot yesterday? **I did it yesterday** is on its row.
- Today's habits are also over today's journal.
- A habit is a page tagged `#Habit` with a `Repeat:` line. Its days are plain
  text under History, such as `2026-12: 2, 4, 7-9`.

### Supertags

Supertags are how Twig classifies: a tag that carries fields.

- On the tag's page, **More → Configure supertag** adds a `Supertag fields`
  block with one `Name: value` child per field (the value is the default;
  empty leaves the field blank). A tag with that block is a type. Anything
  else under the block is **starter content**, copied in when the tag is
  applied and left there when it is removed (**Edit starter content** in the
  definition opens it).
- **+ Add type** under a page's title gives the page a type, such as Project:
  its fields appear on the page and all existing links still point to it.
  **New type…** in the same menu makes a new one. A page or a block can have
  several types. Removing one keeps its field lines as text, and adding it
  back makes them fields again, values and all.
- A link or a search result for a page that holds only a type's definition
  opens the type's table.
- **A page** takes tags from **More → Add tag to page**, the sidebar's
  right-click menu or `⌘K`. They show as chips under the title, with the
  tags' fields beneath, each edited in place; right-click a chip (or its ×)
  to remove it. A page can have several. In the file they are plain lines
  before the first bullet:

  ```markdown
  #[[Blog Post]] #idea
  Status: Draft
  Published: [[2026-12-01]]

  - The first block of the page
  ```

- **A block** takes a tag by typing it; its fields are added as children
  (`- Status: Draft`), and it folds and zooms like any other block. A field
  added to the type later shows as an empty row on everything that has the
  type, and its line is written only when you fill it.
- A field can take only things of one type: choose **From type** in its type
  menu, then the type (say `Author`, from `Person`). Its editor lists the
  pages and blocks of that type as `@` does, and offers a new one from the
  name you type, made only when you choose it. A page is written as
  `[[Page]]`, a block as `((id))`. The list only suggests: other text and
  links stay as they are. When nothing of the type matches, `[[`, `((` and
  `@` open their usual lists. A pick sets one thing; renaming the type updates
  the definition, and deleting it leaves a text field.
- Type `>` on an empty child of a typed block to pick one of the type's
  fields, or to name a new one, which the definition gets too. A space
  after the `>`, or Escape, leaves a quote.
- A `Name: value` line is a field only when a tag on its page or block
  defines that name; any other such line stays your text. Older page
  properties (`status:: draft`) show and edit as fields of the same name.
- A live query lists what has a tag whose field has a value:
  `#[[Blog Post]] | Status = Draft`. Each result reads once: a page as its
  title, a block as its text with its page beside it when that says more.
  The tag's other fields line up in columns you can edit: a click on a link
  in a cell follows it, and anywhere else edits. The results update as you
  edit.
- The sidebar lists every tag, by name, with how many pages and blocks
  have it. Click one for a table of them, with a filter, column sorting and
  grouping; right-click it to configure it, choose its colour, delete it, or
  open, rename or favorite its page. The table's options menu has
  **Rename…** too.
- A select field's options are under it in the type's definition. Click one to
  rename it, × to remove it, **Add option** for more, and right-click for its
  colour and order. Renaming one that notes use asks whether to change them
  too, keeping each file in `grove/bak` first. A removed option stays in the
  notes that have it, in grey.
- Each tag has a colour, taken from its name until you choose one from the
  **Colour** menu (in the sidebar, or the tag page's options). A tag can
  also have an icon from the Reicon outline set: a `supertag-icon::` line on
  the tag's page, kept out of sight and set with `twig tag-icon`.
- Pages written before pages could carry tags often start with a block that
  repeats the title with the tag. **Settings › Library › Page tags**
  previews moving those tags and fields onto their pages, then converts
  them, keeping each file in `grove/bak` first. Only the exact shape is
  converted; the preview says why any other page stays as it is.

![A supertag page with its fields and a live query](docs/screenshots/supertag.png)

### Pages and navigation

- `⌘K` searches page names, block text and field values (a field shows as
  “Season: Spring 2027”), and the commands: type a
  command's name to run it. It finds every word you type, in any order, and
  puts what has them just as typed first, and says how many blocks there are:
  the last line of a long list shows more of them. An empty search lists recent pages,
  and a page that does not exist yet can be made from it.
- Every command is in `⌘K` and, with its key, in **Settings › Shortcuts**.
  The menu bar lists them too, each with the key it has now, and greys those
  that can't be used where you are.
- Rest the pointer on an icon to see what it does and its key, or on a name
  that is cut off to read all of it.
- Search results look as they do in the outline, tags, links and code
  included, and a long line starts near the words you looked for.
- The window opens where you left it, on the same display if it is there.
- The left sidebar lists Journals, your Favorites, All pages (which can be
  filtered to untagged pages), then your tags. `⌘\` (or `t l`) hides it.
- **⇧-click** a link or a bullet to open it in the right sidebar, beside the
  page. It is drawn and edited exactly like the page. **Open page in the
  right sidebar**, in the File menu and `⌘K`, does it for the page shown.
- Each page's **More** menu: Add tag to page, Configure supertag, Add to favorites, Rename
  (every link to the page is rewritten), Copy page as Markdown, Open in
  sidebar, Delete page, Keyboard shortcuts and Settings.
- Right-click a page in the left sidebar for Open, Open in sidebar,
  favorites, Rename, Add tag, Copy page as Markdown and Delete page (which
  asks first).

![Search across pages and blocks](docs/screenshots/search.png)

![A page open in the right sidebar](docs/screenshots/sidebar.png)

### Writing

- **Find in page** (`⌘F`) and **Find and replace** (`⌥⌘F`) search the page
  shown, or the journal's days, without regard to case. Turn on `.*` for a
  regular expression; `${1}` in the replacement is its first group. Enter
  and ⇧Enter step through the matches; Escape opens the one chosen. Replace
  all is one undo step and rewrites only the blocks it changed.
- **Focus mode** (`⇧⌘\`) hides everything but the note; Escape leaves it.
- While you write a block, the rest of the note dims and the block stays at
  full strength. **Block focus** (`⇧⌘P`) turns that off and on.
- **Typewriter mode** (`⇧⌘T`) keeps the block you are writing in the middle
  of the window.
- **Text size**: `⌘=`, `⌘−` and `⌘0`, or ⌘ with the scroll wheel.

![Find and replace in a page](docs/screenshots/find.png)

### Settings and looks

Open Settings (⌘,) to customize Twig.

- **Appearance**: System switches between light and dark with your device,
  or keep one mode. Choose the notes' font (Podkova, unless you pick
  the system font or another), the interface's (the same as the notes', unless
  you pick one) and the text size, and turn animations on or off.
- Open on launch: today's journal or the page you had open.
- **Show due tasks on Today** (General): the carried-task list.
- **Show habits on Today** (General): today's habits over today's notes.
- **Show link brackets**: turn it off and `[[Page]]` shows as just Page,
  underlined, still a link; the block you are editing shows the
  brackets as typed. The files keep them either way.
- **Shortcuts** (`⌘/`) lists every command by group, with a search. Click
  a key to record a new one; Delete clears it; a key another command had
  moves, and Settings says so, with Undo; Restore default shortcuts puts them all back. The
  menu bar, the search palette and the keys all read the same command
  table, so they always agree.
- The notes folder (with Show in Finder), changed at any time. Settings
  live in your user config folder (`Grove/settings.json`); everything else
  is in your Markdown. A settings file that cannot be read is reported
  and kept aside, never silently replaced.
- In-app updates: Twig checks GitHub for a newer release twice a day
  (you can turn this off in General; nothing about you or your notes
  is sent), and installs one only when you click it, after
  checking its checksum.

![Settings › Appearance](docs/screenshots/settings.png)

![Settings › Shortcuts](docs/screenshots/settings-shortcuts.png)

![Dark theme](docs/screenshots/page-dark.png)

## Your files

A graph is a folder of Markdown files:

```
<graph>/journals/2026_12_04.md      the page "Dec 4th, 2026"
<graph>/pages/Garden plan.md        the page "Garden plan"
<graph>/pages/books___Dune.md       the page "books/Dune" ("/" is "___")
<graph>/grove/config.json           the journal title format and favorites
<graph>/grove/bak/                  pages as they were before Twig wrote over them
<graph>/grove/.recycle/             deleted pages
```

- A graph that has a `logseq/` folder from an older Twig (or from
  Logseq) has its `logseq/bak`, `logseq/.recycle` and the journal title
  format and favorites of `logseq/config.edn` copied to `grove/` the
  first time Twig opens it (the settings once, where `grove/config.json`
  has none; it then records `"carriedFromLogseq": true`). Nothing is overwritten: a file that differs
  from one already in `grove/` moves beside it as `name.1.md`; what can't
  move stays where it was, and Twig says so. Every other file in
  `logseq/` stays; the folder goes only if it is left empty, and a
  `logseq` link is never removed.

- A block is a line starting `- `; a child is one tab deeper (two-space
  indentation is read too). Properties are `key:: value` lines;
  `collapsed:: true` folds a block and `id:: <uuid>` names it for
  `((uuid))`.
- **A file you did not edit is never rewritten.** Reading and writing a file
  gives back the same bytes, whatever it holds: blank lines, Windows line
  endings, `*` bullets, front matter, odd indentation, a byte order mark.
  Editing one block changes that block's lines and nothing else.
- Saves happen in the background a moment after you stop typing, and each
  write is atomic (a temporary file, then a rename). A save that fails is
  retried, and the error shows until it succeeds.
- On an exFAT or FAT32 drive a save can't be one step: the old file is moved
  aside, then the new one moved in. If Twig crashes or the drive is unplugged
  in between, the page can be missing or empty, with its old text in
  Settings › Trash. A sync app may carry that empty page to your other
  machines, so check Trash first and eject the drive before unplugging it.
  Twig keeps the version before each page's last save in
  `grove/.recycle/replaced` until the page is deleted or renamed.
- On those drives a change another program makes in the very instant of a
  save can be lost, and one that keeps both a page's length and its file time
  is not noticed.
- Files changed by another app while Twig is open are reloaded. If a page
  you are editing changed on disk too, the other version is kept in
  `grove/bak/` before Twig writes yours.
- A new folder gets `pages/`, `journals/` and a short **Getting started**
  page.

The folder [docs/demo](docs/demo) is the small graph the screenshots show.
Point Twig at a copy of it to try things out.

## Install a release

Download the latest `twig-…-arm64.dmg` from
[Releases](https://github.com/suhasdarsi/grove/releases) (Macs with Apple
silicon), open it and drag Twig to Applications. The `grove-…` image beside it
holds the same app: installed copies under the old name update from it.

The app is not signed with an Apple developer certificate, so macOS blocks
the first launch. Either open System Settings, Privacy & Security, and click
"Open Anyway" after the first attempt, or run:

```sh
xattr -dr com.apple.quarantine /Applications/Twig.app
```

It runs on macOS 13 or later. A copy installed under the old name, from 0.30.0
on, updates to Twig from inside the app. Its file stays `Grove.app`, and Finder
and the Dock call it Twig.

## Build and run

You need [Blood](https://github.com/anomalyco/blood) 0.0.21 on your `PATH`,
Python 3 and the Xcode command line tools.

```sh
git clone https://github.com/suhasdarsi/grove
cd grove
blood run grove.app.main --release           # opens the app
python3 packaging/package.py                 # build/Twig.app and the .dmg
```

Twig starts in `~/Documents/Grove`. `GROVE_GRAPH=<folder>` overrides the saved
location. `grove.app.main --shot picture.png` draws the window into a picture
without opening one.

### iPhone and iPad

There is no iPhone or iPad build at present.

## Keyboard

| Keys | Action |
| --- | --- |
| ⌘K | Search pages and blocks |
| ⌘[ / ⌘] | Back / forward |
| ⌘\ or `t l` | Show or hide the sidebar |
| ⌘, | Settings |
| ⌘/ | Keyboard shortcuts |
| ⌘N | New page |
| ⌘F / ⌥⌘F | Find / find and replace in the page |
| ⇧⌘\ | Focus mode |
| ⇧⌘T / ⇧⌘P | Typewriter mode / block focus |
| ⌘= / ⌘− / ⌘0 | Bigger / smaller / actual text size |
| ⌃⌘D | Toggle dark mode |
| ⌘B / ⌘I / ⇧⌘X / ⌘E / ⇧⌘H | Bold / italic / strikethrough / code / highlight |
| ⌘L | Link the selection as a page |
| ⌥⌘0 – ⌥⌘3 | Turn into text, heading 1–3 |
| `g j` | Journals |
| `g t` | Open tasks |
| `g p` / `g n` | The day before / after |
| Enter | New block |
| Tab / ⇧Tab | Next / previous control; indent / outdent while writing |
| ⌃Tab / ⌃⇧Tab | Next / previous control, also while writing |
| F6 / ⇧F6 | Next / previous area |
| ↑ ↓ ← → | Within a list, a table or the blocks; ← and → also fold and unfold |
| Enter / Space | Use what has the focus; Space ticks a task |
| ⌃Enter or ⇧F10 | Menu of what has the focus |
| ⌘Enter | Cycle TODO, DOING, DONE |
| ⌘. / ⌥⌘, | Zoom in / out |
| ⌘↑ / ⌘↓ | Collapse / expand |
| ⌘O | Open the link at the caret |
| ⌘Z / ⇧⌘Z | Undo / redo |
| Esc | Choose the block |
| ↑ / ↓, ⇧↑ / ⇧↓ | Choose the block above or below, choose more |
| ⌥⇧↑ / ⌥⇧↓ | Move chosen blocks up / down |
| ⌘C / ⌘X / ⌘V | Copy, cut, paste chosen blocks as Markdown |
| ⇧⌘V | Paste everything into one block |
| Delete | Delete chosen blocks |

Every key can be changed in **Settings › Shortcuts** (`⌘/`).

## Command line and agents

`twig` is a small tool over the same engine, printing JSON. **Settings ›
Agent** installs it as `~/.local/bin/twig`, a script that runs the app's
own binary, and installs a skill that teaches Claude Code to use it. Then
ask Claude Code things like "add a TODO to today's journal to call Sam" or
"tidy up my Garden plan page". For any other agent, paste: Run `twig help`
and follow it. Everything stays on your Mac.

`twig help` prints the guide the skill holds. To build the tool from source:
`blood build grove.cli.main --release -o twig`. It is also what the black-box
checks in `verify/` drive; [SPEC.md](SPEC.md) has the full contract.

![Settings › Agent](docs/screenshots/settings-agent.png)

```sh
blood build grove.cli.main --release -o twig
./twig pages ~/Notes                 # every page, with its file
./twig search ~/Notes "apple"        # matching pages and blocks
./twig backlinks ~/Notes "Garden plan"
./twig rename ~/Notes "Sam" "Sam Rivers"   # renames and rewrites every link
```

| Command | Prints |
| --- | --- |
| `twig parse <file>` | the file's blocks |
| `twig format <file>` | the file written back (the same bytes for any file) |
| `twig apply <file> <ops.json>` | the file after outline operations; the file is not changed |
| `twig journal <YYYY-MM-DD>` | a day's page name and file |
| `twig pages <graph>` | every page, journal or not, with its file |
| `twig backlinks <graph> <page>` | blocks that link the page |
| `twig unlinked <graph> <page>` | blocks that name it without a link |
| `twig resolve <graph> <uuid>` | the block with that id |
| `twig search <graph> <query>` | matching pages and blocks |
| `twig rename <graph> <old> <new>` | renames the page's file and rewrites every reference; refuses if the new name is taken |
| `twig stats <graph>` | counts of pages, blocks and links |
| `twig where [--plain]` | the graph folder Twig opens |
| `twig read <graph> <page>` | the page's Markdown |
| `twig write <graph> <page> [file\|-]` | replaces the page with a file or standard input, making it if new |
| `twig append <graph> <page> <text>` | adds one block at the end of the page, making it if new |
| `twig delete <graph> <page>` | moves the page's file to `grove/.recycle` |
| `twig help` | how to use all this, written for an agent |

A `<page>` of `today` or `YYYY-MM-DD` names that day's journal.

Several programs may write at once, and alongside the open app: each waits its
turn, and one that reports success has saved. `read --json` gives a page's
version and `write --if-version` refuses if it changed since.

### Shared memory

The agents on your Mac can keep one memory between them: a Twig folder of its
own (`~/Documents/Twig Memory`), apart from your notes. **Settings › Agent ›
Shared memory** shows exactly what it would add to Claude Code's and Codex's
instructions, and **Connect** adds it; **Remove** takes it out again.

```sh
twig remember decision "Seat price" "We charge per seat." --project harbor
twig recall seat charge              # words in any order
twig memory check                    # duplicates, clashes, stale and lost pages
twig memory import ~/Notes           # Markdown with front matter; a report until --apply
twig memory import ~/Notes --untyped resource   # notes with no type too
```

One page to a thing, each fact with its date and where it came from, replaced
facts kept and marked. Read and correct it in Twig: choose the folder in
Settings › Library. What looks like a password or key is refused, but that is
a net, not a guarantee. Recall matches words, not meaning.

## Limits

- Built and tested on macOS with Apple silicon only.
- Twig gives VoiceOver names, values and the caret, but this has not yet been
  tried with VoiceOver itself.
- Pictures are drawn in notes up to 64 megapixels and 50 MB; SVG and pictures on
  the web are not. Other attachments show as their Markdown text and are not
  opened.
- Live queries are `#tag | Field = value` only; Logseq's `{{query}}` and
  advanced queries are kept in the file but not run. Whiteboards, PDFs,
  flashcards and plugins are not supported.
- Twig keeps the whole graph in memory. A 100,000-block graph holds about
  116 MB in the measurements below.

## Speed

Twig / its last Go version (0.31.2), measured headless and in turn on an Apple
M4 (median of 7 runs):

| | 1,000 blocks | 10,000 blocks | 100,000 blocks |
| --- | --- | --- | --- |
| Launch, to the first frame | 31 / 26 ms | 39 / 33 ms | 93 / 96 ms |
| Launch without the renderer | 12 / 25 ms | 18 / 32 ms | 72 / 94 ms |
| Open a page, with its first frame | 6.1 / 8.9 ms | 8.9 / 12 ms | 32 / 37 ms |
| A keystroke, with its frame drawn | 1.9 / 1.0 ms | 1.9 / 1.0 ms | 1.9 / 1.0 ms |
| Processor time of a keystroke and its frame | 0.2 / 1.0 ms | 0.2 / 1.1 ms | 0.4 / 1.3 ms |
| A save: how long the window waits | 4.7 / 0.1 ms | 5.8 / 1.7 ms | 18 / 19 ms |
| A save, until it is on the disk | 4.7 / 4.1 ms | 5.8 / 4.8 ms | 18 / 19 ms |
| The keystroke after a save | 3.3 / 1.0 ms | 3.2 / 2.1 ms | 4.4 / 12 ms |
| Undo a word | 3.5 / 1.4 ms | 4.7 / 3.7 ms | 5.3 / 31 ms |
| Undo a letter typed onto a tag | 2.8 / 13 ms | 6.2 / 15 ms | 39 / 40 ms |
| Memory | 38 / 31 MB | 49 / 40 MB | 58 / 133 MB |

Launch and memory are for a folder of pages of 50 blocks; the rest is on one
page of that many. Twig draws on the GPU and, with no window, waits for each
picture to be finished; Go drew on the processor only what had changed. That
wait is most of a keystroke here, and starting the GPU is much of a launch.
Twig saves on the window's thread, so the window waits for the disk; Go did not.

About 21 MB of Twig's memory on a small folder is the graphics system's.

`python3 tests/against_go.py` measures this again (it needs `go`, and nothing
else busy) and says what each figure includes. `python3 tests/typing_time.py`
fails if typing on a long page becomes slow.

## How the code is laid out

```
core/        the outline engine: parse, serialize, operations, graph index,
             search, undo. No UI imports.
cli/         the command-line tool over core, printing JSON.
app/         the user interface, its fonts and icons.
packaging/   the script that builds Twig.app and the disk image.
tests/       checks of the command line against recorded answers, the FAT
             drives, typing speed and the updater.
verify/      black-box checks of the core through the command-line tool.
reicon/      the icons a tag can have.
gen.py       writes the Blood sources that hold files (guide, icons, the
             first page).
docs/        user docs, the demo graph and the screenshots.
SPEC.md      what Twig must do.  DESIGN.md  how it must look.
```

The screenshots were rendered without a window from `docs/demo`. They show the
window's content only: the macOS traffic lights and window shadow are not
drawn.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## Credits and licences

Twig is released under the [MIT licence](LICENSE).

- [Blood](https://github.com/anomalyco/blood), its standard library and UI, MIT.
  Their notices ship inside the app.
- [Podkova](https://github.com/cyrealtype/Podkova), for notes and the
  interface, and [Paper Mono](https://github.com/paper-design/paper-mono), for
  code: SIL Open Font License (`app/fonts/`). Twig's Podkova has a slant made
  for it and no kerning; `packaging/podkova.py` makes it.
- [Reicon](https://reicon.dev/) icons, [MIT licence](app/icons/LICENSE).
  See the [icon mapping and upstream credits](app/icons/README.md).
- Tags' icons: the whole [Reicon outline set](https://reicon.dev/icons?weight=outline),
  [MIT licence](reicon/LICENSE); see [reicon/README.md](reicon/README.md).
- Behaviour follows [Logseq](https://github.com/logseq/logseq); the look is
  inspired by [Quiet](https://github.com/s1dashu/quiet-md). Twig shares no
  code with either and is not affiliated with them.

# Twig

A fast, beautiful outliner for the desktop. Called Grove until 0.34.0; Blood workspace `grove`.

- **What it does:** what Logseq does at its core: an outline of blocks on every
  page, `[[links]]` between pages with backlinks, and a daily note.
- **Built with:** [Blood](https://github.com/anomalyco/blood) 0.0.21 and its
  native UI (package `ui`, drawn on the GPU). No Rust, no webview, no
  JavaScript.
- **Looks like:** [Quiet](https://github.com/s1dashu/quiet-md): calm, flat,
  typographic. See `DESIGN.md` (arrives from Lens before the UI milestone).
- **Behaves like:** Logseq. Where this file is silent or unclear, the answer
  is what https://app.logseq.com does, or what the Logseq source says
  (github.com/logseq/logseq, `deps/outliner`, `deps/graph-parser`). Say which
  you checked.

## Roles

- **Dev** builds it.
- **Orbit** (engineering manager) owns this file, `verify/`, reviews every
  milestone, and decides.
- **Lens** owns the design direction and reviews screenshots.

Nobody but Orbit edits `verify/` or this file. If an expectation looks wrong,
raise it with evidence; do not work around it and do not special-case a check.

## Storage: a Logseq file graph

A graph is a folder a person can also open in Logseq, and the reverse:

```
<graph>/journals/2026_11_29.md      the page "Nov 29th, 2026"
<graph>/pages/Project Alpha.md      the page "Project Alpha"
<graph>/pages/books___Dune.md       the page "books/Dune" (namespace: "/" is "___")
```

- A block is a line starting `- `; a child is one tab deeper. Further lines of
  a block are indented by the block's tabs plus two spaces. Read two-space
  indentation too.
- Properties are `key:: value` lines of a block, after its first line.
  `collapsed:: true` folds a block; `id:: <uuid>` names it for `((uuid))`.
- Lines before the first bullet (page properties, usually) are the page's
  first block, the "pre-block" (`"pre": true`, index 0).
- **Supertags** (added 2026-12-05, owner request; the one way to classify).
  A supertag is a tag whose page holds a block marked
  `supertag-template:: true`, with one `Name: default` child per field.
  A field has a type, declared by child lines under its line:
  `- type: text|number|choice|multi-select|date|checkbox|url|email|reference`
  (none, or an unknown one, is text), for a choice or multi-select
  `- options: A, B, C` (comma separated, so an option holds no comma), and
  for a reference `- from: <Type>` (see Tags as objects). Declaring a type
  rewrites no note. A choice is
  read without regard to case and written as its option is spelled; a
  checkbox is `Yes` or `No` (`true`/`false` read too); a date is a day
  however written (`2026-12-05` or a link to that day's journal). A value
  that does not fit is kept and shown as written, marked, never changed
  on its own.
  A page carries its tags in its header, before the first bullet: a first
  line of only tags (`#[[Blog Post]] #idea`), then one `Name: value` line
  per field, then a blank line. A block carries a tag in its text and its
  fields as `Name: value` children. A `Name: value` line is a field only
  where a tag on that page or block defines the name; anywhere else it is
  text. The header ends at its first line that is neither a tag line nor
  such a field. `id`, `collapsed` and the template marker are bookkeeping:
  never shown as fields, never settable. Older `key:: value` page
  properties still read, as fields of the same name. Adding a tag that
  defines a field X makes an existing header line `X: …` that field. A page
  or block can carry several types (see Tags as objects).
- A page reference is `[[Name]]`, `#name` or `#[[two words]]`, also in a
  property's value; never inside `` `code` `` or a fenced block. Page names
  compare without regard to case; the name shown is the file's, or for a page
  with no file, how it was first written.
- A task begins with `TODO`, `DOING` or `DONE` (also read `LATER`, `NOW`,
  `WAITING`, `CANCELED`), then an optional priority `[#A]`.
- **A file that was not edited is never rewritten, and parse then serialize
  returns it byte for byte, whatever the file holds:** blank lines, Windows
  line endings, `*` bullets, headings and prose outside the outline, front
  matter, odd indentation, a byte order mark, bytes that are not UTF-8.
  Text the parser does not understand is kept as it is and stays attached to
  the block it follows (or to the pre-block); it is never dropped and never
  reformatted. Editing one block changes that block's lines and nothing else
  in the file, and keeps the file's line endings. A person's notes are the one thing this app must
  never damage. Writes are atomic (temp file, then rename), except where the
  drive cannot do it (FAT and exFAT drives, below). Files changed by another
  app while Twig is open are reloaded, not overwritten.

## Architecture

```
core/        the outline engine: parse, serialize, operations, graph index,
             search, undo. Imports no UI. `blood test grove.core`.
cli/         the CLI over core (contract below). verify/run.py drives it.
app/         the native UI. Views are functions of state; every edit goes
             through a core operation, never around it.
verify/      Orbit's checks.
```

The split is the point: every behavior that matters is testable without a
window, and the UI stays a thin, fast layer. Every structural operation is
undoable and is covered by a randomized test (apply random operations, assert
the tree stays valid and that undo restores the exact bytes).

## CLI contract (`cli/`)

JSON on standard output, exit status 0; on error a message on standard error
and a non-zero status. A block's address is its path of indexes from the top
(`[1,0]` is the first child of the second block), in the tree as it is when
the operation runs. Offsets count Unicode code points.

| Command | Prints |
| --- | --- |
| `twig parse <file>` | `{"blocks":[Block]}` |
| `twig format <file>` | the file serialized again |
| `twig apply <file> <ops.json>` | the file after the operations, in order; the file is not changed |
| `twig journal <YYYY-MM-DD>` | `{"name":"Nov 29th, 2026","file":"journals/2026_11_29.md"}` |
| `twig pages <graph>` | `[{"name","journal","date"?,"file"}]`, `file` null for a page with no file |
| `twig backlinks <graph> <page>` | `[{"page","path","content"}]`; a link in a block's field is reported as the field's own line |
| `twig unlinked <graph> <page>` | the same, for blocks that name the page in plain text |
| `twig resolve <graph> <uuid>` | `{"page","path","content"}` |
| `twig search <graph> <query> [--words] [--limit <n>]` | `{"pages":[name],"blocks":[{"page","path","content"}]}`; the query is a phrase, or with `--words` each of its words in any order, in a block's text and fields or a page's header fields; `--limit` bounds each list |
| `twig rename <graph> <old> <new>` | `{"page","renamed_to","backups":[path]}`; renames the file and rewrites every reference, in place, keeping a `grove/bak/…` copy of every file it rewrote; the page's favorite is renamed too. A rename that fails partway is undone (below) |
| `twig where [--plain]` | `{"graph":"/path/to/graph"}`; with `--plain`, the path alone. The graph is `GROVE_GRAPH`, else `"graph"` in the user's `Grove/settings.json`, else `~/Documents/Grove` |
| `twig read <graph> <page> [--json]` | the page file's bytes as they are (not JSON); an error if the page has no file. With `--json`, `{"page","file","version","text"}`: `version` names these bytes (16 hex digits of their SHA-256) |
| `twig write <graph> <page> [<file>\|-] [--if-version <v\|none>]` | `{"page","file","created"?,"backup"?,"version"?}`; with `--if-version` nothing is written unless the page is still that version (`none`: not there yet), and the new version is answered. It replaces the page with the file's bytes or standard input's, creating it if new. `backup` is the `grove/bak/…` copy of the version replaced, present only when the content changed; identical content writes nothing; if the backup fails nothing is written |
| `twig append <graph> <page> <text…>` | `{"page","file","created"?}`; adds one top-level block at the end, creating the page if new. No other byte of the file changes, except that it ends with a newline |
| `twig delete <graph> <page>` | `{"page","moved_to"}`; the file moves to `grove/.recycle/` |
| `twig tags <graph>` | `[{"name","fields":[{"name","value","type","options"?,"from"?}],"pages","blocks","icon"?,"color","clash"?}]`: every tag, its fields with their defaults, types, options and (for a reference) the type it takes, how many pages and blocks have it, the colour it shows in (stored or the default for its name) and, when two files read as its page, those files |
| `twig tagged <graph> <tag> [Field=value…]` | `[{"page","file","kind":"page"\|"block","text"?,"path"?,"fields":{name:value}}]`: what has the tag, narrowed by the filters; a filter matches only a field the tag defines, by value for its type (a choice whatever its case, a reference by the linked page's name or block's title). `fields` holds every field the tag defines, an unwritten one as `""` |
| `twig tag <graph> <page> <tag>` | `{"page","file","created"?,"backup"?,"became_fields"?}`; adds the tag to the page's header with the tag's fields and starter content. `became_fields` lists header lines that were text and are now fields |
| `twig untag <graph> <page> <tag>` | `{"page","file","backup"?}`; an error if the page does not have the tag. Field lines and starter content stay |
| `twig set <graph> <page> <field> <value>` | `{"page","file","backup"?}`; sets a field a tag of the page defines, or an older property the page has; refuses any other name, bookkeeping, and a value that does not fit the field's type, saying what it takes. For a reference field, the name of a page that has its type is written as `[[Page]]`; any other value is written as given |
| `twig tag-icon <graph> <tag> <icon\|none>` | `{"page","file","backup"?,"icon"}`; sets or clears the tag's icon, changing only its line. Refuses a name not in the bundled set, and a file another page owns; `none` on a tag with no page writes nothing. A tag named `today` or a date is the tag's page, not a journal |
| `twig tag-color <graph> <tag> <color\|none\|default>` | `{"page","file","backup"?,"color"}`; sets the tag's colour (`blue`, `teal`, `green`, `yellow`, `orange`, `red`, `pink`, `purple`), `none` for no colour, or `default` to remove the line and return to the colour chosen from its name. Changes only that line. A blank value is refused, here and in `tag-icon` |
| `twig tag-delete <graph> <tag> [--dry-run] [--remove-fields]` | `{"tag","dry_run","pages","blocks","fields","fields_kept","definition","recycled"?,"written":[…],"not_written":[…]}`; removes the tag from every page header and block the index counts as a use, and its definition (the tag's page goes to `grove/.recycle` only if it holds nothing else). Field lines stay as text unless `--remove-fields`, which removes only the line of a field no other tag there defines; Action Item's built-in `Due`, `Captured` and `Source` stay either way. A dry run makes the same checks and writes nothing. Prose inside the definition refuses the deletion |
| `twig rename-option <graph> <tag> <field> <old> <new>` | `{"written","not_written","rolled_back","changed_since","values","definition","default"}`; renames a choice's option in the notes, then the definition. If it stops part-way every note it wrote is put back and it fails (`not renamed`) |
| `twig recycled <graph>` | the deleted pages in `grove/.recycle` |
| `twig restore <graph> <recycled> [--as <page>]` | `{"page","restored"}`; restores to exactly the name the file carries, never over an existing page and never to a name the loader would not read; `--as` chooses another name |
| `twig favorites <graph> [add\|remove <page>]` | the favorites, after the change |
| `twig migrate-tags <graph>` | the plan, nothing written: `{"convert":[{"page","file","sha256","removed_block","tags","fields"}],"leave_alone":[{"page","file","block"?,"reason"}]}` |
| `twig migrate-tags <graph> --apply <plan.json\|->` | `{"applied":true,"converted":[…+"backup"],"skipped":[{…,"reason"}],"failed":[{"page","file","error","backup"?}],"untouched":[…]}`, and a non-zero status if a page failed |
| `twig help` | the agent guide as Markdown (not JSON) |
| `twig stats <graph>` | `{"pages","blocks","links"}` |

A `<page>` of `today` or `YYYY-MM-DD` always names that day's journal. So does
a day in the graph's title format or any format Settings offers, unless a page
has exactly that name. A date two formats read as different days names none. Any other
name resolves, without regard to case, to an existing page, or for a new
page to `pages/<name>.md` encoded as the app encodes it; a name can never
reach outside the graph. When Twig has the page open with unsaved typing,
the other program's changes go to the blocks they were made to, beside the
typing. Where both changed one block, both versions are on the page; a block
the other program removed stays. Whenever its change could not be applied as it
was made, its file is kept in `grove/bak`.

Twig's own files live in `<graph>/grove/` (added 2026-12-05, owner request;
no `logseq/` folder is made): `grove/bak/`, `grove/.recycle/` and
`grove/config.json` (`journalTitleFormat`, `favorites`; unknown keys kept).
An older graph's `logseq/bak` and `logseq/.recycle` move there once, never
replacing a file (a clash moves in as `name.1.md`), and the format and
favorites in `logseq/config.edn` are copied once (`carriedFromLogseq`).
Other files in `logseq/` are left; it is removed only when empty and not a
link.

**FAT and exFAT drives** (added 2026-12-26). These have no atomic swap, no
exclusive rename and no hard link, and FAT32 dates a file only to 2 seconds.

- A new name is claimed as an empty file before anything is moved onto it, so
  nothing is ever written over another program's file.
- A save moves the old file into Trash (`grove/.recycle`), moves the new one
  in, checks that what was moved out is what Twig read (else puts it back),
  then keeps it as `grove/.recycle/replaced/<name>`. That is the version
  before the page's last save, one per page, not listed in Trash; deleting or
  renaming the page removes it.
- While the two moves are made, a note in `grove/saving/` names both files.
  After a stop between them, the next writer (or reader) in the folder puts
  the old text back before it does anything else; that save was never
  reported. A stop just before or after can leave an extra Trash entry, empty
  or of the old text.
- Where `pages/` or `journals/` is on another drive than Trash, the old text
  is first copied into Trash, and the file is moved aside beside the page.
- `grove/config.json` is moved to `grove/config.json.held` instead. Twig
  reads it from there while the config is missing or empty, and puts it back
  at the next launch or change. One left beside a whole config is moved to
  `config.json.<n>.old`, never deleted.
- On macOS these drives give accented names back decomposed. Twig composes
  them (NFC), so links match, and because exFAT won't delete and FAT32 won't
  move a file by the decomposed name.
- A change stamp there also sums the file's bytes.
- Not covered: a write by another program between the last check and the
  rename, or one that keeps both a file's length and its time.

A live query is `#tag | Field = value…`, then optionally `| sort Field
[asc|desc]` and `| group Field`. Sorting follows the field's type (choices
in option order; values that do not fit after those that do; empty last).
Changing a query's sort or group rewrites only that block's text; the tag's
own results table keeps its view in Twig's settings (`tagViews`), never in
the notes.

A tag's icon (added 2026-12-05, owner request) is one hidden line on the
tag page's definition, `supertag-icon:: <name>`, a name from the bundled
Reicon outline set (`reicon/`, MIT). It and `supertag-template::` are never
shown as fields or text and their values are never read as tags or links;
every other property's value is. Setting or clearing it changes only that
line (all duplicates on clear, one left on set), and makes a minimal tag
page when there is none. The app draws the icon and never changes it: it
is set by `twig tag-icon` or by hand. An unknown name shows `#`.

A tag's colour (added 2026-12-05, owner request) is a second hidden line
beside the icon, `supertag-color:: <name>`: one of `blue`, `teal`, `green`,
`yellow`, `orange`, `red`, `pink`, `purple`, or `none`. With no line the
tag takes one of the eight from its name (FNV-1a of the lowercased, trimmed
name, in that order), so it is the same on every machine and in the CLI.
An unknown value is kept as written and shows the default. The line follows
the icon line's rules: never a field, text, tag or link, and only its own
line changes, so setting a colour leaves the icon line as it is (even a
name no longer in the set), and the reverse. The app sets it from a tag's
Colour menu (the sidebar's tag menu, the tag table's menu, the icon in the
definition pane), as one undo step that moves nothing on screen; choosing
the name's own colour takes the line off. The bundled icon set is a curated
159 names (`reicon/icons.txt`).

## Tags as objects (added 2026-12-24, owner request)

The way Tana's outliner does it, in the same Markdown: no new syntax. A
*type* is a tag with a definition. Viewing or opening a page never writes,
and an edit writes only the lines it concerns.

- **Several types.** A page or block can have several, and any can be
  removed. A field two of them define is one field, one line. Removing a
  page's type keeps every field line: those another tag defines stay fields
  (moved above the others if need be), the rest stay as text, and adding the
  type again picks them up, values and all. On a block, removing a type is
  taking its tag out of the text: no line moves.
- **Tagging writes the fields.** Typing or picking a tag on a block writes a
  line for each of its fields, with the default, among the block's field
  lines, in one undo step with the tag. "+ Add type", "Add tag" and
  `twig tag` write them in the page's header. New on a type's table makes a
  page with the tag, its fields and its starter content; New on a tag with
  no definition adds a block to today. The app gives no type to a journal or
  to a page that holds a definition.
- **Empty fields.** A defined field with no line (added to the type later,
  or deleted) shows as an empty row. It is not in the file or in copied
  text. Filling it writes that one line, after the block's other field
  lines, or first among its children when it has none. A live query has
  none. On a page, empty fields fold under the filled ones into one "N
  empty fields" row; a tag's table leaves out a column empty in every row,
  with the same button in its toolbar. Checkboxes are always drawn. Neither
  changes the file.
- **Starter content.** A definition's children that are not `Name: value`
  lines are copied under the block, or onto the page, when the app or
  `twig tag` adds the type; `write` and `append` add nothing. Copies carry
  no `id::`. A starter block is not copied where an existing sibling already
  holds all of it (its text, properties other than `id` and `collapsed`, and
  children), whatever else has been written under it. Removing the type
  leaves the copies.
- **A tagged block is an ordinary block:** it opens, folds and zooms, with
  its fields as rows. Folding one that has only empty rows writes
  `collapsed:: true`. Enter at the end of a childless block that tagging has
  just filled makes the next block, not a child.
- **A field that takes one type** (added 2026-12-24, owner request):
  `type: reference` (or `ref`) with `from: <Type>`, the type written plain,
  as `#Type` or as `[[Type]]`. Its values are ordinary `[[Page]]` and
  `((uuid))` links. The limit only guides: nothing is refused, rewritten or
  hidden. Without `from`, or while that type has no definition, the field
  is text.
  - Its editor lists the type's pages and tagged blocks as it opens; on a
    block's own line the list opens once something is typed. A new one can
    be made from the typed name, as New makes it, and is never chosen for
    you. Nothing is chosen either when the editor opens, or while plain
    text is edited in it, so Enter keeps what is written.
  - A pick writes `[[Page]]`, or `((uuid))` giving the block its `id::`. It
    replaces only what was being typed; other links in the value stay.
    Undo restores the field; a new page or an `id::` stays.
  - With `[[`, `((` or `@` open and nothing of the type matching, the usual
    list opens; `/` and `#` on a block's line always do.
  - Sort, group, filter and live queries read a link as the page's name or
    the block's title; a value holding several links matches any of them.
  - Renaming the type rewrites `from:` in definitions. Deleting it changes
    no definition.
  - A removed relation field that names its type (`type: relation` with
    `relation-tag: <Type>`) reads as this field, its lines unchanged until
    the type is renamed. A relation naming no type, and a rollup, are text.
- **`>`** typed first in an empty child of a block with a type lists the
  types' fields. Picking one makes the child that field's line, or goes to
  the line already there. A new name is also added to the first type's
  definition, in the same undo step. A space after the `>`, or Escape,
  leaves a quote.
- **`[[`, `((` and `@`** complete in blocks and in field editors. `@` opens
  only at the start of a line or after a space or tab, lists pages and
  tagged blocks, and writes `[[Page]]` or `((uuid))`, giving the block an
  `id::` if it has none. In a field editor what is typed replaces the
  selection; only `[[` and `((` are closed.
- **Links in a field value or a table or query cell** open on a click; a
  click anywhere else in it edits.
- **Linked references** count a page's header fields and the text before its
  first bullet, and a block's fields (shown as the block that has the
  field). A zoomed block with an `id::` lists what refers to `((uuid))`,
  from its own page too.
- **A page that holds a type's definition and nothing else** opens, from a
  link or ⌘K, as the type's table. Shift-click, the sidebar and All pages
  open the page. The table's menu renames the tag; the definition pane opens
  the starter content.

## Carried tasks (2026-12-24; replaces the built-in Action Item tag)

- Today shows the open tasks (`TODO`, `DOING`, `NOW`, `LATER`, `WAITING`)
  of other pages whose `Due:` is that day or earlier, or that were captured
  that day (`Captured:`, else the journal day they are written on). `Due`
  takes `2026-12-05` or a link to a day's journal; older `due::` and
  `captured::` properties count too.
- They show under an "Action Item" heading, or under the day's own
  `[[Action Item]]` block, by priority and then due day. It is a view:
  nothing is written to today's file. A checkbox or an edit changes the task
  on its own page, with undo.
- Settings › General › Show due tasks on Today turns it off.
- `#Action Item` is no longer a built-in tag. Its `Due`, `Captured` and
  `Source` lines still read as fields; Twig writes none of them into a new
  use.

## Habits (added 2027-01-02, owner request)

A habit is an ordinary page with the tag `#Habit` and a `Repeat:` line:

    #Habit
    Repeat: every Mon, Wed, Fri

    - Shoes by the door the night before.
    - History
    	- 2027-01: 1
    	- 2026-12: 2, 4, 7, 9, 11, 14-16
    	- Paused 2026-12-22 to 2026-12-29
    	- Until 2026-11-30: every day

- **No streak is written.** The run, the longest and the total are worked
  out from the days. `Paused:` and `Retired:` in the header hold the day they
  began; under History, `Paused A to B` is a pause that is over, `Rest A` one
  day off, and `Until A: every day` how often it was up to that day.
- **The run is the number of days done, and only a planned day missed ends
  it.** Today never ends it, and nothing is missed before the first day done.
  A day done on no plan counts. A pause, a rest day and retiring keep it.
- **A number of times a week** is judged by the week, Sunday to Saturday, once
  its Saturday is over, and only if the week is whole: one plan, no day off,
  not before the first day done.
- **Repeats**: `every day`, `every weekday`, `every Mon, Thu`, `every week` and
  `once` to `7 times a week`. `core/repeat.blood` is the one reader, for tasks
  and habits. A number of times a week has no next day, so a task cannot use
  it; a habit cannot use `every 3 days`, `every month` or `every year`.
- **A tick changes its month's line and no other**, and taking it off leaves
  the file as it was (an empty History goes). What Twig cannot read in History is kept and named on
  the habit's page. A `Repeat:` it cannot read plans nothing and ends nothing.
- **Changing how often** in Twig counts from today and writes the `Until` line,
  `no plan` where the old `Repeat:` could not be read.
- **Merging**: a month's line changed here and in another program is merged
  day by day against the version last read: a day added by either is added, a
  day taken off by one is taken off. Notes and properties under a month are
  merged as on any page. A page that comes back with nothing under History (cut short, or
  emptied) takes off no more than a last day.
- **Habits**, in the sidebar, lists today's, those not planned today, then
  paused and retired. "I did it yesterday" shows only where that day makes the
  run whole. Opening it, or a habit's page, writes nothing.
- `#Habit` is an ordinary type with the fields Repeat, Paused and Retired,
  written with the first habit; a type of that name keeps what it has and
  gains what it lacks. Deleting or renaming the type empties the list and
  loses no days.
- **Today** shows today's habits over the day's notes. It is a view: nothing
  is written to the journal. Settings › General › Show habits on Today turns
  it off.
- Left out: a reminder from macOS, counting (8 glasses), and the `twig` command.

File names and page names (2026-12-05): `core.PageName` reads a page's
name from its file name and `core.FileName` writes it, each the other's
inverse, used by the app and the CLI alike. `/` is `___`; `%XX` in a file
name is decoded; in a new file name a literal `%XX` is written `%25XX` and
a run of three or more `_`, or one beside a `/`, is written `%5F`. When
two files read as the same page (`A B.md` and `A%20B.md`) every command
that writes to it, or that reads its fields to check a write (`set`,
`tag`, `untag`, `rename-option`, `migrate-tags`, `tag-delete
--remove-fields`), refuses and names both; `read` of that name refuses the
same way; graph-wide reads go on and say so (`clash`). A name no page has
finds an existing file whose literal stem is that name (a 0.16.0 file
`Release%20Notes.md` asked for as `Release%20Notes`), so no second file
is made.

Saving and outside changes (2026-12-05): a page with a save queued,
running or failed counts as unsaved. A scan never drops such a page when
its file is missing, and never takes an outside version of its file as
read without first keeping it in `grove/bak`. Comparing with the
disk, deciding and accepting are one step under the page's lock: once
saves and scans settle, the text shown is the file, or the page is
unsaved. Outside bytes equal to the pending save are not a conflict. Known limit: a save that
never returns (a hung disk) keeps the page pending and can hold the
window and quitting; nothing times it out.

Added 2026-12-05 (owner request: fix the known limits; delete a tag):

- An edited block rewrites only the lines whose content changed; its other
  lines keep their bytes and their place (endings, indentation, a
  `key:: value` line in the middle of the text). What is written must
  parse back to the outline held; if the kept-lines form does not, the
  block is written in full.
- The app's saver replaces a file only if it still holds what Twig last
  read or wrote; another version is kept in `grove/bak` first, and if it
  cannot be kept nothing is written.
- A page rename that fails partway undoes itself, in the app and the
  command, so it can be tried again. A rewritten file is put back only if
  it still holds what the rename wrote, and the new file is removed only
  if it is unchanged and every other file is back. What cannot be is named
  with how it stands, and both pages are kept. One exception: if the old
  page is already gone and another program's save of it cannot be put
  back, the rename stands, and the error says so and names the file
  holding that save. A crash or power cut during a rename is not undone.
- A reload gives the edited block the keys back only if it had them: a
  block left open under Search, Find or a menu stays open without them,
  so typing does not reach the note. A note zoomed into a block stays on
  the block at that place when its page's blocks are replaced (a reload,
  Undo in the sidebar).
- Before a bulk rewrite from the app (delete tag, option rename, tag
  conversion, page rename) every open editor is committed and edit mode
  ends; if a draft cannot be committed, or a title is being edited, the
  operation is refused. After an outside change the editor returns to its
  block only by `id::`, or at the same path with the same text and the
  same number of blocks before it.
- Only `supertag-template:: true` (the first such property) marks a
  definition, and nothing under one is a tag use, in the index, the
  counts, `tagged` and deletion alike. A page's own header tags always
  count.
- A journal name that two days share (a title format without day, month
  and year) is an error listing the dates; `today` and `YYYY-MM-DD` name a
  day in every command. An oddly named file in `journals/` is left out
  with a warning.
- A live query value may be quoted to hold a pipe: `Status = "A | B"`. A
  quote opens a value only as its first character.
- A second deletion of the same page goes to `grove/.recycle/N/<name>`.

Rules for the commands that write (`write`, `append`, `rename`, `tag`,
`untag`, `set`, `migrate-tags --apply`):

- The page as it was is kept in `grove/bak/<file without .md>/<time>.md`
  first; if that copy cannot be made, nothing is written. Unchanged content
  writes nothing and makes no copy.
- A file is replaced only if it still holds the bytes the command read.
- A page, or its backup folder, that resolves through a symbolic link to
  somewhere outside the graph is refused.
- `tag`, `untag` and `set` refuse an edit after which another header line
  would read differently (text becoming a property, a field becoming text),
  apart from the adoption `became_fields` reports and the removed tag's own
  fields becoming text. `tag` and `untag` may move `Name: value` lines,
  unchanged, to keep the fields together under the tag line. A new field
  line never goes directly on prose or a fence; it may go above a
  `Name: value` line no tag defines.
- `migrate-tags --apply` converts only pages the plan lists, only while the
  file's sha256 is the plan's, and only if the conversion made again from
  the file equals the plan's; anything else is `skipped`. It converts a
  page whose first block repeats the page's title (case and repeated spaces
  aside) and carries the tags; a page it cannot convert without changing
  what other lines mean is left alone, with the reason. It stops at the
  first failure and reports the rest as `untouched`. Running it again
  changes nothing.
- A command that takes flags (`where`, `migrate-tags`) refuses unknown
  flags and `--`.

`Block` is `{"content","properties":[[key,value]],"marker","priority",
"collapsed","id","pre"?,"page_refs","block_refs","children"}`. `content` is
what the person edits: the text with its marker, lines joined by `\n`, without
the property lines.

Operations: `indent`, `outdent`, `move_up`, `move_down`, `split` (`offset`),
`merge_prev`, `delete`, `toggle_collapse`, `cycle_todo`, `set_content`
(`content`). Their meaning, taken from Logseq:

- **indent** (Tab): the block, with its children, becomes the last child of
  the sibling above, which opens if it was collapsed. No sibling above: nothing.
- **outdent** (Shift+Tab): Logseq's default: the block moves to just after its
  parent, and the siblings that followed it become its children, after its own.
- **move_up / move_down** (Alt+Shift+Up/Down): past a sibling. At the edge of
  its parent, do as Logseq does (check it).
- **split** (Enter): at offset 0 of a block with text, an empty block appears
  above. Otherwise the text after the caret goes to a new block: the first
  child if the block has children showing, else the next sibling.
- **merge_prev** (Backspace at the start): the text joins the end of the
  block shown just above; the children stay in place under it.
- **cycle_todo** (Cmd+Enter): nothing, TODO, DOING, DONE, nothing.

`python3 verify/run.py` is the definition of done for the core.

## Milestones

Each ends with a report to Orbit: what was built, the verifier's output pasted
in full, what was not done, and anything in doubt. Commit at each milestone.

**M0. Proof.** A native window opens on this Mac and shows an editable
outline of three hard-coded blocks with a caret. A headless test types
into it. This proves the toolkit before anything is built on it; if the toolkit cannot
do in-place multi-line editing of many rows well, stop and report what it can do.

**M1. Core.** `core/` and `cli/` so that `verify/run.py` passes in full,
plus `blood test` with the randomized test and undo.

**M2. The outliner.** Open a graph folder (default `~/Documents/Grove`, made
on first run with a short welcome page). A page as an editable outline:
bullets, threads, collapse arrows, Enter, Tab, Shift+Tab, Backspace merge,
Alt+Shift+Up/Down, Cmd+Enter, arrows moving the caret across blocks, selection
of several blocks (Shift+arrows, drag), cut, copy, paste of outlines, undo and
redo, zoom into a block with a breadcrumb back. Inline rendering when a block
is not being edited: bold, italic, code, strikethrough, highlight, links, tags,
task checkboxes. Saved as you type (debounced), atomically where the drive can.

**M3. Links and daily notes.** The journal opens at launch and shows today
alone; other days open one at a time, by the arrows beside the date, `g p`
and `g n`, or the calendar. `[[` and `#` autocomplete pages;
clicking a link opens the page, creating it on first write. Linked references
and unlinked references under each page, grouped by page, editable in place.
`((` finds a block and embeds its reference. Rename a page and its links
follow. Sidebar: journals, favorites, all pages (with an All/Untagged filter)
and the tags. Cmd+K finds pages and blocks, lists recent pages when empty, and
makes a page from what was typed. Back and forward.

**M4. Polish.** Light and dark; the `/` menu; block and page properties shown
well; right sidebar (Shift+click opens a page beside this one); a 100,000
block graph opens in under a second and types at the display's frame rate;
settings; a packaged `.app`.

Later, not now: queries, templates, PDF, whiteboards, plugins, sync, the
graph view, flashcards.

## Quality bar

- Typing never waits on the disk or on the index.
- No data loss: see Storage. Test it.
- Every UI behavior of M2 and M3 has a headless test that drives keys
  and asserts on both what is shown and the file written.
- `blood check` clean; no dependency added without a reason in the
  commit message.

## Updates (added 2026-11-30, owner request)

The owner: "add update feature in the app itself, can't ask the user to keep
going to GitHub and install".

**Checking.** Twig asks GitHub for the latest release of
`suhasdarsi/grove` (`/releases/latest`) a few seconds after launch, at most
once every 12 hours (twice a day), soon after the Mac wakes if a check fell
due during sleep, and whenever "Check for updates" is pressed in Settings.
The request carries nothing about the user or their notes: no identifiers,
only a `Twig/<version>` user agent. A Settings switch, "Check for updates
automatically" (on by default), turns the background check off; the manual
button always works. A failed or offline check is silent in the background
and says "Couldn't check for updates" only when the user pressed the button; a
failed background check is tried again an hour later.
Pre-releases and drafts are ignored. Versions compare as numbers
(0.10.0 is newer than 0.9.0).

**Telling.** When a newer version exists, one quiet row appears at the
bottom of the sidebar, "Update to 0.3.0", and the same in Settings beside
the current version, with the release's notes a click away. Nothing pops
up, nothing interrupts typing, and nothing downloads until the user asks.

**Installing.** On click: save everything; download the release's
`twig-<version>-arm64.dmg` (else `grove-<version>-arm64.dmg`, the old name)
and its `checksums.txt` over HTTPS from GitHub only; refuse unless the dmg's
SHA-256 matches; mount it read-only; copy the new Twig.app (else Grove.app)
beside the running one on the same volume; swap them by
rename so that there is never a moment without a whole app at the path;
relaunch; remove the old copy and the download. Progress shows in the row
("Downloading… 42%", "Restart to update"). Any failure leaves the installed
app exactly as it was and says what went wrong in one line.

**When it can't.** If Twig is running from a read-only place (the dmg
itself, a translocated copy, a folder it cannot write to), the row opens
the release page in the browser instead and says to drag Twig to
Applications. Twig never asks for an administrator password.

**Never.** No update without the user's click. No download from any host
but GitHub's. No install of a version that is not newer. No touching the
graph folder. Tests never contact GitHub and never replace an app outside
a temporary folder: the release address is overridable (`GROVE_UPDATE_URL`)
and the tests serve a fake release locally.

## The name (added 2026-12-27, owner request)

The app is Twig; it was Grove. What shows the name says Twig: the app, its
menus, its texts, the command `twig` (`grove` is gone) and Claude Code's skill
`twig`. What holds a person's data keeps its old name: the notes folder's
`grove/`, the settings folder, `~/Documents/Grove`, the bundle identifier
`run.superalign.grove`, and the `GROVE_*` variables.

- **No file is renamed.** An updated install stays `Grove.app` on disk. The
  Info.plist names it Grove and `en.lproj` calls it Twig, so macOS shows Twig
  for `Grove.app` and for a new install's `Twig.app` alike. Renaming the file
  could leave a Dock pin on the old copy the update set aside.
- **Releases** hold `twig-<version>-arm64.dmg` (Twig.app) and
  `grove-<version>-arm64.dmg` (Grove.app, the same build, for installed
  Groves), with both in `checksums.txt`.
- **First launch.** A `~/.local/bin/grove` that is exactly the script Grove
  installed gives way to `~/.local/bin/twig`; a `grove` skill that is to the
  byte one Grove shipped gives way to the `twig` skill. Anything else is left,
  nothing of another's named `twig` is written over, and Settings › Agent says
  what was left and why.

## Keyboard and screen readers (added 2026-12-31)

Every control can be reached and used by key. Tab and Shift+Tab go to the next
and previous control, F6 and Shift+F6 to the next and previous area, the arrows
within a list, a table or the blocks. While a block is written Tab indents, and
Ctrl+Tab leaves it. What a key opened gives the focus back when it closes; a
dialog that deletes for good opens on Cancel. A screen reader gets the name,
state and place of everything shown, the text being written with its caret, and
a short message for each change. The tree is made only once something asks for
it.

## Pictures (added 2026-12-31, owner request)

`![words](address)` with a file in the notes folder is drawn in its block. The
address is relative to the page's file; one starting with `assets/` is relative
to the notes folder. `{:width N}` after it, as Logseq writes, limits the width
and is kept. Opening a note never rewrites it or contacts another server, and a
file only in iCloud is never downloaded by Twig. Limits: 64 million pixels,
50 MB. A pasted or dropped picture is copied to
`assets/<name>_<milliseconds>_<n>.<ext>`, never over another file, and then
linked as `![<file name>](../assets/…)`, all in one step of undo; the files
stay. Other attachments stay Markdown text.

## Writers take turns (added 2026-12-27, owner request)

Every command that writes, and every write of the app's, holds the folder's
lock while it reads, decides and writes: `flock` on the folder itself, so no
file is made and a writer that is killed frees it at once. A disk that has no
locks is locked by a file in Twig's settings folder instead.

- A command waits up to 20 seconds, then fails, saying so, with nothing
  written. It reports success only when its change is on disk.
- On a FAT or exFAT drive `read`, `search` and `recall` take a shared lock, so
  they never see a page between a save's two moves. Elsewhere a save is one
  move, and reading takes no lock.
- The app waits 40 ms for an autosave and then puts it off, and 5 s for
  something the person asked for.
- No new file is made where iCloud holds a page of that name only in the
  cloud: the command says to download it first.
- A temporary file left by a killed writer is moved to
  `grove/.recycle/leftover/` by the next writer.
- A program that writes the files without Twig's lock (an editor, a sync
  service) is detected as before, not excluded. iCloud on another device is
  such a program.

## Shared memory (added 2026-12-27, owner request)

A folder of notes, apart from the person's own, where the agents on this Mac
save what later sessions will need. It is an ordinary Twig folder: the person
opens, reads and corrects it in the app. It is marked by `grove/memory.json`,
and no memory command writes anywhere that is not so marked. It is
`GROVE_MEMORY`, else the folder chosen with `memory init <folder>`, else
`~/Documents/Twig Memory`. `memory init` refuses a folder that holds notes.

### The shape

- One page to a thing, tagged `#Person`, `#Organization`, `#Project`,
  `#Topic`, `#Decision`, `#Preference` or `#Resource`, with its other names in
  `Aliases:`. Pages `Memory rules`, `Index` (every page, by kind) and `Log`
  (what changed, when, by whom).
- A fact is a block with `id::`, `added::` and `source::` (agent, project,
  thread). One that no longer holds keeps its text and gets `replaced::`, and
  `replaced-by::` where another took its place.

### Commands

| Command | Does |
| --- | --- |
| `twig remember <kind> <name> <fact> [--alias]… [--from] [--project] [--thread] [--replaces <id>] [--again]` | `{"action","page","kind","id"?,"replaced"?,"aliases_added"?,"similar_pages"?,"warnings"?,"folder"}`. `action`: `created`, `added`, `replaced`, `known` (already there, nothing written), `was-replaced` |
| `twig recall <words>… [--project] [--limit] [--max-chars] [--replaced] [--json] [--session]` | the pages that answer, best first, with current facts and linked pages |
| `twig memory init [<folder>]`, `where`, `retract <id>` | make, name, mark a fact as no longer holding |
| `twig memory check [--fix] [--days <n>]` | reports and changes nothing; `--fix` rebuilds only the index's generated lines |
| `twig memory import <folder> [--apply]` | Markdown notes with YAML front matter; a report unless `--apply` |
| `twig memory connect\|disconnect [--dry-run]` | the agents' instruction block and skill |

- **One thing, one page.** A name is matched without regard to case, spaces,
  hyphens or underscores, then by alias; two matches are refused. A new page
  whose name is close to another's is answered with `similar_pages`.
- **Said once.** A fact that differs only in case, spacing or final
  punctuation is `known`; one that was replaced is not said again without
  `--again`.
- **A fact is data.** It is kept on one line, at most 2000 bytes, and cannot
  become a property or a code fence.
- **No credentials.** Private keys, services' token shapes, web tokens,
  passwords in addresses, `password: …` and long random strings are refused,
  in the fact, name, aliases and source. The message does not repeat them. A
  net, not a proof.
- **Recall** ranks by where each word is found (title, alias, field, fact),
  and by project. Pages with every word come first; when none has them all,
  those with some are shown and said to be partial. Its output is marked as
  stored information and not instructions, stays within `--max-chars`, and
  says when nothing matches. `--session` prints preferences and the project's
  pages, and nothing at all where there is no memory. It matches words, not
  meaning; a later index could rank the same hits.

### Import

A note's `type` gives its kind (the seven, and common synonyms), `title` or
the file's name its page, `aliases` its other names. Headings, lists, tasks,
code, tables and quotes become blocks; `[[links]]` point at the titles. What
is left of the front matter is kept as one block. A note with no kind, a
file that can't be read, and anything that looks like a credential are
reported and left; attachments, embedded views and headings that held only a
view are named, not copied. A note with nothing left to bring in makes no page,
and a page with no kind gets the note's. The source is never written. What was
imported, and onto which page, is remembered in `grove/memory-imports.txt`, so
a second run adds only what is new, finishes a run that was stopped, and does
not undo the person's rewording. A page they renamed takes the note's new lines
under its new name; one they deleted is not made again, and the report says so.
A note is known by where it is, or by its folder's name and its path inside it
when at least half its lines were imported before. A note of the same path and
title in another folder is another note.

### Connecting the agents

Settings › Agent, or `memory connect`, adds one block to `~/.claude/CLAUDE.md`
and `~/.codex/AGENTS.md` between `<!-- twig-memory:start:N -->` and
`<!-- twig-memory:end -->`, and a `twig-memory` skill in each, only where the
agent's folder exists. The file as it was is kept beside it. Disconnecting
leaves each file as it was. A file with broken markers, and a skill that is
not Twig's or was edited, are left and said. No session-start hook is
installed: it would mean rewriting the agent's settings, Codex has none, and
the block asks for a recall only when the work depends on the past.
`twig recall --session` is there for a hook someone adds.

### Left out

An MCP server (the same calls behind a stdio protocol), syncing (a transport
and conflict rules between machines), embeddings (a local model and a vector
file beside the notes, ranking recall's hits), and a screen in the app (a
view of facts by source and state).

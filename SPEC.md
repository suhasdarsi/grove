# Grove

A fast, beautiful outliner for the desktop. Working name; Go module `grove`.

- **What it does:** what Logseq does at its core: an outline of blocks on every
  page, `[[links]]` between pages with backlinks, and a daily note.
- **Built with:** Go and [MyGo](https://mygo.run) (github.com/egoist/mygo),
  native UI (package `ui`, drawn on the GPU). No Rust, no webview, no
  JavaScript, no cgo.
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
  never damage. Writes are atomic (temp file, then rename). Files changed by
  another app while Grove is open are reloaded, not overwritten.

## Architecture

```
core/        the outline engine: parse, serialize, operations, graph index,
             search, undo. Imports nothing from MyGo. Plain `go test`.
cmd/grove/   the CLI over core (contract below). verify/run.py drives it.
app/         the MyGo native UI. Views are functions of state; every edit goes
             through a core operation, never around it.
verify/      Orbit's checks.
```

The split is the point: every behavior that matters is testable without a
window, and the UI stays a thin, fast layer. Every structural operation is
undoable and is covered by a randomized test (apply random operations, assert
the tree stays valid and that undo restores the exact bytes).

## CLI contract (`cmd/grove`)

JSON on standard output, exit status 0; on error a message on standard error
and a non-zero status. A block's address is its path of indexes from the top
(`[1,0]` is the first child of the second block), in the tree as it is when
the operation runs. Offsets count Unicode code points.

| Command | Prints |
| --- | --- |
| `grove parse <file>` | `{"blocks":[Block]}` |
| `grove format <file>` | the file serialized again |
| `grove apply <file> <ops.json>` | the file after the operations, in order; the file is not changed |
| `grove journal <YYYY-MM-DD>` | `{"name":"Nov 29th, 2026","file":"journals/2026_11_29.md"}` |
| `grove pages <graph>` | `[{"name","journal","date"?,"file"}]`, `file` null for a page with no file |
| `grove backlinks <graph> <page>` | `[{"page","path","content"}]` |
| `grove unlinked <graph> <page>` | the same, for blocks that name the page in plain text |
| `grove resolve <graph> <uuid>` | `{"page","path","content"}` |
| `grove search <graph> <query>` | `{"pages":[name],"blocks":[{"page","path","content"}]}` |
| `grove rename <graph> <old> <new>` | `{"page","renamed_to","backups":[path]}`; renames the file and rewrites every reference, in place, keeping a `logseq/bak/…` copy of every file it rewrote |
| `grove where [--plain]` | `{"graph":"/path/to/graph"}`; with `--plain`, the path alone. The graph is `GROVE_GRAPH`, else `"graph"` in the user's `Grove/settings.json`, else `~/Documents/Grove` |
| `grove read <graph> <page>` | the page file's bytes as they are (not JSON); an error if the page has no file |
| `grove write <graph> <page> [<file>\|-]` | `{"page","file","created"?,"backup"?}`; replaces the page with the file's bytes or standard input's, creating it if new. `backup` is the `logseq/bak/…` copy of the version replaced, present only when the content changed; identical content writes nothing; if the backup fails nothing is written |
| `grove append <graph> <page> <text…>` | `{"page","file","created"?}`; adds one top-level block at the end, creating the page if new. No other byte of the file changes, except that it ends with a newline |
| `grove delete <graph> <page>` | `{"page","moved_to"}`; the file moves to `logseq/.recycle/` |
| `grove help` | the agent guide as Markdown (not JSON) |
| `grove stats <graph>` | `{"pages","blocks","links"}` |

A `<page>` of `today` or `YYYY-MM-DD` names that day's journal. Any other
name resolves, without regard to case, to an existing page, or for a new
page to `pages/<name>.md` encoded as the app encodes it; a name can never
reach outside the graph. When Grove has the page open with unsaved typing,
the typing wins and the command's text is kept in `logseq/bak`.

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

**M0. Proof.** A MyGo native window opens on this Mac and shows an editable
outline of three hard-coded blocks with a caret. A `ui.NewTester` test types
into it. This proves the toolkit before anything is built on it; if MyGo cannot
do in-place multi-line editing of many rows well, stop and report what it can do.

**M1. Core.** `core/` and `cmd/grove` so that `verify/run.py` passes in full,
plus `go test ./...` with the randomized test and undo.

**M2. The outliner.** Open a graph folder (default `~/Documents/Grove`, made
on first run with a short welcome page). A page as an editable outline:
bullets, threads, collapse arrows, Enter, Tab, Shift+Tab, Backspace merge,
Alt+Shift+Up/Down, Cmd+Enter, arrows moving the caret across blocks, selection
of several blocks (Shift+arrows, drag), cut, copy, paste of outlines, undo and
redo, zoom into a block with a breadcrumb back. Inline rendering when a block
is not being edited: bold, italic, code, strikethrough, highlight, links, tags,
task checkboxes. Saved as you type (debounced), atomically.

**M3. Links and daily notes.** The journal opens at launch and shows today
alone; other days open one at a time, by the arrows beside the date, `g p`
and `g n`, or the calendar. `[[` and `#` autocomplete pages;
clicking a link opens the page, creating it on first write. Linked references
and unlinked references under each page, grouped by page, editable in place.
`((` finds a block and embeds its reference. Rename a page and its links
follow. Sidebar: journals, favorites, recent, all pages. Cmd+K finds pages and
blocks and makes a page from what was typed. Back and forward.

**M4. Polish.** Light and dark; the `/` menu; block and page properties shown
well; right sidebar (Shift+click opens a page beside this one); a 100,000
block graph opens in under a second and types at the display's frame rate;
settings; a packaged `.app`.

Later, not now: queries, templates, PDF, whiteboards, plugins, sync, the
graph view, flashcards.

## Quality bar

- Typing never waits on the disk or on the index.
- No data loss: see Storage. Test it.
- Every UI behavior of M2 and M3 has a `ui.NewTester` test that drives keys
  and asserts on both what is shown and the file written.
- `go vet ./...` clean; `gofmt`; no dependency added without a reason in the
  commit message.

## Updates (added 2026-11-30, owner request)

The owner: "add update feature in the app itself, can't ask the user to keep
going to GitHub and install".

**Checking.** Grove asks GitHub for the latest release of
`suhasdarsi/grove` (`/releases/latest`) a few seconds after launch, at most
once every 12 hours (twice a day), soon after the Mac wakes if a check fell
due during sleep, and whenever "Check for updates" is pressed in Settings.
The request carries nothing about the user or their notes: no identifiers,
only a `Grove/<version>` user agent. A Settings switch, "Check for updates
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
`grove-<version>-arm64.dmg` and its `checksums.txt` over HTTPS from GitHub
only; refuse unless the dmg's SHA-256 matches; mount it read-only; copy the
new Grove.app beside the running one on the same volume; swap them by
rename so that there is never a moment without a whole app at the path;
relaunch; remove the old copy and the download. Progress shows in the row
("Downloading… 42%", "Restart to update"). Any failure leaves the installed
app exactly as it was and says what went wrong in one line.

**When it can't.** If Grove is running from a read-only place (the dmg
itself, a translocated copy, a folder it cannot write to), the row opens
the release page in the browser instead and says to drag Grove to
Applications. Grove never asks for an administrator password.

**Never.** No update without the user's click. No download from any host
but GitHub's. No install of a version that is not newer. No touching the
graph folder. Tests never contact GitHub and never replace an app outside
a temporary folder: the release address is overridable (`GROVE_UPDATE_URL`)
and the tests serve a fake release locally.

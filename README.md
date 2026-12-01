# Grove

A fast, quiet outliner for the desktop. Every page is an outline of blocks,
pages link to each other with `[[double brackets]]`, and each day has its own
note. Your notes are plain Markdown files in a folder that
[Logseq](https://github.com/logseq/logseq) can open too.

Grove is written entirely in Go with [MyGo](https://mygo.run), a native UI
toolkit drawn on the GPU. There is no webview, no JavaScript, no Rust and no
cgo.

![Grove in light mode](docs/shots/real-window-light-1440.png)
![Grove in dark mode](docs/shots/real-window-dark-1440.png)

> **Status: 0.10.x, early.** Built and tested on Apple silicon Macs. The app
> is ad hoc signed and ships without notarization. Keep a backup of your notes.
> See the [changelog](CHANGELOG.md) for release details and known limitations.

## Features

### Write and organize

- **Block outliner.** Create, split, merge, move, indent, outdent, fold and zoom
  into blocks. Select a range, copy or cut it as Markdown, paste an outline, and
  undo or redo edits.
- **Markdown and properties.** Use headings, quotes, inline styling, inline code
  and fenced code blocks. Edit page and block properties using `key:: value`.
  The `/` menu inserts common block types, task states, priorities, links and
  relative dates.
- **Links and references.** Autocomplete `[[page]]`, `#tag`, `#[[multiword tag]]`
  and `((block))` references. Follow links with a click or from the keyboard,
  and use Back and Forward to retrace your path. Browse linked and unlinked
  references below pages and edit their source blocks in place.
- **Pages and navigation.** Search pages and blocks with ⌘K, where an empty
  search shows recent pages. Browse and favorite pages in the left sidebar.
  Rename pages with references updated across the graph, copy pages as
  Markdown, or move deleted pages to the graph’s recycle folder. Open pages
  or blocks beside your note in a resizable right sidebar and edit them there.

### Organize with supertags

- Type `#` to find or create a tag. The **Supertags** directory lets you filter
  tags, and clicking a tag chip opens the same results table. Case variants
  share a tag while the Markdown keeps the spelling you wrote.
- Choose **Edit definition** in the menu beside the tag to set fields and defaults. Add
  schema fields from the table or definition, and edit individual cell values
  directly in the table with Undo support. Values live in the original outline.
  Existing blocks keep their values when defaults change.
- Open any result in its original outline or choose **New** to add a
  tagged block to Today with its defaults and its title ready to edit. Scroll
  horizontally when the table needs more room. Column headings stay with
  their cells.

### Work with agents in notes

- Create named agents in the **Agents** directory and mention them in
  outline blocks to start or continue a thread. Review proposed note edits
  before applying them.
- Agent notes show independently collapsible queries for `#instructions`,
  `#memories` and `#skills`. Write a query such as
  `#projects | Status = Active` in any outline to see matching blocks.
- Choose Codex or the Claude API and assign saved read-only app operations
  per agent. See [Working with agents](docs/agents.md).

### Journals, tasks and Codex

- **Board.** See outline tasks in status columns or open **Needs you** to
  review agent results and failed runs. Select a task to see its source
  outline, assign an agent, or set prerequisites.
- **Daily journals.** Start in Today, browse the feed of earlier days, move
  between days, or use the calendar to find dates with notes. Choose a journal
  title format in Settings.
- **Tasks and daily actions.** Use checkbox task states and A, B and C
  priorities. ⌘Enter cycles TODO, DOING and DONE. Today carries eligible open
  tasks into the `[[Action Item]]` outline based on due or capture dates. Toggling
  a carried task updates its original checkbox.
- **Connected sources.** Add an MCP source by URL, local command or existing
  Codex connection name. Preview a resource or read-only tool, then let Codex
  review relevant context and propose editable action items in Today.
- **Optional Codex preparation.** Generate suggested next steps from Today,
  or add an `@agent` child under an open task to request a draft. Replies and
  questions appear as outline blocks for you to review. Codex setup, source
  review and data handling are covered in [Daily actions with Codex](docs/daily-actions.md).

### Files, appearance and updates

- **Local files.** Open or switch between Logseq-compatible Markdown folders.
  New graphs get a Getting started page. Grove saves edits atomically, reloads
  external changes and keeps a backup when changes conflict. Files you
  haven’t edited are left intact.
- **Appearance.** Use light, dark or system appearance. Paper Mono has eight
  weights and six options with live previews: coding ligatures, duospace,
  narrow spaces, small arrows, single-story a and slashed zero.
- **In-app updates.** Grove checks GitHub automatically unless you turn off
  checks in Settings. You can also check manually. Installing an update saves
  your notes, verifies the download against the published SHA-256 checksum,
  and offers a restart.
- **JSON command-line tool.** `cmd/grove` can parse, format and edit outlines,
  list pages and journals, search and inspect references, resolve block IDs,
  rename pages and report graph statistics.

## Install a release

Download the latest `grove-…-arm64.dmg` from
[Releases](https://github.com/suhasdarsi/grove/releases) (Macs with Apple
silicon), open it and drag Grove to Applications.

The app is not signed with an Apple developer certificate, so macOS blocks
the first launch. Either open System Settings, Privacy & Security, and click
"Open Anyway" after the first attempt, or run:

```sh
xattr -dr com.apple.quarantine /Applications/Grove.app
```

## Build and run

You need Go 1.27.4 or newer. MyGo is fetched as a Go tool dependency.

```sh
git clone https://github.com/suhasdarsi/grove
cd grove/app
go tool mygo dev      # run with live reload
go tool mygo build    # build/darwin-arm64/Grove.app and a .dmg
```

A locally built app opens directly.

On first launch Grove asks for a folder. Choose an empty one or an existing
Logseq graph.

## Keyboard

| Keys | Action |
| --- | --- |
| ⌘K | Search pages and blocks |
| ⌘[ / ⌘] | Back / forward |
| ⌘\ or `t l` | Show or hide the sidebar |
| `g j` | Journals |
| `g p` / `g n` | The day before / after |
| Enter | New block |
| Tab / ⇧Tab | Indent / outdent |
| ⌘Enter | Cycle TODO, DOING, DONE |
| ⌘. / ⌥⌘, | Zoom in / out |
| ⌘, | Open Settings |
| ⌘↑ / ⌘↓ | Collapse / expand |
| ⌘O | Open the link at the caret |
| ⌘Z / ⇧⌘Z | Undo / redo |
| Esc | Choose the block |
| ⌥⇧↑ / ⌥⇧↓ | Move chosen blocks up / down |

The full list is in the app under the "more" menu, Keyboard shortcuts.

## How the code is laid out

```
core/        the outline engine: parse, serialize, operations, graph index,
             search, undo. No UI imports; plain `go test`.
cmd/grove/   a command-line tool over core, printing JSON.
app/         the MyGo user interface.
e2e/         tests that drive the built app in a real window.
verify/      black-box checks of the core through the command-line tool.
SPEC.md      what Grove must do.  DESIGN.md  how it must look.
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## Credits and licences

Grove is released under the [MIT licence](LICENSE).

- [MyGo](https://github.com/egoist/mygo), MIT.
- [Paper Mono](https://github.com/paper-design/paper-mono), SIL Open Font
  License (`app/fonts/`).
- [Reicon](https://reicon.dev/) icons, [MIT licence](app/icons/LICENSE).
  See the [icon mapping and upstream credits](app/icons/README.md).
- Behaviour follows [Logseq](https://github.com/logseq/logseq); the look is
  inspired by [Quiet](https://github.com/s1dashu/quiet-md). Grove shares no
  code with either and is not affiliated with them.

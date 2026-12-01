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

> **Status: 0.5.x, early.** Developed and tested on macOS (Apple silicon).
> The app is not signed or notarized. Keep a backup of any notes you point it
> at. See [CHANGELOG.md](CHANGELOG.md) for what is in and what is not.

## What it does

- **Outliner.** Indent, outdent, move, collapse, zoom into a block, choose
  several blocks, copy and paste as Markdown, undo and redo.
- **Links.** `[[Page]]`, `#supertag` and `((block))` references with completion as
  you type; click, Cmd+click or Cmd+O to follow; back and forward.
- **Supertags.** Type `#` to choose a supertag. Its fields appear as child
  bullets. Click the chip to open its page and see its references. Choose
  **More → Configure supertag** on that page and enter one `Name: value`
  child per field. Leave the value empty for a blank field.
- **References.** Linked and unlinked references under every page, editable
  in place.
- **Journal.** A daily note, a feed of days, previous/next day, a calendar
  that marks the days with notes.
- **Tasks.** `TODO`, `DOING`, `DONE` with priorities; Cmd+Enter cycles.
  See [Daily actions with Codex](docs/daily-actions.md) for Today, connected
  connected source review, and optional preparation.
- **Search.** Cmd+K finds pages and blocks.
- **Supertags.** Open the Supertags entry under Journals to find tags and
  browse tagged blocks in a table. Edit a tag’s field template separately.
- **Plain files.** A Logseq-compatible folder (`journals/`, `pages/`). A file
  you did not edit is never rewritten; editing one block changes only that
  block's lines. Writes are atomic, and files changed by another app are
  reloaded rather than overwritten.
- **Light and dark themes**, following the system, set in one typeface
  (Paper Mono) with adjustable weight and font options in Settings.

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

You need Go 1.27 or newer. MyGo is fetched as a Go tool dependency.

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

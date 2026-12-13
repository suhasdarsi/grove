# Grove

A fast, quiet outliner for Mac, iPhone and iPad. Every page is an outline of blocks,
pages link to each other with `[[double brackets]]`, and each day has its own
journal page. Your notes are plain Markdown files in a folder. Grove keeps
its own housekeeping in that folder's `grove/`.

The editor and interface use Go and [MyGo](https://mygo.run). A small Swift
plugin opens folders in Files on iPhone and iPad.

![A page in Grove: properties, headings, nested blocks and tasks](docs/screenshots/page.png)

## Capture on Mac

Write in Today and use Tab or Shift-Tab to nest thoughts. On a wide window,
People, Companies, Projects, Topics, References, Tasks and Ideas open regular
tag tables. Existing singular or plural tags keep their fields. Click the
Grove logo to browse all pages or filter to untagged pages.

On Today, the right panel shows where the organizer filed your thoughts.
Select **Added to #Razorpay** to see the observations and their sources.
The name links to the object. Its type stays a normal tag such as #Company.

**Organize now** sends the current outline and known names to your installed
Claude Code CLI. Usage may be billed. Automatic organization is off by
default. Enable **Organize edited notes** in Settings to process saved
edits after a 15-second pause. Each request is limited to 96,000 bytes
of note content.

New entries are Markdown pages with tags and a link to the source.
Grove leaves existing pages intact. Use Review for ambiguous names and
Activity to undo recent changes. Undo preserves generated notes you have
edited. Extracted observations, review choices and the last 25 changes
are stored locally on this Mac, separately from the Markdown files.

Mac builds are unsigned. The iOS target is experimental and still needs
device testing. Keep an independent backup before connecting a library.

## Relations and rollups

In a tag table, click a column heading and choose **Property type → Relation**.
Existing `[[page links]]` and `((block IDs))` stay in the notes. Open the
heading again to choose **Related tag**, **Limit to one**, or **Show reverse
links**. A reverse column appears on the related tag and shows the original
notes. Edit the forward link to change it.

Use **Link…** or **+** to search. Click a checked result to unlink it.
Choose **Done** to keep multiple links or press Escape to cancel. Clicking
a link opens the target. Shift-click opens it beside the current note.

For example, on a Company table, link a People column to Person. Add a
Total hours column, set its type to **Rollup**, and choose **Relation →
People**, then **Hours → Sum**. Count works for any relation. A related
tag exposes its properties for showing values, averaging numbers, finding
the earliest or latest date, or counting unchecked boxes. Missing links
and notes outside the chosen tag are excluded. Rollups and reverse links
are calculated by the app and never copied into the target files.

## Publish selected notes

Open **Settings → Publish**, or choose **More → Publish…** on a note.
Give the notebook a title and optional introduction. Check the pages and individual journal days
you want to share, then choose **Review site**. Nothing uploads during
selection, review or preview. On Mac, **Preview locally** opens the
snapshot in your browser. **Export folder** creates a fresh site in
Downloads that you can host anywhere. Open its `index.html` to read it.

The homepage features the note with the most incoming and outgoing
public links. The graph highlights connections as you hover over notes.
For large notebooks it starts with the 180 most connected pages. Search
covers every published note. Press **/** to search and **Escape** to close.
The reading view includes a section outline, backlinks and a graph of
the current note’s neighbors. Light and dark themes work offline.

### Connect Cloudflare

1. In Cloudflare, open **Workers & Pages** and set up your
   [workers.dev subdomain](https://developers.cloudflare.com/workers/configuration/routing/workers-dev/).
   Copy the [account ID](https://developers.cloudflare.com/fundamentals/account/find-account-and-zone-ids/)
   for that account.
2. [Create an API token](https://dash.cloudflare.com/profile/api-tokens)
   scoped to that account with **Account → Workers Scripts → Edit**.
   Keep it private. Enter it only in Grove's masked token field.
3. Check every note in the review. Click **Publish to Cloudflare**.
   Grove uploads static files to a dedicated, randomly named Worker.
   Use **Open site**, **Copy site link** or **Copy note link** after deployment.

Grove keeps the site name, account ID and selections in this device's
settings for this library path. It asks for the token on each deployment.
Publish updates from the same device and folder. There is no background
publishing. To remove a note, uncheck it, review and republish. Clearing
the selection and choosing **Unpublish all notes** replaces the notebook
with an empty site. The Worker remains in your account. Cached copies,
older deployments and previously exported folders may still exist.

### Review what you share

The site is public and searchable. It includes the selected titles, body
text, nested and collapsed blocks, inline text and code. Mark a block
with the property `private:: true` to omit it and its children. A page
with that property in its header cannot be published. Grove omits template
blocks and structured page metadata. It replaces links to unselected pages
and block references with “Private note”. Plain mentions, text inside code,
ordinary outline fields and external links can still reveal information.
Check your preview carefully. Local attachments aren't copied.

The [Cloudflare static asset API](https://developers.cloudflare.com/workers/static-assets/direct-upload/)
receives only generated site files. [Static asset requests](https://developers.cloudflare.com/workers/static-assets/billing-and-limitations/)
are free. Grove targets the [free plan limits](https://developers.cloudflare.com/workers/platform/limits/)
of 20,000 files and 25 MiB per file.

## Use one library with iCloud Drive

1. On the device with your notes, open **Settings → Library → iCloud Drive**.
   If the library is already in iCloud Drive, choose **Open shared folder…**.
   Otherwise choose **Copy to iCloud…**, select an empty folder inside iCloud
   Drive and confirm **Copy and switch**. The picker also allows local folders.
   Only a folder in a sync service will transfer between devices.
2. Wait for Finder or Files to finish transferring the folder. Use **Keep
   Downloaded** on each device where available.
3. On each other device, choose **Open shared folder…** and select the same
   folder containing both `pages/` and `journals/`. On iPhone, open the
   sidebar to reach Settings. Verify a test note appears before switching devices.

The initial copy includes pages, journals, assets and `grove/config.json`.
The original folder, existing backups and Trash stay in place. Future backups
and Trash live in the active folder and may sync too. Device preferences and
Files permissions stay on each device. Grove uses one active library. If the
saved folder is unavailable on launch, download it and retry or reselect it.

iCloud Drive transfers the files. Grove watches for changes and does not merge
simultaneous edits. Wait for a change to reach the other device before editing
the same page there. Check Finder or Files for transfer status. Keep a separate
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
- Type `/` in a block for the command menu: TODO, DOING, DONE, priorities A to C,
  headings 1 to 3, code block, quote, page reference, block reference, and
  today's, tomorrow's or yesterday's date.

### Links and references

- `[[Page]]` links a page, and a linked page is made when you need it.
  `#tag` and `#[[two words]]` link too. `((block id))` embeds another
  block's text. Completion opens as you type `[[`, `#` or `((`.
- Click a link to follow it, or `⌘O` with the caret on it. `⌘[` and `⌘]` go
  back and forward.
- Every page lists its **linked references** underneath, grouped by page and
  editable in place. **Unlinked references**, the blocks that mention the
  page's name without linking it, are one click away.

![Linked references under a page](docs/screenshots/references.png)

![Completion for a page link while typing](docs/screenshots/editing.png)

### Journal

- Grove opens on today's journal: today's notes alone. The arrows beside
  the date, or `g p` and `g n`, step to the day before and after; `g j`
  comes back to today from anywhere.
- A calendar in the header marks the days that have notes.
- **Today carries your due tasks.** An open task from any page shows on
  Today when its due date has come or it was captured today, under an
  `[[Action Item]]` block. The task stays on its own page and ticking it
  there or here is the same task. See [Daily actions](docs/daily-actions.md).
- The journal title format (`Dec 4th, 2026`, `2026-12-04` and others) is set
  in Settings and written to the graph's `grove/config.json`.

![Today's journal](docs/screenshots/today.png)

### Tasks

- `TODO`, `DOING` and `DONE` (Logseq's `LATER`, `NOW`, `WAITING` and
  `CANCELED` are read too), each with a checkbox. `⌘Enter` cycles a block
  through TODO, DOING and DONE; clicking the box ticks it.
- Priorities `[#A]`, `[#B]` and `[#C]`.

### Supertags

Supertags are how Grove classifies: a tag that carries fields.

- On the tag's page, **More → Configure supertag** adds a `Supertag fields`
  block with one `Name: value` child per field (the value is the default;
  empty leaves the field blank).
- Open an existing linked note and choose **+ Add type** under its title
  to assign a configured type such as Project. Its fields appear on the
  page and all existing links still point to it. To switch types, remove
  the current type first. You can add multiple ordinary tags.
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
  (`- Status: Draft`).
- A `Name: value` line is a field only when a tag on its page or block
  defines that name; any other such line stays your text. Older page
  properties (`status:: draft`) show and edit as fields of the same name.
- A live query lists what has a tag whose field has a value:
  `#[[Blog Post]] | Status = Draft`. Each result reads once: a page as its
  title, a block as its text with its page beside it when that says more.
  The tag's other fields line up in columns you can edit. The results
  update as you edit.
- The sidebar lists every tag, by name, with how many pages and blocks
  have it. Click one for a table of them, or switch to
  **Cards**; right-click for its actions.
- A tag can have an icon: click the icon by its name, or right-click it
  in the sidebar and choose **Change icon…**. The picker searches the
  whole Reicon outline set. The icon is a `supertag-icon::` line on the
  tag's page, kept out of sight.
- Pages written before pages could carry tags often start with a block that
  repeats the title with the tag. **Settings › Library › Page tags**
  previews moving those tags and fields onto their pages, then converts
  them, keeping each file in `grove/bak` first. Only the exact shape is
  converted; the preview says why any other page stays as it is.

![A supertag page with its fields and a live query](docs/screenshots/supertag.png)

### Pages and navigation

- `⌘K` searches page names and block text, and the commands: type a
  command's name to run it. An empty search lists recent pages, and a page
  that does not exist yet can be made from it.
- The menu bar holds every command with its key: File, Edit, Format (with
  Turn into), Block, View, Go, Window and Help.
- The left sidebar lists Journals, your Favorites, All pages and Untagged
  (each a list of pages), then your tags. `⌘\` (or `t l`) hides it.
- **⇧-click** a link or a bullet to open it in the right sidebar, beside the
  page. It is drawn and edited exactly like the page.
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
- **Typewriter mode** (`⇧⌘T`) keeps the block you are writing in the middle
  of the window; **Block focus** (`⇧⌘P`) fades every other block.
- **Text size**: `⌘=`, `⌘−` and `⌘0`, or ⌘ with the scroll wheel.

![Find and replace in a page](docs/screenshots/find.png)

### Settings and looks

Open Settings (⌘,) to customize Grove.

- **Appearance** controls fonts, sizes and animation. Choose System to switch between
  light and dark with your device, or keep one mode active.
- **Themes** sets the default colors, type and spacing with Classic (the
  default), Moon haze, Ink or Reading. Preview and choose from three light palettes (Orchard Bloom, Laurel Walk,
  Lilac Dew) and three dark palettes (Quiet Inlet, Tidal Pool, Iris Lake).
  The first card restores the built-in colors for that mode. Your fonts
  and spacing stay the same.
- Interface size and family, the notes' family and text size (presets or
  any size), the page title's size, the code family, and animation on or
  off. Paper Mono, the bundled typeface, keeps its weight and options:
  coding ligatures, duospace, narrow spaces, small arrows, single-story a
  and slashed zero.
- On launch: today's journal or the page you had open.
- **Show link brackets**: turn it off and `[[Page]]` shows as just Page, in
  the link colour, still a link; the block you are editing shows the
  brackets as typed. The files keep them either way.
- **Shortcuts** (`⌘/`) lists every command by group, with a search. Click
  a key to record a new one; Delete clears it; a key another command had
  moves, and the page says so; Restore default shortcuts puts them all back. The
  menu bar, the search palette and the keys all read the same command
  table, so they always agree.
- The graph folder (with Show in Finder), changed at any time. Settings
  live in your user config folder (`Grove/settings.json`); everything else
  is in your Markdown. A settings file that cannot be read is reported
  and kept aside, never silently replaced.
- In-app updates: Grove checks GitHub for a newer release twice a day
  (you can turn this off in General; nothing about you or your notes
  is sent), and installs one only when you click it, after
  checking its checksum.

![Settings › Appearance](docs/screenshots/settings.png)

![Settings › Shortcuts](docs/screenshots/settings-shortcuts.png)

![Dark theme](docs/screenshots/page-dark.png)

| Moon haze | Ink | Reading |
| --- | --- | --- |
| ![Moon haze](docs/screenshots/theme-moon.png) | ![Ink](docs/screenshots/theme-ink.png) | ![Reading](docs/screenshots/theme-reading.png) |
| ![Moon haze, dark](docs/screenshots/theme-moon-dark.png) | ![Ink, dark](docs/screenshots/theme-ink-dark.png) | ![Reading, dark](docs/screenshots/theme-reading-dark.png) |

## Your files

A graph is a folder of Markdown files:

```
<graph>/journals/2026_12_04.md      the page "Dec 4th, 2026"
<graph>/pages/Garden plan.md        the page "Garden plan"
<graph>/pages/books___Dune.md       the page "books/Dune" ("/" is "___")
<graph>/grove/config.json           the journal title format and favorites
<graph>/grove/bak/                  pages as they were before Grove wrote over them
<graph>/grove/.recycle/             deleted pages
```

- A graph that has a `logseq/` folder from an older Grove (or from
  Logseq) has its `logseq/bak`, `logseq/.recycle` and the journal title
  format and favorites of `logseq/config.edn` copied to `grove/` the
  first time Grove opens it (the settings once, where `grove/config.json`
  has none; it then records `"carriedFromLogseq": true`). Nothing is overwritten: a file that differs
  from one already in `grove/` moves beside it as `name.1.md`; what can't
  move stays where it was, and Grove says so. Every other file in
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
- Saves happen in the background a moment after you stop typing, and every
  write is atomic (a temporary file, then a rename). A save that fails is
  retried, and the error shows until it succeeds.
- Files changed by another app while Grove is open are reloaded. If a page
  you are editing changed on disk too, the other version is kept in
  `grove/bak/` before Grove writes yours.
- A new folder gets `pages/`, `journals/` and a short **Getting started**
  page.

The folder [docs/demo](docs/demo) is the small graph the screenshots show.
Point Grove at a copy of it to try things out.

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

Grove starts in `~/Documents/Grove` on Mac. `GROVE_GRAPH=<folder>` overrides
the saved location. `GROVE_TIMING=1` prints launch and frame times.

### iPhone and iPad

One target covers both devices on iOS or iPadOS 17 and later. Install full
Xcode with the iOS SDK. From `app/`, build without launching a window.

```sh
go tool mygo build -platform ios/simulator
go tool mygo build -platform ios
```

For a signed device build, configure an Apple developer team and a provisioning
profile for `run.superalign.grove` as described in the
[MyGo mobile guide](https://github.com/egoist/mygo/blob/v0.11.1/docs/mobile/README.md).
Test folder access, reopening after relaunch, background saves, and transfer
in both directions with a disposable library before using personal notes.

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
| `g p` / `g n` | The day before / after |
| Enter | New block |
| Tab / ⇧Tab | Indent / outdent |
| ⌘Enter | Cycle TODO, DOING, DONE |
| ⌘. / ⌥⌘, | Zoom in / out |
| ⌘↑ / ⌘↓ | Collapse / expand |
| ⌘O | Open the link at the caret |
| ⌘Z / ⇧⌘Z | Undo / redo |
| Esc | Choose the block |
| ↑ / ↓, ⇧↑ / ⇧↓ | Choose the block above or below, choose more |
| ⌥⇧↑ / ⌥⇧↓ | Move chosen blocks up / down |
| ⌘C / ⌘X / ⌘V | Copy, cut, paste chosen blocks as Markdown |
| Delete | Delete chosen blocks |

Every key can be changed in **Settings › Shortcuts** (`⌘/`).

## Chat in the desktop app

Install the official Claude Code CLI and run `claude auth login` in Terminal.
Choose **Ask Claude** in the page header or **Settings → Agent**. Grove
checks `claude auth status --json` and runs the CLI directly. The panel
shows the reported account. An inherited `ANTHROPIC_API_KEY` can cause
metered API charges even when you have a subscription. Confirm billing
with your provider. Choose the model and effort from the menus beside Send.
Default leaves the choice to Claude Code.

Enter sends a question and Shift-Enter adds a line. **+** attaches
the entire current page with the next message. That content stays in the
conversation for follow-ups. The chat has no file or shell tools. Use **Copy**
to bring a reply into your notes. **Close** stops an active response and
keeps the chat in memory. **New chat** starts a separate conversation.
Claude Code may retain local session records after you clear the panel.

## Command line and agents

`grove` is a small tool over the same engine, printing JSON. **Settings ›
Agent** installs it as `~/.local/bin/grove`, a script that runs the app's
own binary, and installs a skill that teaches Claude Code to use it. Then
ask Claude Code things like "add a TODO to today's journal to call Sam" or
"tidy up my Garden plan page". For any other agent, paste: Run `grove help`
and follow it. Everything stays on your Mac.

`grove help` prints the guide the skill holds. To build the tool from source:
`go build -o grove ./cmd/grove`. It is also what the black-box checks in
`verify/` drive; [SPEC.md](SPEC.md) has the full contract.

![Settings › Agent](docs/screenshots/settings-agent.png)

```sh
go build -o grove ./cmd/grove
./grove pages ~/Notes                 # every page, with its file
./grove search ~/Notes "apple"        # matching pages and blocks
./grove backlinks ~/Notes "Garden plan"
./grove rename ~/Notes "Sam" "Sam Rivers"   # renames and rewrites every link
```

| Command | Prints |
| --- | --- |
| `grove parse <file>` | the file's blocks |
| `grove format <file>` | the file written back (the same bytes for any file) |
| `grove apply <file> <ops.json>` | the file after outline operations; the file is not changed |
| `grove journal <YYYY-MM-DD>` | a day's page name and file |
| `grove pages <graph>` | every page, journal or not, with its file |
| `grove backlinks <graph> <page>` | blocks that link the page |
| `grove unlinked <graph> <page>` | blocks that name it without a link |
| `grove resolve <graph> <uuid>` | the block with that id |
| `grove search <graph> <query>` | matching pages and blocks |
| `grove rename <graph> <old> <new>` | renames the page's file and rewrites every reference; refuses if the new name is taken |
| `grove stats <graph>` | counts of pages, blocks and links |
| `grove where [--plain]` | the graph folder Grove opens |
| `grove read <graph> <page>` | the page's Markdown |
| `grove write <graph> <page> [file\|-]` | replaces the page with a file or standard input, making it if new |
| `grove append <graph> <page> <text>` | adds one block at the end of the page, making it if new |
| `grove delete <graph> <page>` | moves the page's file to `grove/.recycle` |
| `grove help` | how to use all this, written for an agent |

A `<page>` of `today` or `YYYY-MM-DD` names that day's journal.

## Limits

- Built and tested on macOS with Apple silicon only.
- Images, attachments and web links (`[text](https://…)`) show as their
  Markdown text: they are not drawn or opened.
- Live queries are `#tag | Field = value` only; Logseq's `{{query}}` and
  advanced queries are kept in the file but not run. Whiteboards, PDFs,
  flashcards and plugins are not supported.
- Grove keeps the whole graph in memory. A 100,000-block graph opens in
  about 0.11 s and holds about 90 MB in the benchmarks below.

## Speed

Measured headless on an Apple M4 with `BenchmarkSuite` (`app/bench_suite_test.go`),
on graphs of pages of 50 blocks (median of 3). Headless frames include
MyGo's CPU rasterizer, which the GPU-drawn window does not pay:

| | 1,000 blocks | 10,000 blocks | 100,000 blocks |
| --- | --- | --- | --- |
| Open the graph to the first frame | 12 ms | 22 ms | 111 ms |
| A keystroke, with the frame it causes | 0.9 ms | 0.9 ms | 1.0 ms |
| Save a page that size after a keystroke | 0.13 ms | 1.4 ms | 17 ms |
| Undo on a page that size | 1.3 ms | 2.6 ms | 21 ms |

```sh
CGO_ENABLED=0 go test ./app -run '^$' -bench Suite -benchtime=10x
```

## How the code is laid out

```
core/        the outline engine: parse, serialize, operations, graph index,
             search, undo. No UI imports; plain `go test`.
cmd/grove/   the command-line tool over core, printing JSON.
app/         the MyGo user interface.
e2e/         tests that drive the built app in a real window.
verify/      black-box checks of the core through the command-line tool.
docs/        user docs, the demo graph and the screenshots.
SPEC.md      what Grove must do.  DESIGN.md  how it must look.
```

The screenshots are rendered by the app's own headless renderer from
`docs/demo` (`GROVE_SHOTS=../docs/screenshots go test ./app -run TestReadmeShots`
in `app/`). They show the window's content only: the macOS traffic lights
and window shadow are not drawn, and text is rasterised at 1.25× rather
than the 2× of a Retina screen.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## Credits and licences

Grove is released under the [MIT licence](LICENSE).

- [MyGo](https://github.com/egoist/mygo), MIT.
- [Paper Mono](https://github.com/paper-design/paper-mono), SIL Open Font
  License (`app/fonts/`).
- [Reicon](https://reicon.dev/) icons, [MIT licence](app/icons/LICENSE).
  See the [icon mapping and upstream credits](app/icons/README.md).
- Tags' icons: the whole [Reicon outline set](https://reicon.dev/icons?weight=outline),
  [MIT licence](reicon/LICENSE); see [reicon/README.md](reicon/README.md).
- Behaviour follows [Logseq](https://github.com/logseq/logseq); the look is
  inspired by [Quiet](https://github.com/s1dashu/quiet-md). Grove shares no
  code with either and is not affiliated with them.

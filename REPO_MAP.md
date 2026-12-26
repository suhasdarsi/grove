<!-- commit: 5ee44ae -->
# grove — fast native outliner (Markdown folders; housekeeping in <graph>/grove/)

## Stack
- Go 1.27, MyGo native GPU UI (no cgo, no webview, no JS). Python 3 for `verify/`.

## Commands
- Format: `gofmt -l .` (prints nothing)
- Vet: `go vet ./... && go vet -tags e2e ./e2e`
- Test (headless): `go test -count=1 ./...`; one test: `go test ./app -run TestName`
- Black-box core checks: `python3 verify/run.py`
- Speed: `go test ./app -run '^$' -bench Suite -benchtime=10x`; parser: `go test ./core -run '^$' -bench Parse`
- Dev run: `cd app && go tool mygo dev`; build: `cd app && go tool mygo build`
- Real-window e2e (`-tags e2e`): OFF for agents (AGENTS.md)

## Layout
- `core/` — outline engine: parse, serialize, ops, graph index, search, undo clone. No UI imports.
  - `ReplaceFile` swaps where it can (`swap_*.go`); on FAT/exFAT (`PlainDisk`) `hold.go` moves instead (old version in `.recycle/replaced`); `Listed` composes such a drive's names, on every listing acted on. A renamed page's old file goes to `grove/.recycle/renamed` (7 days). `home.go` — `grove/`: `BackupDir` (grove/bak), `RecycleDir` (grove/.recycle), `grove/config.json` (`ReadConfig`/`UpdateConfig`), `CarryLogseq` (moves `logseq/` across once). Two files for one name: writes refused (`Graph.Unambiguous`). `journal.go`: `PageName`/`FileName`, exact inverses.
  - `atomic.go` — `WriteFileAtomic` (through symlinks); `ReplaceFile` (else `ErrChanged`) and `WriteBacked` (backup, then ReplaceFile): every CLI/migration write goes through these. `tagscan.go` — `ScanTags`, the one tag reader; `fence.go` — `Fence` (``` and ~~~), the one fence reader; `query.go` — `ParseQuery`, the one live-query reader.
  - `supertag.go` — supertag model: `IsTemplate` (nothing under a definition is a use), fields, tag lines, page header, `Defs`, header edits (several types keep their fields); `starter.go` (a definition's other children, `DefinitionOnly`). `fieldtype*.go` — field types (aliases `TypeNamed`): `Fit`, `Refusal`, `MatchValue`, `SetFieldType`, `SetBlockField`, `RenameOption`; `fieldrename.go`; `rename_undo.go`; `reference.go` (the field that takes one type). `tagdelete.go`. `trash.go`: recycle, restore, purge. `tagindex.go` — tags/tagged, `BlockField`. `migrate.go` — page-tags conversion.
  - `tagicon.go`, `tagcolor.go` — `supertag-icon::`/`-color::` lines on the definition (hidden, only that line changes); default colour: hashed name.
- `internal/testdisk/` — exFAT/FAT32 images for `disk_test.go` (skip: `-short`).
- `reicon/` — tag icons (`icons.txt`); `gen.py` regenerates.
- `core/update/` — in-app updates.
- `cli/` — the grove command (JSON over core; contract in SPEC.md); `guide.md` is its help and Claude Code's skill. `cmd/grove/` runs it; so does `Grove cli …`.
- `app/` — MyGo UI. Views are functions of state; edits go through core ops.
  - `outline.go` — app state, places/navigation, `flatten` (rows, carried and query projections), keys.
  - `view.go`, `header.go`, `window.go`, `pane.go` — note, header/menu, sidebar (every width; tags with counts and menus), right sidebar.
  - `page_list.go` — All pages, All/Untagged (`place.pages`); `trash.go` — Trash screen (restore, restore as, purge).
  - `tag_icon.go` — tag icons (# when none; set only by CLI or hand) in the tag's colour (`theme.tagHues`); the Colour submenu (`tagColorItems`). A colour change is a quiet undo step. `tag_delete.go` — Delete tag bar. `field_rename.go` — rename a field (click its name).
  - `field_types.go` — type names, multi-select toggling/pills, open button for URL/email.
  - `supertag*.go` — supertags: fields, a tag's page as its table (`supertag_detail.go`), definition, live queries (`#tag | F = "v" | sort F desc | group F`); `a.tagged` gets a tag's blocks once per change. `supertag_view.go` — `arrangement` (sort, group; cached until an edit), sort headings, group control; views in settings `TagViews`. `tag_toolbar.go`, `tag_filter.go` — the table's title, filter, New. `tag_names.go` — every tag and its spelling. `page_tags.go` — a page's tags and fields under its title, "+ Add type"; `note_type.go` — types (tags with a definition), "New type…". A tagged block's unwritten fields are virtual rows (`itemEmptyField`); nothing is written till filled. `empty_fields.go` — folds a page's empty fields, hides a table's empty columns. `migrate_view.go` — Settings › Library › Page tags.
  - `daily.go`, `daily_outline.go` — Today carries open tasks due (or captured) today from other pages under a virtual "Action Item" heading; showing them writes nothing. Off with `settings.NoCarry`; fold in `CarryFolded`. An `[[Action Item]]` block already written is used as the heading.
  - `complete.go` — `[[`, `#`, `((`, `@` lists (block and field editors); `reference_field.go` (a reference field's list); `complete_field.go` — `>` under a typed block. `refs.go` — linked references, also of a zoomed block.
  - `commands.go` — the command table: every command's id, name, group, menu, default key, scope; drives keys, menu bar (`menubar.go`), palette and Settings › Shortcuts. `keymap.go` — key combos, user bindings, conflicts.
  - `settings_view.go` — Settings as a full-window page (rail + cards: General, Appearance, Shortcuts, Library, Trash, Agent, About). `settings.go` — the settings file (unknown keys ignored; load reports a corrupt file, never resets it).
  - `theme.go` — the one look (Classic) light and dark, type scale (`applyType`); `fonts.go` note fonts; `useType` sets font and size per frame.
  - `agent.go` — Settings › Agent: installs `~/.local/bin/grove` (a script running the app binary) and the skill in `~/.claude/skills/grove`.
  - `writing.go` — find/replace bar, focus mode, typewriter, block focus, text zoom.
  - `store.go` (writer per page, backups to `grove/bak`), `coarse.go` (FAT/exFAT stamps sum bytes), `watch.go` (`scanGraph` off the UI thread). `zone.go` — `localNow`, the app clock. `drive.go` — copying a graph folder; a failed copy is undone inside it.
  - Tests: `health_test.go` (leaks, data loss), `speed_test.go`, `readme_shots_test.go`.
- `blood/` — port of core, CLI and app to Blood (0.0.21); Go is the reference. There, with `~/.blood/bin` on PATH: `blood check app`, `blood test grove.app`, `blood build grove.cli.main -o P`. `gen.py [--check]` writes generated sources; `tests/differential*.py GO BLOOD` compare CLIs.
  - `app/`: `state`+`act` (pure), `store` (disk, `Effect`s), `follow` (reload; pages keep numbers and files, `Graph.keep_places`), `rows`/`scene` (paint), `--shot OUT` draws headless. Set `GROVE_NO_OPEN=1`.
- `e2e/` real-window tests; `verify/` black-box CLI checks; `docs/demo/` demo graph; `docs/screenshots/`.

## Entry points & data flow
- `app/main.go` starts the UI; graph folder chosen on first launch (`GROVE_GRAPH` overrides).
- Pages load into `graph` (index: refs, block ids, supertags); edits → core ops → debounced save of changed lines.
- `loadGraph`: workers parse + `readIndex` pages in parallel.
- Keys: `navKeys` → menu picks + `windowKeys`; block editing `onKey` and `selectionKeys` look up scopeEdit/scopeBlock commands.
- Settings live in the user config dir `Grove/settings.json`; all else is Markdown.

## Conventions & gotchas
- Tests: temp `GROVE_GRAPH` and `HOME`, never real notes; keep `GOMODCACHE`/`GOCACHE` real or Go refetches the toolchain.
- UI and notes: system sans; code: Paper Mono.
- Theme/type: package state set by `useType(a.prefs)`; tests reset with `useType(settings{})`.
- Carried tasks are off in tests unless `dailyHarness`/`startDailyFeature`.
- Typing benchmarks alternate x/Backspace; `GROVE_TIMING=1` times.
- Undo keeps `maxUndo` page snapshots (`undoBlocks`). Per-block view maps are pruned by `pruneBlockMaps`; pages memoize supertag names (`walkTags`).
- A `Name: value` line is a field only where a tag on its block/page defines it. Tag chips use NBSP (`nbsp`), so texts in tests read `#two\u00a0words`.
- `blogFixture` is the owner's Blog Post shape.
- Bulk rewrites from the app call `leaveForFiles` (commit editors, save, stop editing) first.
- A failed save leaves the page unsaved (`p.unsaved()`): rename, delete, tag conversion refuse.
- Sidebar tag counts come from the index (`g.tagBlocks`).
- Unedited files are never rewritten; block edits change only their lines. Old features' text round-trips (`legacy_notes_test.go`, `trim_compat_test.go`).
- Removed, don't re-add unasked: organizer, chat, publish, relations, cards, themes, tags directory, type popup, icon picker. `core.legacyFields`: read, never written.

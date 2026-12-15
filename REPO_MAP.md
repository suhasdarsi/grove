<!-- commit: ea52346 -->
# grove — fast native outliner (Markdown folders; housekeeping in <graph>/grove/)

## Stack
- Go 1.27, MyGo native GPU UI (no cgo, no webview, no JS). Python 3 for `verify/`.

## Commands
- Format: `gofmt -l .` (prints nothing)
- Vet: `go vet ./... && go vet -tags e2e ./e2e`
- Test (headless): `go test -count=1 ./...`; one test: `go test ./app -run TestName`
- Black-box core checks: `python3 verify/run.py`
- Speed: `go test ./app -run '^$' -bench Suite -benchtime=10x`; parser: `go test ./core -run '^$' -bench Parse`
- README shots: `cd app && GROVE_SHOTS=../docs/screenshots go test . -run TestReadmeShots`
- Dev run: `cd app && go tool mygo dev`; build: `cd app && go tool mygo build`
- Real-window e2e (`-tags e2e`): OFF for agents (AGENTS.md)

## Layout
- `core/` — outline engine: parse, serialize, ops, graph index, search, undo clone. No UI imports.
  - `atomic.go` — `ReplaceFile` (every save): atomic swap where the disk can (`swap_*.go`), else check-then-rename. A renamed page's old file goes to `grove/.recycle/renamed` (`RenamedDir`, not in Trash, pruned after 7 days). `home.go` — the graph's `grove/` folder: `BackupDir` (grove/bak), `RecycleDir` (grove/.recycle), `grove/config.json` (`ReadConfig`/`UpdateConfig`), `CarryLogseq` (moves `logseq/` across once). Two files for one name: writes refused (`Graph.Unambiguous`). `journal.go`: `PageName`/`FileName`, exact inverses.
  - `atomic.go` — `WriteFileAtomic` (through symlinks); `ReplaceFile` (else `ErrChanged`) and `WriteBacked` (backup, then ReplaceFile): every CLI/migration write goes through these. `tagscan.go` — `ScanTags`, the one tag reader; `fence.go` — `Fence` (``` and ~~~), the one fence reader; `query.go` — `ParseQuery`, the one live-query reader.
  - `supertag.go` — supertag model (app and CLI): `IsTemplate` (nothing under a definition is a use), fields, tag lines, a page's header, `Defs`, transactional header edits, `HiddenProperty`. `fieldtype.go` — field types (text, number, choice, multi-select, date, checkbox, url, email; aliases via `TypeNamed`): `Fit`, `Refusal`, `MatchValue`, sort `Key`; `fieldtype_edit.go` — `SetFieldType`/`SetFieldOptions`, `SetBlockField`, `RenameOption`; `fieldrename.go` — `PlanFieldRename`/`ApplyFieldRename`. `tagdelete.go` — `DeleteTag` (plan + checks; dry = the plan), `ApplyTagDeletion(plan)`. `trash.go` — recycle, `ListRecycled`, `Restore`, `PurgeEntries`: all through one `os.Root`; deletion times in `deleted.json`. `tagindex.go` — tags/tagged, `BlockField`. `migrate.go` — `PlanPageTags`/`ApplyPageTags(plan)`.
  - `tagicon.go`, `tagcolor.go` — `supertag-icon::`/`-color::` lines on the definition (hidden, only that line changes); default colour: hashed name.
- `reicon/` — curated tag icons (`icons.txt`); `gen.py` regenerates.
- `core/update/` — in-app updates.
- `cli/` — the grove command (JSON over core; contract in SPEC.md); `guide.md` is its help and Claude Code's skill. `supertags.go`: tags, tagged, tag/untag, set, migrate-tags, tag-icon, tag-color, tag-delete; `manage.go`: rename-option, rename-field, recycled, restore, purge, favorites. `cmd/grove/` runs it; so does the app binary as `Grove cli …`.
- `app/` — MyGo UI. Views are functions of state; edits go through core ops.
  - `outline.go` — app state, places/navigation, `flatten` (rows, carried and query projections), keys.
  - `view.go`, `header.go`, `window.go`, `pane.go` — note, header/menu, sidebar (Journals, Favorites, Notes: All pages/Untagged, a Tags heading (opens the Supertags directory), every tag with its count), right sidebar.
  - `page_list.go` — All pages / Untagged (`place.pages`); `trash.go` — Trash screen (restore, restore as, purge).
  - `tag_icon.go` — tag icons (# when none) in the tag's colour (`theme.tagHues`); icon+colour picker. Icon change = a quiet undo step (`openQuiet`). `tag_delete.go` — Delete tag bar. `field_rename.go` — rename a field (click its name).
  - `field_types.go` — type names, multi-select toggling/pills, open button for URL/email.
  - `supertag_cards.go` — a tag's view as cards (default; `tableView.Cards`): virtualized grid rows (`cardLines`), equal-height cards: title, `readable.go` cleans text; toolbar, filter.
  - `supertag*.go` — supertags: fields, directory, results, definition, live queries (`#tag | F = "v" | sort F desc | group F`); `a.tagged` collects a tag's blocks once per change. `supertag_view.go` — `arrangement` (sort, group; cached until an edit), sort headings, group control; views in settings `TagViews` (`tagViewKey`). `page_tags.go` — a page's tags and fields under its title. `migrate_view.go` — Settings › Library › Page tags (preview, convert).
  - `daily.go`, `daily_outline.go` — Today carries open tasks due (or captured) today from other pages under `[[Action Item]]`, as projected rows; only that parent block is written.
  - `commands.go` — the command table: every command's id, name, group, menu, default key, scope; drives keys, menu bar (`menubar.go`), palette and Settings › Shortcuts. `keymap.go` — key combos, user bindings, conflicts.
  - `settings_view.go` — Settings as a full-window page (rail + cards: General, Appearance, Shortcuts, Library, About). `settings.go` — the settings file (load reports a corrupt file, never resets it).
  - `themes.go` — built-in themes (Classic, Moon haze, Ink, Reading); `theme.go` palettes + type scale (`applyType`); `fonts.go` families; `useType` sets them per frame.
  - `agent.go` — Settings › Agent: installs `~/.local/bin/grove` (a script running the app binary) and the skill in `~/.claude/skills/grove`.
  - `writing.go` — find/replace bar, focus mode, typewriter, block focus, text zoom.
  - `store.go` (writer goroutine per page, backups to `grove/bak`), `watch.go` (`scanGraph` off the UI thread).
  - Tests: `health_test.go` (leaks, data loss), `speed_test.go`, `BenchmarkSuite`, `BenchmarkResultsTable`, `readme_shots_test.go`.
- `e2e/` real-window tests; `verify/` black-box CLI checks; `docs/demo/` demo graph, `docs/screenshots/` README shots.

## Entry points & data flow
- `app/main.go` starts the UI; graph folder chosen on first launch (`GROVE_GRAPH` overrides).
- Pages load into `graph` (index: refs, block ids, supertags); edits → core ops → debounced save of changed lines.
- `loadGraph`: workers parse + `readIndex` pages; `addNamesAll` fills name-keyed maps in parallel; `addOwn` serial.
- Keys: `navKeys` → menu-bar picks + `windowKeys` (scopeWindow); block editing `onKey` and chosen blocks `selectionKeys` look up scopeEdit/scopeBlock commands.
- Settings (theme, fonts, keys, graph, updates) live in the user config dir `Grove/settings.json`; everything else is the Markdown.

## Conventions & gotchas
- Tests use a temp `GROVE_GRAPH` and temp `HOME`; never a real notes folder. With a temp `HOME`, keep `GOMODCACHE`/`GOCACHE` pointed at the real ones or Go refetches the toolchain.
- UI in system sans (`fontSans`), notes Paper Mono.
- Theme/type are package state set by `useType(a.prefs)` each frame; tests reset with `useType(settings{})`. Headless `Wheel` carries no modifiers: call `zoomWheel` directly.
- Carried tasks are off in tests unless `dailyHarness` (or `startDailyFeature`) turns them on.
- Typing benchmarks alternate x/Backspace; `GROVE_TIMING=1` prints frame times.
- Undo keeps at most `maxUndo` whole-page snapshots, fewer on huge pages (`undoBlocks`). Per-block view maps are pruned by `pruneBlockMaps`; each page memoizes its texts' supertag names (`walkTags`, read by `scanTags`; equal to `tokenize`, randomized test).
- A `Name: value` line is a field only where a tag on its block/page defines it. Tag chips use NBSP (`nbsp`), so texts in tests read `#two\u00a0words`.
- `blogFixture` (app/blogpost_fixture_test.go) is the owner's Blog Post shape.
- Bulk rewrites from the app call `leaveForFiles` (commit editors, save, stop editing) first.
- A failed save leaves the page unsaved (`p.unsaved()`; `flushEditing` returns the error): file-level work (rename, delete, tag conversion) refuses then.
- The supertag directory's counts are the index's (`g.tagBlocks`, kept by reindex), not a walk per frame.
- Unedited files are never rewritten; block edits change only their lines. Blocks and properties from older Grove versions are plain Markdown (`legacy_notes_test.go`).

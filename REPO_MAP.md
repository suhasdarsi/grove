<!-- commit: 7c4f35a -->
# twig (repo grove) — fast native outliner (Markdown folders; housekeeping in <graph>/grove/)

## Stack
- Blood 0.0.21 (`~/.blood/bin`), its GPU UI (a few C calls). Scripts: Python 3, stdlib.
- macOS 13+, Apple silicon. No iPhone build.

## Commands
- Full headless gate: `scripts/check.sh`. Task flow and review rules: `FACTORY.md`.
`export PATH=$HOME/.blood/bin:$PATH GROVE_NO_OPEN=1 GROVE_GRAPH=$(mktemp -d)`
- Check: `blood check grove.core|grove.cli|grove.app`; test: `blood test grove.core|grove.cli|grove.app`, one file: `blood test app/layout_tests.blood`
- Black-box CLI: `python3 verify/run.py` (builds `bin/twig`)
- Generated sources: `python3 gen.py [--check]`
- CLI against recorded answers: `blood build grove.cli.main --release -o P`, `python3 tests/differential.py P`, `tests/differential_graph.py P` (`--record` rewrites `tests/expected/`)
- exFAT/FAT32 images: `python3 tests/disks.py [test path]` or `-- <cmd>` (runs it with TMPDIR there)
- Typing speed: `python3 tests/typing_time.py`
- Speed beside the last Go version (needs go): `python3 tests/against_go.py [--runs N] [--sizes N,..]`; its Go half is `tests/go/`
- Search speed on 100,000 blocks: `python3 tests/search_time.py [--app P]`
- Real AppKit with no window: `python3 tests/menus.py` (menu bar), `tests/screen_reader.py` (what VoiceOver is told), `tests/pictures.py` (pasted, dropped)
- Keys typed at the real app, unseen, with no click: `python3 tests/keys.py [--app P]`
- Concurrency and memory, black box: `python3 tests/memory.py P [--large N]` (`ONLY=<part of a test's name>`)
- Package: `python3 packaging/package.py --out D`; then `python3 tests/update.py D [--from Grove.app]...`
- Run (opens a window: not for agents): `blood run grove.app.main --release`

## Layout
- `core/` — outline engine, no UI. `doc`, `parse`, `serialize`, `ops`, `graph` (index, search, `keep_places`; `find` takes a date in any form, `named` only the exact name, `set_days_apart` renames a second page of a day in memory), `refs`.
  - `disk.blood` — atomic writes, `stat_follow` (`std.sys.Fs.stat` does not follow links: use it). `drive.blood` (FAT/exFAT, listed names), `hold.blood` (moves in place of a swap or between volumes, `.recycle/replaced`). `names.blood` (`page_key`, `same_name`, spellings; tables in `letters.blood`): key a page by `page_key`, not `lower`; move its file by `move_file`.
  - `config.blood` — `grove/config.json`, logseq carry-over. `journal` (page names ↔ files; `day_named` is the one reader of a name as a day; it is slow, so many links are held against `day_spellings`). `trash`, `rename`, `rename_undo`.
  - `lock` (writers take turns), `merge` (keeps another program's added lines beside unsaved typing).
  - Shared memory: `memory` (remember, retract, init), `recall`, `memory_check`, `memory_import` (+`memory_imported`: the list of what went onto which page), `connect` (agents' instruction blocks), `secrets`.
  - Readers, one each: `tagscan`, `fence`, `tagindex`, `weblink` (web addresses), `picture` (`![](…)` and the file it means), `find` (what a search matches, for the app and `--words`). Supertags: `supertag`, `starter`, `fieldtype`, `fieldedit`, `fieldrename`, `reference`, `tagdelete`, `migrate`, `icons`.
- `cli/` — the twig command (JSON; contract in SPEC.md). `memory.blood` + `memory_more.blood` are `remember`, `recall`, `memory`. `guide.md` is its help and Claude Code's skill. `Twig cli …` runs it too.
- `app/` — the UI. `state` + `act` (pure), `store` (disk, `Effect`s), `follow` (reload), `same_block` (which block an open editor goes on in after one), `rows`/`scene`/`paint` (what is drawn), `window` (draw, input), `main` (entry, `--shot`, `--timing`).
  - `lazy` (a row's place and height told without laying its lines: `need_lines(i)` before reading `laid`).
  - `edit`, `input`, `inline`, `layout`, `metrics`; `menu`, `panes` (right sidebar), `lists` (All pages, Trash), `table`, `types`, `definition`, `reference`, `diagrams`.
  - `pictures` (what a picture's file holds, its place in a laid text, the panels; `look_at_pictures` asks the disk), `picture_add` (paste, drop, `assets/`), `photos` (pixels near the screen, held by the window). A laid line has its own `top` and `h`: never multiply by `line_h`.
  - `submenu` (nested menus: made again from the act that opened them), `options` (a select field's chips), `found` (search rows), `tasks` (open tasks), `due` (`/due`, its calendar), `tips` (tooltips).
  - `focus` (Tab, F6, arrows and the ring: a stop is a hit's row and `part_id`, so a new control is reached once it has a hit with a tip), `spoken` (the tree and messages for a screen reader; made only while `App.listens`; a node's id says what it is, as macOS is told of a move only when the id under the keys changes).
  - `native` + `mac/native.m` (AppKit) and `mac/pictures.m` (ImageIO, clipboard, drops), `menubar` (Twig's commands in the menu bar), `place` (the window's size and place).
  - `settings`(+`_view`), `theme` (DESIGN.md), `shared` (copy to iCloud, and the locked screen for a missing notes folder), `updates`, `agent`, `jobs`, `timing`.
  - `fonts/` (Paper Mono), `icons/`, `Twig.icns`, `resources/` (icon PNG and its SVG source), `getting_started.md`.
- `reicon/` — tag icons (`icons.txt`, `outline.bin`/`.idx`; `gen.py` regenerates).
- `packaging/` — `package.py` (builds `Twig.app`, the `twig-` and `grove-` disk images), the image's layout. `tests/` — the Python checks, `expected/`, `fixtures/`.
- `verify/` black-box CLI checks; `docs/demo/` demo graph; `docs/screenshots/`.

## Entry points & data flow
- `app/main.blood` → `launch()` (`store.blood`): settings, then the graph folder (`GROVE_GRAPH` overrides).
- `App.reload(Reread)`: `Outside`, `Here` keep undo for unchanged pages; `Renamed` clears it.
- Input → `act`/`edit`/`menu` change state → `Effect`s run by `store` → only changed lines written.
- `gen.py` writes `cli/guide_text`, `core/icon_names`, `core/letters`, `app/icon_shapes`, `app/start_text` (`.blood`): edit their sources.
- Settings: `~/Library/Application Support/Grove/settings.json`; all else is Markdown.

## Conventions & gotchas
- Renamed from Grove: what shows says Twig; data folders, bundle id, `GROVE_*`, namespaces and the repo stay `grove`. Never rename an installed `Grove.app`.
- `--shot` leaves HOME alone unless `GROVE_SETTLE` is set (then it installs `twig` in place of Grove's, as a window's launch does).
- Tests: temp `GROVE_GRAPH` and `HOME`, never real notes. App tests use `made_home`/`begin` (`flow_tests.blood`).
- A built app opens a window unless given `--shot`/`--timing`: check the build succeeded first.
- Text slices are bytes and trap inside a character: compare `[u8]` when the byte may not be ASCII.
- `assert` shows values only inside a test body.
- UI: system sans; note bodies and code may be Paper Mono.
- Single-row relayout while typing, undoing and redoing words (`rows.blood`, `retype`); `layout_tests` compares it with a full layout.
- A new page's first block is not yet the page's (`App.blank`): keep or compare a page by `page_doc`, not `doc`.
- The toolkit drops every key unless a view has its own focus: `Msg.Tick` asks for it, first after the first frame (`turn`).
- The toolkit gives only a key event's first letter unless `takes_text` says that text is typed.
- `Block.text_tags` is filled by `derive`: after changing a block's text, `set_content` or `touch` it.
- A `Name: value` line is a field only where a tag on its block/page defines it. Tag chips use NBSP.
- Unedited files are never rewritten; block edits change only their lines.
- Typed text that can't be written goes to `App.keep_typed` (a backup, a lasting notice).
- On exFAT a rename by another spelling fails and still leaves a second entry for the same bytes: never try one.
- A failed save leaves the page unsaved: rename, delete, tag conversion refuse.
- Every write holds `core.lock_folder`; its `std.os.Fd` must be given to `unlock` on every path (no `?` while held).
- Memory commands write only in a folder marked `grove/memory.json`; tests set a temp `HOME`, never the real memory.
- Don't re-add unasked: organizer, chat, publish, relations, cards, themes, tags directory, type popup, icon picker.

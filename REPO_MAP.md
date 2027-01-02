<!-- commit: 3d4833e -->
# twig (repo grove) — fast native outliner (Markdown folders; housekeeping in <graph>/grove/)

## Stack
- Blood 0.0.21 (`~/.blood/bin`), its GPU UI. Python 3.
- macOS 13+, Apple silicon. No iPhone build.

## Commands
- Full headless gate: `scripts/check.sh`. Task flow and review rules: `FACTORY.md`.
`export PATH=$HOME/.blood/bin:$PATH GROVE_NO_OPEN=1 GROVE_GRAPH=$(mktemp -d)`
- Check: `blood check grove.core|grove.cli|grove.app`; test: `blood test grove.core|grove.cli|grove.app`, one file: `blood test app/layout_tests.blood`
- Black-box CLI: `python3 verify/run.py` (builds `bin/twig`)
- Made: `python3 gen.py [--check]`
- CLI against recorded answers: `blood build grove.cli.main --release -o P`, `python3 tests/differential.py P`, `tests/differential_graph.py P` (`--record` rewrites `tests/expected/`)
- exFAT/FAT32 images: `python3 tests/disks.py [test path]` or `-- <cmd>` (runs it with TMPDIR there)
- Typing, scrolling and opening speed: `python3 tests/typing_time.py`
- Speed beside the last Go version (needs go): `python3 tests/against_go.py [--runs N] [--sizes N,..]` (`tests/go/`)
- Search speed on 100,000 blocks: `python3 tests/search_time.py [--app P]`
- Real app, unseen: `python3 tests/menus.py` (menu bar), `screen_reader.py` (VoiceOver), `pictures.py` (pasted, dropped), `keys.py [--app P]`
- Concurrency and memory, black box: `python3 tests/memory.py P [--large N]` (`ONLY=<part of a name>`)
- Package: `python3 packaging/package.py --out D`; then `python3 tests/update.py D [--from Grove.app]...`
- Run (a window: not for agents): `blood run grove.app.main --release`

## Layout
- `core/` — outline engine, no UI. `doc`, `parse`, `serialize`, `ops`, `graph` (index, search, `keep_places`; `find` takes a date in any form, `named` only the exact name, `set_days_apart` renames a second page of a day in memory), `refs`.
  - `disk.blood` — atomic writes, `stat_follow` (`std.sys.Fs.stat` does not follow links: use it). `drive.blood` (FAT/exFAT, listed names), `hold.blood` (moves in place of a swap or between volumes, `.recycle/replaced`). `names.blood` (spellings; tables in `letters.blood`): key a page by `page_key`, not `lower`; move its file by `move_file`.
  - `config.blood` — `grove/config.json`, logseq carry-over. `journal` (page names ↔ files; `day_named` is the one reader of a name as a day; slow, so many links are held against `day_spellings`). `trash`, `rename`, `rename_undo`.
  - `lock` (writers take turns), `merge` (keeps another program's added lines beside unsaved typing).
  - Shared memory: `memory` (remember, retract, init), `recall`, `memory_check`, `memory_import` (+`memory_imported`: the list of what went onto which page), `connect` (agents' instruction blocks), `secrets`.
  - Readers, one each: `tagscan`, `fence`, `tagindex`, `weblink` (web addresses), `picture` (`![](…)` and the file it means), `find` (what a search matches, for the app and `--words`). Supertags: `supertag`, `starter`, `fieldtype`, `fieldedit`, `fieldrename`, `reference`, `tagdelete`, `migrate`, `icons`.
- `cli/` — the twig command (JSON; contract in SPEC.md). `memory.blood` + `memory_more.blood` are `remember`, `recall`, `memory`. `guide.md` is its help and Claude Code's skill. `Twig cli …` runs it too.
- `app/` — the UI. `state` + `act` (pure), `store` (disk, `Effect`s), `follow` (reload), `same_block` (the block an editor goes on in), `rows`/`scene`/`paint` (what is drawn), `window` (draw, input), `main` (entry, `--shot`, `--timing`).
  - `lazy` (a row's place and height told without laying its lines: `need_lines(i)` before reading `laid`).
  - `edit`, `input`, `inline`, `layout`, `metrics`; `menu`, `panes` (right sidebar), `lists` (All pages, Trash), `table`, `types`, `definition`, `reference`, `diagrams`.
  - `pictures` (what a picture's file holds, its place in a laid text, the panels; `look_at_pictures` asks the disk), `picture_add` (paste, drop), `photos` (pixels near the screen). A laid line has its own `top` and `h`: never multiply by `line_h`.
  - `submenu` (nested menus: made again from the act that opened them), `options` (a select field's chips), `found` (search rows), `tasks`, `due` (`/due`, its calendar), `tips` (tooltips).
  - `focus` (Tab, F6, arrows, the ring: a stop is a hit's row and `part_id`; a new control needs a hit with a tip), `spoken` (what a screen reader is told; made only while `App.listens`; macOS hears of a move only when the node id under the keys changes).
  - `native` + `mac/native.m` (AppKit, its accessibility tree) and `mac/pictures.m` (ImageIO, clipboard, drops), `menubar` (Twig's commands in the menu bar), `place` (the window's size and place).
  - `settings`(+`_view`), `theme` (DESIGN.md), `shared` (copy to iCloud, and the locked screen for a missing notes folder), `updates`, `agent`, `jobs`, `timing`.
  - `fonts/` (Podkova, Paper Mono), `icons/`, `Twig.icns`, `resources/` (icon PNG, SVG), `getting_started.md`.
- `reicon/` — tag icons (`icons.txt`, `outline.bin`/`.idx`; `gen.py` regenerates).
- `packaging/` — `podkova.py` (makes `app/fonts/Podkova-*`; needs fontTools), `package.py` (builds `Twig.app`, the `twig-` and `grove-` disk images), the image's layout. `tests/` — the Python checks, `expected/`, `fixtures/`.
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
- Fonts: notes `Family.Text` (`textFont`), interface `Family.Ui` (`interfaceFont`; empty: the notes', in their slots). Code is Paper Mono. `sized`: each font's sizes; `ts.label`: interface words on a note's line; `ts.asked`: the size asked for. Podkova gone: the system's font stands in (`look_for_fonts`).
- Single-row relayout while typing, undoing and redoing words (`rows.blood`, `retype`); `layout_tests` compares it with a full layout.
- A new page's first block is not yet the page's (`App.blank`): keep or compare a page by `page_doc`, not `doc`.
- The toolkit drops every key unless a view has its own focus: `Msg.Tick` asks for it, first after the first frame (`turn`).
- The toolkit gives only a key event's first letter unless `takes_text` says that text is typed.
- `Block.text_tags` is filled by `derive`: after changing a block's text, `set_content` or `touch` it.
- A `Name: value` line is a field only where a tag on its block/page defines it. Tag chips use NBSP.
- Unedited files are never rewritten; block edits change only their lines.
- Typed text that can't be written goes to `App.keep_typed`.
- On exFAT never rename by another spelling: it fails and leaves a second entry.
- A failed save leaves the page unsaved: rename, delete, tag conversion refuse.
- Every write holds `core.lock_folder`; its `std.os.Fd` must be given to `unlock` on every path (no `?` while held).
- Memory commands write only in a folder marked `grove/memory.json`; tests set a temp `HOME`, never the real memory.
- Don't re-add unasked: organizer, chat, publish, relations, cards, themes, tags directory, type popup, icon picker.

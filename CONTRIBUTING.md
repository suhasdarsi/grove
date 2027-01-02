# Contributing to Twig

Thanks for wanting to help. Twig is small and young; bug reports, fixes and
focused features are all welcome.

## Ground rules

1. **Never damage a person's notes.** A file that was not edited is never
   rewritten. Editing one block changes only that block's lines. Any change to
   parsing or writing needs a test that proves this still holds.
2. **Blood only.** The app, the core and the command line are written in
   [Blood](https://github.com/anomalyco/blood); the scripts around them in
   Python 3, standard library only. No webview, no JavaScript. The app calls
   macOS through C functions only where Blood has no way to.
3. **Behaviour follows Logseq.** Where `SPEC.md` is silent, do what Logseq
   does and say in the pull request what you checked.
4. **Looks follow `DESIGN.md`.** Sizes and colours come from the one scale and
   token set in `app/theme.blood`; do not set ad-hoc values in views.
5. **Tests only ever write to temporary folders.**

## Setting up

You need Blood 0.0.21 on your `PATH`, Python 3 and the Xcode command line
tools. macOS on Apple silicon only.

```sh
git clone https://github.com/suhasdarsi/grove
cd grove
blood test grove.core grove.cli grove.app     # core, command line and headless interface tests
python3 verify/run.py                         # black-box checks of the core
blood run grove.app.main --release            # run the app
```

Useful settings when running the app:

| Variable | Effect |
| --- | --- |
| `GROVE_GRAPH=/path` | open this folder instead of the saved one |
| `GROVE_THEME=light\|dark` | force a theme for this run |
| `GROVE_WINDOW=1440x900` | size of the first window |
| `GROVE_NO_OPEN=1` | never open a window or another program |

## Where things live

| Folder | What | How it is tested |
| --- | --- | --- |
| `core/` | parsing, writing, outline operations, graph index, search, undo. No UI. | `blood test grove.core` and `verify/run.py` |
| `cli/` | JSON command-line tool over `core` (contract in `SPEC.md`) | `blood test grove.cli`, `verify/run.py`, `tests/differential*.py` |
| `app/` | the interface. `act` changes state, `store` does the disk, `scene` paints. | `blood test grove.app` (headless) |
| `packaging/` | `Twig.app`, the disk image and its checksums | `tests/update.py` |

Put behaviour in `core/` whenever it can live there: it is the part that is
cheap to test and hard to get wrong twice.

`cli/guide_text.blood`, `core/icon_names.blood`, `app/icon_shapes.blood` and
`app/start_text.blood` are written by `gen.py`. Change what they are made from
and run `python3 gen.py`.

## The recorded answers

`tests/expected/` holds what the twig command answered, and every file it
left, over thousands of random notes and commands:

```sh
blood build grove.cli.main --release -o /tmp/twig
python3 tests/differential.py /tmp/twig
python3 tests/differential_graph.py /tmp/twig
python3 tests/disks.py -- python3 tests/differential_graph.py /tmp/twig   # exFAT and FAT32
```

A difference means a change of behaviour. If it is meant, look at what
differs, then record again with `--record`.

## Before you open a pull request

```sh
python3 gen.py --check
blood check grove.core && blood check grove.cli && blood check grove.app
blood test grove.core && blood test grove.cli && blood test grove.app
python3 verify/run.py             # "49 passed, 0 failed" or more
python3 tests/disks.py            # if you touched how files are written
python3 tests/typing_time.py      # if you touched typing, layout or painting
python3 scripts/laws.py           # if you touched notes, tasks, habits or the keys
python3 tests/use.py              # if a person can see or press what you changed
```

- **Use what you changed in the running app**, with the pointer and the keys,
  before you hand it over; it is used again in review. `tests/use.py` does
  this unseen: its window is clear and behind all others. Give what you add a
  scene there that checks, after each step, what is on the screen and what is
  in the file, and say which scenes you ran. "Not checked in a real window"
  means not ready to release.

- **Keep the laws.** `LAWS.md` says what Twig always does. `scripts/laws.py`
  tries each with cases made up at random, and `scripts/check.sh` runs it. A
  broken one is told in its own words, with the fewest steps found that break it
  and a command that does them again (`--again`). You may add a law, with its
  check; only the owner loosens or removes one.
- Add a test that fails without your change. For a bug, reproduce it first.
- Keep Twig fast: nothing should get slower.
- One topic per pull request, with a short description of what changed and
  how you checked it. Add a line to `CHANGELOG.md` under an "Unreleased"
  heading.
- For anything larger than a fix, open an issue first so we can agree on the
  behaviour before you write it.

## Releasing

1. Set the version in `app/settings_view.blood`, `cli/package.blood` and
   `core/package.blood`, and head `CHANGELOG.md` with it.
2. `python3 scripts/laws.py --long`: twelve times the cases of `check.sh`, and
   other ones each time, as in every review (`FACTORY.md`). A version is not released while a law is broken.
3. `python3 packaging/package.py --out build`, then
   `python3 tests/update.py build`.
4. `python3 tests/use.py --app build/Twig.app/Contents/MacOS/Twig`: the app as
   it will be released, used as a person would. Every scene has to pass. A
   change it has no scene for is used by hand first; one that was not checked
   in a real window is not released.
5. Attach `twig-<version>-arm64.dmg`, `grove-<version>-arm64.dmg` and
   `checksums.txt` to a GitHub release tagged `v<version>`. Installed copies of
   Grove look for the `grove-` name; Twig takes either.

## Reporting a bug

Please include: what you did, what you expected, what happened, your macOS
version, and if a file was involved, the smallest Markdown file that shows
the problem (with anything private removed).

## Licence

By contributing you agree that your work is released under the MIT licence in
`LICENSE`.

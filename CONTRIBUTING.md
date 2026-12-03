# Contributing to Grove

Thanks for wanting to help. Grove is small and young; bug reports, fixes and
focused features are all welcome.

## Ground rules

1. **Never damage a person's notes.** A file that was not edited is never
   rewritten. Editing one block changes only that block's lines. Any change to
   parsing or writing needs a test that proves this still holds.
2. **Go and MyGo only.** No cgo, no webview, no JavaScript, no Rust.
3. **Behaviour follows Logseq.** Where `SPEC.md` is silent, do what Logseq
   does and say in the pull request what you checked.
4. **Looks follow `DESIGN.md`.** Sizes and colours come from the one scale and
   token set in `app/theme.go`; do not set ad-hoc values in views.
5. **Tests only ever write to temporary folders.**

## Setting up

You need Go 1.27 or newer. On macOS, nothing else.

```sh
git clone https://github.com/suhasdarsi/grove
cd grove
go test ./...                 # core and headless interface tests
python3 verify/run.py         # black-box checks of the core (Python 3, no packages)
cd app && go tool mygo dev    # run the app with live reload
```

Useful settings when running the app:

| Variable | Effect |
| --- | --- |
| `GROVE_GRAPH=/path` | open this folder instead of the saved one |
| `GROVE_THEME=light\|dark` | force a theme for this run |
| `GROVE_WINDOW=1440x900` | size of the first window |

## Where things live

| Folder | What | How it is tested |
| --- | --- | --- |
| `core/` | parsing, writing, outline operations, graph index, search, undo. Imports nothing from MyGo. | `go test ./core` and `verify/run.py` |
| `cmd/grove/` | JSON command-line tool over `core` (contract in `SPEC.md`) | `verify/run.py` |
| `app/` | the interface. Views are functions of state; every edit goes through a `core` operation. | `go test ./app` (headless, with pixel checks) |
| `e2e/` | drives the built app in a real window | `CGO_ENABLED=0 go test -count=1 -tags e2e ./e2e -v` |

Put behaviour in `core/` whenever it can live there: it is the part that is
cheap to test and hard to get wrong twice.

The real-window tests open Grove windows on your screen for about 25 seconds
and use the system clipboard (they restore its text). They are macOS only.
The README's screenshots are rendered headless from `docs/demo`:
`cd app && GROVE_SHOTS=../docs/screenshots go test . -run TestReadmeShots`.

## Before you open a pull request

```sh
gofmt -l .                        # prints nothing
go vet ./... && go vet -tags e2e ./e2e
go test -count=1 ./...
python3 verify/run.py             # "49 passed, 0 failed" or more
CGO_ENABLED=0 go test -count=1 -tags e2e ./e2e -v   # if you touched app/ on macOS; opens real windows (people only, see AGENTS.md)
```

- Add a test that fails without your change. For a bug, reproduce it first.
- Keep Grove fast: compare
  `CGO_ENABLED=0 go test ./app -run '^$' -bench Suite -benchtime=10x -count=3`
  before and after your change (open, typing, search, backlinks, save and
  undo on 1,000 to 100,000 blocks); nothing should get slower.
- One topic per pull request, with a short description of what changed and
  how you checked it. Add a line to `CHANGELOG.md` under an "Unreleased"
  heading.
- For anything larger than a fix, open an issue first so we can agree on the
  behaviour before you write it.

## Reporting a bug

Please include: what you did, what you expected, what happened, your macOS
version, and if a file was involved, the smallest Markdown file that shows
the problem (with anything private removed).

## Licence

By contributing you agree that your work is released under the MIT licence in
`LICENSE`.

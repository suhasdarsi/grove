# Rules for automated agents working on Twig

These apply to every AI agent (and any script an agent starts) working in
this repository. They exist because the owner works on the same machine.

## 1. Never take over the owner's screen

- Nothing an agent runs may open a window on the owner's desktop, take
  keyboard focus, move the pointer or switch desktops. This includes tests,
  screenshots, builds launched "to check", and `blood run grove.app.main`.
  A built app opens a window unless it is given `--shot` or `--timing`; check
  that the build succeeded first, because an old program ignores an option it
  does not know.
- The default checks are headless: `blood check`, `blood test` (no window),
  and `python3 verify/run.py`, with `GROVE_NO_OPEN=1`. Use these.
- Real-window runs and real-window screenshots are **off for agents** on the
  owner's desktop. Run them only (a) on a separate computer or virtual
  machine, or (b) when the owner has said, for that occasion, that their
  screen is free.
- Screenshots for review come from the headless renderer (`--shot`).
- Never touch a Twig window or process you did not start. Never open, move
  or replace anything in `/Applications`.

## 2. Run each check once

- One full headless run per commit, by whoever made the commit. Do not
  re-run a passing suite "to be sure".
- The reviewer checks the diff and the reported output, and re-runs only
  what the evidence does not cover. The reviewer does not repeat the
  author's passing runs.
- Never loop a suite to count flakes. A test that fails once is reported
  with its output and fixed or quarantined; it is not re-run until green.
- While iterating, run the one package or test you are changing
  (`blood test app/layout_tests.blood`), and the full suite once at the end.

## 3. The rest

- Tests never read or write a real notes folder: always a temporary
  `GROVE_GRAPH`, and a temporary `HOME`.
- `DESIGN.md`, `SPEC.md` and `verify/` belong to the reviewer.
- Commit locally; the reviewer pushes and releases. The one exception: a
  factory task thread (`FACTORY.md`) pushes its own branch and opens a PR once
  review passes. Merging and releasing stay with the owner.

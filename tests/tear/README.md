# Shared library model

Run from the repository root on macOS or Linux with Go, npm and Bun available.
The script builds a headless test host and installs Tear in a disposable
directory. The Go host uses temporary notes. It reads commands from stdin
and writes the observed document and filesystem state back as JSON lines.

```sh
tests/tear/run.sh --seed 101 --runs 200
```

The model simulates a provider replacing a file, preserving its timestamp,
evicting or downloading a second page, and evicting graph settings. It
also toggles a favorite. Each action goes through the real graph watcher
or settings code. The model checks that the displayed page matches disk,
an evicted note stays cached, existing favorites survive and Grove never
creates a second settings file beside an offline copy.

Replay the two-step settings failure (evict settings, then star a page)
with the fixed code to check that it now passes.

```sh
tests/tear/run.sh --replay tpbt1_VFBCVAEBHOY9Un7PMMUCAAIFAAAAAAABBAAAAACipPqZ
```

This covers sequential provider events between polls. Live iCloud transfers,
OS permissions and writes racing inside a single system call are outside
the model.

The Go host also organizes the replaced page into a Topic and exercises
undo on favorite actions. It checks the tag table and observation index
after each step, using a fixed observation without contacting Claude.

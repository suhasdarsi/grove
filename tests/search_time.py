#!/usr/bin/env python3
"""How long search takes on 100,000 blocks: the last letter typed in the search panel, and
`twig search --words`.

Builds the release app into a new folder, then runs it headless with a temporary HOME and notes.
`--app P` times a program built before, which must know `--timing WORDS search` (any other would
open a window). Run it from the repository root with blood on the PATH and nothing else busy.
"""
import argparse
import os
import re
import subprocess
import sys
import tempfile
import time

BLOCKS = 100_000
PAGES = 1_000
THINGS = ["water", "garden", "timer", "invoice", "letter", "kettle", "ladder", "market"]
# Nothing; a few blocks; every block; two words apart; the same two together; not ASCII.
WORDS = ["zzyzx", "rare thing", "number", "garden block", "block number", "café"]


def notes(folder):
    os.makedirs(folder + "/pages")
    os.makedirs(folder + "/journals")
    n = 0
    for p in range(PAGES):
        with open(f"{folder}/pages/Page {p}.md", "w") as f:
            for i in range(BLOCKS // PAGES):
                more = "a rare thing" if n % 20_011 == 0 else "the café" if n % 9 == 0 else "with **bold**"
                f.write(f"{chr(9) if i % 10 else ''}- block number {n} about the {THINGS[n % 8]}, {more}, "
                        f"a [[Page {n * 7 % PAGES}]] and #tag{n % 40}\n")
                n += 1


def main():
    opts = argparse.ArgumentParser()
    opts.add_argument("--app")
    app = opts.parse_args().app
    with tempfile.TemporaryDirectory(prefix="grove-search-") as tmp:
        if not app:
            app = os.path.join(tmp, "grove")
            built = subprocess.run(["blood", "build", "grove.app.main", "--release", "-o", app],
                                   capture_output=True, text=True)
            if built.returncode != 0 or not os.path.exists(app):
                sys.exit("the build failed:\n" + built.stdout[-2000:] + built.stderr[-2000:])
        graph, home = os.path.join(tmp, "notes"), os.path.join(tmp, "home")
        notes(graph)
        os.makedirs(home)
        env = {"HOME": home, "PATH": "/usr/bin:/bin", "TMPDIR": home, "GROVE_GRAPH": graph,
               "GROVE_NO_OPEN": "1", "GROVE_FONTS": os.path.abspath("app/fonts")}
        done = subprocess.run([app, "--timing", "|".join(WORDS), "search"], env=env, capture_output=True, text=True, timeout=900)
        rows = re.findall(r"search_us=(\d+) least_us=(\d+) most_us=(\d+) draw_us=(\d+) lines=(\d+) words=(.*)", done.stderr)
        if done.returncode != 0 or len(rows) != len(WORDS):
            sys.exit(f"the run failed: {done.stderr[-600:]}")
        for mid, least, most, draw, lines, words in rows:
            print(f"{words:>14}: {int(mid) / 1000:7.1f} ms ({int(least) / 1000:.1f} to {int(most) / 1000:.1f})   "
                  f"draw {int(draw) / 1000:5.1f} ms   {lines} lines")
        for words in WORDS[1], WORDS[3]:
            took = []
            for _ in range(5):
                began = time.monotonic()
                subprocess.run([app, "cli", "search", graph, words, "--words"], env=env, capture_output=True, check=True)
                took.append((time.monotonic() - began) * 1000)
            took.sort()
            print(f"twig search --words \"{words}\": {took[2]:.0f} ms ({took[0]:.0f} to {took[4]:.0f})")


if __name__ == "__main__":
    main()

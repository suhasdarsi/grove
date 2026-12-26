#!/usr/bin/env python3
"""How long opening a page and typing one character take, on pages of many sizes.

Builds the release app into a new folder (so a stale program is never run: it would not know
--timing and would open a window), then runs it headless with a temporary HOME and notes.
Fails when typing on a long page is slow. Run it from the repository root with blood on the PATH.
"""
import os
import re
import subprocess
import sys
import tempfile

SIZES = [100, 1_000, 10_000]
# Milliseconds a key may take on the longest page, and how much longer than on the shortest.
MOST_MS = 3.0
MOST_MORE_MS = 2.0


def notes(folder, blocks):
    os.makedirs(folder + "/pages")
    os.makedirs(folder + "/journals")
    with open(folder + "/pages/big.md", "w") as f:
        for i in range(blocks):
            indent = "\t" if i % 10 else ""
            f.write(f"{indent}- block number {i} with **bold**, a [[link]] and #tag\n")


def main():
    sizes = [int(a) for a in sys.argv[1:]] or SIZES
    with tempfile.TemporaryDirectory(prefix="grove-typing-") as tmp:
        app = os.path.join(tmp, "grove")
        built = subprocess.run(["blood", "build", "grove.app.main", "--release", "-o", app],
                               capture_output=True, text=True)
        if built.returncode != 0 or not os.path.exists(app):
            sys.exit("the build failed:\n" + built.stdout[-2000:] + built.stderr[-2000:])
        keys = {}
        for n in sizes:
            graph, home = os.path.join(tmp, f"g{n}"), os.path.join(tmp, f"home{n}")
            notes(graph, n)
            os.mkdir(home)
            env = {"HOME": home, "PATH": "/usr/bin:/bin", "TMPDIR": home, "GROVE_GRAPH": graph,
                   "GROVE_NO_OPEN": "1", "GROVE_FONTS": os.path.abspath("app/fonts")}
            done = subprocess.run([app, "--timing", "big"], env=env, capture_output=True,
                                  text=True, timeout=600)
            found = dict(re.findall(r"(\w+)=(\w+)", done.stderr))
            if done.returncode != 0 or found.get("typed") != "true":
                sys.exit(f"{n} blocks: the run failed: {done.stderr[-600:]}")
            ms = {k[:-3]: int(v) / 1000 for k, v in found.items() if k.endswith("_us")}
            keys[n] = ms["key"]
            print(f"{n:>7} blocks: open {ms['open']:8.1f} ms   key {ms['key']:6.2f} ms "
                  f"(edit {ms['edit']:.2f})   draw {ms['draw']:5.2f} ms")
    most, least = keys[max(keys)], keys[min(keys)]
    if most > MOST_MS or most - least > MOST_MORE_MS:
        sys.exit(f"typing is slow on a long page: {most:.1f} ms against {least:.1f} ms")


if __name__ == "__main__":
    main()

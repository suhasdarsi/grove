#!/usr/bin/env python3
"""Twig against the last Go version (tag v0.31.2), measured the same way on the same notes.

    python3 tests/against_go.py [--runs N] [--sizes 1000,10000,100000] [--app PROGRAM] [--go PROGRAM]

With --app or --go that program is used (or, for --go, made and kept) rather than built. Otherwise
builds both into a temporary folder (needs blood and go on the PATH, and the tag in this clone),
writes one set of notes, and runs the two in turn, never together, with a temporary HOME. Run it
with nothing else busy. app/timing.blood and tests/go/against_test.go take the same steps. Each
figure is the median of the runs, with the least and the most.

  launch  from starting the program to its first frame, on a folder of pages of 50 blocks
  ready   the same without the renderer: Twig opens the GPU, which Go headless never does
  open    going to a page of that many blocks, with its first frame
  key     one character typed or taken away on that page, until its frame's pixels are drawn
  cpu     processor time of a key and its frame, all threads: headless, Twig then waits for the
          GPU to finish the picture, and Go draws the part that changed on the CPU
  hold    a save after a key: how long the window waits for it
  disk    the same save until the file is on the disk
  next    the key after a save
  undo    a typed word undone, with its frame
  untag   a letter typed onto a tag undone: the tags change, so all rows are looked at again
  memory  the program's footprint, as macOS counts it, 2 s after its first frame
"""
import argparse
import concurrent.futures
import datetime
import os
import re
import shutil
import statistics
import subprocess
import sys
import tempfile
import time

TAG = "v0.31.2"
GO_ARGS = ["-test.run", "^TestAgainst$"]
MEASURES = ["launch", "ready", "open", "key", "cpu", "hold", "disk", "next", "undo", "untag", "memory"]
KEYS = 1000


def many_pages(folder, blocks):
    """Pages of 50 blocks with two links and a tag each, a tenth of them days: Go's own suite's."""
    os.makedirs(folder + "/pages")
    os.makedirs(folder + "/journals")
    pages = blocks // 50
    for i in range(pages):
        lines = [f"- page {i} starts here, under [[hub]]"]
        lines += [f"{chr(9) if k % 5 else ''}- block {k} of page {i}, see [[page {(i * 7 + k) % pages:05d}]] "
                  f"and [[page {(i * 13 + k * 3) % pages:05d}]] #tag{k % 40}" for k in range(1, 50)]
        day = datetime.date(2026, 11, 30) - datetime.timedelta(days=i)
        name = f"journals/{day:%Y_%m_%d}" if i % 10 == 9 else f"pages/page {i:05d}"
        with open(f"{folder}/{name}.md", "w") as f:
            f.write("\n".join(lines) + "\n")
    with open(folder + "/pages/hub.md", "w") as f:
        f.write("- the hub\n")


def one_page(folder, blocks):
    os.makedirs(folder + "/pages")
    with open(folder + "/pages/big.md", "w") as f:
        for i in range(blocks):
            f.write(f"{chr(9) if i % 10 else ''}- block number {i} with **bold**, a [[link]] and #tag\n")


def run(args, **more):
    done = subprocess.run(args, capture_output=True, text=True, **more)
    if done.returncode != 0:
        sys.exit(f"{' '.join(args)} failed:\n{(done.stdout + done.stderr)[-2000:]}")
    return done.stdout


def build_go(tmp):
    """Go's program for the measures, with a clock round MyGo's CPU drawing."""
    src = tmp + "/go"
    os.makedirs(src)
    tar = subprocess.run(["git", "archive", TAG], capture_output=True, check=True).stdout
    subprocess.run(["tar", "-x", "-C", src], input=tar, check=True)
    kit = run(["go", "list", "-m", "-f", "{{.Dir}}", "github.com/egoist/mygo"], cwd=src).strip()
    shutil.copytree(kit, tmp + "/mygo", copy_function=shutil.copyfile)
    subprocess.run(["chmod", "-R", "u+w", tmp + "/mygo"], check=True)
    path = tmp + "/mygo/ui/headless.go"
    with open(path) as f:
        text = f.read()
    drawn = "\th.img.Render(s)\n"
    if text.count(drawn) != 1:
        sys.exit("MyGo's headless drawing is not where it was")
    text = text.replace(drawn, "\tfrom := time.Now()\n" + drawn + "\tRastering += time.Since(from)\n")
    with open(path, "w") as f:
        f.write(text + "\n// Rastering is how long drawing on the CPU took.\nvar Rastering time.Duration\n")
    run(["go", "mod", "edit", "-replace", "github.com/egoist/mygo=../mygo"], cwd=src)
    shutil.copy("tests/go/against_test.go", src + "/app/against_test.go")
    run(["go", "test", "-c", "-o", tmp + "/go-twig", "./app"], cwd=src, env={**os.environ, "CGO_ENABLED": "0"})
    return [tmp + "/go-twig", *GO_ARGS]


def build_blood(tmp):
    run(["blood", "build", "grove.app.main", "--release", "-o", tmp + "/twig"])
    return [tmp + "/twig"]


def one(kind, command, graph, home, page, what):
    """One run of a program: its figures in milliseconds, or its memory in MB."""
    os.makedirs(home, exist_ok=True)
    env = {"HOME": home, "PATH": "/usr/bin:/bin", "TMPDIR": home, "GROVE_GRAPH": graph, "GROVE_NO_OPEN": "1",
           "GROVE_FONTS": os.path.abspath("app/fonts"), "AGAINST_PAGE": page, "AGAINST_WHAT": what}
    args = command if kind == "Go" else command + ["--timing", page, what]
    began = time.perf_counter()
    p = subprocess.Popen(args, env=env, cwd=home, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    said = p.stderr.readline()
    first = (time.perf_counter() - began) * 1000
    if not said.startswith("first drawing_us="):
        sys.exit(f"{kind} did not start: {said}{p.stderr.read()[-1500:]}")
    if what.startswith("keys:"):
        p.stderr.read()
        _, status, used = os.wait4(p.pid, 0)
        p.returncode = os.waitstatus_to_exitcode(status)
        if p.returncode != 0:
            sys.exit(f"{kind} failed while typing")
        return {"cpu": (used.ru_utime + used.ru_stime) * 1000}
    if what == "rest":
        time.sleep(2)
        text = run(["/usr/bin/footprint", str(p.pid)])
        p.kill()
        p.wait()
        size, unit = re.search(r"Footprint: ([\d.]+) (KB|MB|GB)", text).groups()
        return {"launch": first, "ready": first - int(said.split("=")[1]) / 1000, "memory": float(size) * {"KB": 1 / 1024, "MB": 1, "GB": 1024}[unit]}
    text = p.stderr.read()
    if p.wait() != 0 or "typed=true" not in text:
        sys.exit(f"{kind} failed: {text[-1500:]}{p.stdout.read()[-1500:]}")
    return {k: int(v) / 1000 for k, v in re.findall(r"(\w+)_us=(\d+)", text)}


def main():
    ask = argparse.ArgumentParser()
    ask.add_argument("--runs", type=int, default=7)
    ask.add_argument("--sizes", default="1000,10000,100000")
    ask.add_argument("--app", help="a Twig built already, in place of this tree's")
    ask.add_argument("--go", help="where Go's program is, or is to be kept once built")
    asked = ask.parse_args()
    with tempfile.TemporaryDirectory(prefix="twig-against-") as tmp:
        with concurrent.futures.ThreadPoolExecutor() as both:
            made = asked.go and os.path.exists(asked.go)
            go = both.submit(lambda: [os.path.abspath(asked.go), *GO_ARGS] if made else build_go(tmp))
            twig = [os.path.abspath(asked.app)] if asked.app else both.submit(build_blood, tmp).result()
            if asked.go and not made:
                shutil.copy(go.result()[0], asked.go)
            programs = {"Go": go.result(), "Twig": twig}
        print(f"{'blocks':>7} {'':7} {'Go ' + TAG:>26} {'Twig':>26}   Twig/Go")
        for n in map(int, asked.sizes.split(",")):
            many_pages(f"{tmp}/many{n}", n)
            got = {k: {m: [] for m in MEASURES} for k in programs}
            for i in range(asked.runs):
                order = list(programs.items())
                for kind, command in order if i % 2 else order[::-1]:
                    # A page typed on is written, so each run has its own copy.
                    page = f"{tmp}/one{n}-{kind}-{i}"
                    one_page(page, n)
                    found = one(kind, command, page, f"{tmp}/home-{kind}", "big", "against")
                    spent = [one(kind, command, page, f"{tmp}/home-{kind}", "big", f"keys:{k}")["cpu"] for k in (0, KEYS)]
                    found["cpu"] = (spent[1] - spent[0]) / KEYS
                    found.update(one(kind, command, f"{tmp}/many{n}", f"{tmp}/home-{kind}", "hub", "rest"))
                    for m, v in found.items():
                        got[kind][m].append(v)
                    shutil.rmtree(page)
            for m in MEASURES:
                a, b = got["Go"][m], got["Twig"][m]
                shown = [f"{statistics.median(x):8.2f} ({min(x):.2f}–{max(x):.2f})" for x in (a, b)]
                print(f"{n:>7} {m:7} {shown[0]:>26} {shown[1]:>26}   {statistics.median(b) / statistics.median(a):.2f}", flush=True)


if __name__ == "__main__":
    main()

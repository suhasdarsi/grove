#!/usr/bin/env python3
"""How long opening a page, typing one character and scrolling a step take, on pages of
many sizes; opening a day, Enter on it and launch, in a folder with many links to days; and
opening, scrolling and ticking in a long list of open tasks, and in habits with years of days.

Builds the release app into a new folder (so a stale program is never run: it would not know
--timing and would open a window), then runs it headless with a temporary HOME and notes.
Fails when typing on a long page is slow, a day costs much more than a page, or a long list of
tasks scrolls much slower than a short one. Run it from the repository root with blood on the PATH.
"""
import datetime
import os
import re
import subprocess
import sys
import tempfile

SIZES = [100, 1_000, 10_000]
# Milliseconds a key may take on the longest page, and how much longer than on the shortest.
MOST_MS = 3.0
MOST_MORE_MS = 2.0
# How much longer a day may take than a page of the same folder, to open and for Enter; and
# launch, than in the same folder with links to pages in place of days.
DAY_MORE_MS = 8.0
LAUNCH_MORE_MS = 40.0
DAYS = 1_400
# Open tasks: how many, and how much longer a step of scrolling may take in the longest list.
TASKS = [200, 5_000]
TASKS_MORE_MS = 2.0
# Habits: how many, with how many years of days each; how long the list and a tick in it may take;
# and how much longer a launch, a page, a key and a step may take with them than without.
HABITS, YEARS = 20, 5
HABITS_MS = 25.0
HABITS_LAUNCH_MORE_MS = 25.0
HABITS_MORE_MS = 1.0


def notes(folder, blocks):
    os.makedirs(folder + "/pages")
    os.makedirs(folder + "/journals")
    with open(folder + "/pages/big.md", "w") as f:
        for i in range(blocks):
            indent = "\t" if i % 10 else ""
            f.write(f"{indent}- block number {i} with **bold**, a [[link]] and #tag\n")


def ordinal(n):
    return f"{n}{'th' if 10 < n < 14 else {1: 'st', 2: 'nd', 3: 'rd'}.get(n % 10, 'th')}"


def dated_notes(folder, dates):
    """400 pages of 50 blocks, each with a link to one of many days, written five ways."""
    os.makedirs(folder + "/pages")
    os.makedirs(folder + "/journals")
    first = datetime.date(2023, 1, 1)
    ways = [
        lambda d: d.isoformat(),
        lambda d: f"{d:%b} {ordinal(d.day)}, {d.year}",
        lambda d: f"{d:%b} {d.day}, {d.year}",
        lambda d: f"{d:%B} {d.day}, {d.year}",
        lambda d: f"{d:%d-%m-%Y}",
    ]
    at = 0
    for p in range(400):
        with open(f"{folder}/pages/Page {p}.md", "w") as f:
            for i in range(50):
                n = at * 7919 % DAYS
                name = ways[at % 5](first + datetime.timedelta(days=n)) if dates else f"Topic {n}"
                f.write(f"- block {i} of {p} on [[{name}]] with [[Page {(p + i) % 400}]]\n")
                at += 1
    for i in range(DAYS // 2):
        with open(f"{folder}/journals/{first + datetime.timedelta(days=i):%Y_%m_%d}.md", "w") as f:
            f.write("- a note of the day\n" * 6)


def task_notes(folder, count):
    """Tasks of every kind, 20 on a page, due from ten days ago to some months ahead, or never."""
    os.makedirs(folder + "/pages")
    os.makedirs(folder + "/journals")
    today = datetime.date.today()
    for p in range(count // 20):
        with open(f"{folder}/pages/Page {p}.md", "w") as f:
            for n in range(p * 20, p * 20 + 20):
                f.write(f"- {('TODO', 'DOING', 'WAITING')[n % 7 % 3]} {'[#A] ' if n % 5 == 0 else ''}task {n} with [[a link]] and #tag\n")
                if n % 4:
                    f.write(f"\t- Due: {today + datetime.timedelta(days=n * 7 % 90 - 10)}\n")
                if n % 9 == 1:
                    f.write("\t- Repeat: every week\n")


def tasks(app, tmp):
    """Open tasks: coming to it, a step of the wheel, and a tick."""
    steps = {}
    for n in TASKS:
        graph = os.path.join(tmp, f"tasks{n}")
        task_notes(graph, n)
        runs = [timed(app, graph, os.path.join(tmp, f"home-tasks{n}"), "any", f"{n} tasks", "tasks") for _ in range(3)]
        ms = {k: min(r[k] for r in runs) for k in runs[0]}
        steps[n] = ms["scroll"]
        print(f"{n:>7} tasks: open {ms['open']:6.2f} ms   scroll {ms['scroll']:5.2f} ms   tick {ms['tick']:5.2f} ms")
    if steps[max(TASKS)] - steps[min(TASKS)] > TASKS_MORE_MS:
        sys.exit("a long list of tasks scrolls slowly")


def habit_notes(folder):
    """Habits of every kind, each missed now and then, with years of days."""
    today = datetime.date.today()
    for n in range(HABITS):
        how = ("every day", "every weekday", "3 times a week", "every Mon, Thu")[n % 4]
        months = {}
        for back in range(1, 365 * YEARS):
            day = today - datetime.timedelta(days=back)
            if (back * 7 + n) % (29 + n) and (n % 4 != 2 or back % 2):
                months.setdefault(f"{day:%Y-%m}", []).append(day.day)
        with open(f"{folder}/pages/Habit {n}.md", "w") as f:
            f.write(f"#Habit\nRepeat: {how}\n\n- History\n")
            f.writelines(f"\t- {m}: {', '.join(map(str, sorted(d)))}\n" for m, d in months.items())


def habits(app, tmp):
    """The list of habits, and what having them costs everywhere else."""
    best = {}
    for kind in ("without", "with"):
        graph = os.path.join(tmp, kind)
        notes(graph, 1_000)
        if kind == "with":
            habit_notes(graph)
        runs = [timed(app, graph, os.path.join(tmp, "home-" + kind), "big", f"a page {kind} habits") for _ in range(3)]
        best[kind] = ms = {k: min(r[k] for r in runs) for k in runs[0]}
        print(f"{kind:>7} {HABITS} habits of {YEARS} years: launch {ms['launch']:.1f} ms   open {ms['open']:.1f} ms   key {ms['key']:.2f} ms   scroll {ms['scroll']:.2f} ms")
    runs = [timed(app, os.path.join(tmp, "with"), os.path.join(tmp, "home-with"), "any", "habits", "habits") for _ in range(3)]
    ms = {k: min(r[k] for r in runs) for k in runs[0]}
    print(f"{'':>7} the list: open {ms['open']:.2f} ms   scroll {ms['scroll']:.2f} ms   tick {ms['tick']:.2f} ms")
    more = {k: best["with"][k] - best["without"][k] for k in best["with"]}
    if max(ms["open"], ms["tick"]) > HABITS_MS or more["launch"] > HABITS_LAUNCH_MORE_MS or max(more["open"], more["key"], more["scroll"]) > HABITS_MORE_MS:
        sys.exit(f"habits are slow: {ms}, and more than without them by {more}")


def timed(app, graph, home, page, what, *more):
    """What one run with --timing measured, in milliseconds."""
    os.makedirs(home, exist_ok=True)
    env = {"HOME": home, "PATH": "/usr/bin:/bin", "TMPDIR": home, "GROVE_GRAPH": graph,
           "GROVE_NO_OPEN": "1", "GROVE_FONTS": os.path.abspath("app/fonts")}
    done = subprocess.run([app, "--timing", page, *more], env=env, capture_output=True, text=True, timeout=600)
    found = dict(re.findall(r"(\w+)=(\w+)", done.stderr))
    if done.returncode != 0 or found.get("typed") != "true":
        sys.exit(f"{what}: the run failed: {done.stderr[-600:]}")
    return {k[:-3]: int(v) / 1000 for k, v in found.items() if k.endswith("_us")}


def days(app, tmp):
    """A day against a page, and launch with links to days against links to pages."""
    best = {}
    for kind, page in (("dates", "Jan 5th, 2024"), ("dates", "Page 7"), ("plain", "Page 7")):
        graph = os.path.join(tmp, kind)
        if not os.path.exists(graph):
            dated_notes(graph, kind == "dates")
        # The best of three: another program's work only ever adds.
        runs = [timed(app, graph, os.path.join(tmp, "home-" + kind), page, page) for _ in range(3)]
        best[kind, page] = ms = {k: min(r[k] for r in runs) for k in runs[0]}
        print(f"{'links to days' if kind == 'dates' else 'links to pages'}, {page}: launch {ms['launch']:.1f} ms   "
              f"open {ms['open']:.1f} ms   Enter {ms['enter']:.1f} ms")
    day, page, plain = best["dates", "Jan 5th, 2024"], best["dates", "Page 7"], best["plain", "Page 7"]
    slow = [f"{what} takes {a:.1f} ms against {b:.1f} ms" for what, a, b, more in (
        ("opening a day", day["open"], page["open"], DAY_MORE_MS),
        ("Enter on a day", day["enter"], page["enter"], DAY_MORE_MS),
        ("launch with links to days", day["launch"], plain["launch"], LAUNCH_MORE_MS),
    ) if a - b > more]
    if slow:
        sys.exit("days are slow: " + "; ".join(slow))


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
            ms = timed(app, graph, home, "big", f"{n} blocks")
            keys[n] = ms["key"]
            print(f"{n:>7} blocks: open {ms['open']:8.1f} ms   key {ms['key']:6.2f} ms "
                  f"(edit {ms['edit']:.2f})   draw {ms['draw']:5.2f} ms   scroll {ms['scroll']:5.2f} ms   screen reader {ms['read']:5.2f} ms")
        days(app, tmp)
        tasks(app, tmp)
        habits(app, tmp)
    most, least = keys[max(keys)], keys[min(keys)]
    if most > MOST_MS or most - least > MOST_MORE_MS:
        sys.exit(f"typing is slow on a long page: {most:.1f} ms against {least:.1f} ms")


if __name__ == "__main__":
    main()

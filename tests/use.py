#!/usr/bin/env python3
"""Uses the real Twig as a person does, with the pointer and the keys, and checks after each step
what is on the screen and what is in the file.

Builds the app, or takes one with --app, and runs it with tests/native/use.m loaded into it, which
keeps its window clear and behind all others and the program from ever coming to the front. Where
things are comes from the tree a screen reader reads. Notes, HOME and settings are temporary. Run
from the repository root, on a Mac; about a minute. `--only <part of a name>` runs some of it.
"""
import argparse
import datetime
import os
import re
import subprocess
import sys
import tempfile
import threading
import time
from collections import namedtuple

TODAY = datetime.date.today()
MONTHS = "January February March April May June July August September October November December".split()
# From a wide list's left edge: a task's box, and its words.
BOX, WORDS = 124, 150

Node = namedtuple("Node", "deep id name words on x y w h")


class Wrong(Exception):
    pass


def day(ahead):
    return TODAY + datetime.timedelta(days=ahead)


def said(ahead, long=False):
    """A day as the list says it."""
    d = day(ahead)
    if ahead in (0, 1):
        return ["Today", "Tomorrow"][ahead]
    if 1 < ahead < 7:
        return d.strftime("%A")
    month = MONTHS[d.month - 1] if long else MONTHS[d.month - 1][:3]
    return f"{month} {d.day}" + (f", {d.year}" if d.year != TODAY.year else "")


class Twig:
    """A running Twig, on notes of its own."""

    def __init__(self, app, shim, files, size="1100x760", settings=""):
        self.tmp = tempfile.TemporaryDirectory(prefix="twig-use-")
        at = os.path.realpath(self.tmp.name)
        self.notes = os.path.join(at, "notes")
        for name, text in files.items():
            path = os.path.join(self.notes, name)
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "w", encoding="utf-8") as f:
                f.write(text)
        if settings:
            os.makedirs(os.path.join(at, "Library/Application Support/Grove"))
            with open(os.path.join(at, "Library/Application Support/Grove/settings.json"), "w") as f:
                f.write(settings)
        env = {"HOME": at, "TMPDIR": at, "PATH": "/usr/bin:/bin", "GROVE_NO_OPEN": "1", "GROVE_GRAPH": self.notes,
               "GROVE_WINDOW": size, "GROVE_UPDATE_URL": "http://127.0.0.1:9", "DYLD_INSERT_LIBRARIES": shim}
        # One in a bundle is used with the fonts it has.
        if ".app/" not in app:
            env["GROVE_FONTS"] = os.path.abspath("app/fonts")
        self.app = subprocess.Popen([app], env=env, stdin=subprocess.PIPE, stderr=subprocess.PIPE, stdout=subprocess.DEVNULL, text=True, encoding="utf-8")
        # It ends itself after a minute; this is for one that cannot.
        self.guard = threading.Timer(70, self.app.kill)
        self.guard.start()
        try:
            self.until(lambda: self.tree(), "the window came up")
        except BaseException:
            self.__exit__()
            raise

    def __enter__(self):
        return self

    def __exit__(self, *_):
        try:
            self.do("close")
            self.app.wait(5)
        except (Wrong, OSError, subprocess.TimeoutExpired):
            self.app.kill()
            self.app.wait()
        self.guard.cancel()
        self.tmp.cleanup()

    def do(self, *what):
        try:
            self.app.stdin.write("\t".join(str(w) for w in what) + "\n")
            self.app.stdin.flush()
        except BrokenPipeError:
            pass
        out = []
        for line in self.app.stderr:
            if line == "=== done\n":
                return out
            out.append(line.rstrip("\n"))
        raise Wrong(f"Twig ended with {self.app.wait()}: {' '.join(out)[-300:]}")

    def until(self, true, what, secs=4.0):
        """Waits for something to be so, as a person would: a save takes a moment, and a move too."""
        end = time.monotonic() + secs
        while True:
            got = true()
            if got:
                return got
            if time.monotonic() > end:
                raise Wrong(f"not so: {what}\n{self.shown()}")
            time.sleep(0.05)

    # ---- looking

    def tree(self):
        out = []
        for line in self.do("tree"):
            p = line.split("\t")
            if len(p) == 9:
                out.append(Node(int(p[0]), p[1], p[2], p[3], p[4] == "1", *map(float, p[5:])))
        return out

    def list(self):
        """The list on the screen: each row with the heading it is under."""
        out, head = [], ""
        for n in self.tree():
            if n.id.startswith("0 ") and n.id.endswith(" words"):
                head = n.name or n.words
            elif n.id.startswith("0 ") and n.id.endswith(" row"):
                out.append((head, n))
        return out

    def shown(self):
        return "\n".join(f"    {h} | {n.name}{' <- keys' if n.on else ''} @ {n.x:.0f},{n.y:.0f} {n.w:.0f}x{n.h:.0f}" for h, n in self.list()) or "    " + " / ".join(n.name or n.words for n in self.tree())[:600]

    def row(self, words):
        for _, n in self.list():
            if words in n.name:
                return n
        raise Wrong(f"no row {words!r} on the screen\n{self.shown()}")

    def under(self, words):
        return next((h for h, n in self.list() if words in n.name), None)

    def keyed(self):
        return next((n.name for n in self.tree() if n.on), "")

    def sees(self, words):
        return any(words in n.name or words in n.words for n in self.tree())

    def file(self, name):
        try:
            with open(os.path.join(self.notes, name), encoding="utf-8") as f:
                return f.read()
        except FileNotFoundError:
            return None

    # ---- using

    def press(self, x, y, how="press"):
        self.do(how, x, y)

    def press_named(self, name, how="press"):
        n = self.until(lambda: next((n for n in self.tree() if n.name == name or n.name.startswith(name + ",")), None), f"{name!r} is there to press")
        self.press(n.x + n.w / 2, n.y + n.h / 2, how)

    def key(self, *names):
        for n in names:
            self.do("key", n)

    def go(self, where):
        self.press_named(where)
        self.until(lambda: any(n.id.startswith("0 ") and n.name.startswith(where) for n in self.tree()), f"{where} is shown")

    def same(self, what, got, want, secs=4.0):
        """Waits for what is looked at to be what is wanted, and says what it is instead."""
        last = []

        def now():
            last[:] = [got()]
            return last[0] == want
        try:
            self.until(now, what, secs)
        except Wrong as e:
            raise Wrong(f"{what}: {last[0]!r}, not {want!r}\n{self.shown()}") from e

    # ---- the list of open tasks

    def days(self):
        """Each day's name with the tasks under it, as the list has them, without what else they say."""
        out = {}
        for head, n in self.list():
            out.setdefault(head.split(",")[0], []).append(n.name.split(", ")[1])
        return out

    def counted(self):
        """How many tasks the title and the sidebar say there are."""
        names = [n.name for n in self.tree()]
        title = next(n for n in names if re.fullmatch(r"Open tasks(, \d+ tasks?)?", n))
        side = next(n for n in names if n.startswith("Open tasks") and n != title)
        return [int(m[1]) if (m := re.match(r"Open tasks, (\d+) task", n)) else 0 for n in (title, side)]

    def end_of(self, words):
        """The middle of a row's right end, where its calendar button is."""
        r = self.row(words)
        return r.x + r.w - 13, r.y + r.h / 2

    def calendar(self, what):
        return self.until(lambda: self.sees("Next week"), f"{what} opens the calendar")

    def move(self, words, to, how="press"):
        """Gives a task another day with the pointer: its button, then the day."""
        self.press(*self.end_of(words), how)
        self.calendar(f"the button of {words}")
        self.press_named(to, how)


def task(words, ahead=None, *more):
    lines = ([] if ahead is None else [f"Due: {day(ahead)}"]) + list(more)
    return f"- TODO {words}\n" + "".join(f"\t- {x}\n" for x in lines)


GARDEN = task("Order seeds", -5) + task("Water lemon", 0) + task("Turn compost", 1) + task("Call Sam", 6) + task("Someday thing")
LISTED = {"Today": ["Order seeds", "Water lemon"], "Tomorrow": ["Turn compost"], said(6): ["Call Sam"], "No date": ["Someday thing"]}
NOTES = {"pages/Garden.md": GARDEN}


def due(words, ahead):
    """The garden's file with one task due on another day, or on none."""
    was = re.search(rf"- TODO {words}\n(\t- Due: .*\n)?", GARDEN)[0]
    return GARDEN.replace(was, task(words, ahead))


def changed(t, what, days, text):
    t.same(f"the list after {what}", t.days, days)
    t.same(f"the count after {what}", t.counted, [sum(map(len, days.values()))] * 2)
    t.same(f"the file after {what}", lambda: t.file("pages/Garden.md"), text)


# ---- what a person does

def row_moves(t):
    """By where the rows stand alone, whatever their days are called."""
    t.go("Open tasks")
    was = t.row("Water lemon").y
    t.move("Water lemon", "Tomorrow")
    t.until(lambda: f"Water lemon\n\t- Due: {day(1)}" in t.file("pages/Garden.md"), "the file has the new day")
    # Past the room there is between two days.
    t.until(lambda: t.row("Water lemon").y > was + 20, "the task has left its place under Today")


def days_named(t):
    t.go("Open tasks")
    t.same("each day's name and its tasks", t.days, LISTED)


def day_by_pointer(t):
    t.go("Open tasks")
    changed(t, "opening it", LISTED, GARDEN)
    t.move("Water lemon", "Tomorrow")
    to = {**LISTED, "Today": ["Order seeds"], "Tomorrow": ["Water lemon", "Turn compost"]}
    changed(t, "choosing Tomorrow", to, due("Water lemon", 1))
    t.same("the chosen task", lambda: t.keyed().split(", ")[1], "Water lemon")
    t.key("Cmd+z")
    changed(t, "undoing that", LISTED, GARDEN)
    # The only task of a day, to a day of its own, by a hand that is not still.
    far = day(12)
    t.press(*t.end_of("Call Sam"), "slip")
    t.calendar("the button of Call Sam")
    if far.month != TODAY.month and day(6).month == TODAY.month:
        t.press_named("The month after")
    t.press_named(f"{MONTHS[far.month - 1]} {far.day}, {far.year}", "slip")
    to = {k: v for k, v in LISTED.items() if k not in (said(6), "No date")} | {said(12): ["Call Sam"], "No date": ["Someday thing"]}
    changed(t, "choosing a day in the month", to, due("Call Sam", 12))
    t.key("Cmd+z")
    changed(t, "undoing that", LISTED, GARDEN)
    t.move("Order seeds", "No date")
    changed(t, "choosing No date", {**LISTED, "Today": ["Water lemon"], "No date": ["Order seeds", "Someday thing"]}, due("Order seeds", None))
    t.key("Cmd+z", "Shift+Cmd+z", "Cmd+z")
    changed(t, "undoing, redoing and undoing that", LISTED, GARDEN)


def day_by_keys(t):
    t.go("Open tasks")
    t.key("Down", "Down")
    t.same("the chosen task", lambda: t.keyed().split(", ")[1], "Water lemon")
    t.key("d")
    t.calendar("D")
    t.key("Right", "Enter")
    changed(t, "the day after by keys", {**LISTED, "Today": ["Order seeds"], "Tomorrow": ["Water lemon", "Turn compost"]}, due("Water lemon", 1))
    t.same("what has the keys", lambda: t.keyed().split(", ")[:3], ["To do", "Water lemon", "Tomorrow"])
    # At once, before the move has been drawn: the keys are on it there.
    t.key("d", "Left", "Enter", "Down")
    changed(t, "the day before by keys", LISTED, GARDEN)
    t.same("the next task down", lambda: t.keyed().split(", ")[1], "Turn compost")
    t.key("d", "Escape")
    changed(t, "opening the calendar and leaving it", LISTED, GARDEN)


def press_the_date(t):
    t.go("Open tasks")
    for down in (36, 44, 54):
        r = t.row("Order seeds")
        t.press(r.x + WORDS + 15, r.y + down)
        t.calendar(f"a press of '5 days late', {down} down its row,")
        t.key("Escape")
    r = t.row("Order seeds")
    t.press(r.x + WORDS + 15, r.y + 44)
    t.calendar("a press of '5 days late'")
    t.press_named("Today")
    changed(t, "choosing Today", LISTED, due("Order seeds", 0))
    t.same("how late it is", lambda: t.row("Order seeds").name, "To do, Order seeds, Today, Garden, 1 of 5")
    r = t.row("Order seeds")
    t.press(r.x + WORDS + 15, r.y + 14)
    t.until(lambda: t.sees("Outline"), "a press of the words opens the page")


def near_misses(t):
    t.go("Open tasks")
    for words in ("Water lemon", "Turn compost"):
        r = t.row(words)
        for across in (-30, -13, 6):
            for down in (1, r.h / 2, r.h - 1.5):
                t.press(r.x + r.w + across, r.y + down)
                t.calendar(f"a press {across} from the right end of {words}, {down:.0f} down,")
                t.key("Escape")
    # And the box: below it and beside it.
    for across, down in ((BOX - 6, 54), (BOX + 8, 3)):
        r = t.row("Water lemon")
        t.press(r.x + across, r.y + down)
        t.until(lambda: t.row("Water lemon").name.startswith("Done"), f"a press by the box, {across}, {down}, ticks")
        t.press(r.x + across, r.y + down)
        t.until(lambda: t.row("Water lemon").name.startswith("To do"), "and again unticks")


def tick(t):
    t.go("Open tasks")
    at = t.row("Water lemon")
    t.press(at.x + BOX + 8, at.y + 20)
    done = GARDEN.replace("TODO Water", "DONE Water")
    t.same("the file after a tick", lambda: t.file("pages/Garden.md"), done)
    t.same("where a ticked task is", lambda: t.row("Done, Water lemon")[5:], at[5:])
    t.same("the count after a tick", t.counted, [4, 4])
    t.key("Space")
    t.same("the file after Space", lambda: t.file("pages/Garden.md"), GARDEN)
    t.key("Cmd+z")
    t.same("the file after undoing that", lambda: t.file("pages/Garden.md"), done)
    t.key("Cmd+z")
    changed(t, "undoing the tick", LISTED, GARDEN)
    # Another day, and ticked there: it stays on that day until the list is left.
    t.move("Water lemon", "Tomorrow")
    t.until(lambda: t.under("Water lemon").startswith("Tomorrow"), "it is under Tomorrow")
    t.key("Space")
    t.same("the file after ticking it there", lambda: t.file("pages/Garden.md"), due("Water lemon", 1).replace("TODO Water", "DONE Water"))
    t.same("the list", t.days, {**LISTED, "Today": ["Order seeds"], "Tomorrow": ["Water lemon", "Turn compost"]})
    t.press_named("Journals")
    t.until(lambda: t.sees("The day before"), "the journal is shown")
    t.go("Open tasks")
    t.same("the list when it is opened again", t.days, {**LISTED, "Today": ["Order seeds"]})


def repeat(t):
    t.go("Open tasks")
    t.press(*t.end_of("Someday thing"))
    t.calendar("the button of Someday thing")
    t.press_named("Repeat")
    t.press_named("Every day")
    text = GARDEN.replace("TODO Someday thing\n", f"TODO Someday thing\n\t- Due: {TODAY}\n\t- Repeat: every day\n")
    today = {k: v for k, v in LISTED.items() if k != "No date"} | {"Today": ["Order seeds", "Water lemon", "Someday thing"]}
    changed(t, "choosing Every day", today, text)
    at = t.row("Someday thing")
    t.press(at.x + BOX + 8, at.y + 20)
    t.same("the file after its tick", lambda: t.file("pages/Garden.md"), text.replace(f"Due: {TODAY}\n\t- Repeat: every day\n", f"Due: {day(1)}\n\t- Repeat: every day\n\t- Last done: {TODAY}\n"))
    t.same("where it is once ticked", lambda: t.row("Done, Someday thing")[5:], at[5:])
    t.key("Space")
    changed(t, "taking the tick off", today, text)
    # Moved and then ticked, and both undone.
    t.move("Someday thing", "Tomorrow")
    t.until(lambda: t.under("Someday thing").startswith("Tomorrow"), "it is under Tomorrow")
    t.key("Space")
    t.until(lambda: t.row("Someday thing").name.startswith("Done"), "it is ticked there")
    t.key("Cmd+z", "Cmd+z")
    changed(t, "undoing the tick and the move", today, text)
    t.key("Cmd+z", "Cmd+z", "Cmd+z")
    changed(t, "undoing it all", LISTED, GARDEN)


BEGUN = {"pages/Shed.md": "- DOING Paint door\n- WAITING New hinges\n- LATER Fix roof\n- NOW Sweep floor\n"}


def begun(t):
    t.go("Open tasks")
    was = t.file("pages/Shed.md")
    for m, words in (("DOING", "Paint door"), ("WAITING", "New hinges"), ("LATER", "Fix roof"), ("NOW", "Sweep floor")):
        at = t.row(words)
        t.press(at.x + BOX + 8, at.y + 20)
        t.same(f"the file after ticking {words}", lambda: t.file("pages/Shed.md"), was.replace(f"{m} {words}", f"DONE {words}"))
        t.press(at.x + BOX + 8, at.y + 20)
        t.same(f"the file after taking the tick off {words}", lambda: t.file("pages/Shed.md"), was)


LONG = {"pages/Long.md": "".join(task(f"Job {i:03}", i // 3) for i in range(120))}


def out_of_sight(t):
    t.go("Open tasks")
    t.key("PageDown", "PageDown")
    t.until(lambda: not t.sees("Job 010"), "the list is scrolled")
    near = [n.name.split(", ")[1] for _, n in t.list() if 60 < n.y < 700]
    over, one, under = (near[len(near) // 2 + k] for k in (-1, 0, 1))
    was, at = t.file("pages/Long.md"), t.row(over).y
    for to, text in (("Today", "Moved to today"), ("No date", "Moved to No date")):
        t.move(one, to)
        t.until(lambda: t.sees(text), f"a notice says {text}")
        t.same(f"where {over} is", lambda: t.row(over).y, at)
        if not (t.row(one).y < 52 or t.row(one).y > 760):
            raise Wrong(f"{one} is still in view\n{t.shown()}")
        t.until(lambda: t.file("pages/Long.md") != was, "the file is changed")
        if to == "Today":
            t.press_named("Undo")
            # The keys are on the task again, not on the notice that went.
            t.until(lambda: not t.sees("Moved to"), "the notice goes")
            t.key("d")
            t.calendar(f"D on {one}")
            t.key("Escape")
        else:
            t.key("Cmd+z")
        t.same("the file after undoing", lambda: t.file("pages/Long.md"), was)
        t.same("the tasks in view after undoing", lambda: [n.name.split(", ")[1] for _, n in t.list() if 60 < n.y < 700], near)
        t.same(f"where {over} is after undoing", lambda: t.row(over).y, at)
    # By the foot of the window the calendar opens above its row.
    last = [n for _, n in t.list() if n.y + n.h < 750][-1].name.split(", ")[1]
    t.press(*t.end_of(last))
    t.calendar(f"the button of {last}")
    low = max(n.y + n.h for n in t.tree() if n.name.startswith("Repeat"))
    if low > 760:
        raise Wrong(f"the calendar ends at {low}, under the window's foot")
    t.press_named("Tomorrow")
    t.until(lambda: t.sees("Moved to tomorrow"), "a notice says Moved to tomorrow")


def narrow(t):
    t.go("Open tasks")
    days = {"Today": ["Order seeds", "Water lemon"], "Tomorrow": ["Turn compost"], "Next 7 days": ["Call Sam"]}
    t.same("the list", lambda: {k: v for k, v in t.days().items() if k != "No date"}, days)
    t.move("Water lemon", "Tomorrow")
    days = {"Today": ["Order seeds"], "Tomorrow": ["Water lemon", "Turn compost"], "Next 7 days": ["Call Sam"]}
    t.same("the list after choosing Tomorrow", lambda: {k: v for k, v in t.days().items() if k != "No date"}, days)
    t.same("the file", lambda: t.file("pages/Garden.md"), due("Water lemon", 1))
    r = t.row("Order seeds")
    t.press(r.x + 40, r.y + 44)
    t.calendar("a press of '5 days late'")
    t.key("Escape", "Cmd+z")
    t.same("the file after undoing", lambda: t.file("pages/Garden.md"), GARDEN)


def page_beside(t):
    t.go("Open tasks")
    t.key("Down", "Down", "Shift+Enter")
    beside = t.until(lambda: next((n for n in t.tree() if n.id.startswith("1 ") and "Water lemon" in n.name + n.words), None), "its page is beside")
    # Written in there, then given another day in the list.
    t.press(beside.x + beside.w / 2, beside.y + 10)
    t.key("End")
    t.do("type", " tree")
    t.until(lambda: "Water lemon tree" in (t.file("pages/Garden.md") or ""), "what is written there is saved")
    t.move("Water lemon tree", "Tomorrow")
    t.until(lambda: t.under("Water lemon tree").startswith("Tomorrow"), "it is under Tomorrow")
    t.same("the file", lambda: t.file("pages/Garden.md"), due("Water lemon", 1).replace("Water lemon", "Water lemon tree"))
    t.until(lambda: any(n.id.startswith("1 ") and str(day(1)) in n.name + n.words for n in t.tree()), "the page beside says so")
    t.key("Cmd+z")
    t.same("the file after undoing", lambda: t.file("pages/Garden.md"), GARDEN.replace("Water lemon", "Water lemon tree"))


def find_beside(t):
    """The find bar stays while something is written beside the page, and has its words when gone back to."""
    def bar():
        return next((n for n in t.tree() if n.name.startswith("Find in page")), None)

    t.go("Open tasks")
    t.key("Down", "Down", "Shift+Enter")
    beside = t.until(lambda: next((n for n in t.tree() if n.id.startswith("1 ") and "Water lemon" in n.name + n.words), None), "its page is beside")
    r = t.row("Turn compost")
    t.press(r.x + WORDS + 20, r.y + r.h / 2)
    t.until(lambda: any(n.id.startswith("0 ") and n.name == "Garden" for n in t.tree()), "its page is opened")
    t.key("Cmd+f")
    t.until(bar, "the find bar opens")
    t.do("type", "lemon")
    t.key("Enter")
    t.press(beside.x + beside.w / 2, beside.y + 10)
    t.key("End")
    t.do("type", " tree")
    t.until(lambda: "Water lemon tree" in (t.file("pages/Garden.md") or ""), "what is written beside is saved")
    t.until(bar, "the find bar is still there")
    t.press_named("Find in page")
    t.same("the words in it", lambda: bar() and bar().words, "lemon")


def habits(t):
    def row():
        return t.row("Read").name.split(", ")[1:3]

    def days(*ds):
        """The lines of a habit's history that hold these days."""
        months = {}
        for d in sorted(ds):
            months.setdefault(f"{d:%Y-%m}", []).append(str(d.day))
        return [f"{m}: {', '.join(x)}" for m, x in sorted(months.items())]

    def history():
        return sorted(re.findall(r"- (\d{4}-\d\d: .*|Rest .*)", t.file("pages/Read.md") or ""))

    t.go("Habits")
    t.press_named("New habit")
    t.until(lambda: t.sees("What will you do?"), "its card opens")
    t.do("type", "Read")
    t.press_named("Start habit")
    t.same("the new habit", row, ["Not done today", "no run yet"])
    t.until(lambda: "Repeat: every day" in (t.file("pages/Read.md") or ""), "its page is made")
    t.press_named("Mark today done")
    t.same("the habit ticked", lambda: row()[0:1] + [row()[1][:8]], ["Done today", "1 in a r"])
    t.same("its page", history, days(day(0)))
    t.key("y")
    t.same("with yesterday", lambda: row()[1][:8], "2 in a r")
    t.same("its page", history, days(day(-1), day(0)))
    t.key("Cmd+z")
    t.same("its page with that undone", history, days(day(0)))
    t.press_named("Mark today not done")
    t.same("the habit unticked", row, ["Not done today", "no run yet"])
    t.same("its page", history, [])
    t.key("r")
    t.same("a rest day", row, ["Not needed today", "no run yet"])
    t.same("its page", history, [f"Rest {TODAY}"])
    t.key("Cmd+z")
    t.same("that undone", row, ["Not done today", "no run yet"])
    t.same("its page", history, [])


SCENES = [
    ("the row moves", row_moves, NOTES, {}),
    ("the days are named", days_named, NOTES, {}),
    ("a day by the pointer", day_by_pointer, NOTES, {}),
    ("a day by the keys", day_by_keys, NOTES, {}),
    ("the date pressed", press_the_date, NOTES, {}),
    ("near misses", near_misses, NOTES, {}),
    ("a tick", tick, NOTES, {}),
    ("a tick taken off a task begun", begun, BEGUN, {}),
    ("a repeat", repeat, NOTES, {}),
    ("out of sight", out_of_sight, LONG, {}),
    ("the narrowest window", narrow, NOTES, {"size": "640x400"}),
    ("a page beside", page_beside, NOTES, {"size": "1400x760"}),
    ("the find bar beside a page", find_beside, NOTES, {"size": "1400x760"}),
    ("without animations", day_by_pointer, NOTES, {"settings": '{"noMotion": true}'}),
    ("habits", habits, {"pages/Garden.md": "- notes\n"}, {}),
]


def loadable(app, tmp):
    """The app, or a copy of it that takes the shim: one signed for release loads nothing into
    itself, and would open its window before the person's eyes. A bundle's copy is also marked as
    never in the Dock: taken out of it once begun, its window would leave the screen for good."""
    bundle = app.split(".app/")[0] + ".app" if ".app/" in app else app
    signed = subprocess.run(["codesign", "-d", "--verbose", app], capture_output=True, text=True).stderr
    if bundle == app and "runtime" not in (re.search(r"flags=\S+", signed) or [""])[0]:
        return app
    copy = os.path.join(tmp, os.path.basename(bundle))
    subprocess.run(["ditto", bundle, copy], check=True)
    if bundle != app:
        subprocess.run(["plutil", "-replace", "LSBackgroundOnly", "-bool", "YES", os.path.join(copy, "Contents/Info.plist")], check=True)
    subprocess.run(["codesign", "--force", "--deep", "--sign", "-", copy], check=True, capture_output=True)
    return copy + app[len(bundle):]


def main():
    ask = argparse.ArgumentParser()
    ask.add_argument("--app")
    ask.add_argument("--only", default="")
    given = ask.parse_args()
    wrong = []
    with tempfile.TemporaryDirectory(prefix="twig-use-") as tmp:
        shim, app = os.path.join(tmp, "use.dylib"), given.app
        subprocess.run(["clang", "-dynamiclib", "-fobjc-arc", "-Wall", "-Werror", "-framework", "AppKit", "tests/native/use.m", "-o", shim], check=True)
        if not app:
            app = os.path.join(tmp, "Twig")
            subprocess.run(["blood", "build", "grove.app.main", "--release", "-o", app], check=True, stdout=subprocess.DEVNULL)
        app = loadable(os.path.abspath(app), tmp)
        # Asked for a picture it opens no window, whether or not the shim is in it.
        asked = subprocess.run([app, "--shot", os.path.join(tmp, "none.png")], capture_output=True, timeout=60,
                               env={"HOME": tmp, "GROVE_GRAPH": tmp, "GROVE_NO_OPEN": "1", "DYLD_INSERT_LIBRARIES": shim, "TWIG_THERE": "1"})
        if asked.returncode != 7:
            sys.exit("the app does not take tests/native/use.m, so its window would be seen: not used")
        for name, use, files, more in SCENES:
            if given.only not in name:
                continue
            began = time.monotonic()
            try:
                with Twig(app, shim, files, **more) as t:
                    use(t)
                print(f"ok      {name} ({time.monotonic() - began:.1f} s)", flush=True)
            except Wrong as e:
                wrong.append(name)
                print(f"FAILED  {name}: {e}", flush=True)
    if wrong:
        sys.exit(f"FAILED: {', '.join(wrong)}")


if __name__ == "__main__":
    main()

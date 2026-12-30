#!/usr/bin/env python3
"""Checks what app/mac/native.m answers a screen reader, with no window, Dock icon or focus.

Builds tests/native/screen_reader.m with it, gives it a tree as app/spoken.blood writes one, and
asks what macOS asks. What Twig puts in the tree is checked by app/spoken_tests.blood. VoiceOver
itself is not run. Run from the repository root, on a Mac.
"""
import os
import subprocess
import tempfile


def node(key, up, kind, name, value="", at=(0, 0, 0, 0), flags=0, lo=0, hi=0, starts=""):
    return "\t".join(str(x) for x in (key, up, kind, name, value, *at, flags, lo, hi, starts))


def main():
    first = [
        node("head", "", "group", "Header", at=(0, 0, 800, 40)),
        node("off", "head", "button", "Forward", at=(40, 5, 30, 30), flags=2),
        node("note", "", "group", "Note", at=(0, 40, 800, 560)),
        node("title", "note", "heading", "Garden plan", at=(20, 50, 700, 40)),
        node("status", "note", "button", "Status, active", at=(20, 100, 200, 20)),
        node("anim", "note", "switch", "Animations, on", at=(20, 130, 200, 20)),
        node("list", "note", "list", "Outline", at=(20, 200, 700, 400)),
        node("beds", "list", "item", "Beds, level 1", at=(20, 200, 700, 30)),
        node("writing", "list", "text", "Block, level 1", "One\\ntwo\\\\😀", (20, 240, 700, 60), 1, 4, 7, "0,4"),
    ]
    second = [
        node("note", "", "group", "Note", at=(0, 40, 800, 560)),
        node("status", "note", "button", "Status, done", at=(20, 100, 200, 20), flags=1),
        node("ask", "", "dialog", "Delete it?", at=(0, 0, 800, 600)),
    ]
    note = node("note", "", "group", "Note")

    def line(find, value=""):
        key = "typing find" if find else "typing replace"
        idle = node("idle", "note", "line", "Replace with" if find else "Find in page")
        return [note, node(key, "note", "line", "Find in page" if find else "Replace with", value, flags=1, lo=len(value), hi=len(value)), idle]

    def block(first):
        on, off = ("Beans", "Peas") if first else ("Peas", "Beans")
        return [note, node(f"writing {on}", "note", "text", "Block, level 2", on, flags=1), node(off, "note", "item", off)]

    steps = [first, second, line(True), line(False), line(False, "a"), block(True), block(False)]
    with tempfile.TemporaryDirectory(prefix="twig-reader-") as tmp:
        exe = os.path.join(tmp, "screen_reader")
        subprocess.run(["clang", "-fobjc-arc", "-Wall", "-Werror", "-framework", "AppKit", "-framework", "ColorSync",
                        "-DNSAccessibilityPostNotification=posted",
                        "tests/native/screen_reader.m", "app/mac/native.m", "-o", exe], check=True)
        done = subprocess.run([exe], input="\f".join("\n".join(x) for x in steps), capture_output=True, text=True, timeout=30)
    wanted = """wanted before anything asks: 0
children then: 0
wanted after: 1
AXGroup (group) Header [0 560 800 40]
  AXButton (button) Forward [40 565 30 30] off
AXGroup (group) Note [0 0 800 560]
  AXHeading (heading) Garden plan [20 510 700 40]
  AXButton (button) Status, active [20 480 200 20]
  AXButton (switch) Animations, on [20 450 200 20]
  AXList (list) Outline [20 0 700 400]
    AXStaticText (block) - = Beds, level 1 [20 370 700 30]
    AXTextArea (text entry area) Block, level 1 = One
two\\😀 [20 300 700 60] focused
the keys are on: Block, level 1
chosen: 4+3
chosen text: two
line 1: 4+6
the character at 8: 8+2
the caret's line: 1
past the end: none
line 1 is at: 20 300 700 30
under the pointer: Status, active
a press is taken: 1
the menu is taken: 1
then: <press status> <menu status> <focus status>
a press on what is off: 0
a caret, and one past the end: <caret 2 5 writing>
kept: 1
gone: 1
the keys are now on: Status, done
in Find: AXLayoutChanged of the view, AXFocusedUIElementChanged of Find in page
on to Replace, as empty: AXLayoutChanged of the view, AXFocusedUIElementChanged of Replace with
typed there: AXValueChanged of Replace with, AXSelectedTextChanged of Replace with
one block: AXLayoutChanged of the view, AXFocusedUIElementChanged of Block, level 2
the block below: AXLayoutChanged of the view, AXFocusedUIElementChanged of Block, level 2
nothing left: 0
the keys are on the view: 1
"""
    if done.returncode or done.stdout != wanted:
        got = done.stdout.splitlines()
        wrong = [f"missing: {x}" for x in wanted.splitlines() if x not in got] + [f"instead: {x}" for x in got if x not in wanted.splitlines()]
        raise SystemExit("\n".join(["FAILED", *wrong, "--", done.stdout, done.stderr]))
    print("ok: names, places, the caret, presses and the focus, as macOS asks for them")


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Checks the menu bar's C code against the system's own menus, with no window, Dock icon or focus.

Builds tests/native/menus.m with app/mac/native.m, gives it the menus app/menubar.blood names, and
reads back what the system then holds and does. Run from the repository root, on a Mac.
"""
import os
import re
import subprocess
import tempfile


def menus():
    """The menus as bar_text() writes them, from the tables in the source."""
    bar = open("app/menubar.blood").read()
    names = dict(re.findall(r'Command \{ id: "(\w+)", name: "([^"]+)"', open("app/act.blood").read()))
    names.update(re.findall(r'\("(\w+)", "([^"]+)", "(?:Shift\+)?Cmd\+\w"\)', bar))
    out = []
    for name, items in re.findall(r'^    \("(\w+)", "([^"]*)"\)$', bar.split("const BAR")[1].split("\n]")[0], re.M):
        if name == "Window":
            out.append("window")
            continue
        out.append(("help" if name == "Help" else "menu") + "\t" + name)
        for x in items.split():
            out.append("line" if x == "-" else "end" if x == "<" else "sub\t" + x[1:].replace("_", " ") if x[0] == ">"
                       else "system\t" + x[1:] if x[0] == ":" else f"item\t{x}\t{names[x]}")
    return "\n".join(out), names


def main():
    text, names = menus()
    with tempfile.TemporaryDirectory(prefix="twig-menus-") as tmp:
        exe = os.path.join(tmp, "menus")
        subprocess.run(["clang", "-fobjc-arc", "-Wall", "-Werror", "-framework", "AppKit", "-framework", "ColorSync",
                        "tests/native/menus.m", "app/mac/native.m", "-o", exe], check=True)
        done = subprocess.run([exe], input=text, capture_output=True, text=True, timeout=30)
    said = done.stdout.splitlines()
    lines = [x.strip() for x in said]
    wanted = [
        "built with no menus to start from: 0", "built: 1",
        "New page [8 n]", "Rename page (off)", "Focus mode (ticked) [9 \\]",
        "Hide Twig [8 h]", "Quit Twig [8 q]", "Minimize [8 m]", "Close [8 w]",
        "a command's key is the window's: 1", "quit's key is the menu's: 1, once: 1",
        "the full screen key while it is off is the window's: 1", "chosen: newPage, then 0", "displays are told: 1", "window: 0",
    ]
    wrong = [f"missing: {w}" for w in wanted if w not in lines]
    for name in names.values():
        n = sum(1 for x in lines if re.sub(r"( \(off\)| \(ticked\)| \[.*\])*$", "", x) == name)
        if n != 1:
            wrong.append(f"{name}: {n} times")
    tops = [re.sub(r" \[.*", "", x) for x in said if not x.startswith(" ") and ":" not in x]
    if tops[-9:] != ["Twig", "File", "Edit", "Format", "Block", "View", "Go", "Window", "Help"]:
        wrong.append(f"the bar is {tops}")
    if done.returncode or wrong:
        raise SystemExit("\n".join(["FAILED", *wrong, "--", done.stdout, done.stderr]))
    print(f"ok: {len(names)} commands and editing items in the menu bar, each once")


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Checks that the real Twig takes keys from launch with no click, typed through macOS's own events.

Builds the app, or takes one with --app, and runs it with tests/native/keys.m loaded into it, which
keeps its window clear and behind all others and the program from ever coming to the front. Notes,
HOME and settings are temporary. Run from the repository root, on a Mac; about half a minute.
"""
import argparse
import os
import subprocess
import sys
import tempfile

ALL = {
    "Launched": "- one\n\t- twos\n- three\n", "Searched": "- words\n", "Switched": "- words\n", "Hidden": "- words\n",
    "Minimised": "- words\n", "Chosen": "- words\n", "Many at once": "- all of it\n",
    "Composed": "- a庭b\n", "Clicked": "- words\n",
}


def run(app, shim, home, **more):
    env = {"HOME": home, "TMPDIR": home, "PATH": "/usr/bin:/bin", "GROVE_NO_OPEN": "1", "GROVE_FONTS": os.path.abspath("app/fonts"),
           "GROVE_UPDATE_URL": "http://127.0.0.1:9", "DYLD_INSERT_LIBRARIES": shim, **more}
    done = subprocess.run([app], env=env, capture_output=True, text=True, timeout=60)
    return [f"Twig ended with {done.returncode}"] * (done.returncode != 0) + done.stderr.splitlines()


def pages(notes):
    at = os.path.join(notes, "pages")
    return {n[:-3]: open(os.path.join(at, n), encoding="utf-8").read() for n in os.listdir(at) if n.endswith(".md")} if os.path.isdir(at) else {}


def compare(what, wanted, notes):
    got = pages(notes)
    wrong = [f"{what}: {n} is {got.get(n)!r}, not {w!r}" for n, w in wanted.items() if got.get(n) != w]
    return wrong + [f"{what}: a page {n!r} was made" for n in got if n not in wanted and n != "Getting started"]


def main():
    ask = argparse.ArgumentParser()
    ask.add_argument("--app")
    app = ask.parse_args().app
    with tempfile.TemporaryDirectory(prefix="twig-keys-") as tmp:
        tmp = os.path.realpath(tmp)
        shim = os.path.join(tmp, "keys.dylib")
        subprocess.run(["clang", "-dynamiclib", "-fobjc-arc", "-Wall", "-Werror", "-framework", "AppKit", "tests/native/keys.m", "-o", shim], check=True)
        if not app:
            app = os.path.join(tmp, "Twig")
            subprocess.run(["blood", "build", "grove.app.main", "--release", "-o", app], check=True, stdout=subprocess.DEVNULL)
        home, new = os.path.join(tmp, "home"), os.path.join(tmp, "new")
        notes = os.path.join(tmp, "notes")
        for d in [home, new, notes]:
            os.mkdir(d)
        wrong = run(app, shim, home, GROVE_GRAPH=notes)
        wrong += compare("every way", ALL, notes)
        # Closed, and opened again; typed at as soon as it is there.
        wrong += run(app, shim, home, GROVE_GRAPH=notes, TWIG_KEYS="short", TWIG_WAIT="0")
        wrong += compare("opened again", {**ALL, "Again": "- words\n"}, notes)
        wrong += run(app, shim, new, TWIG_KEYS="short")
        wrong += compare("first launch", {"Again": "- words\n"}, os.path.join(new, "Documents", "Grove"))
    if wrong:
        sys.exit("\n".join(["FAILED", *wrong]))
    print("ok: every key works from launch with no click, and after all that takes the keys away")


if __name__ == "__main__":
    main()

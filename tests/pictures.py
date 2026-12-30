#!/usr/bin/env python3
"""Checks how pictures come from the clipboard and are dropped, with no window, Dock icon or focus.

Builds tests/native/pictures.m with app/mac/pictures.m and reads back what it was given, over
pasteboards of its own: the person's clipboard is left alone. Run from the repository root, on a Mac.
"""
import os
import subprocess
import tempfile

WANTED = """text:
  a picture: 0
  saved: -1, png 0, 0 by 0
files: a b.png list.txt
  a picture: 0
png:
  a picture: 1
  saved: 0, png 1, 12 by 8
  saved: 17, png 1, 12 by 8
tiff:
  a picture: 1
  saved: 0, png 1, 12 by 8
takes files: 1
before: 0
entered, not allowed: 0
over: 1 at 50,20
refused: 1
allowed: 1
left: 0
dropped: 1
done: 2 at 60,100, then 0
dropped files: a b.png list.txt
dropped picture:
  saved: 0, png 1, 12 by 8
"""


def main():
    with tempfile.TemporaryDirectory(prefix="twig-pictures-") as tmp:
        exe = os.path.join(tmp, "pictures")
        subprocess.run(["clang", "-fobjc-arc", "-Wall", "-Werror", "-framework", "AppKit", "-framework", "ImageIO",
                        "tests/native/pictures.m", "app/mac/pictures.m", "-o", exe], check=True)
        for name in ["a b.png", "list.txt"]:
            open(os.path.join(tmp, name), "w").close()
        done = subprocess.run([exe, tmp], capture_output=True, text=True, timeout=30)
    if done.returncode or done.stdout != WANTED:
        raise SystemExit("\n".join(["FAILED", done.stdout, "-- wanted", WANTED, "--", done.stderr]))
    print("ok: files and pictures on the clipboard and dropped are taken as they are")


if __name__ == "__main__":
    main()

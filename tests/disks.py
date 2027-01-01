#!/usr/bin/env python3
"""Runs the app's flow tests on temporary exFAT and FAT32 disk images.

The images are attached without showing them, in temporary folders, and detached afterwards.
Run it from the repository root with blood on the PATH. Extra arguments go to `blood test`; after `--` they
are a command of their own, run with its temporary files (TMPDIR) on the image.
"""
import concurrent.futures
import os
import re
import subprocess
import sys
import tempfile

# Seconds a test may take: an image is several times slower than the disk it is on, and two of the
# app's tests pass blood's own 30.
LIMIT = 120
VOLUMES = ["ExFAT", "MS-DOS FAT32"]


def hdiutil(*args):
    return subprocess.run(["hdiutil", *args], capture_output=True, text=True)


def exfat_sum(data):
    total = 0
    for b in data:
        total = ((total << 15 | total >> 1) + b) & 0xFFFF
    return total


def foreign(kind, image, at):
    """A page as only another system writes it, "Renó" with its accent apart: macOS composes every
    name it is given, so the name is changed in the image."""
    for sub, name in (("pages", "RenoX"), ("journals", "2026_12_01")):
        os.mkdir(os.path.join(at, sub))
        with open(os.path.join(at, sub, name + ".md"), "w") as f:
            f.write("- theirs\n")
    hdiutil("detach", at)
    with open(image, "rb") as f:
        data = bytearray(f.read())
    was, now = "RenoX".encode("utf-16-le"), "Reno\u0301".encode("utf-16-le")
    # Not in the name of the ._ file macOS may keep beside it.
    ats = [m.start() for m in re.finditer(re.escape(was), data) if data[m.start() - 4:m.start()] != "._".encode("utf-16-le")]
    if len(ats) != 1:
        sys.exit(f"the name to change is {len(ats)} times in the image")
    data[ats[0]:ats[0] + len(was)] = now
    if kind == "ExFAT":
        # The file's entry and the next, which hold sums of the name and of them all.
        first = ats[0] - 2 - 64
        size = 32 * (1 + data[first + 1])
        name = data[ats[0]:ats[0] + 2 * data[first + 35]].decode("utf-16-le").upper().encode("utf-16-le")
        data[first + 36:first + 38] = exfat_sum(name).to_bytes(2, "little")
        whole = bytes(data[first:first + size])
        data[first + 2:first + 4] = exfat_sum(whole[:2] + whole[4:]).to_bytes(2, "little")
    with open(image, "wb") as f:
        f.write(data)
    hdiutil("attach", "-nobrowse", "-mountpoint", at, image)


def run_on(kind, extra):
    with tempfile.TemporaryDirectory(prefix="grove-disk-") as tmp:
        # One for the tests' folders, and one that is the pages/ of a folder of notes on this Mac's own.
        at, span = os.path.join(tmp, "mnt"), os.path.join(tmp, "span", "notes")
        images = [(os.path.join(tmp, "disk.dmg"), "300m", at), (os.path.join(tmp, "pages.dmg"), "40m", os.path.join(span, "pages"))]
        # For names: tests eject these and put them in again, NAME being at NAME.dmg.
        names = ["new", "older", "listed"]
        images += [(os.path.join(tmp, f"{n}.dmg"), "40m", os.path.join(tmp, n)) for n in [*names, "foreign"]]
        try:
            for image, size, where in images:
                os.makedirs(where, 0o700)
                for args in (
                    ["create", "-size", size, "-fs", kind, "-volname", "GROVETEST", "-layout", "NONE", image],
                    ["attach", "-nobrowse", "-mountpoint", where, image],
                ):
                    done = hdiutil(*args)
                    if done.returncode != 0:
                        sys.exit(f"hdiutil {args[0]}: {done.stderr.strip()}")
            foreign(kind, images[-1][0], images[-1][2])
            env = dict(os.environ, GROVE_TEST_NAMES=os.path.realpath(tmp), GROVE_TEST_DISK=os.path.realpath(at), GROVE_TEST_SPAN=os.path.realpath(span), GROVE_NO_OPEN="1",
                       BLOOD_NO_VERDICT_CACHE="1")
            if extra[:1] == ["--"]:
                command, env["TMPDIR"] = extra[1:], os.path.realpath(at)
            else:
                command = ["blood", "test", *(extra or ["grove.app"]), *([] if any(a.startswith("--timeout") for a in extra) else [f"--timeout={LIMIT}"])]
            done = subprocess.run(command, env=env, capture_output=True, text=True)
            print(f"== {kind}\n{done.stdout[-6000:]}{done.stderr[-3000:] if done.returncode else ''}")
            return done.returncode == 0
        finally:
            for _, _, where in images:
                if os.path.ismount(where) and hdiutil("detach", where).returncode != 0 and hdiutil("detach", "-force", where).returncode != 0:
                    print(f"could not detach {where}", file=sys.stderr)


if __name__ == "__main__":
    # Each has an image of its own, so both run at once.
    with concurrent.futures.ThreadPoolExecutor() as pool:
        results = list(pool.map(lambda kind: run_on(kind, sys.argv[1:]), VOLUMES))
    sys.exit(0 if all(results) else 1)

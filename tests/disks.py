#!/usr/bin/env python3
"""Runs the app's flow tests on temporary exFAT and FAT32 disk images.

The images are attached without showing them, in temporary folders, and detached afterwards.
Run it from the repository root with blood on the PATH. Extra arguments go to `blood test`; after `--` they
are a command of their own, run with its temporary files (TMPDIR) on the image.
"""
import os
import subprocess
import sys
import tempfile

# Seconds a test may take: an image is several times slower than the disk it is on, and two of the
# app's tests pass blood's own 30.
LIMIT = 120
VOLUMES = ["ExFAT", "MS-DOS FAT32"]


def hdiutil(*args):
    return subprocess.run(["hdiutil", *args], capture_output=True, text=True)


def run_on(kind, extra):
    with tempfile.TemporaryDirectory(prefix="grove-disk-") as tmp:
        image, at = os.path.join(tmp, "disk.dmg"), os.path.join(tmp, "mnt")
        os.mkdir(at, 0o700)
        for args in (
            ["create", "-size", "300m", "-fs", kind, "-volname", "GROVETEST", "-layout", "NONE", image],
            ["attach", "-nobrowse", "-mountpoint", at, image],
        ):
            done = hdiutil(*args)
            if done.returncode != 0:
                sys.exit(f"hdiutil {args[0]}: {done.stderr.strip()}")
        try:
            env = dict(os.environ, GROVE_TEST_DISK=os.path.realpath(at), GROVE_NO_OPEN="1",
                       BLOOD_NO_VERDICT_CACHE="1")
            if extra[:1] == ["--"]:
                command, env["TMPDIR"] = extra[1:], os.path.realpath(at)
            else:
                command = ["blood", "test", *(extra or ["grove.app"]), *([] if any(a.startswith("--timeout") for a in extra) else [f"--timeout={LIMIT}"])]
            done = subprocess.run(command, env=env, capture_output=True, text=True)
            print(f"== {kind}")
            print(done.stdout[-6000:])
            if done.returncode != 0:
                print(done.stderr[-3000:])
            return done.returncode == 0
        finally:
            if hdiutil("detach", at).returncode != 0 and hdiutil("detach", "-force", at).returncode != 0:
                print(f"could not detach {at}", file=sys.stderr)


if __name__ == "__main__":
    results = [run_on(kind, sys.argv[1:]) for kind in VOLUMES]
    sys.exit(0 if all(results) else 1)

#!/usr/bin/env python3
"""Builds the release Grove.app, grove-<version>-arm64.dmg and checksums.txt.

The names and the layout are what both updaters expect: the latest GitHub release holds the
two files, and the image holds a whole Grove.app. Run it with blood on the PATH:

    python3 packaging/package.py [--out DIR] [--sign IDENTITY]

Without --sign the app is signed ad hoc, as every release so far has been.
"""
import argparse
import hashlib
import os
import plistlib
import re
import shutil
import subprocess
import sys
import tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ICON = os.path.join(ROOT, "app", "Grove.icns")
FONTS = os.path.join(ROOT, "app", "fonts")
LAYOUT = os.path.join(ROOT, "packaging", "dmg.DS_Store")
# The oldest macOS the app runs on. The Go builds asked for this too.
MINIMUM = "13.0"


def run(*args, **kwargs):
    done = subprocess.run(args, capture_output=True, text=True, **kwargs)
    if done.returncode != 0:
        sys.exit(f"{' '.join(args[:3])} failed:\n{done.stdout[-3000:]}{done.stderr[-3000:]}")
    return done.stdout


def version():
    with open(os.path.join(ROOT, "app", "settings_view.blood")) as f:
        found = re.search(r'^pub const VERSION: str = "(\d+\.\d+\.\d+)"$', f.read(), re.M)
    if not found:
        sys.exit("app/settings_view.blood has no plain VERSION")
    return found.group(1)


def notices(to):
    """The licences of what the program holds besides Grove: Blood's library, and Reicon's icons."""
    os.makedirs(to)
    toolchain = os.path.dirname(os.path.realpath(shutil.which("blood")))
    for name in ("LICENSE", "THIRD-PARTY-NOTICES.md", "UNICODE-LICENSE.txt"):
        shutil.copyfile(os.path.join(toolchain, name), os.path.join(to, "blood-" + name))
    shutil.copyfile(os.path.join(ROOT, "reicon", "LICENSE"), os.path.join(to, "reicon-LICENSE"))


def bundle(work, number, identity):
    app = os.path.join(work, "Grove.app")
    contents = os.path.join(app, "Contents")
    os.makedirs(os.path.join(contents, "MacOS"))
    os.makedirs(os.path.join(contents, "Resources", "fonts"))
    program = os.path.join(contents, "MacOS", "Grove")
    run("blood", "build", "grove.app.main", "--release", "-o", program, cwd=ROOT,
        env=dict(os.environ, MACOSX_DEPLOYMENT_TARGET=MINIMUM))
    built = re.search(r"\bminos (\S+)", run("otool", "-l", program))
    if not built or built.group(1) != MINIMUM:
        sys.exit(f"the program asks for macOS {built and built.group(1)}, not {MINIMUM}")
    shutil.copyfile(ICON, os.path.join(contents, "Resources", "AppIcon.icns"))
    for name in sorted(os.listdir(FONTS)):
        shutil.copyfile(os.path.join(FONTS, name), os.path.join(contents, "Resources", "fonts", name))
    shutil.copyfile(os.path.join(ROOT, "LICENSE"), os.path.join(contents, "Resources", "LICENSE"))
    notices(os.path.join(contents, "Resources", "licenses"))
    with open(os.path.join(contents, "Info.plist"), "wb") as f:
        plistlib.dump({
            "CFBundleName": "Grove",
            "CFBundleDisplayName": "Grove",
            "CFBundleIdentifier": "run.superalign.grove",
            "CFBundleVersion": number,
            "CFBundleShortVersionString": number,
            "CFBundleExecutable": "Grove",
            "CFBundleIconFile": "AppIcon.icns",
            "CFBundlePackageType": "APPL",
            "CFBundleInfoDictionaryVersion": "6.0",
            "LSMinimumSystemVersion": MINIMUM,
            "NSPrincipalClass": "NSApplication",
            "NSHighResolutionCapable": True,
            "NSSupportsAutomaticGraphicsSwitching": True,
        }, f)
    with open(os.path.join(contents, "PkgInfo"), "wb") as f:
        f.write(b"APPL????")
    sign(app, identity, ["--deep"])
    run("codesign", "--verify", "--deep", "--strict", app)
    return app


def sign(path, identity, extra):
    real = [] if identity == "-" else ["--options", "runtime", "--timestamp"]
    run("codesign", "--force", *extra, "--sign", identity, *real, path)


def disk_image(work, app, out, identity):
    src = os.path.join(work, "src")
    os.mkdir(src)
    run("ditto", "--noclone", app, os.path.join(src, "Grove.app"))
    os.symlink("/Applications", os.path.join(src, "Applications"))
    shutil.copyfile(LAYOUT, os.path.join(src, ".DS_Store"))
    shutil.copyfile(ICON, os.path.join(src, ".VolumeIcon.icns"))
    writable, at = os.path.join(work, "rw.dmg"), os.path.join(work, "mnt")
    os.mkdir(at)
    run("hdiutil", "create", "-ov", "-volname", "Grove", "-srcfolder", src, "-fs", "HFS+",
        "-format", "UDRW", writable)
    run("hdiutil", "attach", "-readwrite", "-noverify", "-noautoopen", "-nobrowse",
        "-mountpoint", at, writable)
    try:
        # The volume's Finder flag that says it has an icon of its own.
        run("xattr", "-wx", "com.apple.FinderInfo", "00" * 8 + "0400" + "00" * 22, at)
        for made in (".fseventsd", ".Trashes"):
            shutil.rmtree(os.path.join(at, made), ignore_errors=True)
    finally:
        if subprocess.run(["hdiutil", "detach", at], capture_output=True).returncode != 0:
            run("hdiutil", "detach", "-force", at)
    # macOS 27 wants diskutil for this; older systems have only hdiutil.
    if subprocess.run(["diskutil", "image", "create", "from", "-h"], capture_output=True).returncode == 0:
        run("diskutil", "image", "create", "from", "--format", "ULMO", writable, out)
    else:
        run("hdiutil", "convert", writable, "-format", "ULMO", "-ov", "-o", out)
    if identity != "-":
        run("codesign", "--force", "--timestamp", "--sign", identity, out)


def main():
    args = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    args.add_argument("--out", default=os.path.join(ROOT, "build"))
    args.add_argument("--sign", default="-")
    args = args.parse_args()
    number = version()
    out = os.path.abspath(args.out)
    os.makedirs(out, exist_ok=True)
    name = f"grove-{number}-arm64.dmg"
    with tempfile.TemporaryDirectory(prefix="grove-package-") as work:
        app = bundle(work, number, args.sign)
        image = os.path.join(out, name)
        if os.path.exists(image):
            os.remove(image)
        disk_image(work, app, image, args.sign)
        kept = os.path.join(out, "Grove.app")
        shutil.rmtree(kept, ignore_errors=True)
        run("ditto", app, kept)
    with open(image, "rb") as f:
        digest = hashlib.sha256(f.read()).hexdigest()
    with open(os.path.join(out, "checksums.txt"), "w") as f:
        f.write(f"{digest}  {name}\n")
    print(f"{kept}\n{image}\n{os.path.join(out, 'checksums.txt')}")


if __name__ == "__main__":
    main()

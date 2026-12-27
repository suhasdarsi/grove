#!/usr/bin/env python3
"""Builds the release Twig.app, its two disk images and checksums.txt.

    python3 packaging/package.py [--out DIR] [--sign IDENTITY]

The app was called Grove until 0.34.0, and the latest GitHub release must still serve the
updaters of installed copies of Grove: they ask for grove-<version>-arm64.dmg holding a
Grove.app, and swap it into the place of the app they run in. So the release holds that image
beside twig-<version>-arm64.dmg holding Twig.app, both the same build, and checksums.txt names
both. Run it with blood on the PATH. Without --sign the app is signed ad hoc, as every release
so far has been.

A Mac shows an app's own name for it only while the file is called what the Info.plist says
(CFBundleName, CFBundleDisplayName); any other file name is shown as it is. Both say Grove, and
en.lproj says Twig: an updated Grove.app reads "Twig" in Finder and the Dock, and a fresh
Twig.app reads its own name. Nothing is renamed on anyone's disk.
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
ICON = os.path.join(ROOT, "app", "Twig.icns")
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
    """The licences of what the program holds besides Twig: Blood's library, and Reicon's icons."""
    os.makedirs(to)
    toolchain = os.path.dirname(os.path.realpath(shutil.which("blood")))
    for name in ("LICENSE", "THIRD-PARTY-NOTICES.md", "UNICODE-LICENSE.txt"):
        shutil.copyfile(os.path.join(toolchain, name), os.path.join(to, "blood-" + name))
    shutil.copyfile(os.path.join(ROOT, "reicon", "LICENSE"), os.path.join(to, "reicon-LICENSE"))


def bundle(work, number, identity):
    app = os.path.join(work, "Twig.app")
    contents = os.path.join(app, "Contents")
    os.makedirs(os.path.join(contents, "MacOS"))
    os.makedirs(os.path.join(contents, "Resources", "fonts"))
    os.makedirs(os.path.join(contents, "Resources", "en.lproj"))
    with open(os.path.join(contents, "Resources", "en.lproj", "InfoPlist.strings"), "w", encoding="utf-8") as f:
        f.write('CFBundleName = "Twig";\nCFBundleDisplayName = "Twig";\n')
    program = os.path.join(contents, "MacOS", "Twig")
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
            # The file name the updated installs keep; en.lproj holds the name shown.
            "CFBundleName": "Grove",
            "CFBundleDisplayName": "Grove",
            "LSHasLocalizedDisplayName": True,
            "CFBundleDevelopmentRegion": "en",
            "CFBundleIdentifier": "run.superalign.grove",
            "CFBundleVersion": number,
            "CFBundleShortVersionString": number,
            "CFBundleExecutable": "Twig",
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


def layout_for(app_name):
    """The image window's layout, which places its items by file name. The kept one places
    Grove.app; for another name its record, the last in the file's one list, is written again."""
    with open(LAYOUT, "rb") as f:
        data = f.read()
    def key(name):
        return len(name).to_bytes(4, "big") + name.encode("utf-16-be")
    old, new = key("Grove.app"), key(app_name)
    at = data.find(old + b"Ilocblob")
    # After the name: "Ilocblob", a length of four bytes and the sixteen of the place.
    end = at + len(old) + 28
    spare = len(old) - len(new)
    if at < 0 or data.count(old) != 1 or spare < 0 or any(data[end:end + 64]):
        sys.exit("packaging/dmg.DS_Store is not laid out as layout_for reads it")
    return data[:at] + new + data[at + len(old):end] + bytes(spare) + data[end:]


def disk_image(work, app, out, identity, title):
    src = os.path.join(work, "src-" + title)
    os.mkdir(src)
    run("ditto", "--noclone", app, os.path.join(src, title + ".app"))
    os.symlink("/Applications", os.path.join(src, "Applications"))
    with open(os.path.join(src, ".DS_Store"), "wb") as f:
        f.write(layout_for(title + ".app"))
    shutil.copyfile(ICON, os.path.join(src, ".VolumeIcon.icns"))
    writable, at = os.path.join(work, title + "-rw.dmg"), os.path.join(work, title + "-mnt")
    os.mkdir(at)
    run("hdiutil", "create", "-ov", "-volname", title, "-srcfolder", src, "-fs", "HFS+",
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
    sums, made = [], []
    with tempfile.TemporaryDirectory(prefix="grove-package-") as work:
        app = bundle(work, number, args.sign)
        for title in ("Twig", "Grove"):
            name = f"{title.lower()}-{number}-arm64.dmg"
            image = os.path.join(out, name)
            if os.path.exists(image):
                os.remove(image)
            disk_image(work, app, image, args.sign, title)
            with open(image, "rb") as f:
                sums.append(f"{hashlib.sha256(f.read()).hexdigest()}  {name}\n")
            made.append(image)
        kept = os.path.join(out, "Twig.app")
        shutil.rmtree(kept, ignore_errors=True)
        run("ditto", app, kept)
    with open(os.path.join(out, "checksums.txt"), "w") as f:
        f.write("".join(sums))
    print("\n".join([kept, *made, os.path.join(out, "checksums.txt")]))


if __name__ == "__main__":
    main()

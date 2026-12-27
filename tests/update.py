#!/usr/bin/env python3
"""The packaged app updates itself, and installed copies of Grove become it.

    python3 tests/update.py DIR [--from Grove.app]... [--shot OUT.png]   # DIR: package.py --out DIR

Every app runs with no window (--shot), in a temporary folder, with a temporary HOME, TMPDIR and
notes, against a release served on this machine. Nothing is opened or restarted, and nothing
outside the temporary folder is written.

- Each --from is an app as a release published it (from its grove-<version>-arm64.dmg); with
  none, a copy of the new one labelled older stands in. It is installed as Grove.app with
  settings, notes, the grove command and Claude Code's skill, told to update, and its
  replacement is then launched: it must read "Twig", keep what was there, and have the twig
  command and skill in place of Grove's.
- A fresh install from twig-<version>-arm64.dmg.
- From the new app to a later one, under both file names; and an update that fails.
"""
import argparse
import functools
import hashlib
import http.server
import json
import os
import plistlib
import shutil
import subprocess
import sys
import tempfile
import threading

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OLD = "0.31.0"
LATER = "99.0.0"
SKILL = os.path.join(ROOT, "tests", "fixtures", "grove-skill.md")
problems = []


class Quiet(http.server.SimpleHTTPRequestHandler):
    def log_message(self, *args):
        pass


def check(ok, what):
    if not ok:
        problems.append(what)


def plist(app):
    with open(os.path.join(app, "Contents", "Info.plist"), "rb") as f:
        return plistlib.load(f)


def program(app):
    return os.path.join(app, "Contents", "MacOS", plist(app)["CFBundleExecutable"])


def sign(app):
    subprocess.run(["codesign", "--force", "--deep", "--sign", "-", app], check=True, capture_output=True)


def signed(app):
    return subprocess.run(["codesign", "--verify", "--deep", "--strict", app], capture_output=True).returncode == 0


def labelled(app, to, version):
    subprocess.run(["ditto", app, to], check=True)
    info = plist(to)
    info["CFBundleVersion"] = info["CFBundleShortVersionString"] = version
    with open(os.path.join(to, "Contents", "Info.plist"), "wb") as f:
        plistlib.dump(info, f)
    sign(to)


def shown_name(path):
    """The name Finder gives a file."""
    script = ('ObjC.import("Foundation"); function run(a) '
              '{ return $.NSFileManager.defaultManager.displayNameAtPath(a[0]).js }')
    done = subprocess.run(["osascript", "-l", "JavaScript", "-e", script, path], capture_output=True, text=True)
    return done.stdout.strip()


def read(path):
    with open(path, "rb") as f:
        return f.read()


def write(path, data, mode=None):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "wb") as f:
        f.write(data if isinstance(data, bytes) else data.encode())
    if mode:
        os.chmod(path, mode)


def tree(at):
    found = {}
    for folder, _, files in os.walk(at):
        for name in files:
            path = os.path.join(folder, name)
            found[os.path.relpath(path, at)] = hashlib.sha256(read(path)).hexdigest()
    return found


class Machine:
    """A temporary person: their Applications, HOME, TMPDIR and a release served to them."""

    def __init__(self, tmp, name):
        self.root = os.path.join(tmp, name)
        for part in ("Apps", "site", "home", "tmp"):
            os.makedirs(os.path.join(self.root, part))
        self.apps, self.site, self.home = (os.path.join(self.root, p) for p in ("Apps", "site", "home"))
        self.settings = os.path.join(self.home, "Library", "Application Support", "Grove", "settings.json")
        self.notes = os.path.join(self.home, "My notes")

    def env(self, **more):
        return {"HOME": self.home, "TMPDIR": os.path.join(self.root, "tmp"), "PATH": "/usr/bin:/bin",
                "GROVE_NO_OPEN": "1", **more}

    def run(self, app, steps=(), picture=None, **env):
        picture = picture or os.path.join(self.root, "picture.png")
        done = subprocess.run([program(app), "--shot", picture, *steps], env=self.env(**env),
                              capture_output=True, text=True, timeout=300, cwd=self.root)
        check(done.returncode == 0, f"{app} failed: {done.stderr[-600:]}")

    def release(self, version, images):
        """Serves a release holding these (name, path) images and their checksums."""
        shutil.rmtree(self.site)
        os.makedirs(os.path.join(self.site, "releases"))
        sums = []
        for name, path in images:
            shutil.copyfile(path, os.path.join(self.site, name))
            sums.append(f"{hashlib.sha256(read(path)).hexdigest()}  {name}\n")
        write(os.path.join(self.site, "checksums.txt"), "".join(sums))
        server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), functools.partial(Quiet, directory=self.site))
        base = f"http://127.0.0.1:{server.server_address[1]}"
        assets = [{"name": name, "browser_download_url": f"{base}/{name}",
                   "size": os.path.getsize(os.path.join(self.site, name))}
                  for name in [n for n, _ in images] + ["checksums.txt"]]
        with open(os.path.join(self.site, "releases", "latest"), "w") as f:
            json.dump({"tag_name": "v" + version, "html_url": base, "draft": False, "prerelease": False,
                       "assets": assets}, f)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        return server, base

    def update(self, app, version, images, **env):
        server, base = self.release(version, images)
        waits = ["--do", "wait:300"] * 40
        steps = ["--do", "act:check", *waits[:16], "--do", "act:install", *waits]
        self.run(app, steps, GROVE_UPDATE_URL=base, **env)
        server.shutdown()
        check(subprocess.run(["hdiutil", "info"], capture_output=True, text=True).stdout.count(self.root) == 0,
              "a disk image was left mounted")
        left = os.listdir(os.path.join(self.root, "tmp"))
        check(not any(n.startswith("grove-update-") for n in left), f"the download was left: {left}")


def from_grove(tmp, number, old_app, made, new):
    m = Machine(tmp, f"update-{number}")
    installed = os.path.join(m.apps, "Grove.app")
    if old_app:
        subprocess.run(["ditto", old_app, installed], check=True)
        was, env = plist(installed)["CFBundleShortVersionString"], {}
    else:
        labelled(os.path.join(made, "Twig.app"), installed, OLD)
        was, env = OLD, {"GROVE_VERSION": OLD}
    # What the person has.
    write(os.path.join(m.notes, "pages", "Kept.md"), "- a page of my own, about Grove\n")
    write(os.path.join(m.notes, "journals", "2026_07_01.md"), "- [[Kept]]\n")
    write(os.path.join(m.notes, "grove", "config.json"), '{"favorites":["Kept"]}')
    write(os.path.join(m.notes, "grove", ".recycle", "pages_Gone.md"), "- gone\n")
    settings = {"graph": m.notes, "textSize": 15, "typewriter": True, "keys": {"search": "Cmd+J"},
                "tagViews": {"Kept": {"sort": "Kept", "desc": True}}, "somethingElse": 7}
    write(m.settings, json.dumps(settings))
    old_exe = os.path.join(installed, "Contents", "MacOS", "Grove")
    grove = os.path.join(m.home, ".local", "bin", "grove")
    write(grove, "#!/bin/sh\n# The grove command, installed by Grove's Settings › Agent.\n"
                 f"exec '{old_exe}' cli \"$@\"\n", 0o755)
    old_skill = os.path.join(m.home, ".claude", "skills", "grove", "SKILL.md")
    write(old_skill, read(SKILL))
    notes = tree(m.notes)

    image = f"grove-{new}-arm64.dmg"
    images = [(f"twig-{new}-arm64.dmg", os.path.join(made, f"twig-{new}-arm64.dmg")),
              (image, os.path.join(made, image))]
    m.update(installed, new, images, **env)
    check(plist(installed)["CFBundleShortVersionString"] == new, f"{was}: the installed app was not replaced")
    check(signed(installed), f"{was}: the installed app's signature does not verify")
    apps = sorted(n for n in os.listdir(m.apps) if not n.startswith("."))
    check(apps == ["Grove.app"], f"{was}: beside the app: {apps}")
    check(shown_name(installed) == "Twig", f"{was}: Finder would show {shown_name(installed)!r}")
    check(not os.path.exists(os.path.join(m.home, ".local", "bin", "twig")), f"{was}: the old app's run installed twig")

    # The first launch of what was put there, and another.
    for launch in (1, 2):
        m.run(installed, GROVE_SETTLE="1")
        twig = os.path.join(m.home, ".local", "bin", "twig")
        check(os.path.isfile(twig) and program(installed) in read(twig).decode(), f"{was}, launch {launch}: no twig command")
        check(not os.path.exists(grove), f"{was}, launch {launch}: the grove command is still there")
        check(not os.path.exists(os.path.dirname(old_skill)), f"{was}, launch {launch}: Grove's skill is still there")
        skill = os.path.join(m.home, ".claude", "skills", "twig", "SKILL.md")
        check(os.path.isfile(skill) and read(skill).startswith(b"---\nname: twig\n"), f"{was}, launch {launch}: no twig skill")
    said = subprocess.run([twig, "where", "--plain"], env=m.env(), capture_output=True, text=True)
    check(said.stdout.strip() == m.notes, f"{was}: twig where said {said.stdout!r} {said.stderr!r}")
    found = subprocess.run([twig, "search", m.notes, "of my own"], env=m.env(), capture_output=True, text=True)
    check("Kept" in found.stdout, f"{was}: twig search found {found.stdout[:200]!r}")
    check(tree(m.notes) == notes, f"{was}: the notes folder changed")
    now = json.loads(read(m.settings))
    check(all(now.get(k) == v for k, v in settings.items()), f"{was}: settings changed: {now}")
    return was


def fresh(tmp, made, new, picture):
    m = Machine(tmp, "fresh")
    at = os.path.join(m.root, "image")
    os.mkdir(at)
    for title in ("Grove", "Twig"):
        image = os.path.join(made, f"{title.lower()}-{new}-arm64.dmg")
        subprocess.run(["hdiutil", "attach", "-quiet", "-readonly", "-nobrowse", "-noautoopen",
                        "-mountpoint", at, image], check=True)
        try:
            app = os.path.join(at, title + ".app")
            seen = sorted(n for n in os.listdir(at) if not n.startswith("."))
            check(seen == sorted(["Applications", title + ".app"]), f"{title}'s image holds {seen}")
            check((title + ".app").encode("utf-16-be") in read(os.path.join(at, ".DS_Store")), f"{title}'s image places no {title}.app")
            check(shown_name(app) == "Twig", f"in {title}'s image Finder would show {shown_name(app)!r}")
            check(signed(app), f"{title}'s app does not verify")
            if title == "Twig":
                subprocess.run(["ditto", app, os.path.join(m.apps, "Twig.app")], check=True)
        finally:
            subprocess.run(["hdiutil", "detach", "-quiet", "-force", at], check=True)
    installed = os.path.join(m.apps, "Twig.app")
    for _ in range(2):
        m.run(installed, picture=picture, GROVE_SETTLE="1")
    notes = os.path.join(m.home, "Documents", "Grove", "pages", "Getting started.md")
    check(os.path.isfile(notes) and b"Twig" in read(notes) and b"Grove" not in read(notes).replace(b"Documents/Grove", b""),
          "a new folder's first page does not say Twig")
    check(not os.path.exists(os.path.join(m.home, ".local")) and not os.path.exists(os.path.join(m.home, ".claude")),
          "a fresh install put a command or a skill in place unasked")


def later(tmp, made, new):
    later_app = os.path.join(tmp, "later", "Twig.app")
    labelled(os.path.join(made, "Twig.app"), later_app, LATER)
    image = os.path.join(tmp, f"twig-{LATER}-arm64.dmg")
    subprocess.run(["hdiutil", "create", "-quiet", "-volname", "Twig", "-srcfolder", os.path.dirname(later_app),
                    "-fs", "HFS+", image], check=True)
    # Only the new name, as releases may be once no Grove asks for the old one.
    images = [(f"twig-{LATER}-arm64.dmg", image)]
    for name in ("Twig.app", "Grove.app"):
        m = Machine(tmp, "later-" + name)
        installed = os.path.join(m.apps, name)
        subprocess.run(["ditto", os.path.join(made, "Twig.app"), installed], check=True)
        m.update(installed, LATER, images)
        check(plist(installed)["CFBundleShortVersionString"] == LATER and signed(installed),
              f"{new} to {LATER} as {name}: not replaced")
        check(shown_name(installed) == "Twig", f"{name} at {LATER}: Finder would show {shown_name(installed)!r}")

    # An image that is not what checksums.txt says leaves the installed app alone.
    m = Machine(tmp, "broken")
    installed = os.path.join(m.apps, "Grove.app")
    labelled(os.path.join(made, "Twig.app"), installed, OLD)
    before = tree(installed)
    server, base = m.release(LATER, images)
    write(os.path.join(m.site, f"twig-{LATER}-arm64.dmg"), b"cut short")
    waits = ["--do", "wait:300"] * 30
    m.run(installed, ["--do", "act:check", *waits[:16], "--do", "act:install", *waits],
          GROVE_UPDATE_URL=base, GROVE_VERSION=OLD)
    server.shutdown()
    check(tree(installed) == before and os.listdir(m.apps) == ["Grove.app"], "a failed update touched the app")


def main():
    args = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    args.add_argument("made")
    args.add_argument("--from", dest="olds", action="append", default=[])
    args.add_argument("--shot", help="keep the fresh install's picture here")
    args = args.parse_args()
    made = os.path.abspath(args.made)
    new = plist(os.path.join(made, "Twig.app"))["CFBundleShortVersionString"]
    with tempfile.TemporaryDirectory(prefix="grove-update-test-") as tmp:
        tmp = os.path.realpath(tmp)
        updated = [from_grove(tmp, n, old and os.path.abspath(old), made, new) for n, old in enumerate(args.olds or [None])]
        fresh(tmp, made, new, args.shot and os.path.abspath(args.shot))
        later(tmp, made, new)
    if problems:
        sys.exit("\n".join(problems))
    print(f"updated {', '.join(updated)} to {new}; fresh install; {new} to {LATER} under both names; a failed update")


if __name__ == "__main__":
    main()

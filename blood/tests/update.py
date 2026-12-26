#!/usr/bin/env python3
"""The packaged app updates itself from a release served on this machine.

    python3 tests/update.py DIR     # what packaging/package.py --out DIR made

A copy of the app, labelled older, is installed in a temporary folder and run with no window
(--shot). It is told to check for an update and install it from a fake release at
GROVE_UPDATE_URL, with a temporary HOME, TMPDIR and notes. Nothing is opened or restarted.
"""
import functools
import http.server
import json
import os
import plistlib
import shutil
import subprocess
import sys
import tempfile
import threading

OLD = "0.31.0"


class Quiet(http.server.SimpleHTTPRequestHandler):
    def log_message(self, *args):
        pass


def plist(app):
    with open(os.path.join(app, "Contents", "Info.plist"), "rb") as f:
        return plistlib.load(f)


def main():
    made = os.path.abspath(sys.argv[1])
    new = plist(os.path.join(made, "Grove.app"))["CFBundleShortVersionString"]
    image = f"grove-{new}-arm64.dmg"
    with tempfile.TemporaryDirectory(prefix="grove-update-test-") as tmp:
        tmp = os.path.realpath(tmp)
        folders = {name: os.path.join(tmp, name) for name in ("Apps", "site", "home", "tmp", "notes")}
        for at in folders.values():
            os.mkdir(at)
        installed = os.path.join(folders["Apps"], "Grove.app")
        subprocess.run(["ditto", os.path.join(made, "Grove.app"), installed], check=True)
        info = plist(installed)
        info["CFBundleVersion"] = info["CFBundleShortVersionString"] = OLD
        with open(os.path.join(installed, "Contents", "Info.plist"), "wb") as f:
            plistlib.dump(info, f)
        subprocess.run(["codesign", "--force", "--deep", "--sign", "-", installed],
                       check=True, capture_output=True)

        os.makedirs(os.path.join(folders["site"], "releases"))
        for name in (image, "checksums.txt"):
            shutil.copyfile(os.path.join(made, name), os.path.join(folders["site"], name))
        server = http.server.ThreadingHTTPServer(
            ("127.0.0.1", 0), functools.partial(Quiet, directory=folders["site"]))
        base = f"http://127.0.0.1:{server.server_address[1]}"
        release = {"tag_name": "v" + new, "html_url": base, "draft": False, "prerelease": False,
                   "assets": [{"name": name, "browser_download_url": f"{base}/{name}",
                               "size": os.path.getsize(os.path.join(folders["site"], name))}
                              for name in (image, "checksums.txt")]}
        with open(os.path.join(folders["site"], "releases", "latest"), "w") as f:
            json.dump(release, f)
        threading.Thread(target=server.serve_forever, daemon=True).start()

        env = {"HOME": folders["home"], "TMPDIR": folders["tmp"], "PATH": "/usr/bin:/bin",
               "GROVE_GRAPH": folders["notes"], "GROVE_NO_OPEN": "1",
               "GROVE_UPDATE_URL": base, "GROVE_VERSION": OLD}
        waits = ["--do", "wait:300"] * 40
        steps = ["--do", "act:check", *waits[:16], "--do", "act:install", *waits]
        picture = os.path.join(tmp, "after.png")
        done = subprocess.run([os.path.join(installed, "Contents", "MacOS", "Grove"), "--shot", picture, *steps],
                              env=env, capture_output=True, text=True, timeout=300)
        server.shutdown()
        if len(sys.argv) > 2:
            shutil.copyfile(picture, sys.argv[2])

        problems = []
        if done.returncode != 0:
            problems.append(f"the app failed: {done.stderr[-600:]}")
        if plist(installed)["CFBundleShortVersionString"] != new:
            problems.append("the installed app was not replaced")
        if subprocess.run(["codesign", "--verify", "--deep", "--strict", installed], capture_output=True).returncode != 0:
            problems.append("the installed app's signature does not verify")
        if subprocess.run(["hdiutil", "info"], capture_output=True, text=True).stdout.count(tmp):
            problems.append("a disk image was left mounted")
        left = sorted(os.listdir(folders["tmp"]))
        if any(name.startswith("grove-update-") for name in left):
            problems.append(f"the download was left: {left}")
        if problems:
            sys.exit("\n".join(problems))
        print(f"updated {OLD} to {new}; beside the app: {sorted(os.listdir(folders['Apps']))}")


if __name__ == "__main__":
    main()

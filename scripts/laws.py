#!/usr/bin/env python3
"""Checks the laws of LAWS.md: that each has a check and each check a law, and that none is broken.

A check is a test named "law 7: ..." or "law 7, keys: ..." which looks for a case that breaks the law
by making many up at random. One that is broken is told in the law's own words, with the smallest
steps found that break it and how to do them again. Nothing opens a window, and notes are temporary.

    python3 scripts/laws.py                 the short run, as in scripts/check.sh
    python3 scripts/laws.py --long          before a release: many more cases, other ones each time
    python3 scripts/laws.py --only 7        one law
    python3 scripts/laws.py --again TOKEN   a case that was found, again
    python3 scripts/laws.py --list          only that laws and checks belong together
"""
import argparse
import glob
import os
import re
import secrets
import subprocess
import sys
import tempfile
import time

LAW = re.compile(r"^(\d+)\. (.+)$")
CHECK = re.compile(r'^test "law (\d+)(?:, ([^:"]+))?: ', re.M)
TAG = '@tag("law")\n'
SEARCH = re.compile(r'\bsearch\("([^"]+)", \d+\)')


def laws(text):
    """The numbered lines, with those that go on under them."""
    out, on = {}, None
    for line in text.splitlines():
        m = LAW.match(line)
        if m:
            on = int(m[1])
            if on in out:
                sys.exit(f"LAWS.md has two laws numbered {on}")
            out[on] = m[2]
        elif on and line.startswith("   ") and line.strip():
            out[on] += " " + line.strip()
        else:
            on = None
    return out


def tagged():
    """Tests that scripts/check.sh leaves out with the laws, by their tag, and that are no check of one."""
    wrong = []
    for path in sorted(glob.glob("*/*.blood")):
        with open(path, encoding="utf-8") as f:
            lines = f.read().splitlines(keepends=True)
        for i, line in enumerate(lines):
            if re.search(r'@tag\(.*"law"', line):
                after = lines[i + 1] if i + 1 < len(lines) else ""
                if line != TAG or not CHECK.match(after) or not path.endswith("_tests.blood"):
                    wrong.append(f'{path}:{i + 1}: only a check of a law has the tag law, as {TAG.strip()} on the line before test "law 7: ..."')
    return wrong


def checks():
    """Every check by what it calls itself, and what does not fit."""
    out, wrong = {}, []
    for path in sorted(glob.glob("*/*_tests.blood")):
        with open(path, encoding="utf-8") as f:
            text = f.read()
        for m in CHECK.finditer(text):
            name = m[1] + (f"-{m[2].replace(' ', '-')}" if m[2] else "")
            end = text.find("\ntest \"", m.end())
            made = SEARCH.findall(text[m.end():end if end > 0 else len(text)])
            if name in out:
                wrong.append(f"{path}: two checks are named {name}")
            if made[:1] != [name]:
                wrong.append(f'{path}: the check of law {m[1]} makes no cases with search("{name}", ...)')
            if not text.endswith(TAG, 0, m.start()):
                wrong.append(f"{path}: the check {name} needs {TAG.strip()} before it")
            out[name] = (int(m[1]), path)
    return out, wrong


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--long", action="store_true")
    p.add_argument("--only", default="", help="laws by number, or checks by name: 7,1-merging")
    p.add_argument("--again", default="", metavar="TOKEN")
    p.add_argument("--list", action="store_true")
    p.add_argument("--times", type=int, default=0, help="how many times the cases of the short run")
    p.add_argument("--from", dest="start", type=int, default=-1, help="the first case, to do a long run again")
    o = p.parse_args()
    os.chdir(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))

    with open("LAWS.md", encoding="utf-8") as f:
        law = laws(f.read())
    check, wrong = checks()
    wrong += tagged()
    if not law:
        wrong.append("LAWS.md has no laws")
    for n in law:
        if not any(k == n for k, _ in check.values()):
            wrong.append(f"law {n} has no check: {law[n]}")
    for name, (n, path) in check.items():
        if n not in law:
            wrong.append(f"{path}: the check {name} is of no law in LAWS.md")
    if wrong and (o.only or o.again):
        print("\n".join(wrong), file=sys.stderr)
    elif wrong:
        sys.exit("\n".join(wrong))
    print(f"{len(law)} laws, {len(check)} checks")
    if o.list:
        return

    wanted = [w for w in o.only.split(",") if w]
    if o.again:
        # bt1_<length of the check's name>_<its name>_<the numbers drawn>
        m = re.match(r"bt1_(\d+)_", o.again)
        wanted = [o.again[m.end():m.end() + int(m[1])]] if m else ["?"]
    run = [c for c in check if not wanted or c in wanted or str(check[c][0]) in wanted and not o.again]
    if not run:
        sys.exit(f"no check is named {', '.join(wanted)}")
    times = o.times or (12 if o.long else 1)
    start = o.start if o.start >= 0 else (secrets.randbelow(10**12) if o.long else 0)
    if times > 1:
        print(f"from case {start}; for the same cases again: --times {times} --from {start}")
    with tempfile.TemporaryDirectory(prefix="twig-laws-") as tmp:
        to = os.path.join(tmp, "found")
        notes = os.path.join(tmp, "notes")
        os.mkdir(to)
        os.mkdir(notes)
        # HOME stays real: Blood keeps its packages there. Each check makes a home of its own.
        env = dict(os.environ, GROVE_NO_OPEN="1", GROVE_GRAPH=notes,
                   GROVE_LAWS=f"{times} {start} {to} {o.again or '-'}", BLOOD_NO_VERDICT_CACHE="1",
                   PATH=os.path.expanduser("~/.blood/bin") + os.pathsep + os.environ["PATH"])
        cmd = ["blood", "test", *sorted({check[c][1] for c in run}), "--timeout", "900" if times > 1 else "90"]
        for c in run:
            n, _, part = c.partition("-")
            cmd += ["-k", f"law {n}{', ' + part.replace('-', ' ') if part else ''}: "]
        begun = time.monotonic()
        done = subprocess.run(cmd, env=env, capture_output=True, text=True, encoding="utf-8")
        took = time.monotonic() - begun
        broken, cases, silent = {}, 0, []
        for c in run:
            try:
                with open(os.path.join(to, c), encoding="utf-8") as f:
                    tried, _, found = f.read().partition("\n")
            except FileNotFoundError:
                silent.append(c)
                continue
            cases += int(tried)
            if found:
                broken[c] = found
            elif int(tried) == 0 and not o.again:
                silent.append(c)
    for c, found in broken.items():
        n = check[c][0]
        why, _, again = found.rpartition("again: ")
        print(f"\nLaw {n} is broken: {law[n]}\n{why.rstrip()}\nTo do this again: python3 scripts/laws.py --again '{again.strip()}'")
    if silent or done.returncode and not broken:
        said = [line for line in (done.stdout + done.stderr).splitlines() if not line.startswith(("  rerun", "query-v2"))]
        refused = [k for k, line in enumerate(said) if "rejected" in line]
        print("\n".join(said[refused[0]:][:40] if refused else said[-40:]))
        for c in silent:
            print(f"The check {c} tried no case, so it says nothing of law {check[c][0]}.")
    if broken or silent or done.returncode:
        sys.exit(1)
    print("that case breaks no law now" if o.again else f"no law is broken in {cases} cases, {took:.0f} s")


if __name__ == "__main__":
    main()

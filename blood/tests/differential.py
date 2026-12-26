#!/usr/bin/env python3
"""Runs random notes and random edits through a grove command and holds its answers against the
ones recorded in expected/differential.json (see recorded.py).

    python3 blood/tests/differential.py <grove> [--record [cases] [seed]]

Standard library only; everything it writes goes to a temporary folder.
"""
import concurrent.futures, json, os, subprocess, sys, tempfile

from recorded import Stable, digest, load, save

PIECES = ["- a", "\t- b", "  - c", "", "  cont", "* star", "# head", "prose", "```", "  ```", "key:: v", "  id:: x",
          "-", "- ", "\t\t\t- deep", "    - four", " ", "\t", "- TODO x", "1. one", "> quote", "---", "+ plus",
          "\t  second line", "  collapsed:: true", "- [[l]] #t ((u))", "é\U0001F331", "-no space", "- ~~~", "  ~~~",
          "~~~", "- ```go", "  ````", "\t  ```", "- DOING [#B] y", "- DONE", "  owner:: [[A B]] #c/d", "- \\#not #yes `#no`",
          "- #[[two words]] #दिल्ली", "title:: T", "- (( x )) [[ ]] [[ Foo ]]", "  - DONE\tz", "\r", "- NOW [#A]"]
TEXTS = ["", "x", "new text", "two\nlines", "- bullet", "```\ncode", "k:: v", "a\n\nb", "~~~\nq\n~~~", "DOING t", "#tag [[P]]",
         "é\U0001F331z", " lead", "trail ", "a\nkey:: v\nb"]
OPS = ["indent", "outdent", "move_up", "move_down", "split", "merge_prev", "delete", "toggle_collapse", "cycle_todo",
       "set_content", "set_property", "paste"]


def document(r):
    nl = r.choice(["\n", "\n", "\n", "\r\n"])
    data = nl.join(r.choice(PIECES) for _ in range(r.randint(0, 14)))
    if r.random() < 0.7:
        data += nl
    raw = data.encode("utf-8")
    if r.random() < 0.05:
        raw = raw.replace(b"cont", b"caf\xe9")
    return b"\xef\xbb\xbf" + raw if r.random() < 0.05 else raw


def edits(r):
    out = []
    for _ in range(r.randint(0, 6)):
        op = {"op": r.choice(OPS), "at": [r.randint(0, 3) for _ in range(r.choice([1, 1, 2, 2, 3]))]}
        if op["op"] == "split":
            op["offset"] = r.randint(0, 6)
        elif op["op"] == "set_property":
            op["offset"] = r.randint(0, 2)
            op["content"] = r.choice(["k:: v", "id:: 9", "", "status:: done", "bad"])
        elif op["op"] in ("set_content", "paste"):
            op["content"] = r.choice(TEXTS + ["- p\n\t- q\n- r", "text\n- p\n  k:: v"])
        out.append(op)
    return out


def run(binary, *args):
    p = subprocess.run([binary, *args], capture_output=True, timeout=30)
    return p.returncode, p.stdout


def case(grove, seed, folder, want):
    """The digests of one case, and what is wrong with it: the first answer that is not the one
    recorded. With nothing to hold against (None), only the digests."""
    r = Stable(seed)
    raw = document(r)
    tries = edits(r)
    doc = os.path.join(folder, "%d.md" % seed)
    ops = os.path.join(folder, "%d.json" % seed)
    with open(doc, "wb") as f:
        f.write(raw)
    got = []

    def hold(what, value, shown):
        got.append(digest(value))
        at = len(got) - 1
        if want is None or (at < len(want) and want[at] == got[at]):
            return None
        return "seed %d: %s differs\n  file: %r\n%s" % (seed, what, raw, shown)

    wrong = hold("the case made", [raw, tries], "  (the generator no longer makes what was recorded)")
    if wrong:
        return got, wrong
    a = run(grove, "parse", doc)
    wrong = hold("parse", [a[0], json.loads(a[1]) if a[1] else None], "  got: %r" % (a,))
    if wrong:
        return got, wrong
    back = run(grove, "format", doc)[1]
    if back != raw:
        return got, "seed %d: format changes the file\n  file: %r\n  got:  %r" % (seed, raw, back)
    # Edits that cannot be made stop the list, so each is tried and only the ones that can be are kept.
    good = []
    for op in tries:
        with open(ops, "w") as f:
            json.dump(good + [op], f)
        a = run(grove, "apply", doc, ops)
        wrong = hold("apply", [a[0] == 0, a[1] if a[0] == 0 else None], "  ops:  %s\n  got:  %r" % (json.dumps(good + [op]), a))
        if wrong:
            return got, wrong
        if a[0] == 0:
            good.append(op)
    return got, None


def main():
    grove = os.path.abspath(sys.argv[1])
    record = "--record" in sys.argv
    if record:
        rest = sys.argv[sys.argv.index("--record") + 1:]
        count = int(rest[0]) if rest else 1000
        first = int(rest[1]) if len(rest) > 1 else 1
        wants = [None] * count
    else:
        kept = load("differential.json")
        count, first, wants = kept["cases"], kept["seed"], kept["results"]
    with tempfile.TemporaryDirectory() as folder, concurrent.futures.ThreadPoolExecutor(os.cpu_count()) as pool:
        results = list(pool.map(lambda i: case(grove, first + i, folder, wants[i]), range(count)))
    if record:
        save("differential.json", count, first, [got for got, _ in results])
        print("%d cases recorded" % count)
        return 0
    bad = [wrong for _, wrong in results if wrong]
    for wrong in bad[:6]:
        print(wrong)
    print("%d cases, %d differ" % (count, len(bad)))
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())

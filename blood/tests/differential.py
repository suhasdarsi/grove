#!/usr/bin/env python3
"""Runs random notes and random edits through two grove commands and compares them.

    python3 blood/tests/differential.py <reference grove> <grove under test> [cases] [seed]

The reference is the Go build (go build -o bin/grove-go ./cmd/grove). Standard library only;
everything it writes goes to a temporary folder.
"""
import concurrent.futures, json, os, random, subprocess, sys, tempfile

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


def case(reference, tested, seed, folder):
    r = random.Random(seed)
    raw = document(r)
    doc = os.path.join(folder, "%d.md" % seed)
    ops = os.path.join(folder, "%d.json" % seed)
    with open(doc, "wb") as f:
        f.write(raw)
    a, b = run(reference, "parse", doc), run(tested, "parse", doc)
    if a[0] != b[0] or json.loads(a[1]) != json.loads(b[1]):
        return seed, "parse", raw, None, a, b
    if run(tested, "format", doc)[1] != raw:
        return seed, "format", raw, None, raw, run(tested, "format", doc)
    # Edits that cannot be made stop the list, so each is tried and only the ones that can be are kept.
    good = []
    for op in edits(r):
        with open(ops, "w") as f:
            json.dump(good + [op], f)
        a, b = run(reference, "apply", doc, ops), run(tested, "apply", doc, ops)
        if (a[0] == 0) != (b[0] == 0) or (a[0] == 0 and a[1] != b[1]):
            return seed, "apply", raw, good + [op], a, b
        if a[0] == 0:
            good.append(op)
    return None


def main():
    reference, tested = map(os.path.abspath, sys.argv[1:3])
    count = int(sys.argv[3]) if len(sys.argv) > 3 else 2000
    first = int(sys.argv[4]) if len(sys.argv) > 4 else 1
    with tempfile.TemporaryDirectory() as folder, concurrent.futures.ThreadPoolExecutor(os.cpu_count()) as pool:
        results = pool.map(lambda s: case(reference, tested, s, folder), range(first, first + count))
        bad = [x for x in results if x]
    for seed, what, raw, ops, a, b in bad[:6]:
        print("seed %d: %s differs\n  file: %r\n  ops:  %s\n  want: %r\n  got:  %r" % (seed, what, raw, json.dumps(ops), a, b))
    print("%d cases, %d differ" % (count, len(bad)))
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())

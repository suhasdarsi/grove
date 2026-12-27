#!/usr/bin/env python3
"""Runs random command sequences on random graphs through a grove command and holds what it
prints, whether it fails, and every file it leaves against what is recorded in
expected/differential_graph.json (see recorded.py); run through tests/disks.py, on exFAT and
FAT32 drives, against expected/differential_graph_plain.json.

    python3 tests/differential_graph.py <grove> [--record [cases] [seed]]

Standard library only; every graph, and HOME, is a temporary folder. Failure messages may differ
in wording: only the exit status is held, but for a folder of notes that is not there.
"""
import concurrent.futures, json, os, re, shutil, subprocess, sys, tempfile, unicodedata

from recorded import Stable, digest, load, save

TAGS = ["Post", "idea", "Blog Post", "Person", "Action Item", "x/y", "é"]
FIELDS = ["Status", "Due", "Owner", "Score", "Kind", "Link", "Done", "Total"]
OPTIONS = ["Draft", "Done", "In Review", "Ünï"]
VALUES = OPTIONS + ["", "3", "1,200.5", "2026-01-02", "[[Jan 2nd, 2026]]", "[[Ann]]", "[[Ann]] [[Bob]]", "yes", "Draft, Done",
                    "https://a.b/c", "x@y.zz", "draft", "some text",
                    "Ann", "bob", "((u1))", "[[Ann]], ((u2))", "[[Q]] ((u9))"]
NAMES = TAGS + ["Ann", "Bob", "Notes", "A/B", "Q", "today is", "Jan 2nd, 2026", "What?", "2026-01-02"]
KINDS = ["text", "number", "choice", "multi-select", "date", "checkbox", "url", "email", "relation", "rollup", "reference", "ref", "bogus"]
DONE = {}  # commands that succeeded, so a run shows what it covered
STAMP = re.compile(rb"\d{8}T\d{6}\.\d+|\d{4}-\d\d-\d\dT[\d_:]+(\.\d+)*(Z|[+-]\d\d:\d\d)?")


def tag_text(r, t=None):
    t = t or r.choice(TAGS)
    return "#[[%s]]" % t if " " in t or r.random() < 0.3 else "#" + t


def definition(r):
    out = ["- Supertag fields", "  supertag-template:: true"]
    if r.random() < 0.3:
        out.append("  supertag-color:: " + r.choice(["teal", "RED", "none", "nope"]))
    if r.random() < 0.2:
        out.append("  supertag-icon:: " + r.choice(["pen", "book", "??"]))
    for f in r.sample(FIELDS, r.randint(1, 4)):
        out.append("\t- %s: %s" % (f, r.choice(VALUES + ["", "", ""])))
        if r.random() < 0.7:
            kind = r.choice(KINDS)
            out.append("\t\t- type: " + kind)
            if kind in ("choice", "multi-select"):
                out.append("\t\t- options: " + ", ".join(r.sample(OPTIONS, r.randint(1, 4))))
            if kind == "relation" and r.random() < 0.8:
                out.append("\t\t- relation-tag: " + r.choice(TAGS))
            if kind in ("reference", "ref") and r.random() < 0.85:
                t = r.choice(TAGS + ["", "Nobody"])
                out.append("\t\t- from: " + r.choice([t, t, "#" + t, "[[%s]]" % t]))
            if kind == "rollup":
                out += ["\t\t- rollup-via: " + r.choice(FIELDS), "\t\t- rollup-property: " + r.choice(FIELDS), "\t\t- rollup-calculate: count"]
    # Starter content: a definition's other children.
    if r.random() < 0.4:
        for row in r.sample(["\t- Notes", "\t- TODO read %s" % tag_text(r), "\t-", "\t- **Agenda**\n\t\t- first\n\t\t- second",
                             "\t- kept\n\t  id:: s1", "\t- folded\n\t  collapsed:: true\n\t\t- in", "\t- ```\n\t  code\n\t  ```", "\t- two\n\t  lines"], r.randint(1, 3)):
            out.insert(r.randint(2, len(out)) if r.random() < 0.3 else len(out), row)
    return out


def query(r):
    q = tag_text(r)
    for _ in range(r.randint(0, 2)):
        q += r.choice([' | %s = "%s"' % (r.choice(FIELDS), r.choice(VALUES)), " | sort %s desc" % r.choice(FIELDS), " | group " + r.choice(FIELDS), " | nonsense"])
    return "- {{query %s}}" % q if r.random() < 0.7 else "- " + q


def body(r):
    out = []
    for _ in range(r.randint(0, 5)):
        k = r.random()
        if k < 0.35:
            out.append("- %s %s" % (r.choice(["note", "TODO do", "see [[%s]]" % r.choice(NAMES), "plain ann"]), tag_text(r)))
            for f in r.sample(FIELDS, r.randint(0, 3)):
                out.append("\t- %s: %s" % (f, r.choice(VALUES)))
                if r.random() < 0.1:
                    out.append("\t\t- under it")
        elif k < 0.5:
            out.append(query(r))
        elif k < 0.6:
            out += ["- props", "  %s:: %s" % (r.choice(FIELDS).lower(), r.choice(VALUES)), "  id:: u%d" % r.randint(0, 5)]
        elif k < 0.7:
            out.append("- ((u%d)) `#Post` \\#idea" % r.randint(0, 5))
        else:
            out.append("- " + r.choice(["text", "[[%s]] and #%s" % (r.choice(NAMES), r.choice(["Post", "idea"])), "Notes", "a\n  b"]))
    return out


def page(r, name):
    out = []
    k = r.random()
    if k < 0.35:
        out.append(" ".join(tag_text(r) for _ in range(r.randint(1, 2))))
        for f in r.sample(FIELDS, r.randint(0, 3)):
            out.append("%s: %s" % (f, r.choice(VALUES)))
        if r.random() < 0.8:
            out.append("")
    elif k < 0.6:
        out.append("- %s %s" % (name, " ".join(tag_text(r) for _ in range(r.randint(1, 2)))))
        if r.random() < 0.2:
            out.append("  id:: u%d" % r.randint(0, 5))
        for f in r.sample(FIELDS, r.randint(0, 2)):
            out.append("\t- %s: %s" % (f, r.choice(VALUES)))
        if r.random() < 0.3:
            out.append("")
    elif k < 0.7:
        out += ["%s:: %s" % (r.choice(FIELDS), r.choice(VALUES)), ""]
    elif k < 0.74:
        # What a type taken off leaves behind.
        for f in r.sample(FIELDS, r.randint(1, 3)):
            out.append("%s: %s" % (f, r.choice(VALUES)))
        out.append("")
    elif k < 0.76:
        out += ["-"]
    if name in TAGS and r.random() < 0.8:
        out += definition(r)
    out += body(r)
    return (("\r\n" if r.random() < 0.1 else "\n").join(out) + r.choice(["\n", "\n", "\n", ""])).encode()


def graph(r, folder):
    os.makedirs(folder + "/pages")
    os.makedirs(folder + "/journals")
    for n in r.sample(NAMES, r.randint(3, 10)):
        f = n.replace("/", r.choice(["___", "%2F"])).replace("?", "%3F")
        open("%s/pages/%s.md" % (folder, f), "wb").write(page(r, n))
    if r.random() < 0.08:
        open(folder + "/pages/POST%20.md", "wb").write(page(r, "Post"))
    if r.random() < 0.5:
        open(folder + "/journals/2026_01_02.md", "wb").write(page(r, "Jan 2nd, 2026"))
    if r.random() < 0.3:
        os.makedirs(folder + "/logseq/bak")
        open(folder + "/logseq/config.edn", "w").write('{:journal/page-title-format "%s"\n :favorites ["Ann" "Q"]}\n' % r.choice(["yyyy-MM-dd", "EEE, dd-MM-yyyy", "MMM do, yyyy"]))
        open(folder + "/logseq/bak/x.md", "w").write("- old\n")
    if r.random() < 0.4:  # favorites, which a rename rewrites
        os.makedirs(folder + "/grove", exist_ok=True)
        favorites = r.sample(NAMES + ["ann", "Gone"], r.randint(1, 4))
        kept = {"favorites": favorites} if r.random() < 0.8 else {"mine": [1, {"a": None}], "favorites": favorites}
        open(folder + "/grove/config.json", "w").write(json.dumps(kept, indent=r.choice([2, 4, None])) + r.choice(["\n", ""]))


def commands(r):
    n = lambda: r.choice(NAMES + ["Nowhere", "ANN"])
    t = lambda: r.choice(TAGS + ["#Post", "#[[Blog Post]]", "new one", "bad[tag"])
    f = lambda: r.choice(FIELDS + ["status", "Nope"])
    v = lambda: r.choice(VALUES)
    pick = {
        "pages": lambda: [], "stats": lambda: [], "tags": lambda: [], "recycled": lambda: [], "favorites": lambda: r.choice([[], ["add", n()], ["remove", "Ann"], ["bad", "x"]]),
        "backlinks": lambda: [n()], "unlinked": lambda: [n()], "search": lambda: [r.choice(["a", "ÉÜ", "note", "ann"])], "resolve": lambda: ["u%d" % r.randint(0, 5)],
        "read": lambda: [n()], "append": lambda: [n(), r.choice(["hello", "k:: v", "two\nlines", " "])], "write": lambda: [n()], "delete": lambda: [n()],
        "rename": lambda: [n(), r.choice(["Fresh", "A/C", "Ann", "post", "Two Words", ""])],
        "tagged": lambda: [t()] + (["%s=%s" % (f(), v())] if r.random() < 0.5 else []),
        "tag": lambda: [n(), t()], "untag": lambda: [n(), t()], "set": lambda: [n(), f(), v()],
        "tag-icon": lambda: [t(), r.choice(["pen", "none", "book", "zzz"])], "tag-color": lambda: [t(), r.choice(["teal", "default", "none", "mauve"])],
        "tag-delete": lambda: [t()] + r.choice([[], ["--dry-run"], ["--remove-fields"]]),
        "rename-option": lambda: [t(), f(), r.choice(OPTIONS), r.choice(OPTIONS + ["Shipped", "a,b", ""])] + r.choice([[], [], ["--definition-only"]]),
        "rename-field": lambda: [t(), f(), r.choice(["Stage", "status", "Due", "a:b", "Ref"])] + r.choice([[], [], ["--dry-run"]]),
        "migrate-tags": lambda: r.choice([[], ["--apply", "-"]]),
        "restore": lambda: ["grove/.recycle/pages_%s.md" % r.choice(["Ann", "Post", "Notes"])] + r.choice([[], ["--as", "Back"]]),
        "purge": lambda: r.choice([["--all", "--dry-run"], ["--all"], ["pages_Ann.md"]]),
    }
    changing = ["tag", "untag", "set", "tag-delete", "rename-option", "rename-field", "migrate-tags", "rename", "tagged", "delete", "delete", "restore", "purge"]
    out = []
    for _ in range(r.randint(4, 9)):
        c = r.choice(list(pick) + changing * 2)
        out.append((c, pick[c]()))
    return out


def aimed(r, cmd, args, ask):
    """Points a command at tags, fields and pages the graph has: a random one mostly refuses."""
    if cmd in ("restore", "purge") and "--all" not in args:
        gone = ask("recycled")
        return [r.choice(gone)["file"]] + args[1:] if gone else args
    if r.random() < 0.2 or cmd not in ("tag", "untag", "set", "tagged", "tag-delete", "rename-option", "rename-field"):
        return args
    tags = [t for t in ask("tags") or [] if t["fields"]] or [{"name": "Post", "fields": [{"name": "Status"}]}]
    if cmd == "rename-option":
        tags = [t for t in tags if any(f.get("options") for f in t["fields"])] or tags
    tag = r.choice(tags)
    fields = [f for f in tag["fields"] if f.get("options")] if cmd == "rename-option" else tag["fields"]
    field = r.choice(fields or tag["fields"])
    if cmd in ("tag-delete", "tagged"):
        return [tag["name"]] + args[1:]
    if cmd == "tag":
        return [args[0], tag["name"]]
    if cmd == "rename-option":
        return [tag["name"], field["name"], r.choice(field.get("options") or OPTIONS)] + args[3:]
    if cmd == "rename-field":
        return [tag["name"], field["name"]] + args[2:]
    used = [(x["page"], t["name"], t["fields"]) for t in ask("tags") or [] for x in ask("tagged", t["name"]) or [] if x["kind"] == "page"]
    if not used:
        return args
    page_name, tag_name, defined = r.choice(used)
    if cmd == "untag":
        return [page_name, tag_name]
    field = r.choice(defined or [{"name": "Status"}])
    return [page_name, field["name"], r.choice((field.get("options") or []) + VALUES)]


def run(binary, home, folder, cmd, args, data):
    env = dict(os.environ, HOME=home, GROVE_GRAPH=folder)
    p = subprocess.run([binary, cmd, folder, *args], capture_output=True, timeout=60, env=env, input=data)
    # The recorded answers are Grove's, from before the app and its command were renamed: an
    # error is held against them under the old name.
    err = re.sub(rb"\bTwig\b", b"Grove", re.sub(rb"\btwig\b", b"grove", p.stderr))
    return p.returncode, p.stdout, err


# tests/disks.py: an exFAT or FAT32 drive, which lists accented names taken apart.
# Grove keeps the version a save replaced there, so those runs have a record of their own.
PLAIN_DRIVE = bool(os.environ.get("GROVE_TEST_DISK"))
RECORD = "differential_graph_plain.json" if PLAIN_DRIVE else "differential_graph.json"


def named(rel):
    return unicodedata.normalize("NFC", rel) if PLAIN_DRIVE else rel


def tree(folder):
    out = {}
    for base, dirs, files in os.walk(folder):
        for d in dirs:
            rel = named(os.path.relpath(os.path.join(base, d), folder))
            out[rel] = None
        for f in files:
            if PLAIN_DRIVE and f.startswith("._"):
                continue  # what macOS keeps beside a file there
            full = os.path.join(base, f)
            rel = STAMP.sub(b"STAMP", named(os.path.relpath(full, folder)).encode()).decode()
            data = open(full, "rb").read()
            if rel.endswith(".json"):
                data = shown(data)
            out.setdefault(rel, [])
            out[rel] = sorted(out[rel] + [data], key=repr)
    return out


def shown(raw):
    raw = STAMP.sub(b"STAMP", raw)
    try:
        return json.loads(raw)
    except ValueError:
        return raw


def case(grove, seed, base, want):
    """The digests of one case, and what is wrong with it: the first answer or file tree that is
    not the one recorded. With nothing to hold against (None), only the digests."""
    r = Stable(seed)
    one, home = ["%s/%d-%s" % (base, seed, x) for x in ("a", "home")]
    os.makedirs(home)
    graph(r, one)
    got = []

    def hold(value):
        got.append(digest(value))
        return want is None or (len(got) <= len(want) and want[len(got) - 1] == got[-1])

    try:
        if not hold(tree(one)):
            return got, "seed %d: the generator no longer makes the graph recorded" % seed
        for cmd, args in commands(r):
            args = aimed(r, cmd, args, lambda *q: json.loads(run(grove, home, one, q[0], list(q[1:]), b"")[1] or b"null"))
            data = b"- written #Post\n\t- Status: Draft" if cmd == "write" else b""
            if cmd == "migrate-tags" and args:
                data = run(grove, home, one, cmd, [], b"")[1]
            code, out, err = run(grove, home, one, cmd, args, data)
            where = "seed %d: %s %s" % (seed, cmd, args)
            answer = shown(out)
            if cmd in ("rename-option", "rename-field", "tag-delete", "rename") and code != 0:
                answer = None  # what a refusal prints besides its message is not held
            if not hold([cmd, [STAMP.sub(b"STAMP", a.encode()) for a in args], code, answer]):
                return got, "%s\n  answer differs: status %d\n  %r" % (where, code, (err or out)[:900])
            left = tree(one)
            if not hold(left):
                return got, "%s\n  the files left differ:\n  %s" % (where, "\n  ".join(repr(x)[:900] for x in sorted(left.items())[:6]))
            if cmd == "migrate-tags" and args and answer and answer["converted"]:
                DONE["converted"] = DONE.get("converted", 0) + 1
            DONE[cmd] = DONE.get(cmd, 0) + (code == 0)
        # A folder of notes that is not there: the same answer, and nothing made.
        for cmd, args in commands(r) + [("write", ["Ann"]), ("favorites", ["add", "Ann"])]:
            if cmd == "migrate-tags" and args:
                continue  # it refuses the plan given, in each decoder's own words
            root = "%s/%d-gone" % (base, seed)
            code, out, err = run(grove, home, root + "/notes", cmd, args, b"- x")
            here = os.path.realpath(base).encode() + ("/%d-gone" % seed).encode()
            out, err = [t.replace(here, b"ROOT").replace(root.encode(), b"ROOT") for t in (out, err)]
            answer = [code, shown(out), err, os.path.exists(root)]
            shutil.rmtree(root, ignore_errors=True)
            if not hold([cmd, [STAMP.sub(b"STAMP", a.encode()) for a in args], answer]):
                return got, "seed %d: missing graph: %s %s\n  %r" % (seed, cmd, args, answer)
        return got, None
    finally:
        for d in (one, home):
            shutil.rmtree(d, ignore_errors=True)


def main():
    grove = os.path.abspath(sys.argv[1])
    record = "--record" in sys.argv
    if record:
        rest = sys.argv[sys.argv.index("--record") + 1:]
        count = int(rest[0]) if rest else 600
        first = int(rest[1]) if len(rest) > 1 else 7
        wants = [None] * count
    else:
        kept = load(RECORD)
        count, first, wants = kept["cases"], kept["seed"], kept["results"]
    base = tempfile.mkdtemp()
    try:
        with concurrent.futures.ThreadPoolExecutor(os.cpu_count()) as pool:
            results = list(pool.map(lambda i: case(grove, first + i, base, wants[i]), range(count)))
    finally:
        shutil.rmtree(base, ignore_errors=True)  # a FAT drive leaves "._" files of its own
    print("succeeded: " + ", ".join("%s %d" % x for x in sorted(DONE.items())))
    if record:
        save(RECORD, count, first, [got for got, _ in results])
        print("%d cases recorded" % count)
        return
    bad = [wrong for _, wrong in results if wrong]
    for wrong in bad[:12]:
        print(wrong)
    print("%d cases, %d differ" % (count, len(bad)))
    sys.exit(1 if bad else 0)


main()

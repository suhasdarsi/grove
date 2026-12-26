"""What the two differential scripts share: cases made the same way by any Python, and the
digests of what Grove answered for them, kept in expected/.

The answers were first recorded from the Go build of Grove 0.31.2 (the original, since removed),
so a difference means the grove command no longer does what Grove did. Record anew only for a
change of behaviour that is meant, after reading what differs.
"""
import hashlib, json, os, random

HERE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "expected")


class Stable(random.Random):
    """Choices made from random() alone, which Python promises to keep the same."""

    def _randbelow(self, n):
        return int(self.random() * n)


def plain(x):
    """A value that JSON writes one way whatever order or form it was read in."""
    if isinstance(x, bytes):
        return "b:" + x.decode("latin-1")
    if isinstance(x, dict):
        return {k: plain(v) for k, v in x.items()}
    if isinstance(x, (list, tuple)):
        return [plain(v) for v in x]
    if isinstance(x, float) and x.is_integer():
        return int(x)
    return x


def digest(*what):
    return hashlib.sha256(json.dumps(plain(what), sort_keys=True).encode()).hexdigest()[:12]


def load(name):
    with open(os.path.join(HERE, name)) as f:
        return json.load(f)


def save(name, count, first, results):
    """One case a line, so that a change of record can be read."""
    os.makedirs(HERE, exist_ok=True)
    with open(os.path.join(HERE, name), "w") as f:
        f.write('{"cases": %d, "seed": %d, "results": [\n%s\n]}\n' % (count, first, ",\n".join(json.dumps(x) for x in results)))

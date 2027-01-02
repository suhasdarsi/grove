#!/bin/sh
# The one headless gate: run once on the final commit. Opens no window.
set -eu
cd "$(dirname "$0")/.."
export PATH="$HOME/.blood/bin:$PATH" GROVE_NO_OPEN=1
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
# HOME stays real: Blood keeps its packages there. verify/run.py uses a temporary one itself.
export GROVE_GRAPH="$tmp/graph"
mkdir "$GROVE_GRAPH"

python3 gen.py --check
for p in core cli app; do blood check "grove.$p"; done
# The laws first: each in LAWS.md has a check, and none is broken. They are not run again with the rest.
python3 scripts/laws.py
for p in core cli; do blood test "grove.$p"; done
blood test grove.app --skip-tag law
python3 verify/run.py

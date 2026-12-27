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
for p in core cli app; do blood test "grove.$p"; done
python3 verify/run.py

#!/bin/sh
# Run from any directory. Requires Go, npm and Bun on PATH.
set -eu
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)" GOPATH="$(go env GOPATH)"
export HOME="$work/home" GROVE_GRAPH="$work/graph" TMPDIR="$work/tmp" CGO_ENABLED=0
mkdir "$HOME" "$GROVE_GRAPH" "$TMPDIR"
go test -c -tags tear -o "$work/grove.test" ./app
cp tests/tear/shared.tear.ts "$work/"
cd "$work"
npm install --ignore-scripts --no-fund --no-audit --no-save @anomaly/tear@0.3.1
node_modules/.bin/tear test shared.tear.ts "$@"

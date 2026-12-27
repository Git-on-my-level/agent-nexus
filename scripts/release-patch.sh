#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
test -z "$(git status --porcelain)"
IFS=. read -r major minor patch < VERSION
v="$major.$minor.$((patch+1))"
scripts/set-version.sh "$v"
make check build
git add VERSION web-ui/package.json
git commit -m "Release $v"
git tag "$v"

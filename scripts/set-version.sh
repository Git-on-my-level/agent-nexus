#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ ${1:-} =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
node -e 'const fs=require("node:fs"), p="web-ui/package.json"; const d=require("./"+p); d.version=process.argv[1]; fs.writeFileSync(p, JSON.stringify(d,null,2)+"\n")' "${1#v}"
echo "$1" > VERSION

#!/usr/bin/env bash
set -euo pipefail

[ $# -eq 1 ] || { echo "usage: $0 OUT" >&2; exit 2; }
[ ! -e "$1" ] || { echo "$1 already exists" >&2; exit 1; }
mkdir -p "$1"
out="$(cd "$1" && pwd)"
cd "$(dirname "$0")/.."

cp -R docs/configuration docs/migration.md docs/migration.zh.md docs/deprecated.md docs/deprecated.zh.md "$out/"
cp LICENSE release/licenses/*.txt provider/remote/subscription/NOTICE "$out/"
echo "https://github.com/fl0w1nd/sing-box/tree/$(git rev-parse HEAD)" > "$out/SOURCE"

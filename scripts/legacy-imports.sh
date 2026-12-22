#!/usr/bin/env bash
# Points imports of MyGo's package ui and plugins/glass at legacy/, where they
# live now. For a branch from before the move: merge main, run this, commit.
# Files that import the new engine, always as nui, are left alone.
#
#   scripts/legacy-imports.sh
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."

mygo=github.com/egoist/mygo
files=$(git grep -lE "\"$mygo/(ui|plugins/glass)[/\"]" -- main.go internal scripts |
  xargs -r grep -LE "nui \"$mygo/ui\"|\"$mygo/style\"" || true)
if [ -z "$files" ]; then
  echo "Nothing to change."
  exit 0
fi
# shellcheck disable=SC2086 # Paths of Go files here have no spaces.
sed -i.bak -E "s#\"$mygo/(ui|plugins/glass)([/\"])#\"$mygo/legacy/\1\2#" $files
for f in $files; do rm "$f.bak"; done
# shellcheck disable=SC2086
gofmt -w $files
echo "$files"

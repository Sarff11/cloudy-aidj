#!/usr/bin/env bash
# Moves Cloudy to a newer MyGo: puts our commits of the framework on
# upstream's tag, pins the result in both go.mod files, and builds and vets
# for the three systems. It pushes nothing unless told to.
#
#   scripts/mygo-upgrade.sh MYGO_CHECKOUT [TAG] [--push]
#
# MYGO_CHECKOUT is a checkout of github.com/nya-owo/mygo with no changes.
# TAG is upstream's newest v1 tag if left out. The commits go on a branch of
# their own, claude/cloudy-TAG: a branch is never rewritten, so the releases
# made before still build. With --push that branch is pushed to nya-owo/mygo
# and pinned; without it, the build uses the checkout and go.mod is put back.
set -euo pipefail

push=false
args=()
for arg in "$@"; do
  if [ "$arg" = --push ]; then push=true; else args+=("$arg"); fi
done
if [ ${#args[@]} -lt 1 ] || [ ${#args[@]} -gt 2 ]; then
  sed -n '2,14s/^# \{0,1\}//p' "$0"
  exit 2
fi
mygo=$(cd -- "${args[0]}" && pwd)
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."

upstream=https://github.com/egoist/mygo
ours=https://github.com/nya-owo/mygo
path=github.com/egoist/mygo

for dir in "$mygo" .; do
  if [ -n "$(git -C "$dir" status --porcelain)" ]; then
    echo "$dir has changes: commit or drop them first." >&2
    exit 1
  fi
done

git -C "$mygo" fetch -q --tags "$upstream"
tag=${args[1]:-$(git -C "$mygo" tag -l 'v1.*' --sort=-v:refname --format='%(refname:short)' |
  { grep -v -- - || true; } | head -1)}
if [ -z "$tag" ]; then # No release of 1.0 yet, so the newest beta.
  tag=$(git -C "$mygo" tag -l 'v1.*' --sort=-v:refname | head -1)
fi

base=$(go mod edit -json | sed -n '/"Require"/,/\]/{/"Path": "github.com\/egoist\/mygo"/{n;s/.*"Version": "\(.*\)".*/\1/p;};}')
pinned=$(sed -n "s#^replace $path => .*-\([0-9a-f]\{12\}\)\$#\1#p" go.mod)
if [ "$base" = "$tag" ]; then
  echo "Cloudy is on $tag already."
  exit 0
fi
echo "From $base to $tag, with these commits of ours:"
git -C "$mygo" log --oneline "$base..$pinned"

branch=claude/cloudy-$tag
git -C "$mygo" switch -q -c "$branch" "$pinned"
if ! git -C "$mygo" rebase -q --onto "$tag" "$base"; then
  echo "Settle the conflicts in $mygo, or drop a commit upstream has taken" >&2
  echo "(git rebase --skip). Then pin the branch as this script does." >&2
  exit 1
fi

pin() { # Points both modules at $1.
  local dir
  for dir in legacy .; do
    (
      cd "$dir"
      go mod edit -require="$path@$tag" -replace="$path=$1"
      GOFLAGS=-mod=mod go mod tidy
    )
  done
}

if $push; then
  git -C "$mygo" push "$ours" "$branch"
  pin "github.com/nya-owo/mygo@$(git -C "$mygo" rev-parse HEAD)"
else
  trap 'git checkout -q -- go.mod go.sum legacy/go.mod legacy/go.sum' EXIT
  pin "$(cygpath -m "$mygo" 2>/dev/null || echo "$mygo")"
fi

for os in windows linux darwin; do
  echo "== $os"
  GOOS=$os CGO_ENABLED=0 go build ./...
  GOOS=$os CGO_ENABLED=0 go vet ./internal/... ./scripts/...
  (cd legacy && GOOS=$os CGO_ENABLED=0 go vet ./...)
done
echo "Built on $tag. Next: commit go.mod and go.sum, open a pull request, and"
echo "look at a test build: upstream still changes what things do."

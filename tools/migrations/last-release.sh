#!/usr/bin/env bash
# The last release (09#4 F8, 03#5 TS-11; decision W2-07a): prints origin's newest vX.Y.Z tag and
# makes sure its commit is here, fetching that one tag alone when it is missing (CI checks out two
# commits and no tags). ERGON_LAST_RELEASE names the tag instead.
#
#   last-release.sh [root]          prints the tag
#   last-release.sh --tree [root]   prints a directory holding the tag's tree, unpacked once into
#                                   <root>/.tools/last-release/<tag>
#
# Exit 0: printed. 2: no release found or fetched ("scan failed", never clean).
# Written for bash 3.2 (macOS) too.
set -uo pipefail

tree=0
if [ "${1:-}" = --tree ]; then
  tree=1
  shift
fi
root="${1:-.}"
cd "$root" || {
  echo "last-release: scan failed (no directory $root)" >&2
  exit 2
}

tag="${ERGON_LAST_RELEASE:-}"
if [ -z "$tag" ]; then
  tag="$(git ls-remote --tags --refs origin 'v*' | sed 's|.*refs/tags/||' | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1)"
  [ -n "$tag" ] || {
    echo "last-release: scan failed (origin has no vX.Y.Z tag, or could not be reached)" >&2
    exit 2
  }
fi
if ! git rev-parse --verify --quiet "refs/tags/$tag^{commit}" >/dev/null; then
  # A shallow checkout (CI) takes the tag's commit alone; a full clone must not become shallow.
  depth=""
  [ "$(git rev-parse --is-shallow-repository)" = true ] && depth="--depth=1"
  # shellcheck disable=SC2086 # depth is one flag or none
  git fetch --quiet --no-tags $depth origin "refs/tags/$tag:refs/tags/$tag" || {
    echo "last-release: scan failed (could not fetch $tag from origin)" >&2
    exit 2
  }
fi
if [ "$tree" = 0 ]; then
  echo "$tag"
  exit 0
fi
dir="$PWD/.tools/last-release/$tag"
if [ ! -f "$dir/go.mod" ]; then
  rm -rf "$dir" "$dir.part"
  mkdir -p "$dir.part"
  if ! git archive "$tag" | tar -x -C "$dir.part" || ! mv "$dir.part" "$dir"; then
    rm -rf "$dir.part"
    echo "last-release: scan failed (could not unpack $tag)" >&2
    exit 2
  fi
fi
echo "$dir"

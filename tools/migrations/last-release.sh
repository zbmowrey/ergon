#!/usr/bin/env bash
# The last release (09#4 F8, 03#5 TS-11; decision W2-07a): prints origin's newest vX.Y.Z tag and
# makes sure its commit is here, fetching that one tag alone when it is missing (CI checks out two
# commits and no tags). ERGON_LAST_RELEASE names the tag instead.
#
#   last-release.sh [root]              prints the tag
#   last-release.sh --tree DIR [root]   unpacks the tag's tree into DIR (made if missing) and prints
#                                       DIR. Keep DIR outside the repository: go-arch-lint reads
#                                       every Go file under it, .tools/ included
#
# Exit 0: printed. 2: no release found or fetched ("scan failed", never clean).
# Written for bash 3.2 (macOS) too.
set -uo pipefail

tree=""
if [ "${1:-}" = --tree ]; then
  tree="${2:-}"
  [ -n "$tree" ] || {
    echo "last-release: --tree needs a directory" >&2
    exit 2
  }
  shift 2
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
  # The tag's commit can be here already, without the tag: on the push of a release merge to main
  # the newest tag names HEAD itself. A shallow fetch of a commit that is here marks it shallow and
  # cuts off its parents, so HEAD^1 (the base of testframe coverage and the floor guards) would
  # be gone. Name that commit locally instead of fetching it. The peeled line (^{}) is the commit
  # of an annotated tag; it sorts after the tag's own line.
  commit="$(git ls-remote origin "refs/tags/$tag" "refs/tags/$tag^{}" | sort -k2 | tail -1 | cut -f1)"
  if [ -n "$commit" ] && git cat-file -e "$commit^{commit}" 2>/dev/null; then
    git update-ref "refs/tags/$tag" "$commit" || {
      echo "last-release: scan failed (could not name $commit as $tag)" >&2
      exit 2
    }
  else
    # A shallow checkout (CI) takes the tag's commit alone; a full clone must not become shallow.
    depth=""
    [ "$(git rev-parse --is-shallow-repository)" = true ] && depth="--depth=1"
    # shellcheck disable=SC2086 # depth is one flag or none
    git fetch --quiet --no-tags $depth origin "refs/tags/$tag:refs/tags/$tag" || {
      echo "last-release: scan failed (could not fetch $tag from origin)" >&2
      exit 2
    }
  fi
fi
if [ -z "$tree" ]; then
  echo "$tag"
  exit 0
fi
if ! mkdir -p "$tree" || ! git archive "$tag" | tar -x -C "$tree"; then
  echo "last-release: scan failed (could not unpack $tag into $tree)" >&2
  exit 2
fi
echo "$tree"

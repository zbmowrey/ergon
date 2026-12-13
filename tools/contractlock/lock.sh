#!/usr/bin/env bash
# D6 (09#4; decisions W2-17a and W2-17c): the contract lock in check. tools/contractlock compares
# the last release's contract with the tree's and fails a break that no commit since that release
# marks as breaking.
#
# The base is the newest release whose tree commits the generated contract (docs/openapi-draft.yaml
# sits beside docs/openapi.yaml). Until a release does, it is commit f25f96a, whose two files are
# what 0.6.0 and 0.6.1 serve, byte for byte (W2-17a). The messages are main's commits since the
# release and, on a pull request, its title (the squash commit's header); in a full clone, the
# commits since the release up to HEAD. A shallow checkout (CI) fetches main's history back to the
# release first (50 commits at a time). Exit 0: no break, or each named by a breaking-change commit. 1: a break and no
# such commit. 2: the lock could not run ("scan failed", never clean).
set -uo pipefail

here="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$here" || exit 2
bootstrap=f25f96adb886245c7f9e2c67a0b59161b08ae582
fail() {
  echo "contract-lock: scan failed ($1)"
  exit 2
}

tag="$(bash tools/migrations/last-release.sh .)" || fail "no last release"
end=HEAD
if [ "$(git rev-parse --is-shallow-repository)" = true ]; then
  # Deepen until the release is in main's history (--shallow-exclude does not deepen a tip that
  # is here already, such as the merge commit's first parent).
  end=refs/remotes/origin/main
  git fetch --quiet --no-tags origin "+refs/heads/main:$end" || fail "could not fetch main"
  for _ in 1 2 3 4 5 6 7 8; do
    git merge-base --is-ancestor "$tag" "$end" 2>/dev/null && break
    git fetch --quiet --no-tags --deepen=50 origin "+refs/heads/main:$end" || fail "could not fetch main's history since $tag"
  done
fi
title=""
if [ "${GITHUB_EVENT_NAME:-}" = pull_request ] && [ -n "${GITHUB_EVENT_PATH:-}" ]; then
  title="$(jq -r '.pull_request.title // empty' "$GITHUB_EVENT_PATH")" || fail "the event file is not JSON"
  end=refs/remotes/origin/main
fi
git merge-base --is-ancestor "$tag" "$end" 2>/dev/null || fail "$tag is not in the history of $end here"
base="$tag"
git cat-file -e "$tag:docs/openapi-draft.yaml" 2>/dev/null || base="$bootstrap"

dir="$(mktemp -d)"
trap 'rm -rf "$dir"' EXIT
for f in docs/openapi.yaml internal/mcp/testdata/tools_list.golden.jsonl; do
  mkdir -p "$dir/base/$(dirname "$f")"
  git show "$base:$f" >"$dir/base/$f" 2>/dev/null || fail "cannot read $f at $base"
done
git log -z --format=%B "$tag..$end" >"$dir/messages" || fail "cannot list the commits since $tag"
[ -z "$title" ] || printf '%s\0' "$title" >>"$dir/messages"
go build -o "$dir/contractlock" ./tools/contractlock || fail "tools/contractlock does not build"
if [ "$base" = "$tag" ]; then
  echo "contract-lock: base $tag"
else
  echo "contract-lock: base ${base:0:7}, the contract $tag serves; $tag commits no generated contract (W2-17a)"
fi
"$dir/contractlock" check -base "$dir/base" -head . -messages "$dir/messages"

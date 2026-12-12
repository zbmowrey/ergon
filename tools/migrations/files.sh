#!/usr/bin/env bash
# F8 and G8 for the migration files (docs/09-repo-guard-rails.md section 4; decision W2-07a),
# against the last release (tools/migrations/last-release.sh). The schema files are the store's
# SQL files (internal/store/postgres/schema/*.sql) and the framework's migrations
# (database/migrations/*.go but migrations.go, the list, which grows). Findings:
#
#   F8-released-edited   a schema file the release carries differs in the tree
#   F8-released-removed  a schema file the release carries is gone or renamed
#   F8-new-file-order    a new store SQL file sorts before the release's last one: an upgraded
#                        database would run it after files that a new database runs after it
#   squawk rule ids      a new store SQL file (one the release does not carry) takes a lock or
#                        rewrites a table in a way tools/squawk/squawk.toml refuses; released files
#                        have run in production already and cannot change, so they are not linted
#
#   files.sh [root] [tag]
#
# tag defaults to the last release. Exit 0: clean. 1: findings. 2: could not check ("scan failed",
# never clean). Written for bash 3.2 (macOS) too.
set -uo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")/../.." && pwd)"
root="${1:-.}"
tag="${2:-}"
squawk="$here/.tools/squawk/bin/squawk"
store=internal/store/postgres/schema
cd "$root" || {
  echo "migration-files: scan failed (no directory $root)"
  exit 2
}
[ -x "$squawk" ] || {
  echo "migration-files: scan failed (squawk is not installed: just squawk-tools)"
  exit 2
}
if [ -z "$tag" ]; then
  tag="$(bash "$here/tools/migrations/last-release.sh" .)" || exit 2
fi
released="$(git ls-tree -r --name-only "$tag" -- "$store" database/migrations 2>/dev/null)" || {
  echo "migration-files: scan failed (cannot read release $tag here)"
  exit 2
}

fail=0
count=0
last=""
while IFS= read -r f; do
  case "$f" in
  "" | database/migrations/migrations.go) continue ;;
  "$store"/*.sql) last="$f" ;; # ls-tree lists in byte order, so the last one is the greatest
  esac
  count=$((count + 1))
  if [ ! -f "$f" ]; then
    echo "F8-released-removed: $f is in $tag and gone from the tree (released migrations are append-only)"
    fail=1
  elif [ "$(git rev-parse "$tag:$f")" != "$(git hash-object "$f")" ]; then
    echo "F8-released-edited: $f differs from $tag (released migrations are append-only: add a new file)"
    fail=1
  fi
done <<<"$released"

new=()
for f in "$store"/*.sql; do
  [ -f "$f" ] || continue
  grep -qxF "$f" <<<"$released" && continue
  new+=("$f")
  if [ -n "$last" ] && [[ "$f" < "$last" ]]; then
    echo "F8-new-file-order: $f is new and sorts before $last of $tag (number it after the released files)"
    fail=1
  fi
done

if [ "${#new[@]}" -eq 0 ]; then
  echo "squawk: no store SQL file after $tag"
else
  "$squawk" -c "$here/tools/squawk/squawk.toml" --reporter gcc "${new[@]}"
  case $? in
  0) echo "squawk: ${#new[@]} store SQL file(s) after $tag are clean" ;;
  1)
    echo "squawk: findings in the store SQL files after $tag (tools/squawk/squawk.toml)"
    fail=1
    ;;
  *)
    echo "migration-files: scan failed (squawk could not run)"
    exit 2
    ;;
  esac
fi
[ "$fail" -eq 0 ] && echo "migration-files: the $count schema files of $tag are unchanged"
exit $fail

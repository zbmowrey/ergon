#!/usr/bin/env bash
# G10 for threshold files other than the Scorecard floor (docs/09-repo-guard-rails.md, the G10
# baseline guard; decision W2-04a). Compares each file with its copy at the base and fails, naming
# each value, when a threshold loosened:
#   .github/scorecard-floor.json, tools/testframe/coverage.json : a number lower, or removed; an
#       exemption (exempt, isolationExempt, testSupport) added. A packageFloors entry may go when
#       its package has no .go file left (the package was deleted; W5-12d)
#   justfile                                                    : a --threshold-efficacy lower, or removed
#   .golangci.yml                                               : a ceiling (min-complexity, lines,
#       statements, threshold, max) higher, or removed
#
#   thresholdguard.sh                      every file above, against the base
#   thresholdguard.sh <kind> <file> <base-file>   one file, for the canaries
#                                          (kind: json | efficacy | ceilings)
#
# Waiver (owner-approved by name 2026-12-15, task 20261215-83): a JSON number may be LOWERED (never
# removed, no exemption added) when the same change adds a docs/decisions.md table row naming it (its
# last name, e.g. Branch-Protection). Added rows: THRESHOLDGUARD_ADDED_DECISIONS (a file of added
# lines, for the canaries) else git diff of docs/decisions.md against the base.
#
# The base is ERGON_FLOOR_BASE (CI: the parent of the merge commit), else the merge base with
# origin/main. Exit 0: nothing loosened. 1: findings. 2: could not compare ("scan failed").
# Written for bash 3.2 (macOS) too.
# shellcheck disable=SC2329 # json, efficacy and ceilings are called by name from check
set -uo pipefail

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT

# gone_package <line>: true when the line removes a packageFloors entry whose package directory (from
# the repository root) holds no .go file, so the floor belongs to code that no longer exists.
gone_package() {
  local p
  case "$1" in packageFloors.*": removed (was "*) ;; *) return 1 ;; esac
  p="${1#packageFloors.}"
  p="${p%%: removed (was *}"
  ! ls "$p"/*.go >/dev/null 2>&1
}

# json <file> <base-file>: print one "name: how" line per loosened value.
json() {
  local f out line
  for f in "$1" "$2"; do
    jq -e 'type == "object"' "$f" >/dev/null 2>&1 || {
      echo "thresholdguard: scan failed ($f is not a JSON object)"; return 2
    }
  done
  out="$(jq -r --slurpfile b "$2" '
    def nums: [paths(type == "number") as $p | {k: ($p | map(tostring) | join(".")), v: getpath($p)}];
    def members: [(.exempt // [])[].package | "exempt " + .] + [(.isolationExempt // [])[].package | "isolationExempt " + .]
      + [(.testSupport // [])[] | "testSupport " + .];
    . as $now
    | ( ($b[0] | nums[]) as $o
        | ($now | nums | map(select(.k == $o.k))[0].v) as $n
        | if $n == null then "\($o.k): removed (was \($o.v))"
          elif $n < $o.v then "\($o.k): lowered from \($o.v) to \($n)" else empty end ),
      ( ($now | members) - ($b[0] | members) | .[] | "\(.): added (a threshold file may only lose exemptions)" )' "$1")" || {
    echo "thresholdguard: scan failed (jq could not compare $1)"; return 2
  }
  while IFS= read -r line; do
    [ -z "$line" ] || gone_package "$line" || waived "$line" || echo "$line"
  done <<<"$out"
}

# waived <line>: true when the line is a lowered number and an added decisions row names its key.
waived() {
  local name rows
  case "$1" in *": lowered from "*) ;; *) return 1 ;; esac
  name="${1%%: lowered from*}"
  name="${name##*.}"
  [ -f "${THRESHOLDGUARD_ADDED_DECISIONS:-/nonexistent}" ] || return 1
  rows="$(grep '^+|' "$THRESHOLDGUARD_ADDED_DECISIONS" || true)"
  grep -qF "$name" <<<"$rows" || return 1
  echo "thresholdguard: waived (docs/decisions.md row added naming $name): $1" >&2
}

# efficacy <file> <base-file>: the --threshold-efficacy values, in order, may not drop or go away.
efficacy() {
  local i=0 o n
  while IFS= read -r o; do
    i=$((i + 1))
    n="$(grep -o -E -e '--threshold-efficacy [0-9]+' "$1" | awk -v i="$i" 'NR == i { print $2 }')"
    if [ -z "$n" ]; then
      echo "threshold-efficacy #$i: removed (was $o)"
    elif [ "$n" -lt "$o" ]; then echo "threshold-efficacy #$i: lowered from $o to $n"; fi
  done < <(grep -o -E -e '--threshold-efficacy [0-9]+' "$2" | awk '{print $2}')
}

# ceilings <file> <base-file>: "<linter>/<rule>/<key> <n>" for each ceiling of .golangci.yml; a
# value may only go down. The linter is the four-space key above it, the rule the "- name:" above.
ceilings() {
  local out
  for f in now:"$1" old:"$2"; do
    awk '
      /^    [a-z0-9_]+:/ { lint = $1; sub(/:$/, "", lint); rule = "" }
      /^ +- name: / { rule = $3 }
      /^ +(- )?(min-complexity|lines|statements|threshold|max): *-?[0-9]+/ {
        key = $0; sub(/^ +(- )?/, "", key); n = key; sub(/:.*/, "", key); sub(/^[^:]*: */, "", n)
        print lint "/" rule "/" key, n
      }' "${f#*:}" >"$tmpdir/${f%%:*}.txt"
  done
  out="$(awk -v nowf="$tmpdir/now.txt" '
    BEGIN { while ((getline l < nowf) > 0) { split(l, a, " "); now[a[1]] = a[2] } }
    { if (!($1 in now)) print $1 ": removed (was " $2 ")"; else if (now[$1] + 0 > $2 + 0) print $1 ": raised from " $2 " to " now[$1] }' \
    "$tmpdir/old.txt")"
  [ -z "$out" ] || echo "$out"
}

# check <kind> <file> <base-file> <label>
check() {
  local out rc
  out="$("$1" "$2" "$3")"
  rc=$?
  [ "$rc" -ne 2 ] || {
    echo "$out"; return 2
  }
  if [ -n "$out" ]; then
    printf '%s\n' "$out" | awk -v p="$4" '{ print p ": " $0 }'; return 1
  fi
  return 0
}

if [ "$#" -eq 3 ]; then
  case "$1" in json | efficacy | ceilings) ;; *)
    echo "thresholdguard: scan failed (unknown kind $1)"; exit 2
    ;;
  esac
  for f in "$2" "$3"; do [ -f "$f" ] || {
    echo "thresholdguard: scan failed ($f is missing)"; exit 2
  }; done
  check "$1" "$2" "$3" "$2"
  rc=$?
  case $rc in
  0) echo "thresholdguard: no threshold in $2 is looser than at the base" ;;
  1) echo "thresholdguard: findings (a threshold in $2 may only tighten)" ;;
  esac
  exit $rc
fi

base="${ERGON_FLOOR_BASE:-}"
if [ -z "$base" ]; then
  base="$(git merge-base origin/main HEAD 2>/dev/null)" || {
    echo "thresholdguard: scan failed (no base: set ERGON_FLOOR_BASE or fetch origin/main)"; exit 2
  }
fi
git rev-parse --verify --quiet "$base^{commit}" >/dev/null || {
  echo "thresholdguard: scan failed (base $base is not a commit here; fetch more history)"; exit 2
}

if [ -z "${THRESHOLDGUARD_ADDED_DECISIONS:-}" ]; then
  THRESHOLDGUARD_ADDED_DECISIONS="$tmpdir/added-decisions.txt"
  git diff "$base" -- docs/decisions.md 2>/dev/null | grep '^+|' >"$THRESHOLDGUARD_ADDED_DECISIONS" || true
fi

status=0
guard() { # <kind> <file>
  local oldfile rc
  oldfile="$tmpdir/base.$(basename "$2")"
  if ! git cat-file -e "$base:$2" 2>/dev/null; then
    echo "thresholdguard: $2 has no copy at $base; nothing to compare"; return 0
  fi
  [ -f "$2" ] || {
    echo "$2: removed (a threshold file may not go away)"
    status=1; return 0
  }
  git show "$base:$2" >"$oldfile"
  check "$1" "$2" "$oldfile" "$2"
  rc=$?
  if [ "$rc" -eq 2 ]; then status=2; elif [ "$rc" -eq 1 ] && [ "$status" -eq 0 ]; then status=1; fi
}
guard json tools/testframe/coverage.json
guard json .github/scorecard-floor.json
guard efficacy justfile
guard ceilings .golangci.yml
case $status in
0) echo "thresholdguard: no threshold is looser than at the base" ;;
1) echo "thresholdguard: findings (a threshold may only tighten)" ;;
*) echo "thresholdguard: scan failed" ;;
esac
exit $status

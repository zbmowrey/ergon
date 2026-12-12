#!/usr/bin/env bash
# G10 for floor files (docs/09-repo-guard-rails.md, the G10 baseline guard; decision PW-7a): a floor only moves up.
# Compares a floor file ({"floor": {"<check>": <number>, ...}}) with its copy at the base and fails,
# naming each check, when a value is lower than at the base or a check was removed.
#
#   floorguard.sh [file] [base-file]
#
# file defaults to .github/scorecard-floor.json. Without base-file the base copy is read from git at
# ERGON_FLOOR_BASE (CI: the parent of the merge commit), else the merge base with origin/main.
# Exit 0: no value lowered. 1: findings. 2: could not compare ("scan failed", never clean).
# Written for bash 3.2 (macOS) too.
set -uo pipefail

file="${1:-.github/scorecard-floor.json}"
base_file="${2:-}"
tmp=""
trap '[ -z "$tmp" ] || rm -f "$tmp"' EXIT

if [ -z "$base_file" ]; then
  base="${ERGON_FLOOR_BASE:-}"
  if [ -z "$base" ]; then
    base="$(git merge-base origin/main HEAD 2>/dev/null)" || {
      echo "floor-guard: scan failed (no base: set ERGON_FLOOR_BASE or fetch origin/main)"; exit 2
    }
  fi
  git rev-parse --verify --quiet "$base^{commit}" >/dev/null || {
    echo "floor-guard: scan failed (base $base is not a commit here; fetch more history)"; exit 2
  }
  if ! git cat-file -e "$base:$file" 2>/dev/null; then
    echo "floor-guard: $file has no copy at $base; nothing to compare"; exit 0
  fi
  tmp="$(mktemp)"
  git show "$base:$file" >"$tmp"
  base_file="$tmp"
fi

for f in "$base_file" "$file"; do
  [ -f "$f" ] || {
    echo "floor-guard: findings ($file was removed; a floor file may not go away)"; exit 1
  }
  jq -e '(.floor | type) == "object" and all(.floor[]; type == "number")' "$f" >/dev/null 2>&1 ||
    {
      echo "floor-guard: scan failed ($f has no {\"floor\": {name: number}} object)"; exit 2
    }
done

bad="$(jq -r --slurpfile b "$base_file" '
  .floor as $now | $b[0].floor | to_entries[]
  | if $now[.key] == null then "\(.key): removed (was \(.value))"
    elif $now[.key] < .value then "\(.key): lowered from \(.value) to \($now[.key])"
    else empty end' "$file")"
if [ -n "$bad" ]; then
  echo "$bad"
  echo "floor-guard: findings (a floor in $file may only move up)"; exit 1
fi
echo "floor-guard: no floor in $file is lower than at the base"

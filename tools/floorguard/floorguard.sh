#!/usr/bin/env bash
# G10 for floor files (docs/09-repo-guard-rails.md, the G10 baseline guard; decision PW-7a): a floor only moves up.
# Compares a floor file ({"floor": {"<check>": <number>, ...}}) with its copy at the base and fails,
# naming each check, when a value is lower than at the base or a check was removed.
#
#   floorguard.sh [file] [base-file]
#
# file defaults to .github/scorecard-floor.json. Without base-file the base copy is read from git at
# ERGON_FLOOR_BASE (CI: the parent of the merge commit), else the merge base with origin/main.
# Waiver (owner-approved 2026-12-15, task 20261215-83): a floor may be LOWERED (never removed) when the same
# change adds a docs/decisions.md table row naming that check. Added rows come from FLOORGUARD_ADDED_DECISIONS
# (a file of added lines; for the self-test) or else from git diff of docs/decisions.md against the base.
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
  if [ -z "${FLOORGUARD_ADDED_DECISIONS:-}" ]; then
    added="$(mktemp)"
    git diff "$base" -- docs/decisions.md 2>/dev/null | grep '^+|' >"$added" || true
    FLOORGUARD_ADDED_DECISIONS="$added"
  fi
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
  kept=""
  nl=$'\n'
  while IFS= read -r line; do
    name="${line%%: lowered from*}"
    rows=""
    [ -f "${FLOORGUARD_ADDED_DECISIONS:-/nonexistent}" ] && rows="$(grep '^+|' "$FLOORGUARD_ADDED_DECISIONS" || true)"
    if [ "$name" != "$line" ] && grep -qF "$name" <<<"$rows"; then
      echo "floor-guard: waived (docs/decisions.md row added naming $name): $line"
    else
      kept="$kept$line$nl"
    fi
  done <<<"$bad"
  bad="${kept%"$nl"}"
fi
if [ -n "$bad" ]; then
  echo "$bad"
  echo "floor-guard: findings (a floor in $file may only move up)"; exit 1
fi
echo "floor-guard: no floor in $file is lower than at the base"

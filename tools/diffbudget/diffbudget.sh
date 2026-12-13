#!/usr/bin/env bash
# G5 (docs/09-repo-guard-rails.md; decision W2-04a): the diff budget. A pull request may change at
# most 400 lines (added plus deleted, against the base), not counting lockfiles, checksum files,
# the generated store code, the generated contract (docs/openapi.yaml and the MCP tools/list golden,
# which `just contract` writes and their regenerate-and-diff tests hold to the catalogue),
# release-please's changelog and fuzz corpora. The only waiver is the
# `size-exception` label, read from the pull_request event (GITHUB_EVENT_PATH), which the check
# prints, so a waived run is on record in its log.
#
#   diffbudget.sh            judge the change
#   diffbudget.sh --budget   print the budget (the canaries read it from here)
#
# The base is ERGON_DIFF_BASE, else ERGON_FLOOR_BASE (CI: HEAD^1, the base branch of the merge
# commit), else the merge base with origin/main. On a push (main after the merge) there is nothing to
# judge: the pull request was. Exit 0: within budget, waived, or not a pull request. 1: over budget.
# 2: could not judge ("scan failed", never clean). Written for bash 3.2 (macOS) too.
set -uo pipefail

budget=400
label="size-exception"
[ "${1:-}" != "--budget" ] || {
  echo "$budget"; exit 0
}

if [ "${GITHUB_EVENT_NAME:-pull_request}" != pull_request ]; then
  echo "diff-budget: event ${GITHUB_EVENT_NAME} is not a pull request; the budget is judged on the pull request"; exit 0
fi

base="${ERGON_DIFF_BASE:-${ERGON_FLOOR_BASE:-}}"
if [ -z "$base" ]; then
  base="$(git merge-base origin/main HEAD 2>/dev/null)" || {
    echo "diff-budget: scan failed (no base: set ERGON_DIFF_BASE or fetch origin/main)"; exit 2
  }
fi
git rev-parse --verify --quiet "$base^{commit}" >/dev/null || {
  echo "diff-budget: scan failed (base $base is not a commit here; fetch more history)"; exit 2
}

# Lockfiles, checksums, generated code and the changelog are not read by a reviewer.
excluded=(
  ':(exclude,glob)**/pnpm-lock.yaml' ':(exclude,glob)**/package-lock.json' ':(exclude,glob)**/go.sum'
  ':(exclude,glob)**/requirements.txt' ':(exclude)CHANGELOG.md'
  ':(exclude)internal/store/postgres/sqlcdb' ':(exclude,glob)**/testdata/fuzz/**'
  ':(exclude)docs/openapi.yaml' ':(exclude,glob)internal/mcp/testdata/*.golden.jsonl'
)
stat="$(git diff --numstat -M "$base" HEAD -- . "${excluded[@]}")" || {
  echo "diff-budget: scan failed (git diff could not run)"; exit 2
}
total="$(awk '$1 != "-" { n += $1 + $2 } END { print n + 0 }' <<<"$stat")"

waived=false
if [ -n "${GITHUB_EVENT_PATH:-}" ]; then
  [ -f "$GITHUB_EVENT_PATH" ] || {
    echo "diff-budget: scan failed (event file $GITHUB_EVENT_PATH is missing)"; exit 2
  }
  found="$(jq -r --arg l "$label" '.pull_request.labels // [] | map(.name) | index($l) != null' "$GITHUB_EVENT_PATH" 2>/dev/null)" || {
    echo "diff-budget: scan failed (event file is not JSON)"; exit 2
  }
  [ "$found" != true ] || waived=true
fi

if [ "$total" -le "$budget" ]; then
  echo "diff-budget: $total changed lines, within the budget of $budget"; exit 0
fi
if [ "$waived" = true ]; then
  echo "diff-budget: $total changed lines, over the budget of $budget; the $label label is present (recorded)"; exit 0
fi
awk '$1 != "-" { print $1 + $2 "\t" $3 }' <<<"$stat" | sort -rn | head -8 | sed 's/^/  /'
echo "diff-budget: findings ($total changed lines, over the budget of $budget; split the change, or the owner adds the $label label)"
exit 1

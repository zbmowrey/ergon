# shellcheck shell=bash
# shellcheck disable=SC2154,SC2034,SC2016 # sourced by controls.sh: here, t and fail are its variables; the bodies are literal source
# Canaries for W2-04 (09#4 G5, G10, B7; G11). Sourced by controls.sh, whose expect, in_dir, $t, $here
# and $fail it uses. Each gate refuses its bad input by name and passes a good one. The values
# (the budget, a floor, a ceiling) are read from the committed config, never typed here, so tightening
# one does not break its canary.

# --- G5: the diff budget. A scratch repository with a base commit and a change of N lines. ---
db="$t/db"
budget="$(bash tools/diffbudget/diffbudget.sh --budget)"
mkdir -p "$db"
git -C "$db" init -q -b main
git -C "$db" -c user.name=canary -c user.email=canary@example.test -c commit.gpgsign=false commit -q --allow-empty -m base
dbase="$(git -C "$db" rev-parse HEAD)"
# dbchange <lines>: replace the change with a file of that many lines, committed on top of the base.
dbchange() {
  git -C "$db" reset -q --hard "$dbase"
  seq "$1" >"$db/change.txt"
  git -C "$db" add change.txt
  git -C "$db" -c user.name=canary -c user.email=canary@example.test -c commit.gpgsign=false commit -q -m change
}
dbevent() { # <labels as a JSON array of names> -> an event file
  jq -n --argjson l "$1" '{pull_request: {labels: ($l | map({name: .}))}}' >"$t/event.json"
}
dbjust() { # run the budget with the scratch repository as the checkout and the event as the runner sets it
  (cd "$db" && ERGON_DIFF_BASE="$dbase" GITHUB_EVENT_NAME="$1" GITHUB_EVENT_PATH="$t/event.json" bash "$here/tools/diffbudget/diffbudget.sh")
}
dbevent '[]'
dbchange "$budget"
expect G5-diff-budget good 0 "$budget changed lines, within the budget" -- dbjust pull_request
dbchange "$((budget + 1))"
expect G5-diff-budget bad 1 "findings \\($((budget + 1)) changed lines, over the budget of $budget" -- dbjust pull_request
dbevent '["size-exception"]'
expect G5-diff-budget-waived good 0 'the size-exception label is present \(recorded\)' -- dbjust pull_request
dbevent '["bug"]'
expect G5-diff-budget-other-label bad 1 'over the budget' -- dbjust pull_request
expect G5-diff-budget-push good 0 'not a pull request' -- dbjust push
# A lockfile of any size does not count.
git -C "$db" reset -q --hard "$dbase"
seq "$((budget * 3))" >"$db/pnpm-lock.yaml"
git -C "$db" add pnpm-lock.yaml
git -C "$db" -c user.name=canary -c user.email=canary@example.test -c commit.gpgsign=false commit -q -m lock
expect G5-diff-budget-lockfile good 0 '0 changed lines' -- dbjust pull_request
# Nor does the generated contract (`just contract` writes both files); a hand-written file over the
# budget beside it still fails, counted alone.
mkdir -p "$db/docs" "$db/internal/mcp/testdata"
seq "$((budget * 3))" >"$db/docs/openapi.yaml"
seq "$((budget * 3))" >"$db/internal/mcp/testdata/tools_list.golden.jsonl"
git -C "$db" add docs internal
git -C "$db" -c user.name=canary -c user.email=canary@example.test -c commit.gpgsign=false commit -q -m contract
expect G5-diff-budget-generated good 0 '0 changed lines' -- dbjust pull_request
seq "$((budget + 1))" >"$db/change.txt"
git -C "$db" add change.txt
git -C "$db" -c user.name=canary -c user.email=canary@example.test -c commit.gpgsign=false commit -q -m by-hand
expect G5-diff-budget-generated bad 1 "findings \\($((budget + 1)) changed lines" -- dbjust pull_request
# A base that is no commit is "scan failed", not a pass.
expect G5-diff-budget-nobase unreadable 2 'scan failed' -- env GITHUB_EVENT_NAME=pull_request ERGON_DIFF_BASE=0000000000000000000000000000000000000000 bash tools/diffbudget/diffbudget.sh

# --- G10: the threshold files. Values come from the committed files. ---
tg() { bash tools/thresholdguard/thresholdguard.sh "$@"; }
cov=tools/testframe/coverage.json
pf="$(jq -r .packageFloor "$cov")"
jq '.packageFloor -= 1' "$cov" >"$t/tg-cov-down.json"
jq '.diffFloor += 1' "$cov" >"$t/tg-cov-up.json"
jq 'del(.diffFloor)' "$cov" >"$t/tg-cov-gone.json"
jq '.packageFloors["tools/testframe"] -= 1' "$cov" >"$t/tg-cov-pkg-down.json"
jq '.exempt += [{package: "canary", why: "added by the canary"}]' "$cov" >"$t/tg-cov-exempt.json"
expect G10-coverage-floor good 0 'looser' -- tg json "$cov" "$cov"
expect G10-coverage-floor good 0 'looser' -- tg json "$t/tg-cov-up.json" "$cov"
expect G10-coverage-floor bad 1 "packageFloor: lowered from $pf to $((pf - 1))" -- tg json "$t/tg-cov-down.json" "$cov"
expect G10-coverage-floor bad 1 "packageFloors.tools/testframe: lowered from $(jq '.packageFloors["tools/testframe"]' "$cov")" -- tg json "$t/tg-cov-pkg-down.json" "$cov"
expect G10-coverage-floor-removed bad 1 'diffFloor: removed' -- tg json "$t/tg-cov-gone.json" "$cov"
# A package's floor may go only with the package: a live package's floor removed is a finding, a
# floor of a directory with no .go file (a deleted package) is not (W5-12d).
jq 'del(.packageFloors["tools/testframe"])' "$cov" >"$t/tg-cov-pkg-gone.json"
jq '.packageFloors["canary/deleted"] = 99' "$cov" >"$t/tg-cov-pkg-deleted.json"
expect G10-coverage-floor-removed bad 1 'packageFloors.tools/testframe: removed' -- tg json "$t/tg-cov-pkg-gone.json" "$cov"
expect G10-coverage-floor-removed good 0 'looser' -- tg json "$cov" "$t/tg-cov-pkg-deleted.json"
expect G10-coverage-exempt bad 1 'exempt canary: added' -- tg json "$t/tg-cov-exempt.json" "$cov"
# Waiver: a lowered number passes only with an added decisions row naming it; removal never does.
printf '+| FL-9 | 2026-12-15 | owner | **packageFloor lowered** | x |\n' >"$t/tg-rows.txt"
printf '+| FL-9 | 2026-12-15 | owner | **another threshold lowered** | x |\n' >"$t/tg-rows-other.txt"
expect G10-waiver good 0 'looser' -- env THRESHOLDGUARD_ADDED_DECISIONS="$t/tg-rows.txt" bash tools/thresholdguard/thresholdguard.sh json "$t/tg-cov-down.json" "$cov"
expect G10-waiver-wrong-row bad 1 "packageFloor: lowered from $pf" -- env THRESHOLDGUARD_ADDED_DECISIONS="$t/tg-rows-other.txt" bash tools/thresholdguard/thresholdguard.sh json "$t/tg-cov-down.json" "$cov"
expect G10-waiver-removed bad 1 'diffFloor: removed' -- env THRESHOLDGUARD_ADDED_DECISIONS="$t/tg-rows.txt" bash tools/thresholdguard/thresholdguard.sh json "$t/tg-cov-gone.json" "$cov"
echo '[1]' >"$t/tg-notobject.json"
expect G10-coverage-unreadable unreadable 2 'scan failed' -- tg json "$t/tg-notobject.json" "$cov"
# The mutation floors in the justfile.
ef="$(grep -o -E -e '--threshold-efficacy [0-9]+' justfile | head -1 | awk '{print $2}')"
awk -v ef="$ef" '!done && sub("--threshold-efficacy " ef, "--threshold-efficacy " ef - 1) { done = 1 } { print }' justfile >"$t/tg-just-down"
# The last floor goes: removing the first would only shift the rest, which reads as lowered.
last="$(grep -o -E -e '--threshold-efficacy [0-9]+' justfile | tail -1 | awk '{print $2}')"
grep -v -e "--threshold-efficacy $last" justfile >"$t/tg-just-gone"
n="$(grep -c -e '--threshold-efficacy' justfile)"
expect G10-efficacy-floor bad 1 "threshold-efficacy #1: lowered from $ef to $((ef - 1))" -- tg efficacy "$t/tg-just-down" justfile
expect G10-efficacy-floor-removed bad 1 "threshold-efficacy #$n: removed \\(was $last\\)" -- tg efficacy "$t/tg-just-gone" justfile
expect G10-efficacy-floor good 0 'looser' -- tg efficacy justfile justfile
# The complexity and length ceilings of .golangci.yml: the first gocognit value, raised by one.
gc="$(awk '/^    gocognit:/ { f = 1 } f && /min-complexity:/ { print $2; exit }' .golangci.yml)"
sed "/^    gocognit:/,/min-complexity/ s/min-complexity: $gc/min-complexity: $((gc + 1))/" .golangci.yml >"$t/tg-gl-up.yml"
awk '!/^    gocyclo:/ && !skip { print; next } /^    gocyclo:/ { skip = 1; next } skip { skip = 0 }' .golangci.yml >"$t/tg-gl-gone.yml"
expect G10-lint-ceiling bad 1 "gocognit//min-complexity: raised from $gc to $((gc + 1))" -- tg ceilings "$t/tg-gl-up.yml" .golangci.yml
expect G10-lint-ceiling-removed bad 1 'gocyclo//min-complexity: removed' -- tg ceilings "$t/tg-gl-gone.yml" .golangci.yml
expect G10-lint-ceiling good 0 'looser' -- tg ceilings .golangci.yml .golangci.yml
# The files against themselves: the base is the checkout, so no history is needed.
expect G10-thresholds good 0 'no threshold is looser' -- env ERGON_FLOOR_BASE=HEAD bash tools/thresholdguard/thresholdguard.sh

# --- B7: lychee --offline over the docs: a dead relative link is refused naming it. ---
mkdir -p "$t/lk/docs"
printf '# Good\n\nSee [the other page](other.md).\n' >"$t/lk/docs/good.md"
printf '# Other\n' >"$t/lk/docs/other.md"
expect B7-links-offline good 0 '0 Errors' -- just links-offline "$t/lk/docs"
printf '# Bad\n\nSee [a page that is gone](missing-page.md).\n' >"$t/lk/docs/bad.md"
expect B7-links-offline bad 2 'missing-page\.md' -- just links-offline "$t/lk/docs"

# The entry point (H5). `just check` is what CI's `check` job runs.

set shell := ["bash", "-euo", "pipefail", "-c"]

# The private list is kept outside the repository (D-19); see tools/privatescan.
private_list := env("ERGON_PRIVATE_LIST", env("HOME", "") / ".config/ergon/private-list")

default:
    @just --list

# Install the pinned tools and the git hooks.
bootstrap:
    pnpm install --frozen-lockfile
    go tool lefthook install

# Everything CI runs as the check job.
check: fmt-check vet test tidy-check lint-workflows

# Fail when a Go file is not gofmt-formatted.
fmt-check:
    @out="$(gofmt -l $(git ls-files '*.go'))"; if [ -n "$out" ]; then echo "$out"; echo "run: gofmt -w"; exit 1; fi

# The pre-commit form of fmt-check, over the given files.
fmt-check-files +files:
    @out="$(gofmt -l {{files}})"; if [ -n "$out" ]; then echo "$out"; echo "run: gofmt -w"; exit 1; fi

vet:
    go vet ./...

test:
    go test -race -shuffle=on ./...

# go.mod and go.sum match the code.
tidy-check:
    go mod tidy -diff

# The GitHub workflows (A6, E6): actionlint (runs shellcheck over run: blocks when it is on PATH),
# every action pinned by full SHA, and zizmor offline.
lint-workflows: zizmor
    go tool actionlint
    go tool pinact run --fix=false --no-api

# zizmor, installed from tools/zizmor/requirements.txt (version and hashes) into .tools/zizmor.
zizmor:
    #!/usr/bin/env bash
    set -euo pipefail
    v=.tools/zizmor
    if [ ! -x "$v/bin/zizmor" ] || ! cmp -s tools/zizmor/requirements.txt "$v/requirements.txt"; then
      rm -rf "$v"
      python3 -m venv "$v"
      "$v/bin/pip" install --quiet --disable-pip-version-check --require-hashes --no-deps -r tools/zizmor/requirements.txt
      cp tools/zizmor/requirements.txt "$v/requirements.txt"
    fi
    "$v/bin/zizmor" --offline .github/workflows

# Lint a commit message file, or the last commit when none is given.
lint-commit file="":
    @if [ -n "{{file}}" ]; then pnpm exec commitlint --edit "{{file}}"; else pnpm exec commitlint --last; fi

# Scan the tracked tree for private strings. An unreadable list is a failure.
scan-private:
    go run ./tools/privatescan -list "{{private_list}}" $(git ls-files)

# The pre-commit form: scans only the staged files, and skips (loudly) when this machine has no
# private list, since only maintainers hold one. CI's scan is the binding check.
scan-private-staged +files:
    @if [ -r "{{private_list}}" ]; then go run ./tools/privatescan -list "{{private_list}}" {{files}}; else echo "private-strings: no private list on this machine; skipped (CI scans every change)"; fi

# Confirm this checkout is ready: pinned toolchains present and the git hooks installed.
doctor:
    #!/usr/bin/env bash
    set -uo pipefail
    fail=0
    ok()  { printf 'ok    %s\n' "$1"; }
    bad() { printf 'FAIL  %s\n' "$1"; fail=1; }
    want_go="$(sed -n 's/^toolchain go//p' go.mod)"
    have_go="$(go env GOVERSION 2>/dev/null | sed 's/^go//')"
    [ "$have_go" = "$want_go" ] && ok "go $have_go" || bad "go: want $want_go (go.mod toolchain), have ${have_go:-none}"
    want_node="$(cat .node-version)"
    have_node="$(node --version 2>/dev/null | sed 's/^v//')"
    [ "${have_node%%.*}" = "${want_node%%.*}" ] && ok "node $have_node (pinned $want_node)" || bad "node: want major of $want_node (.node-version), have ${have_node:-none}"
    want_pnpm="$(sed -n 's/.*"packageManager": "pnpm@\([^+"]*\).*/\1/p' package.json)"
    have_pnpm="$(pnpm --version 2>/dev/null)"
    [ "$have_pnpm" = "$want_pnpm" ] && ok "pnpm $have_pnpm" || bad "pnpm: want $want_pnpm (package.json), have ${have_pnpm:-none}"
    [ -x node_modules/.bin/commitlint ] && ok "commitlint installed" || bad "commitlint missing: run just bootstrap"
    go tool lefthook version >/dev/null 2>&1 && ok "lefthook $(go tool lefthook version)" || bad "lefthook does not run: check go.mod"
    hooks="$(git rev-parse --git-path hooks)"
    for h in commit-msg pre-commit; do
      grep -q lefthook "$hooks/$h" 2>/dev/null && ok "hook $h installed" || bad "hook $h not installed: run just bootstrap"
    done
    exit $fail

# GitHub repository settings and rulesets, kept as code in .github/ (09#2.2). Maintainers only:
# applying needs admin on the repository. Both recipes need gh and jq.
gh_repo := env("ERGON_GH_REPO", "zbmowrey/ergon")

# Apply .github/settings.json and every .github/rulesets/*.json (a ruleset is matched by name).
settings-apply:
    #!/usr/bin/env bash
    set -euo pipefail
    r="repos/{{gh_repo}}"
    s=.github/settings.json
    jq '.repo' "$s" | gh api -X PATCH "$r" --input - >/dev/null
    jq '.actions_workflow_permissions' "$s" | gh api -X PUT "$r/actions/permissions/workflow" --input - >/dev/null
    if [ "$(jq '.private_vulnerability_reporting' "$s")" = true ]; then m=PUT; else m=DELETE; fi
    gh api -X "$m" "$r/private-vulnerability-reporting" >/dev/null
    if [ "$(jq '.vulnerability_alerts' "$s")" = true ]; then m=PUT; else m=DELETE; fi
    gh api -X "$m" "$r/vulnerability-alerts" >/dev/null
    echo "settings applied"
    for f in .github/rulesets/*.json; do
      name="$(jq -r .name "$f")"
      id="$(gh api "$r/rulesets" --jq ".[] | select(.name == \"$name\") | .id")"
      if [ -n "$id" ]; then gh api -X PUT "$r/rulesets/$id" --input "$f" >/dev/null
      else gh api -X POST "$r/rulesets" --input "$f" >/dev/null; fi
      echo "ruleset $name applied"
    done

# Read the live settings and rulesets back and fail on any drift from the committed JSON. Every
# value committed must match; fields GitHub adds on its own (ids, links, defaults) are ignored.
settings-check:
    #!/usr/bin/env bash
    set -euo pipefail
    r="repos/{{gh_repo}}"
    s=.github/settings.json
    fail=0
    sub='def sub(a; b): if (a|type) == "object" then (b|type) == "object" and all(a|keys[]; . as $k | sub(a[$k]; b[$k])) elif (a|type) == "array" then (b|type) == "array" and (a|length) == (b|length) and all(range(0; a|length); . as $i | sub(a[$i]; b[$i])) else a == b end;'
    cmp() {
      if jq -en --argjson w "$2" --argjson g "$3" "$sub"' sub($w; $g)' >/dev/null; then echo "ok     $1"
      else echo "DRIFT  $1"; echo "  want $(jq -c . <<<"$2")"; echo "  have $(jq -c --argjson w "$2" 'if type == "object" and ($w|type) == "object" then with_entries(select(.key as $k | $w | has($k))) else . end' <<<"$3")"; fail=1; fi
    }
    cmp repo "$(jq '.repo' "$s")" "$(gh api "$r")"
    cmp actions_workflow_permissions "$(jq '.actions_workflow_permissions' "$s")" "$(gh api "$r/actions/permissions/workflow")"
    cmp private_vulnerability_reporting "$(jq '.private_vulnerability_reporting' "$s")" "$(gh api "$r/private-vulnerability-reporting" --jq .enabled)"
    if gh api "$r/vulnerability-alerts" --silent 2>/dev/null; then va=true; else va=false; fi
    cmp vulnerability_alerts "$(jq '.vulnerability_alerts' "$s")" "$va"
    norm='{name, target, enforcement, conditions, bypass_actors, rules: (.rules | sort_by(.type))}'
    live_names="$(gh api "$r/rulesets" --jq '[.[].name] | sort')"
    want_names="$(jq -s '[.[].name] | sort' .github/rulesets/*.json)"
    cmp "ruleset names" "$want_names" "$live_names"
    for f in .github/rulesets/*.json; do
      name="$(jq -r .name "$f")"
      id="$(gh api "$r/rulesets" --jq ".[] | select(.name == \"$name\") | .id")"
      if [ -z "$id" ]; then echo "DRIFT  ruleset $name: missing"; fail=1; continue; fi
      cmp "ruleset $name" "$(jq "$norm" "$f")" "$(gh api "$r/rulesets/$id" | jq "$norm")"
    done
    exit $fail

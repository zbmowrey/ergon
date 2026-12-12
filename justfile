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
check: fmt-check vet sqlc-check test tidy-check lint-workflows arch frontend build-repro

# Fail when a Go file is not gofmt-formatted.
fmt-check:
    @out="$(gofmt -l $(git ls-files '*.go'))"; if [ -n "$out" ]; then echo "$out"; echo "run: gofmt -w"; exit 1; fi

# The pre-commit form of fmt-check, over the given files.
fmt-check-files +files:
    @out="$(gofmt -l {{files}})"; if [ -n "$out" ]; then echo "$out"; echo "run: gofmt -w"; exit 1; fi

vet:
    go vet ./...

# The shell's tests need PostgreSQL (DATABASE_URL; the user must be able to create databases).
test:
    go test -race -shuffle=on ./...

# The store's generated SQL code (docs/01-architecture.md 7.1, AR-06), from sqlc pinned in its
# own module. Regenerate after changing internal/store/postgres/{schema,queries}/*.sql.
sqlc_run := "go tool -modfile=tools/sqlc/go.mod sqlc -f internal/store/postgres/sqlc.yaml"

sqlc:
    {{sqlc_run}} generate

# D6: the committed generated code is what sqlc makes from the committed SQL.
sqlc-check:
    {{sqlc_run}} diff

# go.mod and go.sum match the code.
tidy-check:
    go mod tidy -diff

# The D1 role map (docs/01-architecture.md section 4): the generated configs and the doc's table
# match tools/rolemap/roles.json, then its three checks: depguard, go-arch-lint, the closure check.
# All four run, so a refusal shows every check that caught it.
arch:
    #!/usr/bin/env bash
    set -uo pipefail
    fail=0
    for check in rolemap-check depguard arch-lint arch-closure; do just "$check" || fail=1; done
    exit $fail

rolemap-check:
    go run ./tools/rolemap

# Regenerate the depguard block of .golangci.yml and .go-arch-lint.yml from tools/rolemap/roles.json.
rolemap-write:
    go run ./tools/rolemap -write

# golangci-lint (only depguard is enabled), from its own module so it never moves the app's versions.
depguard:
    go tool -modfile=tools/lint/go.mod golangci-lint run ./...

# go-arch-lint also fails a package that belongs to no role (PK-1).
arch-lint:
    go tool -modfile=tools/archlint/go.mod go-arch-lint check

# The closure check (01#5.3): nothing under internal/, test files included, reaches the framework,
# not even through a third package.
arch-closure:
    #!/usr/bin/env bash
    set -euo pipefail
    bad="$(go list -test -f '{{"{{"}}.ImportPath{{"}}"}} {{"{{"}}join .Deps " "{{"}}"}}' ./internal/... | awk '/ go\.laravel\.com/ {print $1}')"
    if [ -n "$bad" ]; then
      echo "D1 closure: these packages under internal/ reach go.laravel.com:"; echo "$bad"; exit 1
    fi
    echo "D1 closure: no package under internal/ (tests included) reaches go.laravel.com"

# The front end (D3): vp check (oxfmt, oxlint with type-aware rules, the type check), then the
# dependency rules of .dependency-cruiser.cjs.
frontend:
    pnpm exec vp check
    pnpm exec depcruise resources/js --config .dependency-cruiser.cjs

# A1 (11-roadmap 4.3): the pinned framework builds reproducibly. Module checksums are verified,
# then two builds with separate, empty build caches must give the same binary.
build-repro:
    #!/usr/bin/env bash
    set -euo pipefail
    go mod verify
    t="$(mktemp -d)"; trap 'rm -rf "$t"' EXIT
    for i in 1 2; do
      GOCACHE="$t/cache$i" CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$t/ergon$i" .
    done
    a="$(shasum -a 256 "$t/ergon1" | cut -d' ' -f1)"
    b="$(shasum -a 256 "$t/ergon2" | cut -d' ' -f1)"
    echo "A1: $(go list -m -f '{{"{{"}}.Path{{"}}"}} {{"{{"}}.Version{{"}}"}}' go.laravel.com), $(go env GOVERSION) $(go env GOOS)/$(go env GOARCH), ergon sha256 $a"
    if [ "$a" != "$b" ]; then echo "A1: two clean builds differ ($b)"; exit 1; fi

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

# Scan the tracked tree for private strings (D-19). An unreadable or empty list is "scan failed".
scan-private:
    #!/usr/bin/env bash
    set -uo pipefail
    files=(); while IFS= read -r f; do files+=("$f"); done < <(git ls-files)
    # Built first: go run reports every failure as exit 1, which would hide "scan failed".
    go build -o .tools/privatescan ./tools/privatescan || { echo "private-strings: scan failed (could not build)"; exit 2; }
    .tools/privatescan -list "{{private_list}}" "${files[@]}"
    case $? in
      0) echo "private-strings: clean" ;;
      1) echo "private-strings: findings"; exit 1 ;;
      *) echo "private-strings: scan failed (no readable private list, or a file could not be read)"; exit 2 ;;
    esac

# The pre-commit form: scans only the staged files, and skips (loudly) when this machine has no
# private list, since only maintainers hold one. CI's scan is the binding check.
scan-private-staged +files:
    @if [ -r "{{private_list}}" ]; then go run ./tools/privatescan -list "{{private_list}}" {{files}}; else echo "private-strings: no private list on this machine; skipped (CI scans every change)"; fi

# The security job (E3, E4, E5, D-19; docs/09-repo-guard-rails.md sections 4 and 10). Every
# scanner tells findings (exit 1) apart from a scanner that could not run (exit 2, "scan failed"),
# which is never read as a pass.
security: secrets vulns licences scan-private

# The scanners, pinned in tools/scanners/go.mod (kept apart from Ergon's own go.mod).
scanners := "go tool -modfile=tools/scanners/go.mod"

# The E5 allow-list (09#7.1).
licence_allow := "MIT,BSD-2-Clause,BSD-3-Clause,Apache-2.0,ISC,0BSD,MPL-2.0"

# E3 and the public half of D-19: betterleaks over the tracked tree, with .gitleaks.toml.
secrets:
    #!/usr/bin/env bash
    set -uo pipefail
    files=(); while IFS= read -r f; do files+=("$f"); done < <(git ls-files)
    {{scanners}} betterleaks dir --config .gitleaks.toml --no-banner --no-color --redact --exit-code 3 "${files[@]}"
    case $? in
      0) echo "secrets: clean" ;;
      3) echo "secrets: findings (betterleaks)"; exit 1 ;;
      *) echo "secrets: scan failed (betterleaks could not run)"; exit 2 ;;
    esac

# E4: govulncheck (reachable Go code), osv-scanner over every lockfile, pnpm audit.
vulns:
    #!/usr/bin/env bash
    set -uo pipefail
    fail=0
    {{scanners}} govulncheck ./...
    case $? in
      0) echo "vulns: govulncheck clean" ;;
      3) echo "vulns: findings (govulncheck)"; fail=1 ;;
      *) echo "vulns: scan failed (govulncheck could not run)"; exit 2 ;;
    esac
    locks=(); while IFS= read -r f; do locks+=("$f"); done < <(git ls-files go.mod '*/go.mod' pnpm-lock.yaml '*/requirements.txt')
    args=(); for l in "${locks[@]}"; do args+=(-L "$l"); done
    {{scanners}} osv-scanner scan source --verbosity error "${args[@]}"
    case $? in
      0) echo "vulns: osv-scanner clean" ;;
      1) echo "vulns: findings (osv-scanner)"; fail=1 ;;
      *) echo "vulns: scan failed (osv-scanner could not run)"; exit 2 ;;
    esac
    out="$(pnpm audit --json)"; rc=$?
    if ! jq -e 'has("metadata") and (has("error") | not)' >/dev/null 2>&1 <<<"$out"; then
      head -20 <<<"$out"; echo "vulns: scan failed (pnpm audit could not run)"; exit 2
    fi
    if [ "$rc" -ne 0 ]; then pnpm audit; echo "vulns: findings (pnpm audit)"; fail=1; else echo "vulns: pnpm audit clean"; fi
    exit $fail

# E5: go-licenses over the Go packages, osv-scanner's licence report over the pnpm lockfile.
licences:
    #!/usr/bin/env bash
    set -uo pipefail
    fail=0
    out="$({{scanners}} go-licenses check --allowed_licenses={{licence_allow}} ./... 2>&1)"; rc=$?
    grep -v '^W' <<<"$out" || true
    if [ "$rc" -eq 0 ]; then echo "licences: go-licenses clean"
    elif grep -q -i -E 'not allowed|forbidden|failed to find license' <<<"$out"; then echo "licences: findings (go-licenses)"; fail=1
    else echo "licences: scan failed (go-licenses could not run)"; exit 2; fi
    json="$({{scanners}} osv-scanner scan source --verbosity error --format json --licenses={{licence_allow}} -L pnpm-lock.yaml)"; rc=$?
    if [ "$rc" -gt 1 ] || ! jq -e '.results' >/dev/null 2>&1 <<<"$json"; then echo "licences: scan failed (osv-scanner could not run)"; exit 2; fi
    bad="$(jq -r '.results[]?.packages[]? | select((.license_violations // []) | length > 0) | "\(.package.name)@\(.package.version): \(.license_violations | join(", "))"' <<<"$json")"
    if [ -n "$bad" ]; then echo "$bad"; echo "licences: findings (osv-scanner)"; fail=1; else echo "licences: osv-scanner clean"; fi
    exit $fail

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

# The entry point (H5). `just check` is what CI's `check` job runs.

set shell := ["bash", "-euo", "pipefail", "-c"]

# The private list is kept outside the repository (D-19); see tools/privatescan.
private_list := env("ERGON_PRIVATE_LIST", env("HOME", "") / ".config/ergon/private-list")

# The public exceptions to the private-list scan: allowed forms and the accepted history (PS-a, PS-b).
private_exceptions := justfile_directory() / "tools/privatescan/exceptions.txt"

default:
    @just --list

# Install the pinned tools and the git hooks.
bootstrap:
    pnpm install --frozen-lockfile
    go tool lefthook install

# Everything CI runs as the check job.
check: fmt-check vet lint astgrep shell-lint hygiene config-lint spell deadcode sqlc-check sqlc-vet migration-files test coverage isolation stories contract-lock tidy-check lint-workflows arch frontend test-frontend build-repro deploy-test floor-guard threshold-guard diff-budget links-offline browser

# Fail when a Go file is not gofumpt- and goimports-formatted (A1, W2-03a): `golangci-lint fmt` with
# the formatters of .golangci.yml, which only reports (--diff) and never rewrites. `just fmt` fixes.
fmt-check:
    go tool -modfile=tools/lint/go.mod golangci-lint fmt --diff ./...

# Rewrite every Go file as fmt-check wants it.
fmt:
    go tool -modfile=tools/lint/go.mod golangci-lint fmt ./...

# TS-10 (03#5, E5.1, W5-11): the Observer's path in Chrome against a built Ergon with its worker and
# socket server (sees a task move, opens its page, a break-glass edit, a stale edit refused), with
# axe-core's WCAG 2.2 AA audit on every view it passes. Needs DATABASE_URL and Chrome (ERGON_CHROME).
browser:
    bash tools/browser/run.sh

# The pre-commit form of fmt-check, over the given files.
fmt-check-files +files:
    go tool -modfile=tools/lint/go.mod golangci-lint fmt --diff {{files}}

# The pre-commit form of shell-lint, over the given files.
shell-lint-files +files: pytools
    {{hygiene_tool}} shfmt -d {{files}}
    .tools/pytools/bin/shellcheck {{files}}

# A6 (09#4): shfmt (.editorconfig, pinned in tools/hygiene) and shellcheck (shellcheck-py in
# tools/pytools) over every tracked shell script. Both run; any finding fails.
shell-lint: pytools
    #!/usr/bin/env bash
    set -uo pipefail
    fail=0
    scripts=(); while IFS= read -r f; do scripts+=("$f"); done < <(git ls-files '*.sh')
    {{hygiene_tool}} shfmt -d "${scripts[@]}" || { echo "A6: shfmt findings (run: go tool -modfile=tools/hygiene/go.mod shfmt -w <file>)"; fail=1; }
    .tools/pytools/bin/shellcheck "${scripts[@]}" || { echo "A6: shellcheck findings"; fail=1; }
    exit $fail

vet:
    go vet ./...

# The shell's tests need PostgreSQL (DATABASE_URL; the user must be able to create databases).
# T1 (03#6): race detector, shuffled order, a timeout per package. One coverage profile across
# packages (-coverpkg), so a package tested from another counts; `just coverage` reads it.
# The acceptance suite (TS-12) builds Ergon and drives it over HTTP from here too, and TS-11
# (tests/migrations) builds the last release from its tree, unpacked into a temporary folder
# outside the repository (W2-07c), unless ERGON_LAST_RELEASE_DIR names one.
test:
    #!/usr/bin/env bash
    set -euo pipefail
    mkdir -p .tools
    if [ -z "${ERGON_LAST_RELEASE_DIR:-}" ]; then
      release="$(mktemp -d)"
      trap 'rm -rf "$release"' EXIT
      ERGON_LAST_RELEASE_DIR="$(bash tools/migrations/last-release.sh --tree "$release/tree")"
    fi
    export ERGON_LAST_RELEASE_DIR
    go test -race -shuffle=on -timeout=5m -coverpkg=./... -coverprofile=.tools/coverage.out ./...

# T2 (03#6): every package at or above its floor and the change's lines at or above the diff
# floor (tools/testframe/coverage.json). The change is measured against ERGON_COVERAGE_BASE
# (CI: the parent of the merge commit), else the merge base with origin/main. Run after test.
coverage:
    go run ./tools/testframe coverage

# E3.2 (W3-02): the MCP budget recipe. Seeds 1,000 made-up tasks in a scratch instance (the memory
# store), calls each read tool at its maximum and the main writes at maximum-size text, and writes the
# table of answer sizes against 05#9.2's budgets to evidence/e3/mcp-budgets.md. Exit 1 when a tool is
# over its budget and was not over at the phase 2 baseline (the byte caps are W3-10).
mcp-budgets out="evidence/e3/mcp-budgets.md":
    ERGON_MCP_BUDGETS_OUT="$(pwd)/{{out}}" go test ./internal/mcp -run TestRecipe_MCPBudgetsOver1000Tasks -count=1

# Canary for mcp-budgets: a budget planted too low (tag_list at 1,000 bytes) makes the recipe exit 1.
mcp-budgets-canary:
    #!/usr/bin/env bash
    set -uo pipefail
    if ERGON_MCP_BUDGETS_OUT="$(mktemp)" ERGON_MCP_BUDGETS_PLANT=tag_list=1000 go test ./internal/mcp -run TestRecipe_MCPBudgetsOver1000Tasks -count=1 >/dev/null 2>&1; then
      echo "mcp-budgets-canary: a planted budget did not fail the recipe" >&2
      exit 1
    fi
    echo "mcp-budgets-canary: the planted budget failed the recipe, as it should"

# T6 (03#6): every Go package with tests checks for leaked goroutines (goleak in TestMain).
isolation:
    go run ./tools/testframe isolation

# The two story checks of docs/11-roadmap.md 4.4: story-id traceability (DOR-3, DOD-P-1) and
# criterion-to-test match (DOD-S-7), over docs/requirements and every test name.
stories:
    go run ./tools/stories

# D6 (09#4; W2-17): the contract lock. The last release's openapi.yaml and tools/list golden
# against the tree's; a break needs a breaking-change commit since that release (feat!: or a
# BREAKING CHANGE: footer). tools/contractlock/lock.sh names the base and each break.
contract-lock:
    bash tools/contractlock/lock.sh

# The deploy route's scripts (deploy/README.md; docs/10-hosting-and-deploy.md sections 6 and 9):
# Python standard library only, run by its unittest suite; verify.sh is parsed by sh -n.
deploy-test dir="deploy":
    sh -n "{{dir}}/verify.sh"
    cd "{{dir}}" && PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -p 'test_*.py'

# T1 for the front end: Vitest, shuffled, no focused test, every test asserts (vite.config.ts).
# The Laravel plugin refuses to load under CI without the bypass; tests start no dev server.
test-frontend:
    LARAVEL_BYPASS_ENV_CHECK=1 pnpm exec vp test run

# T3 (03#6): mutation testing with gremlins, from its own module. Floors (test efficacy): 70% on
# every core package, 50% on every adapter package (W2-44: each package on its own, so a weak
# package cannot hide in a strong run's total); generated code is not mutated. Scheduled
# (scheduled.yml), not in check: the job fails when a package is under its floor, and a
# surviving mutant is listed as LIVED with its file and line. One run over everything passed 60
# minutes (W3-15a), so the scheduled job is a matrix of parts (W3-16a): core-domain, core-ops-1,
# core-ops-2, core-ops-3, store, transport, rest, mcp. internal/core/ops alone passed 60 minutes,
# so its three parts share it by the first letter of the file name (ERG-1972: a-k, l-s, the rest),
# and each part is held to the floor on its own; `just mutation` with no part runs them all in turn and keeps going
# after a red one, so one red part still reports the others. `out` keeps gremlins' reports
# (default: a temporary folder).
gremlins := "go tool -modfile=tools/gremlins/go.mod gremlins unleash --exclude-files sqlcdb/"

mutation part="all" out="":
    #!/usr/bin/env bash
    set -euo pipefail
    out="{{out}}"
    if [ -z "$out" ]; then out="$(mktemp -d)"; trap 'rm -rf "$out"' EXIT; fi
    mkdir -p "$out"
    skip=()
    case "{{part}}" in
    all)
      status=0
      for p in core-domain core-ops-1 core-ops-2 core-ops-3 store transport rest mcp; do
        just mutation "$p" "$out" || status=1
      done
      exit "$status"
      ;;
    core-domain) pkgs=(./internal/core/domain/...) ;;
    # The three patterns complement each other: a new file lands in exactly one part.
    core-ops-1) pkgs=(./internal/core/ops/...) skip=(--exclude-files '(^|/)[^a-k][^/]*[.]go$') ;;
    core-ops-2) pkgs=(./internal/core/ops/...) skip=(--exclude-files '(^|/)[^l-s][^/]*[.]go$') ;;
    core-ops-3) pkgs=(./internal/core/ops/...) skip=(--exclude-files '(^|/)[a-s][^/]*[.]go$') ;;
    store)
      pkgs=(./internal/store/...)
      # Keep the 0.8 assignment defaults. Reversing or removing i += 2 in pgarray.quoted
      # can grow the builder until the runner dies, well before a test timeout.
      skip=(--invert-assignments=false --remove-self-assignments=false
            --timeout-max 5m --test-memory-limit 2G --fail-on errored)
      ;;
    transport) pkgs=(./internal/transport) ;;
    rest) pkgs=(./internal/rest) ;;
    mcp) pkgs=(./internal/mcp) ;;
    *)
      echo "mutation: unknown part {{part}} (all, core-domain, core-ops-1, core-ops-2, core-ops-3, store, transport, rest, mcp)" >&2
      exit 2
      ;;
    esac
    {{gremlins}} ${skip[@]+"${skip[@]}"} -o "$out/{{part}}.json" "${pkgs[@]}"
    case "{{part}}" in
    core-*) go run ./tools/testframe mutation --threshold-efficacy 70 "$out/{{part}}.json" ;;
    *) go run ./tools/testframe mutation --threshold-efficacy 50 "$out/{{part}}.json" ;;
    esac

# E9 and TS-13: run every fuzz target for fuzz_time each. The seed corpora already run in test.
# A failure leaves the failing input under the package's testdata/fuzz and prints it.
fuzz fuzz_time="60s" root=".":
    #!/usr/bin/env bash
    set -euo pipefail
    cd "{{root}}"
    found=0
    for pkg in $(go list ./...); do
      for target in $(go test -list '^Fuzz' "$pkg" | grep '^Fuzz' || true); do
        found=1
        echo "fuzz: $pkg $target for {{fuzz_time}}"
        if ! go test -run '^$' -fuzz "^$target\$" -fuzztime {{fuzz_time}} "$pkg"; then
          git status --porcelain --untracked-files=all -- '*testdata/fuzz/*' | while read -r _ f; do echo "--- $f"; cat "$f"; done
          exit 1
        fi
      done
    done
    [ "$found" = 1 ] || { echo "fuzz: no fuzz target found"; exit 2; }

# E2.3 and TS-2 (P2-k): every property (pgregory.net/rapid) with `checks` cases instead of rapid's
# default 100, which `just test` uses. The packages are those whose test binary links rapid, so a
# new property is picked up with no list to keep. Daily in scheduled.yml (job property-long, with
# PostgreSQL for the store's tests). A failure prints rapid's fail file (testdata/rapid/<test>/),
# which replays the case with -rapid.failfile; no property at all fails as exit 2. A property with its
# own seeded generator and a fixed count (the transition table's, W2-10) runs in full in `just test`;
# it joins this recipe once it reads a count from here. In Ergon's own tree the recipe first runs
# E2.4's concurrency run in full (W2-42b): 8 writers x `e24` calls on PostgreSQL, against the 25
# of `just test`; its log names the seed (ERGON_E24_SEED replays it).
property-long checks="10000" timeout="45m" root="." e24="1000":
    #!/usr/bin/env bash
    set -euo pipefail
    cd "{{root}}"
    pkgs="$(go list -test -f '{{{{.ImportPath}} {{{{join .Deps " "}}' ./... | awk '$1 ~ /\.test$/ && / pgregory\.net\/rapid( |$)/ { print substr($1, 1, length($1) - 5) }')"
    [ -n "$pkgs" ] || { echo "property-long: no property found (no test links pgregory.net/rapid)"; exit 2; }
    if [ "$(go list -m)" = github.com/zbmowrey/ergon ]; then
      echo "property-long: E2.4, 8 writers x {{e24}} calls on PostgreSQL"
      ERGON_E24_CHANGES={{e24}} go test -count=1 -timeout={{timeout}} -run '^TestE24WritersReplaysAndOrder$' -v ./internal/store/postgres
    fi
    echo "property-long: {{checks}} checks per property in:"; sed 's/^/  /' <<<"$pkgs"
    # shellcheck disable=SC2086 # one package per word
    if ! go test -count=1 -shuffle=on -timeout={{timeout}} $pkgs -rapid.checks={{checks}}; then
      git status --porcelain --untracked-files=all -- '*testdata/rapid/*' | while read -r _ f; do echo "--- $f"; cat "$f"; echo; done
      exit 1
    fi

# The store's generated SQL code (docs/01-architecture.md 7.1, AR-06), from sqlc pinned in its
# own module. Regenerate after changing internal/store/postgres/{schema,queries}/*.sql.
sqlc_run := "go tool -modfile=tools/sqlc/go.mod sqlc -f internal/store/postgres/sqlc.yaml"

sqlc:
    {{sqlc_run}} generate

# D6: the committed generated code is what sqlc makes from the committed SQL.
sqlc-check:
    {{sqlc_run}} diff

# A6: `sqlc vet` runs the rules of sqlc.yaml (no DDL in a query, no UPDATE or DELETE without WHERE) over the
# store's queries. The rules need no database.
sqlc-vet:
    {{sqlc_run}} vet

# squawk (09#4 F8), installed from tools/squawk/requirements.txt (version and hashes) into .tools/squawk.
squawk-tools:
    #!/usr/bin/env bash
    set -euo pipefail
    v=.tools/squawk
    if [ ! -x "$v/bin/squawk" ] || ! cmp -s tools/squawk/requirements.txt "$v/requirements.txt"; then
      rm -rf "$v"
      python3 -m venv "$v"
      "$v/bin/pip" install --quiet --disable-pip-version-check --require-hashes --no-deps -r tools/squawk/requirements.txt
      cp tools/squawk/requirements.txt "$v/requirements.txt"
    fi

# F8 and G8 (09#4; W2-07a) against the last release, origin's newest v* tag (fetched alone when it is
# missing; tag names another): the schema files it carries are unchanged, new store SQL files sort
# after its last one, and squawk (tools/squawk/squawk.toml) lints the new ones for locking.
# tools/migrations/files.sh names each finding; exit 2 is "scan failed".
migration-files root="." tag="": squawk-tools
    bash tools/migrations/files.sh "{{root}}" "{{tag}}"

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

# golangci-lint, from its own module so it never moves the app's versions. `just lint` runs the whole
# set of .golangci.yml (09#4 B2-B5, B7, B9, C1, C2, C4, C5, D2, D4, D7, E1, E10, T1, T7, G9), after
# `config verify` (G11); `just depguard` runs only the D1 role map, for `just arch`.
lint:
    go tool -modfile=tools/lint/go.mod golangci-lint config verify
    go tool -modfile=tools/lint/go.mod golangci-lint run ./...

depguard:
    go tool -modfile=tools/lint/go.mod golangci-lint run --enable-only depguard ./...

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

# Dependabot updates the Docker tag independently of setup-node's version file.
node-pin:
    #!/usr/bin/env bash
    set -eu
    pin="$(cat .node-version)"
    image="$(awk '/^FROM / { for (i = 2; i <= NF; i++) if ($i ~ /^node:/) { split($i, tag, /[:-]/); print tag[2] } }' Dockerfile)"
    if [[ -z "$pin" || "$pin" != "$image" ]]; then
        echo "Update .node-version ($pin) and Dockerfile Node ($image) together" >&2
        exit 1
    fi

# The front end (D3): vp check (oxfmt, oxlint with type-aware rules, the type check), then the
# dependency rules of .dependency-cruiser.cjs.
frontend: node-pin
    pnpm exec vp check
    just d3

# D3's dependency rules over <root>/resources/js. Exit 1: a rule is broken (named). Exit 2: scan
# failed, the tool did not read every .ts and .tsx file there (or there is none), so "no
# violations" would mean nothing. dependency-cruiser itself exits 0 when it cruises 0 modules,
# which it does when it cannot use the installed TypeScript (decision PW-2a).
d3 root=".":
    #!/usr/bin/env bash
    set -uo pipefail
    here="{{justfile_directory()}}"
    bin="$here/node_modules/.bin"
    [ -x "$bin/depcruise" ] || { echo "D3: scan failed (dependency-cruiser is not installed; run pnpm install)"; exit 2; }
    t="$(mktemp -d)"; trap 'rm -rf "$t"' EXIT
    cd "{{root}}" || { echo "D3: scan failed (no directory {{root}})"; exit 2; }
    [ -d resources/js ] || { echo "D3: scan failed (no resources/js under {{root}})"; exit 2; }
    "$bin/depcruise" resources/js --config "$here/.dependency-cruiser.cjs" --output-type json > "$t/cruise.json" 2> "$t/stderr"
    jq -e '.summary.totalCruised | numbers' "$t/cruise.json" >/dev/null 2>&1 || { cat "$t/stderr"; echo "D3: scan failed (dependency-cruiser gave no result)"; exit 2; }
    find resources/js -type f \( -name '*.ts' -o -name '*.tsx' \) | sort > "$t/files"
    jq -r '.modules[].source' "$t/cruise.json" | sort > "$t/cruised"
    files="$(wc -l < "$t/files" | tr -d ' ')"
    missed="$(comm -23 "$t/files" "$t/cruised")"
    mods="$(jq -r '.summary.totalCruised' "$t/cruise.json")"
    deps="$(jq -r '.summary.totalDependenciesCruised' "$t/cruise.json")"
    if [ "$files" -eq 0 ] || [ "$mods" -eq 0 ] || [ -n "$missed" ]; then
      cat "$t/stderr"
      [ -z "$missed" ] || printf 'not cruised: %s\n' $missed
      echo "D3: scan failed ($mods modules cruised for $files source files under resources/js)"
      exit 2
    fi
    if [ "$(jq -r '.summary.error' "$t/cruise.json")" -ne 0 ]; then
      "$bin/depcruise-fmt" --output-type err "$t/cruise.json"
      echo "D3: findings ($files source files, $mods modules, $deps dependencies cruised)"
      exit 1
    fi
    echo "D3: no dependency violations ($files source files, $mods modules, $deps dependencies cruised)"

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
    echo "A1: $(go list -m -f '{{"{{"}}.Path{{"}}"}} {{"{{"}}.Version{{"}}"}}' go.laravel.com), $(go env GOVERSION) $(go env GOOS)/$(go env GOARCH)"
    bash tools/buildrepro/same.sh "$t/ergon1" "$t/ergon2"

# The repository hygiene tools, pinned in tools/hygiene/go.mod.
hygiene_tool := "go tool -modfile=tools/hygiene/go.mod"

# A2, A5, G2 and E10 over the tracked tree (09#4): editorconfig-checker (.editorconfig-checker.json),
# ls-lint (.ls-lint.yml), then tools/hygiene/hygiene.sh: no file over 1 MB unless listed in
# tools/hygiene/large-files.txt, no two paths that differ only in case, no conflict markers, no
# binary file outside the allowed types, no //go:linkname. Every check runs; any finding fails.
hygiene:
    #!/usr/bin/env bash
    set -uo pipefail
    fail=0
    {{hygiene_tool}} editorconfig-checker -no-color || { echo "A2: editorconfig-checker findings"; fail=1; }
    {{hygiene_tool}} ls_lint || { echo "A5: ls-lint findings"; fail=1; }
    bash tools/hygiene/hygiene.sh || fail=1
    exit $fail

# E3 on the staged changes (G2, pre-commit hook): betterleaks with .gitleaks.toml.
secrets-staged:
    @{{scanners}} betterleaks git --staged --config .gitleaks.toml --no-banner --redact .

# The pre-commit form of the hygiene checks over the staged files (G2).
hygiene-staged +files:
    @{{hygiene_tool}} editorconfig-checker -no-color {{files}}
    @bash tools/hygiene/hygiene.sh {{files}}

# The Python-packaged lint tools (A3, A4), installed from tools/pytools/requirements.txt
# (version and hashes) into .tools/pytools.
pytools:
    #!/usr/bin/env bash
    set -euo pipefail
    v=.tools/pytools
    if [ ! -x "$v/bin/typos" ] || ! cmp -s tools/pytools/requirements.txt "$v/requirements.txt"; then
      rm -rf "$v"
      python3 -m venv "$v"
      "$v/bin/pip" install --quiet --disable-pip-version-check --require-hashes --no-deps -r tools/pytools/requirements.txt
      cp tools/pytools/requirements.txt "$v/requirements.txt"
    fi

# A3 (09#4): yamllint (.yamllint.yaml) over every tracked YAML file; the workflows and
# dependabot.yml against the schemas check-jsonschema vendors (never fetched live); every tracked
# JSON file parses; rumdl (.rumdl.toml) over the Markdown; Redocly (redocly.yaml) over docs/openapi.yaml (generated) and
# docs/openapi-draft.yaml (04's draft, P2-i). gomoddirectives runs in `just lint`.
config-lint: pytools
    #!/usr/bin/env bash
    set -uo pipefail
    fail=0
    b=.tools/pytools/bin
    yaml=(); while IFS= read -r f; do yaml+=("$f"); done < <(git ls-files '*.yml' '*.yaml')
    "$b/yamllint" --strict "${yaml[@]}" || { echo "A3: yamllint findings"; fail=1; }
    "$b/check-jsonschema" --builtin-schema vendor.github-workflows .github/workflows/*.yml || { echo "A3: a workflow does not match its schema"; fail=1; }
    "$b/check-jsonschema" --builtin-schema vendor.dependabot .github/dependabot.yml || { echo "A3: dependabot.yml does not match its schema"; fail=1; }
    while IFS= read -r f; do jq empty "$f" || { echo "A3: $f is not valid JSON"; fail=1; }; done < <(git ls-files '*.json')
    md=(); while IFS= read -r f; do md+=("$f"); done < <(git ls-files '*.md')
    "$b/rumdl" check --no-cache "${md[@]}" || { echo "A3: rumdl findings"; fail=1; }
    pnpm exec redocly lint --config redocly.yaml docs/openapi.yaml docs/openapi-draft.yaml || { echo "A3: redocly findings"; fail=1; }
    exit $fail

# A4 (09#4): typos over code and docs (_typos.toml).
spell: pytools
    .tools/pytools/bin/typos

# C5 (09#4): x/tools deadcode over the whole program, tests included, diffed against
# tools/hygiene/deadcode-allow.txt, a list that only shrinks: a new unreachable function fails, and
# so does an entry that is no longer unreachable (remove it from the list).
deadcode root=".":
    #!/usr/bin/env bash
    set -uo pipefail
    t="$(mktemp -d)"; trap 'rm -rf "$t"' EXIT
    bin="$({{hygiene_tool}} -n deadcode)" || { echo "C5: scan failed (deadcode could not be built)"; exit 2; }
    (cd "{{root}}" && "$bin" -test ./...) > "$t/out" 2>&1 || { cat "$t/out"; echo "C5: scan failed (deadcode could not run)"; exit 2; }
    sed -E 's/:[0-9]+:[0-9]+:/:/' "$t/out" | sort > "$t/found"
    grep -v '^#' tools/hygiene/deadcode-allow.txt | sed '/^$/d' | sort > "$t/allow"
    new="$(comm -23 "$t/found" "$t/allow")"; gone="$(comm -13 "$t/found" "$t/allow")"
    [ -z "$new" ] || { echo "$new"; echo "C5: unreachable code (delete it, or list it with a reason in tools/hygiene/deadcode-allow.txt)"; }
    [ -z "$gone" ] || { echo "$gone"; echo "C5: these allow-list entries are reachable now or gone; remove them"; }
    [ -z "$new$gone" ] || exit 1
    echo "C5: no unreachable code outside the allow-list ($(wc -l < "$t/allow" | tr -d ' ') entries)"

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

# ast-grep, installed from tools/astgrep/requirements.txt (version and hashes) into .tools/astgrep.
astgrep-tools:
    #!/usr/bin/env bash
    set -euo pipefail
    v=.tools/astgrep
    if [ ! -x "$v/bin/ast-grep" ] || ! cmp -s tools/astgrep/requirements.txt "$v/requirements.txt"; then
      rm -rf "$v"
      python3 -m venv "$v"
      "$v/bin/pip" install --quiet --disable-pip-version-check --require-hashes --no-deps -r tools/astgrep/requirements.txt
      cp tools/astgrep/requirements.txt "$v/requirements.txt"
    fi

# B6, G9 (09#4; W2-05): the rules of tools/astgrep. Their tests run first, so a rule that stops
# catching its bad example fails here (G11); then the rules over root, where an unused
# suppression marker fails too. Each ast-grep-ignore names its rules and none of the
# suppression- rules: a marker hides every finding on its line, its own audit included. A run
# that reads no file is "scan failed" (exit 2). Hidden files are read (.github, the dot configs).
astgrep root=".": astgrep-tools
    #!/usr/bin/env bash
    set -uo pipefail
    sg="{{justfile_directory()}}/.tools/astgrep/bin/ast-grep"
    cfg="{{justfile_directory()}}/tools/astgrep/sgconfig.yml"
    fail=0
    "$sg" test -c "$cfg" --skip-snapshot-tests || fail=1
    cd "{{root}}" || exit 2
    scan=("$sg" scan -c "$cfg" --no-ignore hidden --globs '!.git')
    files="$("${scan[@]}" --inspect summary . 2>&1 >/dev/null | sed -n 's/.*scannedFileCount=\([0-9]*\).*/\1/p')"
    if [ "${files:-0}" -eq 0 ]; then echo "astgrep: scan failed (0 files read in {{root}})"; exit 2; fi
    "${scan[@]}" --error=unused-suppression . || fail=1
    bad="$(grep -rnIE --exclude-dir=.git --exclude-dir=node_modules --exclude-dir=.tools --exclude-dir=docs --exclude-dir=astgrep \
      -e '(//|#|/\*)[[:space:]]*ast-grep[-]ignore([^:]|$)' -e 'ast-grep[-]ignore:[[:space:]]*([a-z0-9-]+[[:space:]]*,[[:space:]]*)*suppression-' . || true)"
    if [ -n "$bad" ]; then
      echo "$bad"; echo "astgrep: an ast-grep-ignore must name its rules (ast-grep-ignore: <rule> -- <why>), and none of the suppression- rules"; fail=1
    fi
    exit $fail

# Lint a commit message file, or the last commit when none is given.
lint-commit file="":
    @if [ -n "{{file}}" ]; then pnpm exec commitlint --edit "{{file}}"; else pnpm exec commitlint --last; fi

# Scan the tracked tree for private strings (D-19). An unreadable or empty list is "scan failed".
# On a pull request in CI it scans the messages too: the title and description, which become the
# squash commit, and every commit of the branch (PS-c).
scan-private:
    #!/usr/bin/env bash
    set -uo pipefail
    files=(); while IFS= read -r f; do files+=("$f"); done < <(git ls-files)
    # Built first: go run reports every failure as exit 1, which would hide "scan failed".
    go build -o .tools/privatescan ./tools/privatescan || { echo "private-strings: scan failed (could not build)"; exit 2; }
    .tools/privatescan -list "{{private_list}}" "${files[@]}"
    case $? in
      0) echo "private-strings: clean"; rc=0 ;;
      1) echo "private-strings: findings"; rc=1 ;;
      *) echo "private-strings: scan failed (no readable private list, or a file could not be read)"; exit 2 ;;
    esac
    if [ "${GITHUB_EVENT_NAME:-}" = pull_request ]; then
      just scan-private-messages "${GITHUB_EVENT_PATH:-}"; m=$?
      [ "$m" -eq 2 ] && exit 2
      [ "$m" -eq 1 ] && rc=1
    fi
    exit "$rc"

# PS-c: the messages of a pull request, read from its event file (GITHUB_EVENT_PATH): the title and
# description, and the message of every commit between the base and the head. A shallow checkout
# is deepened from origin. A finding names the message and the line, never the value.
scan-private-messages event repo="." exceptions=private_exceptions:
    #!/usr/bin/env bash
    set -uo pipefail
    go build -o .tools/privatescan ./tools/privatescan || { echo "private-messages: scan failed (could not build)"; exit 2; }
    scan="$PWD/.tools/privatescan"
    [ -r "{{event}}" ] || { echo "private-messages: scan failed (no readable event file)"; exit 2; }
    base="$(jq -r '.pull_request.base.sha // empty' "{{event}}")"; head="$(jq -r '.pull_request.head.sha // empty' "{{event}}")"
    [ -n "$base" ] && [ -n "$head" ] || { echo "private-messages: scan failed (the event names no pull request)"; exit 2; }
    t="$(mktemp -d)"; trap 'rm -rf "$t"' EXIT
    mkdir -p "$t/pull-request" "$t/commit"
    jq -r '.pull_request.title // ""' "{{event}}" > "$t/pull-request/title"
    jq -r '.pull_request.body // ""' "{{event}}" > "$t/pull-request/description"
    exc="$(cd "$(dirname "{{exceptions}}")" && pwd)/$(basename "{{exceptions}}")"
    cd "{{repo}}" || exit 2
    if [ "$(git rev-parse --is-shallow-repository)" = true ]; then
      git fetch --quiet --no-tags --unshallow origin "$base" "$head" || { echo "private-messages: scan failed (could not fetch the branch)"; exit 2; }
    fi
    commits="$(git rev-list "$base..$head")" || { echo "private-messages: scan failed (the branch is not in the checkout)"; exit 2; }
    n=0
    for c in $commits; do git log -1 --format=%B "$c" > "$t/commit/$c" || exit 2; n=$((n + 1)); done
    "$scan" -list "{{private_list}}" -exceptions "$exc" "$t" 2>/dev/null | sed "s|^$t/||"
    case "${PIPESTATUS[0]}" in
      0) echo "private-messages: clean (title, description and $n commit message(s))" ;;
      1) echo "private-messages: findings"; exit 1 ;;
      *) echo "private-messages: scan failed (no readable private list, or a message could not be read)"; exit 2 ;;
    esac

# PS-d: the private list over the history: the message, the author and committer, and the added
# lines of every commit after the accepted one (history-through in the exceptions file). Needs a
# full-depth checkout. A finding names the commit and the line, never the value.
scan-private-history repo="." exceptions=private_exceptions:
    #!/usr/bin/env bash
    set -uo pipefail
    go build -o .tools/privatescan ./tools/privatescan || { echo "private-history: scan failed (could not build)"; exit 2; }
    scan="$PWD/.tools/privatescan"
    exc="$(cd "$(dirname "{{exceptions}}")" && pwd)/$(basename "{{exceptions}}")"
    through="$(awk '$1 == "history-through" { print $2 }' "$exc")"
    cd "{{repo}}" || exit 2
    [ "$(git rev-parse --is-shallow-repository)" = false ] || { echo "private-history: scan failed (shallow checkout; fetch the full history)"; exit 2; }
    [ -n "$through" ] && git merge-base --is-ancestor "$through" HEAD 2>/dev/null || { echo "private-history: scan failed (history-through is not in this history)"; exit 2; }
    t="$(mktemp -d)"; trap 'rm -rf "$t"' EXIT
    n=0
    for c in $(git rev-list "$through..HEAD"); do
      mkdir -p "$t/$c"
      git log -1 --format=%B "$c" > "$t/$c/message" || exit 2
      git log -1 --format='author %an <%ae>%ncommitter %cn <%ce>' "$c" > "$t/$c/identity" || exit 2
      git show --no-color --no-ext-diff --format= --unified=0 "$c" | grep '^+' > "$t/$c/added"
      n=$((n + 1))
    done
    echo "private-history: $(git rev-list --count "$through") commit(s) up to $(git rev-parse --short "$through") accepted (PS-a); $n after it scanned"
    "$scan" -list "{{private_list}}" -exceptions "$exc" "$t" 2>/dev/null | sed "s|^$t/||"
    case "${PIPESTATUS[0]}" in
      0) echo "private-history: clean" ;;
      1) echo "private-history: findings"; exit 1 ;;
      *) echo "private-history: scan failed (no readable private list, or a commit could not be read)"; exit 2 ;;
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
    # ERGON_SETTINGS_PUBLIC=1 (the scheduled job, when it holds no token that can read admin
    # settings): only what anyone can read is compared, the rulesets without their bypass actors.
    public="$(printenv ERGON_SETTINGS_PUBLIC || true)"
    norm='{name, target, enforcement, conditions, bypass_actors, rules: (.rules | sort_by(.type))}'
    if [ -n "$public" ]; then
      echo "skipped repo settings, workflow permissions, vulnerability reporting and alerts, and bypass actors: they need a token that can read administration (secret ERGON_SETTINGS_TOKEN)"
      norm='{name, target, enforcement, conditions, rules: (.rules | sort_by(.type))}'
    else
      cmp repo "$(jq '.repo' "$s")" "$(gh api "$r")"
      cmp actions_workflow_permissions "$(jq '.actions_workflow_permissions' "$s")" "$(gh api "$r/actions/permissions/workflow")"
      cmp private_vulnerability_reporting "$(jq '.private_vulnerability_reporting' "$s")" "$(gh api "$r/private-vulnerability-reporting" --jq .enabled)"
      if gh api "$r/vulnerability-alerts" --silent 2>/dev/null; then va=true; else va=false; fi
      cmp vulnerability_alerts "$(jq '.vulnerability_alerts' "$s")" "$va"
    fi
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

# The image job (09#9 step 6): hadolint (A6), trivy config (E7), the build, container-structure-test
# with the module versions and a read-only start (H7), the size budget (F6) and trivy image (E8).
# Every check runs, so one run shows every finding; a tool that could not run is "scan failed".
image_tag := env("ERGON_IMAGE", "ergon:local")

# F6: the most the image may weigh, uncompressed (docker image inspect .Size), in MB of 10^6 bytes.
image_budget_mb := "60"

image: image-tools
    #!/usr/bin/env bash
    set -uo pipefail
    fail=0
    just image-lint || fail=1
    just image-config-scan || fail=1
    just image-build || exit 1
    for check in image-test image-size image-scan; do just "$check" || fail=1; done
    exit $fail

# hadolint, trivy and container-structure-test, by version and checksum, into .tools/image.
image-tools:
    bash tools/image/install.sh

image-build:
    docker build --tag {{image_tag}} .

# A6: hadolint with every rule on (.hadolint.yaml), and E6: every FROM pins a digest.
image-lint dockerfile="Dockerfile":
    #!/usr/bin/env bash
    set -uo pipefail
    fail=0
    .tools/image/hadolint "{{dockerfile}}" || fail=1
    unpinned="$(grep -n -i -E '^[[:space:]]*FROM[[:space:]]' "{{dockerfile}}" | grep -v -E '@sha256:[0-9a-f]{64}' || true)"
    if [ -n "$unpinned" ]; then echo "$unpinned"; echo "E6: every FROM must pin a digest (@sha256:...)"; fail=1; fi
    exit $fail

# E7: trivy's misconfiguration checks on the Dockerfile (and any manifests added later).
image-config-scan dir=".":
    #!/usr/bin/env bash
    set -uo pipefail
    .tools/image/trivy config --quiet --exit-code 3 --skip-dirs node_modules,.tools "{{dir}}"
    case $? in
      0) echo "image-config: clean" ;;
      3) echo "image-config: findings (trivy config)"; exit 1 ;;
      *) echo "image-config: scan failed (trivy could not run)"; exit 2 ;;
    esac

# E8: trivy on the built image: OS packages and the Go binary, every severity that has a fix.
image-scan:
    #!/usr/bin/env bash
    set -uo pipefail
    .tools/image/trivy image --quiet --exit-code 3 --ignore-unfixed --cache-dir .tools/image/trivy-cache {{image_tag}}
    case $? in
      0) echo "image-scan: clean" ;;
      3) echo "image-scan: findings (trivy image)"; exit 1 ;;
      *) echo "image-scan: scan failed (trivy could not run)"; exit 2 ;;
    esac

# H7: the structure test (non-root, no shell, expected files, port, routes listed), the binary's
# Go and framework versions, then a start with a read-only root filesystem, no capabilities and
# only /app/storage writable: /up answers 200 and the page's built assets are served.
image-test:
    #!/usr/bin/env bash
    set -euo pipefail
    .tools/image/container-structure-test test --image {{image_tag}} --config tools/image/structure-test.yaml
    t="$(mktemp -d)"; cid=""
    trap 'rm -rf "$t"; [ -z "$cid" ] || docker rm -f "$cid" >/dev/null' EXIT
    cid="$(docker create {{image_tag}})"; docker cp -q "$cid:/app/ergon" "$t/ergon"; docker rm "$cid" >/dev/null; cid=""
    info="$(go version -m "$t/ergon")"
    want_go="$(sed -n 's/^toolchain //p' go.mod)"
    want_fw="$(go list -m -f '{{"{{"}}.Version{{"}}"}}' go.laravel.com)"
    have_go="$(awk 'NR == 1 {print $2}' <<<"$info")"
    have_fw="$(awk '$1 == "dep" && $2 == "go.laravel.com" {print $3}' <<<"$info")"
    if [ "$have_go" != "$want_go" ] || [ "$have_fw" != "$want_fw" ]; then
      echo "H7: the binary has $have_go and go.laravel.com $have_fw; go.mod wants $want_go and $want_fw"; exit 1
    fi
    echo "H7: binary built with $have_go, go.laravel.com $have_fw"
    key="base64:$(head -c 32 /dev/urandom | base64)"
    cid="$(docker run --detach --read-only --cap-drop ALL --security-opt no-new-privileges \
      --tmpfs /app/storage:uid=65532,gid=65532 --env APP_KEY="$key" --env APP_URL=http://localhost:8000 \
      --publish 127.0.0.1::8000 {{image_tag}})"
    port="$(docker port "$cid" 8000 | head -1 | sed 's/.*://')"
    get() { curl -s -o "$t/body" -w '%{http_code}' -H 'Host: localhost:8000' "http://127.0.0.1:$port$1" || true; }
    for _ in $(seq 30); do [ "$(get /up)" = 200 ] && break; sleep 1; done
    if [ "$(get /up)" != 200 ]; then docker logs "$cid"; echo "H7: /up did not answer 200 with a read-only root"; exit 1; fi
    [ "$(get /)" = 200 ] || { echo "H7: / did not answer 200"; exit 1; }
    asset="$(grep -o '/build/assets/[^"]*\.js' "$t/body" | head -1)"
    [ -n "$asset" ] && [ "$(get "$asset")" = 200 ] || { echo "H7: the page's built assets are not served (${asset:-none})"; exit 1; }
    echo "H7: read-only start ok: /up 200, / 200, $asset 200"

# F6: fail when the image is over budget.
image-size:
    #!/usr/bin/env bash
    set -euo pipefail
    size="$(docker image inspect {{image_tag}} --format '{{"{{"}}.Size{{"}}"}}')"
    mb=$(( (size + 999999) / 1000000 ))
    echo "F6: image {{image_tag}} is $mb MB ($size bytes); budget {{image_budget_mb}} MB"
    [ "$mb" -le {{image_budget_mb}} ] || { echo "F6: over the image size budget"; exit 1; }

# --- W1-13: the scheduled jobs (docs/09-repo-guard-rails.md sections 2.4, 4, 5 and 10) ---

# Scorecard's CLI, by version and checksum, into .tools/scorecard.
scorecard-tools:
    bash tools/scorecard/install.sh

# Scorecard over the repository, as JSON, into a file (needs GITHUB_AUTH_TOKEN): the checks the floor
# file names, SBOM among them, which Scorecard 5.7.0 still calls experimental. With SCORECARD_COMMIT
# set it scans that commit, which Scorecard limits to the checks that read files (a branch scan,
# canary SC-floor); without it, the default branch with every one of those checks.
scorecard-scan out="scorecard.json": scorecard-tools
    #!/usr/bin/env bash
    set -uo pipefail
    names="$(jq -er '.floor | keys | join(",") | select(length > 0)' .github/scorecard-floor.json)" || {
      echo "scorecard-scan: scan failed (no floor in .github/scorecard-floor.json)"; exit 2; }
    scope=(--checks="$names")
    [ -z "$(printenv SCORECARD_COMMIT)" ] || scope=(--commit="$(printenv SCORECARD_COMMIT)")
    if ! SCORECARD_EXPERIMENTAL=1 .tools/scorecard/scorecard --repo=github.com/{{gh_repo}} "${scope[@]}" --format=json > "{{out}}.part"; then
      rm -f "{{out}}.part"; echo "scorecard-scan: scan failed (scorecard could not run)"; exit 2
    fi
    mv "{{out}}.part" "{{out}}"; echo "scorecard-scan: $(jq -r '"score \(.score) at \(.repo.commit[0:7])"' "{{out}}")"

# G10 for Scorecard (2.4): fail when any check in a result is under its floor in
# .github/scorecard-floor.json. A result without checks is "scan failed", never clean. A check the
# result lacks fails, except with ERGON_FLOOR_PARTIAL set (a branch scan, which has file checks only).
scorecard-floor result="scorecard.json":
    #!/usr/bin/env bash
    set -uo pipefail
    if ! jq -e '(.checks | type) == "array" and (.checks | length) > 0' "{{result}}" >/dev/null 2>&1; then
      echo "scorecard-floor: scan failed (no checks in {{result}})"; exit 2
    fi
    partial=false; [ -z "$(printenv ERGON_FLOOR_PARTIAL)" ] || partial=true
    bad="$(jq -r --slurpfile f .github/scorecard-floor.json '
      (.checks | map({(.name): .score}) | add) as $a
      | $f[0].floor | to_entries[]
      | select(if $a[.key] == null then ($partial | not) else $a[.key] < .value end)
      | "\(.key): \($a[.key] // "missing") is under the floor \(.value)"' --argjson partial "$partial" "{{result}}")" || {
      echo "scorecard-floor: scan failed (the result or the floor file could not be read)"; exit 2; }
    if [ -n "$bad" ]; then echo "$bad"; echo "scorecard-floor: findings"; exit 1; fi
    echo "scorecard-floor: every check at or above its floor"

# G10 (decision PW-7a): no value in .github/scorecard-floor.json is lower than at the base
# (ERGON_FLOOR_BASE, in CI the parent of the merge commit; else the merge base with origin/main),
# and no check is removed. Part of check, so a pull request that lowers a floor is refused.
floor-guard:
    bash tools/floorguard/floorguard.sh .github/scorecard-floor.json

# G10 for the other threshold files (decision W2-04a): coverage.json, the mutation efficacy floors in
# this file and the .golangci.yml ceilings are no looser than at the base (ERGON_FLOOR_BASE, else the
# merge base with origin/main). Part of check, so a pull request that loosens one is refused.
threshold-guard:
    bash tools/thresholdguard/thresholdguard.sh

# Write the contract from the catalogue (PL-7, G8, T5): docs/openapi.yaml and the MCP tools/list
# golden (05#16). CI never writes them; their tests fail on any difference, so review the diff.
contract:
    ERGON_WRITE_CONTRACT=1 go test ./internal/rest -run TestTheContractFileIsGenerated -count=1
    ERGON_WRITE_GOLDEN=1 go test ./internal/mcp -run 'TestToolsListIsTheGolden|TestPromptsAndResourcesAreTheGolden' -count=1

# G5 (decision W2-04a): the change is at most 400 changed lines against ERGON_DIFF_BASE (CI: HEAD^1),
# lockfiles, checksums and generated code excluded, unless the pull request carries the size-exception
# label (read from the event file the runner sets). Not judged on a push: main took the pull request.
diff-budget:
    bash tools/diffbudget/diffbudget.sh

# B7 (decision W2-04b): every relative link in the docs and root files resolves, offline. Anchors are
# not checked (the wireframes route by script); outside links are the scheduled `links` job.
links-offline +paths="README.md CONTRIBUTING.md SECURITY.md MAINTAINERS.md CODE_OF_CONDUCT.md docs": lychee-tools
    .tools/lychee/lychee --offline --no-progress {{paths}}

# The OSPS Baseline report (2.4): Level 2 (maturity-2) as JSON, stored by the scheduled job. It
# reads the default branch (Scorecard refuses --commit with a catalog). Scorecard judges only the
# controls it can read; docs/osps-baseline.md holds the reading of the others.
osps-report out="osps.json": scorecard-tools
    #!/usr/bin/env bash
    set -uo pipefail
    if ! .tools/scorecard/scorecard --repo=github.com/{{gh_repo}} --catalog=osps-baseline --profile=maturity-2 --format=json > "{{out}}.part"; then
      rm -f "{{out}}.part"; echo "osps-report: scan failed (scorecard could not run)"; exit 2
    fi
    mv "{{out}}.part" "{{out}}"; echo "osps-report: written to {{out}}"

# The lychee link checker, by version and checksum, into .tools/lychee (decision PW-7c).
lychee-tools:
    bash tools/lychee/install.sh

# Links to the outside world in the docs and the root files (B7, scheduled). Logs the pinned version.
links: lychee-tools
    .tools/lychee/lychee --version
    .tools/lychee/lychee --no-progress --scheme https --scheme http --max-retries 2 --accept 200,204,206,429 --exclude-loopback \
      --exclude 'example\.(com|org|net)' --exclude '^https://github\.com/zbmowrey/ergon/(pull|issues)/' \
      --exclude 'api\.scorecard\.dev|scorecard\.dev/viewer' \
      README.md CONTRIBUTING.md SECURITY.md MAINTAINERS.md CODE_OF_CONDUCT.md docs

# Decision RO-a (09#5): what ci.yml's check job runs on release-please's pull request in place of
# `just check`: every check that reads the two files a release changes. S-24's test holds the
# manifest's version to a semver and to CHANGELOG.md's newest entry (a run that matches no test is a
# failure, not a pass); then typos and the hygiene checks over the two files.
release-check: pytools
    #!/usr/bin/env bash
    set -euo pipefail
    files=(CHANGELOG.md .release-please-manifest.json)
    out="$(go test -count=1 -v -run '^TestS24_AC3_' ./tools/stories)" || { echo "$out"; exit 1; }
    grep -q '^--- PASS: TestS24_AC3_' <<<"$out" || { echo "$out"; echo "release-check: scan failed (the S-24 release test did not run)"; exit 2; }
    echo "release-check: the manifest and the changelog agree (TestS24_AC3)"
    .tools/pytools/bin/typos "${files[@]}"
    just hygiene-staged "${files[@]}"
    echo "release-check: clean"

# 09#10 (decision PW-7b): print "true" when the change since base touches a gate's configuration, a
# tool version or a canary, so CI runs gates-selftest on it; the files that matched go to stderr.
selftest-needed base="HEAD^1":
    #!/usr/bin/env bash
    set -euo pipefail
    files="$(git diff --name-only "{{base}}" HEAD)"
    hit="$(grep -E '^(\.gitleaks\.toml|\.dependency-cruiser\.cjs|\.golangci\.yml|\.go-arch-lint\.yml|\.hadolint\.yaml|osv-scanner\.toml|commitlint(\.[a-z]+)?\.config\.js|tsconfig\.json|package\.json|pnpm-lock\.yaml|\.node-version|go\.mod|justfile|\.github/scorecard-floor\.json|\.editorconfig|\.editorconfig-checker\.json|\.ls-lint\.yml|\.yamllint\.yaml|\.rumdl\.toml|typos\.toml|lefthook\.yml|\.github/workflows/(ci|scheduled)\.yml|tools/.*|testdata/canaries/.*)$' <<<"$files" || true)"
    if [ -n "$hit" ]; then echo "$hit" | sed 's/^/selftest-needed: /' >&2; echo true; else echo false; fi

# E3 over the whole history, not just the tree (09#5): every commit of a full-depth checkout.
secrets-history:
    #!/usr/bin/env bash
    set -uo pipefail
    [ "$(git rev-parse --is-shallow-repository)" = false ] || { echo "secrets-history: scan failed (shallow checkout; fetch the full history)"; exit 2; }
    # Only the history of the checked-out branch: the canary branches are scanned on purpose elsewhere.
    {{scanners}} betterleaks git --config .gitleaks.toml --no-banner --no-color --redact --exit-code 3 --log-opts HEAD .
    case $? in
      0) echo "secrets-history: clean" ;;
      3) echo "secrets-history: findings (betterleaks)"; exit 1 ;;
      *) echo "secrets-history: scan failed (betterleaks could not run)"; exit 2 ;;
    esac

# E8 on the latest release's image (09#5): the digest the release notes record, rescanned with
# today's vulnerability data. Needs gh and GH_TOKEN; trivy comes from image-tools.
image-rescan: image-tools
    #!/usr/bin/env bash
    set -uo pipefail
    body="$(gh release view --repo {{gh_repo}} --json body --jq .body)" || { echo "image-rescan: scan failed (could not read the latest release)"; exit 2; }
    ref="$(grep -o 'ghcr\.io/[a-z0-9/_.-]*@sha256:[0-9a-f]\{64\}' <<<"$body" | head -1)"
    [ -n "$ref" ] || { echo "image-rescan: scan failed (no image digest in the latest release notes)"; exit 2; }
    echo "image-rescan: $ref"
    .tools/image/trivy image --quiet --exit-code 3 --ignore-unfixed --cache-dir .tools/image/trivy-cache "$ref"
    case $? in
      0) echo "image-rescan: clean" ;;
      3) echo "image-rescan: findings (trivy image)"; exit 1 ;;
      *) echo "image-rescan: scan failed (trivy could not run)"; exit 2 ;;
    esac

# G11 (10): each tool-level gate that has a canary is run on a bad and a good input in a scratch
# directory, and the bad one must fail naming the expected rule. The bad inputs are made here, from
# parts, so no secret-shaped string sits in the repository. ERGON_KEEP=1 keeps the scratch directory.
gates-selftest:
    #!/usr/bin/env bash
    set -uo pipefail
    fail=0
    t="$(mktemp -d)"; trap '[ -n "$(printenv ERGON_KEEP)" ] || rm -rf "$t"' EXIT
    # scan <canary> <rule id> <bad|good> <dir>: betterleaks over a directory.
    scan() {
      local name="$1" rule="$2" want="$3" dir="$4" rep="$t/$1.$3.json"
      {{scanners}} betterleaks dir --config .gitleaks.toml --no-banner --no-color --redact --exit-code 3 --report-format json --report-path "$rep" "$dir" >/dev/null 2>&1
      local rc=$?
      if [ "$want" = good ]; then
        if [ "$rc" -eq 0 ]; then echo "ok    $name: the good input passes"; else echo "FAIL  $name: the good input did not pass (exit $rc)"; fail=1; fi
      elif [ "$rc" -ne 3 ]; then echo "FAIL  $name: the bad input gave exit $rc, want 3 (findings)"; fail=1
      elif jq -e --arg r "$rule" 'any(.[]; .RuleID == $r)' "$rep" >/dev/null 2>&1; then echo "ok    $name: the bad input fails with $rule"
      else echo "FAIL  $name: the bad input failed without rule $rule"; fail=1; fi
    }
    mkdir -p "$t/e3-bad" "$t/e3-good" "$t/ip-bad" "$t/ip-good" "$t/host-bad" "$t/host-good"
    { printf -- '-----BEGIN %s-----\n' "PRIVATE KEY"; head -c 180 /dev/urandom | base64; printf -- '-----END %s-----\n' "PRIVATE KEY"; } > "$t/e3-bad/key.pem"
    printf 'key_file = %s\n' "set-in-the-environment" > "$t/e3-good/config.txt"
    printf 'server: %s.%s.%s.%s\n' 192 168 7 21 > "$t/ip-bad/notes.md"
    printf 'server: %s\n' "the address is read from the environment" > "$t/ip-good/notes.md"
    printf 'host: nas-%s.%s\n' box lan > "$t/host-bad/notes.md"
    printf 'host: %s\n' "ergon.example.com" > "$t/host-good/notes.md"
    scan E3-secret private-key bad "$t/e3-bad";            scan E3-secret private-key good "$t/e3-good"
    scan D19-private d19-private-ip bad "$t/ip-bad";           scan D19-private d19-private-ip good "$t/ip-good"
    scan D19-private-host d19-private-host bad "$t/host-bad";  scan D19-private-host d19-private-host good "$t/host-good"
    # SC-floor, tool level: a result under the floor fails naming the check; one at the floor passes.
    jq '{checks: [.floor | to_entries[] | {name: .key, score: .value}]}' .github/scorecard-floor.json > "$t/sc-good.json"
    jq '.checks |= map(if .name == "Security-Policy" then .score = 0 else . end)' "$t/sc-good.json" > "$t/sc-bad.json"
    if just scorecard-floor "$t/sc-good.json" >/dev/null 2>&1; then echo "ok    SC-floor: a result at the floor passes"; else echo "FAIL  SC-floor: a result at the floor did not pass"; fail=1; fi
    out="$(just scorecard-floor "$t/sc-bad.json" 2>&1)"; rc=$?
    if [ "$rc" -eq 1 ] && grep -q '^Security-Policy: 0 is under the floor' <<<"$out"; then echo "ok    SC-floor: Security-Policy under its floor fails, naming it"; else echo "FAIL  SC-floor: the bad result gave exit $rc: $out"; fail=1; fi
    echo '{}' > "$t/sc-empty.json"
    just scorecard-floor "$t/sc-empty.json" >/dev/null 2>&1; rc=$?
    if [ "$rc" -eq 2 ]; then echo "ok    SC-floor: an empty result is 'scan failed' (exit 2)"; else echo "FAIL  SC-floor: an empty result gave exit $rc, want 2"; fail=1; fi
    echo '{"checks": [1]}' > "$t/sc-odd.json"
    just scorecard-floor "$t/sc-odd.json" >/dev/null 2>&1; rc=$?
    if [ "$rc" -eq 2 ]; then echo "ok    SC-floor: a result jq cannot read is 'scan failed' (exit 2)"; else echo "FAIL  SC-floor: an unreadable result gave exit $rc, want 2"; fail=1; fi
    # D3: each rule of .dependency-cruiser.cjs refuses its bad input by name, the good input passes,
    # and a run that reads no source file is "scan failed", not a pass (decision PW-2a).
    d3() {
      local rule="$1" dir="testdata/canaries/D3/$2" out rc
      out="$(just d3 "$dir" 2>&1)"; rc=$?
      if [ "$rc" -eq 1 ] && grep -q "error $rule:" <<<"$out"; then echo "ok    D3: the bad input fails with $rule"; else echo "FAIL  D3: $dir gave exit $rc, want 1 naming $rule: $out"; fail=1; fi
    }
    d3 D3-page-imports-page bad-page-imports-page
    d3 D3-imports-from-pages bad-imports-from-pages
    d3 D3-no-cycles bad-cycle
    out="$(just d3 testdata/canaries/D3/good 2>&1)"; rc=$?
    if [ "$rc" -eq 0 ]; then echo "ok    D3: the good input passes"; else echo "FAIL  D3: the good input gave exit $rc: $out"; fail=1; fi
    mkdir -p "$t/d3-empty/resources/js/pages"; printf 'export const page = 1;\n' > "$t/d3-empty/resources/js/pages/Home.vue"
    out="$(just d3 "$t/d3-empty" 2>&1)"; rc=$?
    if [ "$rc" -eq 2 ] && grep -q 'scan failed (0 modules cruised' <<<"$out"; then echo "ok    D3: a run that cruises 0 modules is 'scan failed' (exit 2)"; else echo "FAIL  D3: 0 modules gave exit $rc, want 2: $out"; fail=1; fi
    # G10 floor guard (PW-7a): a lowered or removed floor fails naming the check; equal or raised passes.
    # The check and its value are read from the committed file, so raising or lowering a floor there
    # does not break these cases: the first check whose floor is above 0.
    k="$(jq -r '[.floor | to_entries[] | select(.value > 0)][0].key' .github/scorecard-floor.json)"
    v="$(jq -r --arg k "$k" '.floor[$k]' .github/scorecard-floor.json)"
    jq --arg k "$k" '.floor[$k] += 1' .github/scorecard-floor.json > "$t/fg-up.json"
    jq --arg k "$k" '.floor[$k] -= 1' .github/scorecard-floor.json > "$t/fg-down.json"
    jq --arg k "$k" 'del(.floor[$k])' .github/scorecard-floor.json > "$t/fg-gone.json"
    fg() {
      local name="$1" want="$2" file="$3" out rc
      out="$(bash tools/floorguard/floorguard.sh "$file" .github/scorecard-floor.json 2>&1)"; rc=$?
      if [ "$want" = pass ]; then
        if [ "$rc" -eq 0 ]; then echo "ok    G10-floor: $name passes"; else echo "FAIL  G10-floor: $name gave exit $rc: $out"; fail=1; fi
      elif [ "$rc" -eq 1 ] && grep -qF "$k: $want" <<<"$out"; then echo "ok    G10-floor: $name fails, naming $k"
      else echo "FAIL  G10-floor: $name gave exit $rc, want 1 naming $k: $out"; fail=1; fi
    }
    fg "an unchanged floor" pass .github/scorecard-floor.json
    fg "a raised floor" pass "$t/fg-up.json"
    fg "a lowered floor" "lowered from $v to $((v - 1))" "$t/fg-down.json"
    fg "a removed check" "removed (was $v)" "$t/fg-gone.json"
    # Waiver: a lowered floor passes only with an added decisions row naming the check.
    printf '+| FL-9 | 2026-12-15 | owner | **%s lowered** | x |\n' "$k" > "$t/fg-rows.txt"
    printf '+| FL-9 | 2026-12-15 | owner | **other check lowered** | x |\n' > "$t/fg-rows-other.txt"
    out="$(FLOORGUARD_ADDED_DECISIONS="$t/fg-rows.txt" bash tools/floorguard/floorguard.sh "$t/fg-down.json" .github/scorecard-floor.json 2>&1)"; rc=$?
    if [ "$rc" -eq 0 ]; then echo "ok    G10-floor: a lowered floor with a decisions row naming it is waived"; else echo "FAIL  G10-floor: waiver gave exit $rc: $out"; fail=1; fi
    out="$(FLOORGUARD_ADDED_DECISIONS="$t/fg-rows-other.txt" bash tools/floorguard/floorguard.sh "$t/fg-down.json" .github/scorecard-floor.json 2>&1)"; rc=$?
    if [ "$rc" -eq 1 ]; then echo "ok    G10-floor: a decisions row naming another check does not waive"; else echo "FAIL  G10-floor: wrong-row waiver gave exit $rc: $out"; fail=1; fi
    out="$(FLOORGUARD_ADDED_DECISIONS="$t/fg-rows.txt" bash tools/floorguard/floorguard.sh "$t/fg-gone.json" .github/scorecard-floor.json 2>&1)"; rc=$?
    if [ "$rc" -eq 1 ]; then echo "ok    G10-floor: a removed check is never waived"; else echo "FAIL  G10-floor: removal waived, exit $rc"; fail=1; fi
    echo '{"floor": "none"}' > "$t/fg-bad.json"
    bash tools/floorguard/floorguard.sh "$t/fg-bad.json" .github/scorecard-floor.json >/dev/null 2>&1; rc=$?
    if [ "$rc" -eq 2 ]; then echo "ok    G10-floor: an unreadable floor file is 'scan failed' (exit 2)"; else echo "FAIL  G10-floor: an unreadable floor file gave exit $rc, want 2"; fail=1; fi
    if [ "$fail" -eq 0 ]; then echo "gates-selftest: every canary behaved"; else echo "gates-selftest: a gate did not behave as its canary says"; fi
    exit $fail

# DOD-P-5: a bad and a good input for every gated control that had not been seen to refuse
# (A6, B1, B3 TS, B8, C6, D6, E7, E8, E9, F6, G8, G9, H1, H2, H7, T1, T6, T7, build-repro, deploy-test).
# Needs docker, node_modules (pnpm install) and the image tools (just image-tools).
gates-selftest-controls:
    bash tools/selftest/controls.sh

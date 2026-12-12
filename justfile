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
check: fmt-check vet test tidy-check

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

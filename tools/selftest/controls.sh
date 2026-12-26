#!/usr/bin/env bash
# Control canaries (task 20261212-102, DOD-P-5): every gated control that had never been seen to
# refuse anything gets a bad input that must fail naming what it caught, and a good input that must
# pass. Run by "just gates-selftest-controls" (scheduled.yml, job gates-selftest) beside the
# betterleaks, Scorecard and D3 cases of "just gates-selftest". Each case runs the gate's own recipe
# where the recipe takes an input, else the gate's tool with the repository's config and flags.
# Inputs are made in a scratch directory. ERGON_KEEP=1 keeps it.
#
# Needs: go, just, jq, docker, python3, pnpm with node_modules installed, and .tools/image
# (just image-tools). CodeQL (E1, E2) cannot run here: its canary is a pull request (evidence.md).
set -uo pipefail

here="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$here" || exit 2
fail=0
t="$(mktemp -d)"
# The Go module cache is read-only; make it writable so the scratch directory can be removed.
trap '[ -n "$(printenv ERGON_KEEP)" ] || { chmod -R u+w "$t"; rm -rf "$t"; }' EXIT
log="$t/out"

# expect <case> <bad|good|none> <want exit> <pattern or ""> -- <command...>: run the command, then
# check its exit status and that its output matches the pattern (for a bad input: what it caught).
expect() {
  local name="$1" kind="$2" want="$3" pat="$4"
  shift 5
  "$@" >"$log" 2>&1
  local rc=$?
  if [ "$rc" -ne "$want" ]; then
    echo "FAIL  $name: the $kind input gave exit $rc, want $want"
    tail -15 "$log" | sed 's/^/      /'
    fail=1
  elif [ -n "$pat" ] && ! grep -q -E -- "$pat" "$log"; then
    echo "FAIL  $name: the $kind input gave exit $rc but its output does not match /$pat/"
    tail -15 "$log" | sed 's/^/      /'
    fail=1
  elif [ "$kind" = good ]; then
    echo "ok    $name: the good input passes"
  else
    echo "ok    $name: the $kind input fails with exit $rc ($(grep -m1 -o -E -- "$pat" "$log" | head -1))"
  fi
}

# gomod <dir>: a scratch Go module at the repository's go version.
gover="$(sed -n 's/^go //p' go.mod)"
gomod() {
  mkdir -p "$1"
  printf 'module canary\n\ngo %s\n' "$gover" >"$1/go.mod"
}
in_dir() {
  local d="$1"; shift
  (cd "$d" && "$@")
}

# --- A6: hadolint with every rule on (just image-lint <Dockerfile>), actionlint on workflows ---
alpine_old="alpine@sha256:451eee8bedcb2f029756dc3e9d73bab0e7943c1ac55cff3a4861c52a0fdd3e98" # 3.10, 2019
mkdir -p "$t/a6"
printf 'FROM %s\nRUN apk add --no-cache curl\nUSER 65532\n' "$alpine_old" >"$t/a6/Dockerfile"
expect A6-hadolint bad 1 'DL3018' -- just image-lint "$t/a6/Dockerfile"
expect A6-hadolint good 0 '' -- just image-lint Dockerfile
mkdir -p "$t/a6wf/.github/workflows"
printf 'name: canary\non: push\npermissions: {}\njobs:\n  build:\n    steps:\n      - run: echo hi\n' >"$t/a6wf/.github/workflows/bad.yml"
expect A6-actionlint bad 1 '"runs-on" section is missing' -- go tool actionlint "$t/a6wf/.github/workflows/bad.yml"
expect A6-actionlint good 0 '' -- go tool actionlint

# --- B1, B3, H2, T1 for the front end: vp lint with vite.config.ts (oxlint, type-aware, type check,
# denyWarnings). Files sit in a scratch directory that sees the repository's node_modules. ---
mkdir -p "$t/ts"
ln -s "$here/node_modules" "$t/ts/node_modules"
printf "export const x: number = 'text';\n" >"$t/ts/b1.ts"
printf 'export function f(): number {\n    debugger;\n    return 1;\n}\n' >"$t/ts/h2.ts"
printf "import { expect, it } from 'vite-plus/test';\n\nit.only('runs alone', () => {\n    expect(1).toBe(1);\n});\n" >"$t/ts/t1.test.ts"
printf "import { expect, it } from 'vite-plus/test';\n\nit('runs', () => {\n    expect(1).toBe(1);\n});\n" >"$t/ts/good.test.ts"
printf 'export function f(): number {\n    return 1;\n}\n' >"$t/ts/good.ts"
expect B1-ts bad 1 'TS2322' -- pnpm exec vp lint "$t/ts/b1.ts"
# A warning (no-debugger is a warning by default) fails the run: denyWarnings (H2). Under CI oxlint
# prints GitHub annotations, so only the message is matched.
# shellcheck disable=SC2016 # a backtick in a pattern, not a command substitution
expect B3-H2-ts bad 1 '`debugger` statement is not allowed' -- pnpm exec vp lint "$t/ts/h2.ts"
expect T1-ts bad 1 'vitest\(no-focused-tests\)' -- pnpm exec vp lint "$t/ts/t1.test.ts"
expect B1-B3-T1-ts good 0 '' -- pnpm exec vp lint "$t/ts/good.ts" "$t/ts/good.test.ts"

# --- B1 Go: go vet ---
gomod "$t/b1-bad"
printf 'package canary\n\nimport "fmt"\n\nfunc F() { fmt.Printf("%%d\\n", "text") }\n' >"$t/b1-bad/f.go"
gomod "$t/b1-good"
printf 'package canary\n\nimport "fmt"\n\nfunc F() { fmt.Printf("%%d\\n", 1) }\n' >"$t/b1-good/f.go"
expect B1-go bad 1 'Printf format %d has arg' -- in_dir "$t/b1-bad" go vet ./...
expect B1-go good 0 '' -- in_dir "$t/b1-good" go vet ./...

# --- B8 Go: the race detector, with just test's flags ---
gomod "$t/b8-bad"
printf 'package canary\n\nimport "testing"\n\nfunc TestCount(t *testing.T) {\n\tn := 0\n\tdone := make(chan bool)\n\tgo func() { n++; done <- true }()\n\tn++\n\t<-done\n\tif n == 0 {\n\t\tt.Fatal("no count")\n\t}\n}\n' >"$t/b8-bad/c_test.go"
gomod "$t/b8-good"
printf 'package canary\n\nimport "testing"\n\nfunc TestCount(t *testing.T) {\n\tn := 0\n\tdone := make(chan bool)\n\tgo func() { n++; done <- true }()\n\t<-done\n\tn++\n\tif n == 0 {\n\t\tt.Fatal("no count")\n\t}\n}\n' >"$t/b8-good/c_test.go"
expect B8-race bad 1 'WARNING: DATA RACE' -- in_dir "$t/b8-bad" go test -race -shuffle=on -timeout=5m ./...
expect B8-race good 0 '' -- in_dir "$t/b8-good" go test -race -shuffle=on -timeout=5m ./...

# --- T1 (forbidigo: no committed skip), T7 (thelper), G9 (nolintlint), H2 Go (any finding fails):
# golangci-lint with the repository's .golangci.yml over a scratch module ---
lint="$(go tool -modfile=tools/lint/go.mod -n golangci-lint)"
# shellcheck disable=SC2329 # run by name through expect, not called
golangci() { (cd "$1" && "$lint" run --config "$here/.golangci.yml" ./...); }
gomod "$t/t1-bad"
printf 'package canary\n\nimport "testing"\n\nfunc TestLater(t *testing.T) {\n\tt.Skip("later")\n}\n' >"$t/t1-bad/s_test.go"
gomod "$t/t7-bad"
printf 'package canary\n\nimport "testing"\n\nfunc check(n int, t *testing.T) {\n\tt.Helper()\n\tif n != 1 {\n\t\tt.Fatal(n)\n\t}\n}\n\nfunc TestOne(t *testing.T) { check(1, t) }\n' >"$t/t7-bad/h_test.go"
gomod "$t/g9-bad"
printf 'package canary\n\nimport "testing"\n\nfunc TestLater(t *testing.T) {\n\tt.Skip("later") //nolint:forbidigo\n}\n' >"$t/g9-bad/s_test.go"
gomod "$t/g9-any"
printf 'package canary\n\nimport "testing"\n\nfunc TestLater(t *testing.T) {\n\tt.Skip("later") //nolint // kept on purpose\n}\n' >"$t/g9-any/s_test.go"
gomod "$t/lint-good"
printf 'package canary_test\n\nimport "testing"\n\nfunc check(t *testing.T, n int) {\n\tt.Helper()\n\tif n != 1 {\n\t\tt.Fatal(n)\n\t}\n}\n\nfunc TestOne(t *testing.T) { check(t, 1) }\n\nfunc TestLater(t *testing.T) {\n\tt.Skip("later") //nolint:forbidigo // canary: a suppression that names its linter and says why\n}\n' >"$t/lint-good/h_test.go"
expect T1-go-skip bad 1 'T1 \(03#6\): a committed skip fails' -- golangci "$t/t1-bad"
expect T7-thelper bad 1 '\(thelper\)' -- golangci "$t/t7-bad"
expect G9-no-reason bad 1 'should provide explanation' -- golangci "$t/g9-bad"
expect G9-not-specific bad 1 'should mention specific linter' -- golangci "$t/g9-any"
expect T1-T7-G9-go good 0 '' -- golangci "$t/lint-good"

# --- T6: every package with tests runs goleak (testframe isolation) ---
mkdir -p "$t/t6-bad/pkg" "$t/t6-good/pkg"
printf 'package pkg\n\nimport "testing"\n\nfunc TestA(t *testing.T) {}\n' >"$t/t6-bad/pkg/a_test.go"
printf 'package pkg\n\nimport (\n\t"testing"\n\n\t"go.uber.org/goleak"\n)\n\nfunc TestMain(m *testing.M) { goleak.VerifyTestMain(m) }\n\nfunc TestA(t *testing.T) {}\n' >"$t/t6-good/pkg/a_test.go"
expect T6-isolation bad 1 'T6' -- go run ./tools/testframe isolation -root "$t/t6-bad"
expect T6-isolation good 0 '' -- go run ./tools/testframe isolation -root "$t/t6-good"

# --- C6 and G8: go mod tidy -diff (just tidy-check) ---
gomod "$t/c6-bad"
printf 'package canary\n' >"$t/c6-bad/f.go"
printf '\nrequire github.com/google/uuid v1.6.0\n' >>"$t/c6-bad/go.mod"
gomod "$t/c6-good"
printf 'package canary\n' >"$t/c6-good/f.go"
expect C6-tidy bad 1 '^-require github.com/google/uuid' -- in_dir "$t/c6-bad" go mod tidy -diff
expect C6-tidy good 0 '' -- in_dir "$t/c6-good" go mod tidy -diff

# --- build-repro's go mod verify half (A1 EXT, C6): a module changed in the cache is refused ---
gomod "$t/verify"
printf 'package canary\n\nimport _ "github.com/google/uuid"\n' >"$t/verify/f.go"
printf '\nrequire github.com/google/uuid v1.6.0\n' >>"$t/verify/go.mod"
cache="$t/modcache"
in_dir "$t/verify" env GOMODCACHE="$cache" GOFLAGS=-modcacherw go mod tidy >/dev/null 2>&1
expect A1-mod-verify good 0 'all modules verified' -- in_dir "$t/verify" env GOMODCACHE="$cache" go mod verify
chmod -R u+w "$cache"
echo '// changed' >>"$cache/github.com/google/uuid@v1.6.0/uuid.go"
expect A1-mod-verify bad 1 'has been modified' -- in_dir "$t/verify" env GOMODCACHE="$cache" go mod verify

# --- build-repro's other half (A1): two builds that differ are refused, by the script the recipe calls ---
gomod "$t/repro"
printf 'package main\n\nvar stamp = "none"\n\nfunc main() { println(stamp) }\n' >"$t/repro/main.go"
in_dir "$t/repro" go build -trimpath -buildvcs=false -o one .
in_dir "$t/repro" go build -trimpath -buildvcs=false -o same .
in_dir "$t/repro" go build -trimpath -buildvcs=false -ldflags '-X main.stamp=later' -o other .
expect A1-two-builds bad 1 'two clean builds differ' -- bash tools/buildrepro/same.sh "$t/repro/one" "$t/repro/other"
expect A1-two-builds good 0 'two clean builds are the same' -- bash tools/buildrepro/same.sh "$t/repro/one" "$t/repro/same"
expect A1-no-build bad 1 'No such file' -- bash tools/buildrepro/same.sh "$t/repro/one" "$t/repro/none"

# --- D6 and G8: sqlc diff (just sqlc-check) over a copy of the store's SQL and generated code ---
sqlc="$(go tool -modfile=tools/sqlc/go.mod -n sqlc)"
for k in bad good; do
  mkdir -p "$t/d6-$k"
  cp -R internal/store/postgres/sqlc.yaml internal/store/postgres/schema internal/store/postgres/queries internal/store/postgres/sqlcdb "$t/d6-$k/"
done
gen="$(find "$t/d6-bad/sqlcdb" -name '*.go' | sort | head -1)"
echo '// edited by hand' >>"$gen"
expect D6-sqlc bad 1 'edited by hand' -- "$sqlc" -f "$t/d6-bad/sqlc.yaml" diff
expect D6-sqlc good 0 '' -- "$sqlc" -f "$t/d6-good/sqlc.yaml" diff

# --- E7: trivy config (just image-config-scan <dir>) ---
mkdir -p "$t/e7-bad" "$t/e7-good"
printf 'FROM %s\nCOPY f /f\n' "$alpine_old" >"$t/e7-bad/Dockerfile"
cp Dockerfile "$t/e7-good/Dockerfile"
expect E7-trivy-config bad 1 'DS-?0002' -- just image-config-scan "$t/e7-bad"
expect E7-trivy-config good 0 '' -- just image-config-scan "$t/e7-good"

# --- E8, F6, H7 on images: a tiny image built here (good for E8 and F6), an old Alpine (bad E8) ---
mkdir -p "$t/img"
printf 'canary\n' >"$t/img/f"
printf 'FROM scratch\nCOPY f /f\n' >"$t/img/Dockerfile"
tiny=ergon-canary:tiny
if docker build --quiet --tag "$tiny" "$t/img" >/dev/null 2>&1; then
  expect E8-trivy-image bad 1 'CVE-' -- just --set image_tag "$alpine_old" image-scan
  expect E8-trivy-image good 0 '' -- just --set image_tag "$tiny" image-scan
  expect F6-image-size bad 1 'over the image size budget' -- just --set image_tag "$tiny" --set image_budget_mb 0 image-size
  expect F6-image-size good 0 '' -- just --set image_tag "$tiny" image-size
  # The good H7 input is Ergon's own image: the required image job runs image-test on every PR.
  expect H7-structure bad 1 'FAIL' -- just --set image_tag "$tiny" image-test
  docker image rm "$tiny" >/dev/null 2>&1
else
  echo "FAIL  E8/F6/H7: could not build the scratch image (is docker running?)"
  fail=1
fi

# --- E9: just fuzz <time> <root> over scratch modules ---
fuzzmod() {
  gomod "$1"
  (cd "$1" && git init -q)
  printf 'package canary\n\nimport "testing"\n\nfunc FuzzParse(f *testing.F) {\n\tf.Add("a")\n\tf.Fuzz(func(t *testing.T, s string) {\n\t\tif %s {\n\t\t\tt.Fatalf("parse crashed on %%q", s)\n\t\t}\n\t})\n}\n' "$2" >"$1/f_test.go"
}
fuzzmod "$t/e9-bad" 's != "" && s[0] == 0x21'
fuzzmod "$t/e9-good" 'len(s) < 0'
gomod "$t/e9-none"
printf 'package canary\n' >"$t/e9-none/f.go"
expect E9-fuzz bad 1 'parse crashed on' -- just fuzz 30s "$t/e9-bad"
expect E9-fuzz good 0 '' -- just fuzz 3s "$t/e9-good"
expect E9-fuzz none 2 'no fuzz target found' -- just fuzz 3s "$t/e9-none"

# --- TS2-property-long (E2.3, W2-08): just property-long <checks> <timeout> <root> over scratch modules
# that use rapid at the repository's version. A planted property that breaks must turn the run red
# and keep rapid's fail file (the recipe prints it); a run with no property is exit 2. ---
rapidver="$(awk '$1 == "pgregory.net/rapid" { print $2 }' go.mod)"
propmod() {
  gomod "$1"
  (cd "$1" && git init -q)
  printf '\nrequire pgregory.net/rapid %s\n' "$rapidver" >>"$1/go.mod"
  grep "^pgregory.net/rapid ${rapidver}[ /]" go.sum >"$1/go.sum"
  printf 'package canary\n\nimport (\n\t"testing"\n\n\t"pgregory.net/rapid"\n)\n\nfunc TestPlantedProperty(t *testing.T) {\n\trapid.Check(t, func(rt *rapid.T) {\n\t\tif n := rapid.IntRange(0, 1000).Draw(rt, "n"); %s {\n\t\t\trt.Fatalf("planted property broken by %%d", n)\n\t\t}\n\t})\n}\n' "$2" >"$1/p_test.go"
}
propmod "$t/ts2-bad" 'n > 900'
propmod "$t/ts2-good" 'n < 0'
gomod "$t/ts2-none"
printf 'package canary\n\nimport "testing"\n\nfunc TestPlain(t *testing.T) {}\n' >"$t/ts2-none/p_test.go"
expect TS2-property-long bad 1 '^--- testdata/rapid/TestPlantedProperty/' -- just property-long 1000 5m "$t/ts2-bad"
expect TS2-property-long good 0 'passed|ok' -- just property-long 1000 5m "$t/ts2-good"
expect TS2-property-long none 2 'no property found' -- just property-long 1000 5m "$t/ts2-none"

# --- H1: the toolchain pin. A go directive above the toolchain is refused with GOTOOLCHAIN=local (as
# in the Dockerfile). ---
mkdir -p "$t/h1-bad"
printf 'module canary\n\ngo 1.99.0\n' >"$t/h1-bad/go.mod"
printf 'package canary\n' >"$t/h1-bad/f.go"
gomod "$t/h1-good"
printf 'package canary\n' >"$t/h1-good/f.go"
expect H1-go bad 1 'requires go >= 1.99.0' -- in_dir "$t/h1-bad" env GOTOOLCHAIN=local go build ./...
expect H1-go good 0 '' -- in_dir "$t/h1-good" env GOTOOLCHAIN=local go build ./...
# H1 Node half (CO-c): pnpm 12 reads engineStrict from pnpm-workspace.yaml (not engine-strict from
# .npmrc). A scratch project with the repository's setting, pnpm pin and an engines range that excludes
# the running Node must be refused by name; the same project with a range that admits it installs.
pnpm_pin="$(sed -n 's/^ *"packageManager": "\(.*\)",$/\1/p' package.json)"
for k in bad good; do
  mkdir -p "$t/h1-node-$k"
  range=">=99"
  [ "$k" = good ] && range=">=1"
  printf '{"name":"canary","private":true,"packageManager":"%s","engines":{"node":"%s"}}\n' "$pnpm_pin" "$range" >"$t/h1-node-$k/package.json"
  # The repository's overrides name packages the scratch project does not have; keep only the setting.
  printf 'engineStrict: true\n' >"$t/h1-node-$k/pnpm-workspace.yaml"
done
expect H1-node bad 1 'ERR_PNPM_UNSUPPORTED_ENGINE.*\{"node":">=99"\}|Unsupported engine' -- in_dir "$t/h1-node-bad" pnpm install
expect H1-node good 0 '' -- in_dir "$t/h1-node-good" pnpm install
grep -q '^engineStrict: true$' pnpm-workspace.yaml || {
  echo "FAIL  H1-node: pnpm-workspace.yaml no longer sets engineStrict: true"
  fail=1
}

# --- deploy-test: just deploy-test <dir> over a copy of deploy/ with the pre-release refusal removed ---
for k in bad good; do
  mkdir -p "$t/deploy-$k"
  cp deploy/*.py deploy/*.sh "$t/deploy-$k/"
done
sed 's/if release.get("draft") or release.get("prerelease"):/if release.get("draft"):/' deploy/ergon_deploy.py >"$t/deploy-bad/ergon_deploy.py"
if cmp -s deploy/ergon_deploy.py "$t/deploy-bad/ergon_deploy.py"; then
  echo "FAIL  deploy-test: the canary edit no longer applies to deploy/ergon_deploy.py; update this case"
  fail=1
else
  expect deploy-test bad 1 'FAILED \(' -- just deploy-test "$t/deploy-bad"
fi
expect deploy-test good 0 '' -- just deploy-test "$t/deploy-good"
printf 'if then\n' >>"$t/deploy-bad/verify.sh"
expect deploy-test-sh bad 2 '[Ss]yntax error' -- sh -n "$t/deploy-bad/verify.sh"

# --- Scan failed is not findings (09#10): a scanner that could not run gives exit 2 and says so,
# never exit 1 (findings) and never 0. Each tool is made unable to run, the rest run for real. ---
shim="bash $here/tools/selftest/scanfail-shim.sh"
sc="go tool -modfile=tools/scanners/go.mod"
expect SF-betterleaks bad 2 'secrets: scan failed \(betterleaks could not run\)' -- just --set scanners "$shim betterleaks $sc" secrets
expect SF-govulncheck bad 2 'vulns: scan failed \(govulncheck could not run\)' -- just --set scanners "$shim govulncheck $sc" vulns
expect SF-osv-scanner bad 2 'vulns: scan failed \(osv-scanner could not run\)' -- just --set scanners "$shim osv-scanner $sc" vulns
expect SF-trivy-config bad 2 'image-config: scan failed \(trivy could not run\)' -- just image-config-scan "$t/no-such-directory"
expect SF-trivy-image bad 2 'image-scan: scan failed \(trivy could not run\)' -- just --set image_tag "localhost:1/ergon-canary/absent:none" image-scan

# --- D-19 over messages and history (decisions PS-c, PS-d): the private list over a pull
# request's title, description and commit messages, and over every commit after the accepted one
# (its message, author and committer, added lines). A made-up list and a scratch repository. ---
ps="$t/ps"
mkdir -p "$ps"
printf 'planted-host.example-private.test\n' >"$ps/list"
noreply="canary <1+canary@users.noreply.github.com>"
psgit() { git -C "$ps/repo" -c user.name=canary -c user.email=1+canary@users.noreply.github.com -c commit.gpgsign=false "$@"; }
# shellcheck disable=SC2329 # run by name through expect, not called
psjust() { ERGON_PRIVATE_LIST="$ps/list" just "$@"; }
psevent() { jq -n --arg b "$1" --arg h "$2" --arg title "$3" --arg body "Signed-off-by: $noreply" \
  '{pull_request: {base: {sha: $b}, head: {sha: $h}, title: $title, body: $body}}' >"$4"; }
git init -q -b main "$ps/repo"
psgit commit -q --allow-empty -m "chore: accepted as it is, planted-host.example-private.test"
accepted="$(psgit rev-parse HEAD)"
psgit commit -q --allow-empty -m "docs: a clean change" -m "Signed-off-by: $noreply"
clean="$(psgit rev-parse HEAD)"
{
  printf 'history-through %s\n' "$accepted"
  grep '^allow ' tools/privatescan/exceptions.txt
} >"$ps/exceptions"
psevent "$accepted" "$clean" "docs: a clean change" "$ps/good.json"
expect D19-private-message good 0 '' -- psjust scan-private-messages "$ps/good.json" "$ps/repo" "$ps/exceptions"
expect D19-private-history good 0 '' -- psjust scan-private-history "$ps/repo" "$ps/exceptions"
psgit commit -q --allow-empty -m "docs: name planted-host.example-private.test"
bad="$(psgit rev-parse HEAD)"
psevent "$clean" "$bad" "docs: a clean title" "$ps/bad-commit.json"
expect D19-private-message bad 1 "commit/$bad:1: private string" -- psjust scan-private-messages "$ps/bad-commit.json" "$ps/repo" "$ps/exceptions"
psevent "$accepted" "$clean" "docs: name planted-host.example-private.test" "$ps/bad-title.json"
expect D19-private-title bad 1 'pull-request/title:1: private string' -- psjust scan-private-messages "$ps/bad-title.json" "$ps/repo" "$ps/exceptions"
echo '{}' >"$ps/no-pr.json"
expect D19-private-message unreadable 2 'scan failed \(the event names no pull request\)' -- psjust scan-private-messages "$ps/no-pr.json" "$ps/repo" "$ps/exceptions"
expect D19-private-history bad 1 "$bad/message:1: private string" -- psjust scan-private-history "$ps/repo" "$ps/exceptions"
psgit reset -q --hard "$clean"
printf 'host: planted-host.example-private.test\n' >"$ps/repo/notes.md"
psgit add notes.md
git -C "$ps/repo" -c user.name=x -c user.email=x@planted-host.example-private.test -c commit.gpgsign=false commit -q -m "docs: add notes"
expect D19-private-identity bad 1 '/identity:1: private string' -- psjust scan-private-history "$ps/repo" "$ps/exceptions"
expect D19-private-added bad 1 '/added:2: private string' -- psjust scan-private-history "$ps/repo" "$ps/exceptions"
printf 'history-through %040d\n' 0 >"$ps/exceptions-gone"
expect D19-private-history unreadable 2 'scan failed \(history-through is not in this history\)' -- psjust scan-private-history "$ps/repo" "$ps/exceptions-gone"
# PS-g: a squash merge carries the account's name next to its noreply address (author line and
# Co-authored-by); that is allowed, and the same name next to another address is still a finding.
printf 'planted person\n' >>"$ps/list"
psgit reset -q --hard "$clean"
git -C "$ps/repo" -c user.name="Planted Person" -c user.email=1+canary@users.noreply.github.com -c commit.gpgsign=false \
  commit -q --allow-empty -m "docs: a squash merge" -m "Co-authored-by: Planted Person <1+canary@users.noreply.github.com>"
expect D19-private-noreply-name good 0 '' -- psjust scan-private-history "$ps/repo" "$ps/exceptions"
git -C "$ps/repo" -c user.name="Planted Person" -c user.email=person@example.test -c commit.gpgsign=false commit -q --allow-empty -m "docs: another"
expect D19-private-noreply-name bad 1 '/identity:1: private string' -- psjust scan-private-history "$ps/repo" "$ps/exceptions"

# The controls wired by task 20261212-108 (09#4 Go linter set, A2-A5, G2, T4).
# shellcheck source=tools/selftest/linters.sh
# shellcheck disable=SC1091 # linters.sh is a script of its own; shell-lint checks it there
. "$here/tools/selftest/linters.sh"

# The ast-grep rules (W2-05: B6, G9, G11).
# shellcheck source=tools/selftest/astgrep.sh
# shellcheck disable=SC1091 # astgrep.sh is a script of its own; shell-lint checks it there
. "$here/tools/selftest/astgrep.sh"

# The diff budget, the threshold guard and the offline link check (W2-04: G5, G10, B7).
# shellcheck source=tools/selftest/budget.sh
# shellcheck disable=SC1091 # budget.sh is a script of its own; shell-lint checks it there
. "$here/tools/selftest/budget.sh"

# The migration file checks (W2-07: F8, G8).
# shellcheck source=tools/selftest/migrations.sh
# shellcheck disable=SC1091 # migrations.sh is a script of its own; shell-lint checks it there
. "$here/tools/selftest/migrations.sh"

# The generated contract (W2-16: G8, D6).
# shellcheck source=tools/selftest/contract.sh
# shellcheck disable=SC1091 # contract.sh is a script of its own; shell-lint checks it there
. "$here/tools/selftest/contract.sh"

# The release-only answer that lets ci.yml's check job skip `just check` (decision RO-a).
# shellcheck source=tools/selftest/releaseonly.sh
# shellcheck disable=SC1091 # releaseonly.sh is a script of its own; shell-lint checks it there
. "$here/tools/selftest/releaseonly.sh"

# The DCO sign-off on every commit and pull request description (W7-08, OSPS LE-01.01).
# shellcheck source=tools/selftest/dco.sh
# shellcheck disable=SC1091 # dco.sh is a script of its own; shell-lint checks it there
. "$here/tools/selftest/dco.sh"

if [ "$fail" -eq 0 ]; then echo "gates-selftest-controls: every canary behaved"; else echo "gates-selftest-controls: a gate did not behave as its canary says"; fi
exit $fail

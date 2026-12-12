# shellcheck shell=bash
# shellcheck disable=SC2154,SC2034,SC2016 # sourced by controls.sh: here, t and fail are its variables
# Canaries for the controls wired by task 20261212-108 (option A of PW-5): the Go linter set of
# 09#4 (B2-B5, B7, B9, C1, C2, C4, C5, D2/D7, D4, E1, E10) and the repository tools (A2-A5, G2, T4).
# Sourced by controls.sh, whose expect, golangci, gomod, in_dir, $t, $here and $fail it uses: each
# gate refuses a bad input by name and passes a good one. Needs python3 (just pytools).
just pytools >/dev/null || {
  echo "FAIL  pytools: could not install tools/pytools"
  fail=1
}
py="$here/.tools/pytools/bin"
lsbin="$(go tool -modfile=tools/hygiene/go.mod -n ls_lint)"
ecbin="$(go tool -modfile=tools/hygiene/go.mod -n editorconfig-checker)"

# goset <dir> <file> <body>: a scratch Go module with one file.
goset() {
  gomod "$1"
  printf '%b' "$3" >"$1/$2"
}

# --- B2, B3, B4, B5, B7, B9, C1, C2, C4, C5, D4, E1, E10: golangci-lint with .golangci.yml ---
goset "$t/b2" f.go '// Package canary is a canary.\npackage canary\n\n// F reads an int.\nfunc F(x any) int { return x.(int) }\n'
expect B2-forcetypeassert bad 1 '\(forcetypeassert\)' -- golangci "$t/b2"
goset "$t/b3" f.go '// Package canary is a canary.\npackage canary\n\nimport "os"\n\n// F removes a file.\nfunc F() { os.Remove("x") }\n'
expect B3-errcheck bad 1 '\(errcheck\)' -- golangci "$t/b3"
goset "$t/b4" f.go '// Package canary is a canary.\npackage canary\n\nvar count = 1\n\n// F reads count.\nfunc F() int { return count }\n'
expect B4-gochecknoglobals bad 1 '\(gochecknoglobals\)' -- golangci "$t/b4"
goset "$t/b5" f.go '// Package canary is a canary.\npackage canary\n\n// Has reports whether s holds x.\nfunc Has(s []string, x string) bool {\n\tfor _, v := range s {\n\t\tif v == x {\n\t\t\treturn true\n\t\t}\n\t}\n\treturn false\n}\n'
expect B5-modernize bad 1 'slicescontains' -- golangci "$t/b5"
goset "$t/b7" f.go '// Package canary is a canary.\npackage canary\n\nfunc F() int { return 1 }\n'
expect B7-exported bad 1 'exported function F should have comment' -- golangci "$t/b7"
goset "$t/b9" f.go '// Package canary is a canary.\npackage canary\n\n// Status is a status.\ntype Status int\n\n// The statuses.\nconst (\n\tOpen Status = iota\n\tDone\n)\n\n// Name names a status.\nfunc Name(s Status) string {\n\tswitch s {\n\tcase Open:\n\t\treturn "open"\n\t}\n\treturn ""\n}\n'
expect B9-exhaustive bad 1 '\(exhaustive\)' -- golangci "$t/b9"
# C1: one function, nested loops and branches far past gocognit 15.
c1='// Package canary is a canary.\npackage canary\n\n// F counts.\nfunc F(a [][]int) int {\n\tn := 0\n\tfor _, r := range a {\n\t\tfor _, v := range r {\n\t\t\tif v > 0 {\n\t\t\t\tif v%2 == 0 {\n\t\t\t\t\tif v > 10 {\n\t\t\t\t\t\tn++\n\t\t\t\t\t} else if v > 5 {\n\t\t\t\t\t\tn += 2\n\t\t\t\t\t}\n\t\t\t\t} else if v > 3 || v < -3 {\n\t\t\t\t\tn--\n\t\t\t\t}\n\t\t\t}\n\t\t}\n\t}\n\treturn n\n}\n'
goset "$t/c1" f.go "$c1"
expect C1-gocognit bad 1 '\(gocognit\)' -- golangci "$t/c1"
# C2: a function of 85 lines, and one with six parameters.
{
  printf '// Package canary is a canary.\npackage canary\n\n// F is long.\nfunc F() int {\n\tn := 0\n'
  for _ in $(seq 85); do printf '\tn++\n'; done
  printf '\treturn n\n}\n\n// G takes six.\nfunc G(a, b, c, d, e, f int) int { return a + b + c + d + e + f }\n'
} >"$t/c2.go"
gomod "$t/c2"
mv "$t/c2.go" "$t/c2/f.go"
expect C2-funlen bad 1 '\(funlen\)' -- golangci "$t/c2"
expect C2-argument-limit bad 1 'argument-limit' -- golangci "$t/c2"
goset "$t/c4" f.go '// Package canary is a canary.\npackage canary\n\n// A names.\nfunc A() []string { return []string{"queued", "queued", "queued"} }\n'
expect C4-goconst bad 1 '\(goconst\)' -- golangci "$t/c4"
goset "$t/c5" f.go '// Package canary is a canary.\npackage canary\n\nfunc unusedHelper() int { return 1 }\n'
expect C5-unused bad 1 '\(unused\)' -- golangci "$t/c5"
goset "$t/d4" f.go '// Package canary is a canary.\npackage canary\n\n// Oops is an error.\ntype Oops struct{}\n\nfunc (Oops) Error() string { return "oops" }\n'
printf 'package canary\n\nimport "testing"\n\nfunc TestOops(t *testing.T) {\n\tif (Oops{}).Error() == "" {\n\t\tt.Fatal("empty")\n\t}\n}\n' >"$t/d4/f_test.go"
expect D4-errname bad 1 '\(errname\)' -- golangci "$t/d4"
expect D4-testpackage bad 1 '\(testpackage\)' -- golangci "$t/d4"
goset "$t/e1" f.go '// Package canary is a canary.\npackage canary\n\nimport "crypto/md5"\n\n// Sum hashes.\nfunc Sum(b []byte) [16]byte { return md5.Sum(b) }\n'
expect E1-gosec bad 1 'G501' -- golangci "$t/e1"
goset "$t/e10" f.go '// Package canary is a canary.\npackage canary\n\nimport "unsafe"\n\n// Size measures.\nfunc Size() uintptr { var x int; return unsafe.Sizeof(x) }\n'
expect E10-unsafe bad 1 'E10 \(09#4\): package unsafe' -- golangci "$t/e10"
goset "$t/lint-all-good" f.go '// Package canary is a canary.\npackage canary\n\nimport "slices"\n\n// Status is a status.\ntype Status int\n\n// The statuses.\nconst (\n\tOpen Status = iota\n\tDone\n)\n\n// Name names a status.\nfunc Name(s Status) string {\n\tswitch s {\n\tcase Open:\n\t\treturn "open"\n\tcase Done:\n\t\treturn "done"\n\t}\n\treturn ""\n}\n\n// Has reports whether s holds x.\nfunc Has(s []string, x string) bool { return slices.Contains(s, x) }\n'
printf 'package canary_test\n\nimport (\n\t"canary"\n\t"testing"\n)\n\nfunc TestName(t *testing.T) {\n\tt.Parallel()\n\tif canary.Name(canary.Done) != "done" {\n\t\tt.Fatal("name")\n\t}\n}\n' >"$t/lint-all-good/f_test.go"
expect B2-B9-C1-C5-D4-E1-E10 good 0 '' -- golangci "$t/lint-all-good"

# --- C5: x/tools deadcode against the allow-list (just deadcode <root>) ---
goset "$t/c5dc-bad" main.go '// Package main is a canary.\npackage main\n\nfunc main() {}\n\n// Orphan is never called.\nfunc Orphan() int { return 1 }\n'
goset "$t/c5dc-good" main.go '// Package main is a canary.\npackage main\n\nfunc main() {}\n'
expect C5-deadcode bad 1 'unreachable func: Orphan' -- just deadcode "$t/c5dc-bad"
expect C5-deadcode good 0 '' -- just deadcode "$t/c5dc-good"

# --- D7, A3 Go: gomoddirectives refuses a local replace in go.mod ---
gomod "$t/d7/x"
sed -i.bak 's/^module canary$/module example.com\/x/' "$t/d7/x/go.mod"
printf '// Package x is a canary.\npackage x\n\n// One is one.\nconst One = 1\n' >"$t/d7/x/x.go"
goset "$t/d7/m" f.go '// Package canary is a canary.\npackage canary\n\nimport "example.com/x"\n\n// One is x.One.\nconst One = x.One\n'
printf '\nrequire example.com/x v0.0.0\n\nreplace example.com/x => ../x\n' >>"$t/d7/m/go.mod"
expect A3-D7-gomoddirectives bad 1 '\(gomoddirectives\)' -- golangci "$t/d7/m"

# --- E10: //go:linkname, and the other tools/hygiene/hygiene.sh checks (A5, G2) ---
mkdir -p "$t/hy"
printf 'package canary\n\nimport _ "unsafe"\n\n//go:linkname now runtime.nanotime\nfunc now() int64\n' >"$t/hy/link.go"
head -c 600000 /dev/zero | tr '\0' 'a' >"$t/hy/big.txt"
printf 'one\n%s ours\ntwo\n' '<<<<<<<' >"$t/hy/merge.md"
printf '\000\001\002binary' >"$t/hy/blob.dat"
{
  printf -- '-----BEGIN %s-----\n' "RSA PRIVATE KEY"
  printf 'MIIB\n'
  printf -- '-----END %s-----\n' "RSA PRIVATE KEY"
} >"$t/hy/key.txt"
printf 'plain text\n' >"$t/hy/good.md"
expect E10-linkname bad 1 'linkname: ' -- bash tools/hygiene/hygiene.sh "$t/hy/link.go"
expect A5-large-file bad 1 'large-file: ' -- bash tools/hygiene/hygiene.sh "$t/hy/big.txt"
expect G2-conflict-marker bad 1 'conflict-marker: ' -- bash tools/hygiene/hygiene.sh "$t/hy/merge.md"
expect A5-binary bad 1 'binary: ' -- bash tools/hygiene/hygiene.sh "$t/hy/blob.dat"
expect A5-private-key bad 1 'private-key: ' -- bash tools/hygiene/hygiene.sh "$t/hy/key.txt"
expect A5-case-conflict bad 1 'case-conflict: ' -- bash tools/hygiene/hygiene.sh README.MD
expect A5-G2-E10-hygiene good 0 '' -- bash tools/hygiene/hygiene.sh "$t/hy/good.md"

# --- A2: editorconfig-checker with the repository's .editorconfig ---
mkdir -p "$t/a2"
cp .editorconfig .editorconfig-checker.json "$t/a2/"
printf 'line with a trailing space \n' >"$t/a2/bad.txt"
printf 'clean line\n' >"$t/a2/good.md"
printf 'package canary\n\nfunc f() {\n    return\n}\n' >"$t/a2/bad.go"
expect A2-trailing-space bad 1 'Trailing whitespace' -- in_dir "$t/a2" "$ecbin" -no-color bad.txt
expect A2-indent-style bad 1 'spaces instead of tabs' -- in_dir "$t/a2" "$ecbin" -no-color bad.go
expect A2-editorconfig good 0 '' -- in_dir "$t/a2" "$ecbin" -no-color good.md

# --- A3: yamllint, check-jsonschema (vendored workflow schema), JSON parse, rumdl ---
mkdir -p "$t/a3"
printf 'name: one\nname: two\n' >"$t/a3/dup.yml"
printf 'name: one\nlist:\n  - a\n' >"$t/a3/good.yml"
expect A3-yamllint bad 1 'key-duplicates' -- "$py/yamllint" --strict -c .yamllint.yaml "$t/a3/dup.yml"
expect A3-yamllint good 0 '' -- "$py/yamllint" --strict -c .yamllint.yaml "$t/a3/good.yml"
printf 'name: canary\non: push\njobs:\n  build:\n    runs-on: ubuntu-24.04\n    stepz: []\n' >"$t/a3/wf.yml"
expect A3-workflow-schema bad 1 'Schema validation errors' -- "$py/check-jsonschema" --builtin-schema vendor.github-workflows "$t/a3/wf.yml"
expect A3-workflow-schema good 0 '' -- "$py/check-jsonschema" --builtin-schema vendor.github-workflows .github/workflows/ci.yml
printf '{"a": 1,}\n' >"$t/a3/bad.json"
expect A3-json bad 5 'parse error' -- jq empty "$t/a3/bad.json"
printf '# Title\n\n| a | b |\n|---|---|\n| 1 | 2 | 3 |\n' >"$t/a3/bad.md"
printf '# Title\n\n| a | b |\n|---|---|\n| 1 | 2 |\n' >"$t/a3/good.md"
expect A3-rumdl bad 1 'MD056' -- "$py/rumdl" check --no-cache --config .rumdl.toml "$t/a3/bad.md"
expect A3-rumdl good 0 '' -- "$py/rumdl" check --no-cache --config .rumdl.toml "$t/a3/good.md"

printf 'openapi: 3.1.0\ninfo:\n  title: Canary\n  version: 1.0.0\n  license:\n    name: MIT\npaths:\n  /x:\n    get:\n      operationId: getX\n      summary: X\n      responses:\n        "200":\n          description: ok\n          content:\n            application/json:\n              schema:\n                $ref: "#/components/schemas/Missing"\n' >"$t/a3/bad.yaml"
expect A3-redocly bad 1 'no-unresolved-refs' -- pnpm exec redocly lint --config redocly.yaml "$t/a3/bad.yaml"
expect A3-redocly good 0 '' -- pnpm exec redocly lint --config redocly.yaml docs/openapi.yaml

# --- A4: typos with typos.toml ---
mkdir -p "$t/a4"
printf '%s%s gate refuses this.\n' 'Te' 'h' >"$t/a4/bad.md"
printf 'The gate passes this.\n' >"$t/a4/good.md"
expect A4-typos bad 2 '.T[e]h. should be' -- "$py/typos" --config typos.toml "$t/a4/bad.md"
expect A4-typos good 0 '' -- "$py/typos" --config typos.toml "$t/a4/good.md"

# --- A5: ls-lint with .ls-lint.yml ---
mkdir -p "$t/a5-bad/web" "$t/a5-good/web"
cp .ls-lint.yml "$t/a5-bad/"
cp .ls-lint.yml "$t/a5-good/"
printf 'package canary\n' >"$t/a5-bad/ProbeStore.go"
printf 'x\n' >"$t/a5-bad/web/My_Page.ts"
printf 'package canary\n' >"$t/a5-good/probe_store.go"
printf 'x\n' >"$t/a5-good/web/my-page.ts"
expect A5-ls-lint bad 1 'ProbeStore.go failed' -- in_dir "$t/a5-bad" "$lsbin"
expect A5-ls-lint good 0 '' -- in_dir "$t/a5-good" "$lsbin"

# --- T4: a property test with rapid finds a counterexample and fails ---
goset "$t/t4" f.go '// Package canary is a canary.\npackage canary\n\n// Abs forgot to negate, so every negative input breaks the property.\nfunc Abs(n int8) int8 { return n }\n'
printf 'package canary\n\nimport (\n\t"testing"\n\n\t"pgregory.net/rapid"\n)\n\nfunc TestAbsIsNeverNegative(t *testing.T) {\n\trapid.Check(t, func(rt *rapid.T) {\n\t\tif n := rapid.Int8().Draw(rt, "n"); Abs(n) < 0 {\n\t\t\trt.Fatalf("Abs(%%d) = %%d", n, Abs(n))\n\t\t}\n\t})\n}\n' >"$t/t4/f_test.go"
printf '\nrequire pgregory.net/rapid %s\n' "$(go list -m -f '{{.Version}}' pgregory.net/rapid)" >>"$t/t4/go.mod"
grep 'pgregory.net/rapid' go.sum >"$t/t4/go.sum"
expect T4-rapid bad 1 'Abs\(-[0-9]+\) = -[0-9]+' -- in_dir "$t/t4" go test ./...
expect T4-rapid good 0 '' -- go test -run 'TestTextRoundTripsAnyArray|TestTextRefusesANulByteAnywhere' ./internal/store/postgres/pgarray/

# --- A1: gofumpt and goimports through `golangci-lint fmt --diff` (just fmt-check) ---
# The formatters come from the repository's .golangci.yml; the diff shows what each one would change:
# gofumpt drops the blank line that opens a function body, goimports sets the module's own imports
# in a group of their own (local-prefixes).
fmtchk() { (cd "$1" && "$lint" fmt --config "$here/.golangci.yml" --diff ./...); }
gomod "$t/a1-gofumpt"
printf 'package canary\n\nfunc F() int {\n\n\treturn 1\n}\n' >"$t/a1-gofumpt/f.go"
expect A1-gofumpt bad 1 '^-$' -- fmtchk "$t/a1-gofumpt"
gomod "$t/a1-goimports"
printf 'package canary\n\nimport (\n\t"fmt"\n\t"github.com/zbmowrey/ergon/x"\n)\n\n// F uses both.\nfunc F() { fmt.Println(x.A) }\n' >"$t/a1-goimports/f.go"
expect A1-goimports bad 1 '^\+$' -- fmtchk "$t/a1-goimports"
gomod "$t/a1-good"
printf 'package canary\n\nimport (\n\t"fmt"\n\n\t"github.com/zbmowrey/ergon/x"\n)\n\n// F uses both.\nfunc F() int {\n\tfmt.Println(x.A)\n\treturn 1\n}\n' >"$t/a1-good/f.go"
expect A1-gofumpt-goimports good 0 '' -- fmtchk "$t/a1-good"
for f in gofumpt goimports; do
  grep -q -E "^    - $f\$" .golangci.yml || {
    echo "FAIL  A1-$f: .golangci.yml does not enable the formatter"
    fail=1
  }
done

# --- A6: shfmt (indent from .editorconfig) and shellcheck over shell scripts ---
shfmtbin="$(go tool -modfile=tools/hygiene/go.mod -n shfmt)"
mkdir -p "$t/a6sh"
cp .editorconfig "$t/a6sh/"
printf '#!/usr/bin/env bash\nif true; then\necho hi\nfi\n' >"$t/a6sh/fmt-bad.sh"
printf '#!/usr/bin/env bash\nif true; then\n  echo hi\nfi\n' >"$t/a6sh/good.sh"
printf '#!/usr/bin/env bash\nf=$1\nrm -r $f\n' >"$t/a6sh/lint-bad.sh"
expect A6-shfmt bad 1 '^\+  echo hi' -- in_dir "$t/a6sh" "$shfmtbin" -d fmt-bad.sh
expect A6-shfmt good 0 '' -- in_dir "$t/a6sh" "$shfmtbin" -d good.sh
expect A6-shellcheck bad 1 'SC2086' -- "$py/shellcheck" "$t/a6sh/lint-bad.sh"
expect A6-shellcheck good 0 '' -- "$py/shellcheck" "$t/a6sh/good.sh"
expect A6-shell-lint good 0 '' -- just shell-lint

# --- A6: sqlc vet with the rules of the store's sqlc.yaml (just sqlc-vet) ---
sqlcbin="$(go tool -modfile=tools/sqlc/go.mod -n sqlc)"
sqlcset() { # <dir> <query>: a scratch sqlc project that carries the store's rules block
  mkdir -p "$1/q" "$1/s"
  printf 'CREATE TABLE t (id int, v text);\n' >"$1/s/s.sql"
  printf '%b' "$2" >"$1/q/q.sql"
  {
    printf 'version: "2"\nsql:\n  - engine: postgresql\n    schema: s\n    queries: q\n    gen:\n      go:\n        package: x\n        out: o\n    rules: [no-ddl-in-queries, update-needs-where, delete-needs-where]\n'
    sed -n '/^rules:/,$p' internal/store/postgres/sqlc.yaml
  } >"$1/sqlc.yaml"
}
sqlcset "$t/sq-ddl" '-- name: A :exec\nDROP TABLE t;\n'
sqlcset "$t/sq-upd" '-- name: B :exec\nUPDATE t SET v = $1;\n'
sqlcset "$t/sq-del" '-- name: C :exec\nDELETE FROM t;\n'
sqlcset "$t/sq-good" '-- name: D :one\nSELECT id, v FROM t WHERE id = $1;\n\n-- name: E :exec\nUPDATE t SET v = $2 WHERE id = $1;\n\n-- name: F :exec\nDELETE FROM t WHERE id = $1;\n'
expect A6-sqlc-vet-ddl bad 1 'no-ddl-in-queries' -- in_dir "$t/sq-ddl" "$sqlcbin" vet
expect A6-sqlc-vet-update bad 1 'update-needs-where' -- in_dir "$t/sq-upd" "$sqlcbin" vet
expect A6-sqlc-vet-delete bad 1 'delete-needs-where' -- in_dir "$t/sq-del" "$sqlcbin" vet
expect A6-sqlc-vet good 0 '' -- in_dir "$t/sq-good" "$sqlcbin" vet
expect A6-sqlc-vet-store good 0 '' -- just sqlc-vet

# --- D7: depguard refuses package reflect outside the allow-list of tools/rolemap/roles.json ---
refl='// Package x is a canary.\npackage x\n\nimport "reflect"\n\n// T names a type.\nfunc T(v any) string { return reflect.TypeOf(v).String() }\n'
mkdir -p "$t/d7r/internal/core/x" "$t/d7r-ok/internal/store/storetest"
gomod "$t/d7r"
gomod "$t/d7r-ok"
printf '%b' "$refl" >"$t/d7r/internal/core/x/f.go"
printf '%b' "$refl" >"$t/d7r-ok/internal/store/storetest/f.go"
mkdir -p "$t/d7r-ok/internal/core/y"
printf 'package y_test\n\nimport (\n\t"reflect"\n\t"testing"\n)\n\nfunc TestT(t *testing.T) {\n\tt.Parallel()\n\tif reflect.TypeFor[int]().String() != "int" {\n\t\tt.Fatal("type")\n\t}\n}\n' >"$t/d7r-ok/internal/core/y/y_test.go"
expect D7-reflect bad 1 "reflect-allow-list" -- golangci "$t/d7r"
expect D7-reflect good 0 '' -- golangci "$t/d7r-ok"

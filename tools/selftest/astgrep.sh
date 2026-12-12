# shellcheck shell=bash
# shellcheck disable=SC2154,SC2034,SC2016 # sourced by controls.sh: here, t and fail are its variables; the bodies are literal source
# Canaries for the ast-grep rules of tools/astgrep (W2-05; 09#4 B6, G9, G11). Sourced by
# controls.sh, whose expect, $t, $here and $fail it uses. Each rule refuses its bad input by id in a
# scratch tree (just astgrep <root>) and a tree of good inputs passes. Then each rule's test must
# fail once the rule stops catching its bad example: a copy of tools/astgrep with that one rule
# emptied. The rule ids are read from the committed rules, so a new rule is covered by the second
# half without a change here.
just astgrep-tools >/dev/null || {
  echo "FAIL  astgrep: could not install tools/astgrep"
  fail=1
}
ag="$t/astgrep"
# agfile <case> <path> <body>: one file in the scratch tree of a case.
agfile() {
  mkdir -p "$(dirname "$ag/$1/$2")"
  printf '%b' "$3" >"$ag/$1/$2"
}
agfile clock internal/core/ops/stamp.go 'package ops\n\nimport "time"\n\nfunc stamp() time.Time { return time.Now() }\n'
agfile dbclock internal/store/postgres/q.go 'package postgres\n\nconst renew = `update leases set expires_at = now() + interval '"'"'1 minute'"'"'`\n'
agfile caller internal/rest/who.go 'package rest\n\nfunc who(r *http.Request) uuid.UUID {\n\ta, _ := transport.ActorFrom(r.Context())\n\treturn a\n}\n'
agfile nosec tools/x/open.go 'package x\n\nfunc open(p string) { _, _ = os.Open(p) // #nosec G304\n}\n'
agfile exhaustive tools/x/name.go 'package x\n\nfunc name(s int) string {\n\t//exhaustive:ignore\n\tswitch s {\n\tcase 0:\n\t\treturn "open"\n\t}\n\treturn ""\n}\n'
agfile zizmor .github/workflows/w.yml 'on: push\njobs:\n  b:\n    steps:\n      - uses: actions/checkout@v6 # zizmor: ignore[artipacked]\n'
agfile yamllint config.yml 'a: yes # yamllint disable-line rule:truthy\n'
agfile shellcheck run.sh '#!/bin/sh\n# shellcheck disable=SC2086\necho $1\n'
agfile tsignore web/a.ts "// @ts-ignore\nexport const n: number = 'x';\n"
# The bare marker is built from parts, so this file does not trip the guard it tests.
bare="ast-grep-""ignore"
agfile bare internal/core/ops/bare.go "package ops\n\nimport \"time\"\n\nfunc stamp() time.Time { return time.Now() } // $bare\n"
agfile unused internal/core/ops/unused.go 'package ops\n\n// ast-grep-ignore: pl2-clock-port -- nothing below reads the clock\nconst one = 1\n'
expect B6-pl2-clock-port bad 1 'error\[pl2-clock-port\]' -- just astgrep "$ag/clock"
expect B6-pl2-no-db-clock bad 1 'error\[pl2-no-db-clock\]' -- just astgrep "$ag/dbclock"
expect B6-caller-not-from-context bad 1 'error\[caller-not-from-context\]' -- just astgrep "$ag/caller"
expect G9-suppression-reason-go bad 1 'error\[suppression-reason-go\]' -- just astgrep "$ag/nosec"
expect G9-suppression-form-go bad 1 'error\[suppression-form-go\]' -- just astgrep "$ag/exhaustive"
expect G9-suppression-reason-yaml bad 1 'error\[suppression-reason-yaml\]' -- just astgrep "$ag/zizmor"
expect G9-suppression-form-yaml bad 1 'error\[suppression-form-yaml\]' -- just astgrep "$ag/yamllint"
expect G9-suppression-reason-bash bad 1 'error\[suppression-reason-bash\]' -- just astgrep "$ag/shellcheck"
expect G9-suppression-reason-ts bad 1 'error\[suppression-reason-ts\]' -- just astgrep "$ag/tsignore"
expect G9-astgrep-ignore-bare bad 1 'an ast-grep-ignore must name its rules' -- just astgrep "$ag/bare"
expect G9-astgrep-ignore-unused bad 1 'error\[unused-suppression\]' -- just astgrep "$ag/unused"
agfile good internal/core/ops/stamp.go 'package ops\n\nfunc stamp(c Clock) time.Time { return c.Now() }\n'
agfile good internal/transport/deadline.go 'package transport\n\nfunc deadline(l Limit) time.Time {\n\t// ast-grep-ignore: pl2-clock-port -- a read deadline the operating system keeps\n\treturn time.Now().Add(l.Timeout)\n}\n'
agfile good internal/store/postgres/q.go 'package postgres\n\nconst renew = `update leases set expires_at = $1 where id = $2`\n'
agfile good internal/rest/who.go 'package rest\n\nfunc who(r *http.Request) domain.Caller { return transport.Caller(r, domain.SurfaceAPI) }\n'
agfile good tools/x/open.go 'package x\n\nfunc open(p string) { _, _ = os.Open(p) // #nosec G304 -- the path is a fixed test file\n}\n'
agfile good .github/workflows/w.yml 'on: push\njobs:\n  b:\n    steps:\n      - uses: actions/checkout@v6 # zizmor: ignore[artipacked] -- this job pushes with the checkout credentials\n'
agfile good run.sh '#!/bin/sh\n# shellcheck disable=SC2086 # the words must split here\necho $1\n'
agfile good web/a.ts "// @ts-expect-error -- the old type is tested on purpose\nexport const n: number = 'x';\n"
expect B6-G9-astgrep good 0 '' -- just astgrep "$ag/good"
mkdir -p "$ag/empty"
expect B6-G9-astgrep unreadable 2 'scan failed \(0 files read' -- just astgrep "$ag/empty"

# G11: each rule's test fails once the rule no longer catches its bad example.
sg="$here/.tools/astgrep/bin/ast-grep"
for f in tools/astgrep/rules/*.yml; do
  while IFS= read -r id; do
    rm -rf "$ag/mute"
    cp -R tools/astgrep "$ag/mute"
    python3 - "$ag/mute/rules/$(basename "$f")" "$id" <<'PY'
import re, sys
path, rid = sys.argv[1], sys.argv[2]
docs = open(path, encoding="utf-8").read().split("\n---\n")
for i, d in enumerate(docs):
    if re.search(r"^id: " + re.escape(rid) + r"$", d, re.M):
        lang = re.search(r"^language: (\S+)$", d, re.M).group(1)
        docs[i] = f"id: {rid}\nlanguage: {lang}\nseverity: error\nmessage: emptied by the canary\nrule:\n  pattern: canary_matches_nothing\n"
open(path, "w", encoding="utf-8").write("\n---\n".join(docs))
PY
    # ast-grep test exits 4 when a case fails.
    expect "G11-astgrep-test-$id" bad 4 "FAIL $id " -- "$sg" test -c "$ag/mute/sgconfig.yml" --skip-snapshot-tests
  done < <(sed -n 's/^id: //p' "$f")
done
expect G11-astgrep-test good 0 '' -- "$sg" test -c tools/astgrep/sgconfig.yml --skip-snapshot-tests

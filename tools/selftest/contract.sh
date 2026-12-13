# shellcheck shell=bash
# shellcheck disable=SC2154,SC2034 # sourced by controls.sh: t, here and fail are its variables
# Canaries for the generated contract of W2-16 (09#4 G8, D6; T5): in a copy of the tree, a hand
# edit of docs/openapi.yaml fails its regenerate-and-diff test by name (G8-contract), and so does
# a hand edit of the MCP tools/list golden (D6-mcp-golden); the tree itself passes both. The lock
# (W2-17) names a field dropped from the contract, refused with no breaking-change commit and
# passed with one (D6-breaking; W2-19 repeats it against a release). And for TS-6 (W2-17): an
# operation added to REST alone is refused by the list of gaps (PAR-rest-only), and a tool that
# drops an argument REST keeps is refused by the parity table (PAR-diverge).
g8="$t/g8"
mkdir -p "$g8"
g8ref="$(git stash create)"
git archive "${g8ref:-HEAD}" | tar -x -C "$g8"
g8plant() { # g8plant <file> <sed expression>: edit the copy's file by hand, or fail the canary
  sed -i.bak "$2" "$g8/$1"
  if cmp -s "$g8/$1" "$g8/$1.bak"; then
    echo "FAIL  G8: the plant did not apply to $1"
    fail=1
  fi
}
g8rest='^TestTheContractFileIsGenerated$'
g8plant docs/openapi.yaml 's/^  title: Ergon REST API$/  title: Ergon REST API, edited by hand/'
expect G8-contract bad 1 'docs/openapi.yaml is not what the catalogue generates' -- in_dir "$g8" go test -count=1 -run "$g8rest" ./internal/rest
expect G8-contract good 0 '' -- go test -count=1 -run "$g8rest" ./internal/rest
mv "$g8/docs/openapi.yaml.bak" "$g8/docs/openapi.yaml"
g8plant docs/openapi.yaml 's/^        title:$/        headline:/'
printf 'feat(api): rename title\0' >"$t/d6-plain"
printf 'feat(api)!: rename title\0' >"$t/d6-bang"
go build -o "$t/contractlock" ./tools/contractlock
expect D6-breaking bad 1 'D6-breaking: REST .*the field title is gone' -- "$t/contractlock" check -base . -head "$g8" -messages "$t/d6-plain"
expect D6-breaking good 0 'named by the breaking-change commit' -- "$t/contractlock" check -base . -head "$g8" -messages "$t/d6-bang"
mv "$g8/docs/openapi.yaml.bak" "$g8/docs/openapi.yaml"
g8mcp='^TestToolsListIsTheGolden$'
g8plant internal/mcp/testdata/tools_list.golden.jsonl 's/"Read every actor, by handle"/"Read every actor"/'
expect D6-mcp-golden bad 1 'tools/list differs from testdata/tools_list.golden.jsonl' -- in_dir "$g8" go test -count=1 -run "$g8mcp" ./internal/mcp
expect D6-mcp-golden good 0 '' -- go test -count=1 -run "$g8mcp" ./internal/mcp
par='^(TestTS6_TheGapsAre05s|TestS09_AC2_BothSurfacesMakeTheSameChangeEventAndRefusal)$'
g8plant internal/core/ops/catalogue.go 's|^var catalogue = \[\]Entry{|&{Name: "task.pin", Kind: KindWrite, Needs: domain.CapProduce, Surfaces: api, Summary: "Pin a task"},|'
expect PAR-rest-only bad 1 'task.pin is on REST and not MCP, and 05#14 lists no gap' -- in_dir "$g8" go test -count=1 -run "$par" ./internal/harness
mv "$g8/internal/core/ops/catalogue.go.bak" "$g8/internal/core/ops/catalogue.go"
g8plant internal/mcp/task.go 's|json.Unmarshal(b, &in.Reason) != nil|json.Unmarshal(b, new(*string)) != nil|'
expect PAR-diverge bad 1 'accepted task.create: the state differs after the call' -- in_dir "$g8" go test -count=1 -run "$par" ./internal/harness
mv "$g8/internal/mcp/task.go.bak" "$g8/internal/mcp/task.go"
expect PAR good 0 '' -- go test -count=1 -run "$par" ./internal/harness

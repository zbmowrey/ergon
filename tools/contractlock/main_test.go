package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// base is a small contract (testdata/base) with an argument and an answer field of each kind the
// rules look at.
const base = "testdata/base"

// changed is a tree whose files are base's with each old string replaced by the new one after it.
func changed(t *testing.T, oldNew ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, f := range []string{restFile, mcpFile} {
		b, err := os.ReadFile(filepath.Join(base, f)) // #nosec G304 -- a file of the test tree
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.NewReplacer(oldNew...).Replace(string(b))), 0o600); err != nil { // #nosec G703 -- a temporary tree of the test
			t.Fatal(err)
		}
	}
	return root
}

// S-09 criterion 3: a change that breaks the contract without a breaking-change commit fails the
// check; the same change with one passes (a "!" header or a footer), and so does no break.
func TestS09_AC3_ABreakWithoutABreakingChangeCommitFails(t *testing.T) {
	broken := changed(t, "              due: {type: [string, \"null\"]}\n", "")
	for _, c := range []struct {
		head, want string
		msgs       []string
		code       int
	}{
		{base, "no break against the base", []string{"feat(api): a new thing"}, 0},
		{broken, "D6-breaking: REST GET /tasks/{task} (task.get) 200: the field due is gone", []string{"feat(api): drop due", "fix: other"}, 1},
		{broken, "no breaking-change commit since the base", nil, 1},
		{broken, `named by the breaking-change commit "feat(api)!: drop due"`, []string{"fix: other", "feat(api)!: drop due\n\nClients read due no more."}, 0},
		{broken, "breaking: REST POST /tasks (task.create) 201: the field due is gone", []string{"refactor: due\n\nBREAKING CHANGE: due is gone"}, 0},
	} {
		p := filepath.Join(t.TempDir(), "messages")
		if err := os.WriteFile(p, []byte(strings.Join(c.msgs, "\x00")), 0o600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if got := run([]string{"check", "-base", base, "-head", c.head, "-messages", p}, &out); got != c.code || !strings.Contains(out.String(), c.want) {
			t.Errorf("%q: exit %d, want %d; output does not say %q:\n%s", c.msgs, got, c.code, c.want, out.String())
		}
	}
}

// Each rule of 05#16: what breaks.
func TestTheRulesOfABreak(t *testing.T) {
	for _, c := range []struct{ old, new, want string }{
		{`{"name":"actor_me"`, `{"name":"actor_whoami"`, "tool actor_me: the tool is gone"},
		{`"required":["task"]`, `"required":["task","view"]`, "tool task_get input: the argument view is now required"},
		{`,"notes":{"type":["string","null"]}`, "", "tool task_get input: the argument notes is gone"},
		{`"notes":{"type":["string","null"]}`, `"notes":{"type":"string"}`, "input.notes: takes [string], no longer [string null]"},
		{`"enum":["full","summary"]`, `"enum":["full"]`, "input.view: no longer takes summary"},
		{`"maxLength":200`, `"maxLength":100`, "input.task: maxLength lowered to 100"},
		{`"maximum":100`, `"maximum":100,"minimum":1`, "input.limit: minimum raised to 1"},
		{`"required":["id","kind"]`, `"required":["id"]`, "tool task_get output: the field kind may now be absent"},
		{`,"due":{"type":["string","null"]}`, "", "tool task_get output: the field due is gone"},
		{`"id":{"type":"string"}`, `"id":{"type":["string","null"]}`, "output.id: may now be [string null], not only [string]"},
		{`"required":["name"],"properties":{"name":{"type":"string"}}`, `"properties":{"name":{"type":"string"}}`, "output.tags[]: the field name may now be absent"},
		{"    post:", "    put:", "REST POST /tasks (task.create): the operation is gone"},
		{"        - {name: view,", "        - {required: true, name: view,", "(task.get): the argument query view is now required"},
		{"enum: [full, summary]", "enum: [full]", "(task.get).query view: no longer takes summary"},
		{"                notes: {type: [string, \"null\"]}\n", "", "(task.create).body: the argument notes is gone"},
		{"required: [title]", "required: [title, notes]", "(task.create).body: the argument notes is now required"},
		{"\"201\":", "\"202\":", "(task.create): the 201 answer is gone"},
		{"required: [id, kind]", "required: [id]", "(task.get) 200: the field kind may now be absent"},
	} {
		got, err := compare(base, changed(t, c.old, c.new))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(got, "\n"), c.want) {
			t.Errorf("%s -> %s: breaks %q, want one saying %q", c.old, c.new, got, c.want)
		}
	}
}

// What 05#16 says is not breaking: a new tool, optional argument, answer field or answer enum
// value, a wider argument type and a higher limit.
func TestWhatDoesNotBreak(t *testing.T) {
	head := changed(t,
		`"view":{`, `"parent":{"type":"string"},"view":{`,
		`"due":{`, `"flags":{"type":"array"},"due":{`,
		`"enum":["task","epic"]`, `"enum":["task","epic","story"]`,
		`"limit":{"type":"integer","maximum":100}`, `"limit":{"type":"number","maximum":500}`,
		`{"name":"actor_me"`, `{"name":"lane_list","inputSchema":{},"outputSchema":{}}`+"\n"+`{"name":"actor_me"`,
	)
	if got, err := compare(base, head); err != nil || len(got) > 0 {
		t.Errorf("breaks %q, %v; want none", got, err)
	}
}

// The tree's own contract against itself has no break.
func TestTheTreeAgainstItselfHasNoBreak(t *testing.T) {
	if got, err := compare("../..", "../.."); err != nil || len(got) > 0 {
		t.Errorf("breaks %q, %v", got, err)
	}
}

func TestTheCommandNamesEachBreak(t *testing.T) {
	broken := changed(t, `,"due":{"type":["string","null"]}`, "")
	for _, c := range []struct {
		args []string
		want string
		code int
	}{
		{[]string{"check", "-base", base, "-messages", "no-such-file"}, "scan failed", 2},
		{[]string{"check", "-base", base, "-head", changed(t, "openapi: 3.1.0", "openapi: [")}, "scan failed", 2},
		{[]string{"check", "-base", base, "-head", base}, "contract-lock: no break against the base", 0},
		{[]string{"check", "-base", base, "-head", broken}, "D6-breaking: MCP tool task_get output: the field due is gone", 1},
		{nil, "scan failed", 2},
		{[]string{"check"}, "scan failed", 2},
		{[]string{"check", "-base", t.TempDir()}, "scan failed", 2},
		{[]string{"check", "-base", changed(t, "}", "")}, "scan failed", 2},
	} {
		var out bytes.Buffer
		if got := run(c.args, &out); got != c.code || !strings.Contains(out.String(), c.want) {
			t.Errorf("%q: exit %d, want %d; output does not say %q:\n%s", c.args, got, c.code, c.want, out.String())
		}
	}
}

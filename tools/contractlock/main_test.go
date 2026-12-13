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

// changed is a tree whose golden is base's with each old string replaced by the new one after it.
func changed(t *testing.T, oldNew ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(base, mcpFile))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	p := filepath.Join(root, mcpFile)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.NewReplacer(oldNew...).Replace(string(b))), 0o600); err != nil { // #nosec G703 -- a temporary tree of the test
		t.Fatal(err)
	}
	return root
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

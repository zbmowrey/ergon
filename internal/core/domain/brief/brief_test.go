package brief_test

import (
	_ "embed"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain/brief"
)

// The goldens of TS-7 (E3.4). They are written by hand and read back here; no test writes them.
var (
	//go:embed testdata/full.golden
	fullGolden string
	//go:embed testdata/empty.golden
	emptyGolden string
)

// TestBriefGoldens: a task with every contract field set and one with every field empty render
// as 08#6 says (C-07 criteria 1 and 2, P-09 criteria 2 and 3, E3.4).
func TestBriefGoldens(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		in     brief.Input
		golden string
	}{
		{"every field set", brief.Input{Task: fullTask(), Attempt: new(int64(2))}, fullGolden},
		{"every field empty", brief.Input{Task: emptyTask()}, emptyGolden},
	}
	for _, c := range cases {
		if got := brief.Render(c.in); got != c.golden {
			t.Errorf("%s: the render differs from its golden\n--- got\n%s\n--- want\n%s", c.name, got, c.golden)
		}
	}
}

// TestEveryContractFieldIsAlwaysShown: the ten labels in order, each once, "none" for a field
// not set, and nothing after Escalation without content (B-1 to B-3).
func TestEveryContractFieldIsAlwaysShown(t *testing.T) {
	t.Parallel()
	got := brief.Render(brief.Input{Task: emptyTask()})
	want := []string{
		"Owner's words", "Goal", "Scope", "Allowed changes", "Verification", "Prohibited",
		"Data handling", "Known context", "Output", "Escalation",
	}
	var heads []string
	for l := range strings.SplitSeq(got, "\n") {
		if label, ok := strings.CutPrefix(l, "## "); ok {
			heads = append(heads, label)
		}
	}
	if strings.Join(heads, "|") != strings.Join(want, "|") {
		t.Errorf("sections %q, want %q", heads, want)
	}
	if n := strings.Count(got, "\nnone\n"); n != len(want) {
		t.Errorf("%d sections show none, want %d", n, len(want))
	}
}

// TestHeader: the header line's values, "none" for each one not set.
func TestHeader(t *testing.T) {
	t.Parallel()
	task := emptyTask()
	task.Lane, task.Project = new("sonnet"), new("p")
	got := strings.Split(brief.Render(brief.Input{Task: task, Attempt: new(int64(11))}), "\n")[1]
	want := "Attempt 11 · Lane: sonnet · Effort: none · Project: p · Repo: none · Priority: normal · Due: none"
	if got != want {
		t.Errorf("header %q, want %q", got, want)
	}
}

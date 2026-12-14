package brief_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain/brief"
)

// TestGoldensParseBack: each golden parses back to its task's contract (C-07 criterion 3).
func TestGoldensParseBack(t *testing.T) {
	t.Parallel()
	full := brief.ContractOf(fullTask())
	assertContract(t, "full", parse(t, fullGolden), &full)
	assertContract(t, "empty", parse(t, emptyGolden), &brief.Contract{})
}

// TestRoundTrip: a rendered brief parsed back gives each field identical, a field that is only
// "none" coming back as not set (B-4's stated exception).
func TestRoundTrip(t *testing.T) {
	t.Parallel()
	texts := []string{
		"", "x", "\n", "\n\n", "a\n", "\na", "a\r\nb", "## Goal", "\\## Goal", "\\\\## Goal",
		"## Scope\n## Escalation", "## Description", "## Changed since you last read", "## Goalx",
		" ## Goal", "##  Goal", "# Goal", "\\", "\\x", "none\n", "nonee", "# ERG-1 · t",
	}
	for _, s := range texts {
		task := emptyTask()
		for _, slot := range []**string{&task.OwnerWords, &task.Goal, &task.Escalation, &task.Description} {
			*slot = new(s)
		}
		task.Title = s
		want := brief.ContractOf(task)
		assertContract(t, strings.ReplaceAll(s, "\n", "\\n"), parse(t, brief.Render(brief.Input{Task: task})), &want)
	}
	task := emptyTask()
	task.Goal = new(brief.None)
	if c := parse(t, brief.Render(brief.Input{Task: task})); c.Goal != nil {
		t.Errorf("a goal of %q came back as %q, want not set", brief.None, *c.Goal)
	}
}

// TestParseRefusesWhatIsNotABrief names the problem for each malformed document.
func TestParseRefusesWhatIsNotABrief(t *testing.T) {
	t.Parallel()
	good := brief.Render(brief.Input{Task: emptyTask()})
	cases := []struct{ name, doc, says string }{
		{"no title", strings.TrimPrefix(good, "# "), "first line"},
		{"empty", "", "first line"},
		{"a section missing", strings.Replace(good, "## Scope\nnone\n\n", "", 1), "9 of the 10"},
		{"sections out of order", swap(good, "## Goal", "## Scope"), `section 2 is "## Scope", want "Goal"`},
		{"no blank line", strings.Replace(good, "none\n\n## Goal", "none\n## Goal", 1), `"Owner's words" has no text`},
		{"label right after", strings.Replace(good, "## Owner's words\nnone\n", "## Owner's words\n", 1), "has no text"},
		{"a later section first", strings.Replace(good, "## Owner's words", "## Description", 1), "section 1"},
	}
	for _, c := range cases {
		_, err := brief.Parse(c.doc)
		if !errors.Is(err, brief.ErrNotABrief) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: got %v, want ErrNotABrief saying %q", c.name, err, c.says)
		}
	}
}

// FuzzRoundTrip (TS-13): any field text survives render and parse, and Parse never panics.
func FuzzRoundTrip(f *testing.F) {
	for _, s := range []string{"", "none", "## Goal", "\\## Output", "a\n\n## Description\nb", fullGolden} {
		f.Add(s, s)
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		_, _ = brief.Parse(a)
		task := emptyTask()
		task.Title, task.Scope, task.Escalation, task.Description = a, new(a), new(b), new(b)
		want := brief.ContractOf(task)
		for _, slot := range []**string{&want.Scope, &want.Escalation} {
			if **slot == brief.None {
				*slot = nil
			}
		}
		assertContract(t, "fuzz", parse(t, brief.Render(brief.Input{Task: task})), &want)
	})
}

func parse(t *testing.T, doc string) brief.Contract {
	t.Helper()
	c, err := brief.Parse(doc)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, doc)
	}
	return c
}

func assertContract(t *testing.T, name string, got brief.Contract, want *brief.Contract) {
	t.Helper()
	g, w := fieldsOf(&got), fieldsOf(want)
	for i := range w {
		if (g[i] == nil) != (w[i] == nil) || (g[i] != nil && *g[i] != *w[i]) {
			t.Errorf("%s: field %d is %s, want %s", name, i, show(g[i]), show(w[i]))
		}
	}
}

func fieldsOf(c *brief.Contract) []*string {
	return []*string{
		c.OwnerWords, c.Goal, c.Scope, c.AllowedChanges, c.Verification, c.Prohibited,
		c.DataHandling, c.KnownContext, c.Deliverable, c.Escalation,
	}
}

func show(s *string) string {
	if s == nil {
		return "not set"
	}
	return "\"" + *s + "\""
}

func swap(s, a, b string) string {
	return strings.NewReplacer(a+"\n", b+"\n", b+"\n", a+"\n").Replace(s)
}

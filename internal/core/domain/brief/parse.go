package brief

import (
	"errors"
	"fmt"
	"strings"
)

// ErrNotABrief is wrapped by every refusal of Parse.
var ErrNotABrief = errors.New("not a brief")

// Parse reads the ten contract sections back from a rendered brief (C-07 criterion 3). Each
// comes back byte for byte as rendered, label lines unescaped (B-4); a section whose whole text
// is "none" comes back as not set, the one stated exception of B-4.
func Parse(doc string) (Contract, error) {
	lines := strings.Split(doc, "\n")
	if !strings.HasPrefix(lines[0], "# ") {
		return Contract{}, fmt.Errorf("%w: the first line is not the task's title", ErrNotABrief)
	}
	labels, heads := contractLabels(), headings(lines)
	if len(heads) < len(labels) {
		return Contract{}, fmt.Errorf("%w: %d of the %d contract sections", ErrNotABrief, len(heads), len(labels))
	}
	heads = append(heads, len(lines))
	var c Contract
	for i, slot := range c.slots() {
		if lines[heads[i]] != "## "+labels[i] {
			return Contract{}, fmt.Errorf("%w: section %d is %q, want %q", ErrNotABrief, i+1, lines[heads[i]], labels[i])
		}
		end := heads[i+1] - 1
		if end-heads[i] < 2 || lines[end] != "" {
			return Contract{}, fmt.Errorf("%w: section %q has no text or does not end with a blank line", ErrNotABrief, labels[i])
		}
		text := strings.Join(unescapeAll(lines[heads[i]+1:end]), "\n")
		if text != None {
			*slot = &text
		}
	}
	return c, nil
}

// headings are the indexes of the lines that are a label of 08#6 as a level-2 heading.
func headings(lines []string) []int {
	var at []int
	for i, l := range lines {
		if label, ok := strings.CutPrefix(l, "## "); ok && isLabel(label) {
			at = append(at, i)
		}
	}
	return at
}

func unescapeAll(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = unescape(l)
	}
	return out
}

// unescape takes one backslash off a line that escape wrote.
func unescape(line string) string {
	if strings.HasPrefix(line, "\\") && escaped(line[1:]) {
		return line[1:]
	}
	return line
}

func (c *Contract) slots() []**string {
	return []**string{
		&c.OwnerWords, &c.Goal, &c.Scope, &c.AllowedChanges, &c.Verification, &c.Prohibited,
		&c.DataHandling, &c.KnownContext, &c.Deliverable, &c.Escalation,
	}
}

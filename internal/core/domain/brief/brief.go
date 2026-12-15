// Package brief renders a task as Conductor's brief and parses the brief back
// (docs/08-conductor-integration.md section 6, rules B-1 to B-4; C-07, P-09). It is pure core code:
// the rendering of task.bundle's brief form (F-01) calls it, and the parse exists to test the
// render (C-07 criterion 3), not to write tasks.
package brief

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// None is the word a field that is not set shows (B-2).
const None = "none"

// Contract is the ten sections from Owner's words to Escalation (B-1), each nil when not set.
type Contract struct {
	OwnerWords     *string
	Goal           *string
	Scope          *string
	AllowedChanges *string
	Verification   *string
	Prohibited     *string
	DataHandling   *string
	KnownContext   *string
	Deliverable    *string
	Escalation     *string
}

// ContractOf is the task's ten brief fields; "Output" is the field deliverable (B-1).
func ContractOf(t *domain.Task) Contract {
	return Contract{
		OwnerWords: t.OwnerWords, Goal: t.Goal, Scope: t.Scope, AllowedChanges: t.AllowedChanges,
		Verification: t.Verification, Prohibited: t.Prohibited, DataHandling: t.DataHandling,
		KnownContext: t.KnownContext, Deliverable: t.Deliverable, Escalation: t.Escalation,
	}
}

// Input is what a brief is rendered from: the task and the number of its open attempt, nil
// when it has none.
type Input struct {
	Task    *domain.Task
	Attempt *int64
}

// contractLabels are the ten labels of B-1, in order.
func contractLabels() []string {
	return []string{
		"Owner's words", "Goal", "Scope", "Allowed changes", "Verification", "Prohibited",
		"Data handling", "Known context", "Output", "Escalation",
	}
}

// laterLabels are the labels after Escalation, in order; each appears only with content (B-3).
func laterLabels() []string {
	return []string{
		"Description", "Part of", "Depends on", "Other links", "Earlier attempts",
		"Questions and answers", "Comments", "Attachments", "Changed since you last read", LeftOut,
	}
}

// Render is the brief of in.Task: the header, the ten contract sections and the sections after
// them that have content. It never fails: a field that is not set shows "none" (B-2).
func Render(in Input) string {
	t := in.Task
	var b strings.Builder
	b.WriteString(escape("# " + t.Key + " · " + t.Title))
	b.WriteString("\n")
	b.WriteString(header(in))
	b.WriteString("\n")
	c := ContractOf(t)
	labels := contractLabels()
	for i, f := range c.fields() {
		section(&b, labels[i], or(f))
	}
	if t.Description != nil {
		section(&b, laterLabels()[0], *t.Description)
	}
	return b.String()
}

func header(in Input) string {
	t := in.Task
	attempt := None
	if in.Attempt != nil {
		attempt = strconv.FormatInt(*in.Attempt, 10)
	}
	effort, due := None, None
	if t.ReasoningEffort != nil {
		effort = string(*t.ReasoningEffort)
	}
	if t.DueAt != nil {
		due = t.DueAt.UTC().Format(time.RFC3339)
	}
	return escape(fmt.Sprintf("Attempt %s · Lane: %s · Effort: %s · Project: %s · Repo: %s · Priority: %s · Due: %s",
		attempt, or(t.Lane), effort, or(t.Project), or(t.Repo), string(t.Priority), due))
}

// section writes one section: its label, the text byte for byte with label lines escaped (B-4),
// and the blank line that ends it.
func section(b *strings.Builder, label, text string) {
	b.WriteString("\n## " + label + "\n")
	b.WriteString(escape(text))
	b.WriteString("\n")
}

func or(s *string) string {
	if s == nil {
		return None
	}
	return *s
}

func (c *Contract) fields() []*string {
	return []*string{
		c.OwnerWords, c.Goal, c.Scope, c.AllowedChanges, c.Verification, c.Prohibited,
		c.DataHandling, c.KnownContext, c.Deliverable, c.Escalation,
	}
}

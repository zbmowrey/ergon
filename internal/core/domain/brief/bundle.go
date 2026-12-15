package brief

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// LeftOut is the last heading of a cut brief (04#8.1, FX-21): one line per cut.
const LeftOut = "Left out"

// Fetch is where the rest of a cut can be read, on the surface the brief is sent over.
type Fetch func(key string, c domain.Cut) string

// RenderBundle is the brief of a context bundle (F-01, 04#8.1): Render's header and sections,
// then the sections after Description that have content (B-3), each text escaped (B-4), and the
// cuts under "## Left out", with fetch naming where to read the rest. No cut, no heading.
func RenderBundle(b domain.Bundle, fetch Fetch) string {
	var s strings.Builder
	s.WriteString(Render(Input{Task: &b.Task}))
	for _, sec := range []struct {
		label string
		text  string
	}{
		{"Part of", parents(b.Parents)},
		{"Depends on", lines(b.Dependencies, func(d domain.BundleTask) string { return "- " + related(d) })},
		{"Other links", lines(b.Links, link)},
		{"Earlier attempts", blocks(b.EarlierAttempts, earlier)},
		{"Questions and answers", blocks(b.Questions, question)},
		{"Comments", blocks(b.Comments, comment)},
		{"Attachments", blocks(b.Attachments, attachment)},
		{LeftOut, lines(b.Cuts, func(c domain.Cut) string { return "- " + Omitted(c) + "; the rest: " + fetch(b.Task.Key, c) })},
	} {
		if sec.text != "" {
			section(&s, sec.label, sec.text)
		}
	}
	return s.String()
}

// Omitted says in words what a cut left out.
func Omitted(c domain.Cut) string {
	switch c.Section {
	case domain.SectionAttachments:
		return fmt.Sprintf("attachments: the text of %d of %d attachments", c.Omitted, c.Of)
	case domain.SectionComments:
		return fmt.Sprintf("comments: the oldest %d of %d comments", c.Omitted, c.Of)
	case domain.SectionEarlier:
		return fmt.Sprintf("earlier_attempts: the oldest %d of %d attempts", c.Omitted, c.Of)
	}
	return fmt.Sprintf("%s: all %d", c.Section, c.Of)
}

func parents(ps []domain.BundleTask) string {
	return blocks(ps, func(p domain.BundleTask) string { return "### " + p.Key + " · " + p.Title + "\nGoal: " + or(p.Goal) })
}

func related(t domain.BundleTask) string { return t.Key + " · " + t.Title + " · " + string(t.Status) }

func link(l domain.BundleLink) string {
	if l.Inbound {
		return "- " + related(l.Other) + " · " + l.Kind + " this task"
	}
	return "- " + l.Kind + " " + related(l.Other)
}

// question is one question as the brief shows it: its key, state and asker, the words, the options,
// the recommendation and the answer, or the note it was withdrawn with.
func question(bq domain.BundleQuestion) string {
	q := bq.Question
	var b strings.Builder
	b.WriteString("### " + domain.QuestionKey(q.Number) + " · " + string(q.State) + " · asked by " + bq.AskedBy + "\n" + q.Body)
	for _, o := range q.Options {
		b.WriteString("\n- " + o.Key + ": " + o.Label)
		if o.Detail != nil {
			b.WriteString(" (" + *o.Detail + ")")
		}
	}
	out := b.String()
	if q.Recommendation != nil {
		out += "\nRecommendation: " + *q.Recommendation
	}
	switch {
	case q.Answer != nil:
		by := ""
		if bq.AnsweredBy != nil {
			by = " (" + *bq.AnsweredBy + ")"
		}
		out += "\nAnswer" + by + ": " + *q.Answer
		if q.ChosenOption != nil {
			out += "\nChosen: " + *q.ChosenOption
		}
	case q.WithdrawnNote != nil:
		out += "\nWithdrawn: " + *q.WithdrawnNote
	}
	return out
}

// earlier is an ended attempt as the brief shows it (08#6): its number, outcome, when and by whom
// it ended, its summary, then each part of its result that was reported and the note it ended with.
func earlier(e domain.BundleAttempt) string {
	a := e.Attempt
	var b strings.Builder
	b.WriteString("### Attempt " + strconv.FormatInt(a.Number, 10) + " · " + string(*a.Outcome) + " · ended " + a.EndedAt.UTC().Format(time.RFC3339))
	if e.EndedBy != nil {
		b.WriteString(" by " + *e.EndedBy)
	}
	b.WriteString("\n" + or(a.Summary))
	b.WriteString(join(a.Findings, func(f string) string { return "\nFinding: " + f }, ""))
	b.WriteString(join(a.Changed, func(c domain.ChangedFile) string { return "\nChanged: " + c.Path }, ""))
	b.WriteString(join(a.Commits, func(c domain.CommitRef) string { return "\nCommit: " + c.SHA }, ""))
	for _, p := range []struct {
		label string
		v     *string
	}{{"Verified", a.Verified}, {"Next", a.Next}, {"Ended with", a.EndNote}} {
		if p.v != nil {
			b.WriteString("\n" + p.label + ": " + *p.v)
		}
	}
	return b.String()
}

func comment(c domain.BundleComment) string {
	return "### " + c.Comment.CreatedAt.UTC().Format(time.RFC3339) + " · " + c.Comment.Kind + " · " + c.Author + "\n" + c.Comment.Body
}

func attachment(a domain.BundleAttachment) string {
	at := a.Attachment
	parts := []string{at.Kind}
	for _, p := range []*string{at.Title, at.FileName, at.MediaType, at.URL, at.Repo, at.Path, at.Ref, at.Locator, at.ExternalSystem, at.ExternalID} {
		if p != nil {
			parts = append(parts, *p)
		}
	}
	if at.SizeBytes != nil {
		parts = append(parts, strconv.FormatInt(*at.SizeBytes, 10)+" bytes")
	}
	out := "- " + strings.Join(parts, " · ")
	if at.Description != nil {
		out += "\n" + *at.Description
	}
	if a.Text != nil {
		fence := strings.Repeat("`", max(3, longestRun(*a.Text, '`')+1))
		out += "\n" + fence + "text\n" + *a.Text + "\n" + fence
	}
	return out
}

// longestRun is the longest run of r in s, so a fence around s is longer than any inside it.
func longestRun(s string, r rune) int {
	best, run := 0, 0
	for _, c := range s {
		if c == r {
			run++
			best = max(best, run)
		} else {
			run = 0
		}
	}
	return best
}

// lines is one line per item; blocks the items with a blank line between them.
func lines[T any](items []T, line func(T) string) string { return join(items, line, "\n") }

func blocks[T any](items []T, block func(T) string) string { return join(items, block, "\n\n") }

func join[T any](items []T, each func(T) string, sep string) string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, each(it))
	}
	return strings.Join(out, sep)
}

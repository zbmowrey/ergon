package brief_test

import (
	_ "embed"
	"strings"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/brief"
)

//go:embed testdata/bundle.golden
var bundleGolden string

// fullBundle has a section of every kind after Description, one cut, and texts holding label lines.
func fullBundle() domain.Bundle {
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	return domain.Bundle{
		Task:         *fullTask(),
		Parents:      []domain.BundleTask{{Key: "ERG-140", Title: "Phase 3", Goal: new("Ship phase 3.\n## Scope")}, {Key: "ERG-100", Title: "Ergon"}},
		Dependencies: []domain.BundleTask{{Key: "ERG-141", Title: "Brief core", Status: domain.StatusDone}},
		Links: []domain.BundleLink{
			{Kind: domain.LinkRelatedTo, Other: domain.BundleTask{Key: "ERG-150", Title: "Prompts", Status: domain.StatusInbox}},
			{Kind: domain.LinkFollowUpOf, Inbound: true, Other: domain.BundleTask{Key: "ERG-151", Title: "Follow-up", Status: domain.StatusReady}},
		},
		EarlierAttempts: []domain.BundleAttempt{
			{Attempt: domain.Attempt{Number: 2, Outcome: new(domain.OutcomeFailed), EndedAt: new(at.Add(2 * time.Hour)), EndNote: new("Tests red."), Result: domain.Result{
				Summary: new("Half done.\n## Goal"), Findings: []string{"The golden is stale."}, Changed: []domain.ChangedFile{{Path: "brief.go"}},
				Commits: []domain.CommitRef{{SHA: "8e6400b"}}, Verified: new("go test"), Next: new("Fix the golden."),
			}}, EndedBy: new("agent-0")},
			{Attempt: domain.Attempt{Number: 1, Outcome: new(domain.OutcomeExpired), EndedAt: new(at)}},
		},
		Comments: []domain.BundleComment{
			{Comment: domain.Comment{Kind: "decision", Body: "Render in the core.\n## Goal", CreatedAt: at}, Author: "owner"},
			{Comment: domain.Comment{Kind: "note", Body: "Goldens by hand.", CreatedAt: at.Add(time.Hour)}, Author: "agent-0"},
		},
		Attachments: []domain.BundleAttachment{
			{Attachment: domain.Attachment{Kind: domain.AttachmentLink, Title: new("08#6"), URL: new("https://example.com/08"), Description: new("The layout.")}},
			{
				Attachment: domain.Attachment{Kind: domain.AttachmentFile, FileName: new("notes.md"), MediaType: new("text/markdown"), SizeBytes: new(int64(24))},
				Text:       new("```go\nx := 1\n```\n## Goal"),
			},
		},
		Cuts: []domain.Cut{{Section: domain.SectionComments, Omitted: 3, Of: 5}},
	}
}

func fetch(key string, c domain.Cut) string { return "GET /tasks/" + key + "/" + c.Section }

// TestTheBundleBriefGolden: the brief of a bundle shows the sections after Description that have
// content, in 08#6's order, each text escaped (B-4), and the cuts under "## Left out" (04#8.1). The
// golden is written by hand; no test writes it.
func TestTheBundleBriefGolden(t *testing.T) {
	t.Parallel()
	if got := brief.RenderBundle(fullBundle(), fetch); got != bundleGolden {
		t.Errorf("the render differs from its golden\n--- got\n%s\n--- want\n%s", got, bundleGolden)
	}
}

// TestTheBundleBriefRoundTripsTheContract: the ten contract sections parse back from a bundle's
// brief exactly as from the task's alone (C-07 criterion 3), whatever follows them.
func TestTheBundleBriefRoundTripsTheContract(t *testing.T) {
	t.Parallel()
	b := fullBundle()
	got, err := brief.Parse(brief.RenderBundle(b, fetch))
	want := brief.ContractOf(&b.Task)
	if err != nil || *got.Goal != *want.Goal || *got.Escalation != *want.Escalation || *got.Verification != *want.Verification {
		t.Errorf("parse: %+v %v", got, err)
	}
}

// TestAnEmptyBundleBriefIsTheTasksBrief: a bundle with no context and no cut renders as the task's
// brief alone: no later heading, no "Left out" (B-3).
func TestAnEmptyBundleBriefIsTheTasksBrief(t *testing.T) {
	t.Parallel()
	task := emptyTask()
	if got := brief.RenderBundle(domain.Bundle{Task: *task}, fetch); got != brief.Render(brief.Input{Task: task}) || strings.Contains(got, brief.LeftOut) {
		t.Errorf("an empty bundle:\n%s", got)
	}
}

// TestOmittedSaysWhatWasCut: each cut in words.
func TestOmittedSaysWhatWasCut(t *testing.T) {
	t.Parallel()
	for c, want := range map[domain.Cut]string{
		{Section: domain.SectionAttachments, Omitted: 1, Of: 2}: "attachments: the text of 1 of 2 attachments",
		{Section: domain.SectionComments, Omitted: 3, Of: 25}:   "comments: the oldest 3 of 25 comments",
		{Section: domain.SectionLinks, Omitted: 4, Of: 4}:       "links: all 4",
		{Section: domain.SectionEarlier, Omitted: 2, Of: 5}:     "earlier_attempts: the oldest 2 of 5 attempts",
	} {
		if got := brief.Omitted(c); got != want {
			t.Errorf("%+v: %q, want %q", c, got, want)
		}
	}
}

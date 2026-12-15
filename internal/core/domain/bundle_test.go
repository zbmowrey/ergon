package domain_test

import (
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// sized measures a bundle as the bytes of its texts, a stand-in for a surface's encoding.
func sized(b domain.Bundle) int {
	n := len(b.Task.Title) + 10*len(b.Cuts)
	for _, c := range b.Comments {
		n += len(c.Comment.Body)
	}
	for _, a := range b.Attachments {
		if a.Text != nil {
			n += len(*a.Text)
		}
	}
	return n + 100*len(b.Links) + 100*len(b.Parents) + 100*len(b.Dependencies)
}

func bigBundle(comments int) domain.Bundle {
	b := domain.Bundle{Task: domain.Task{Title: "t"}, Parents: []domain.BundleTask{{Key: "ERG-1"}}, Dependencies: []domain.BundleTask{{Key: "ERG-2"}}}
	b.Attachments = []domain.BundleAttachment{{Text: new(strings.Repeat("a", 1000))}, {}}
	for range comments {
		b.Comments = append(b.Comments, domain.BundleComment{Comment: domain.Comment{Body: strings.Repeat("c", 100)}})
	}
	b.Links = []domain.BundleLink{{Kind: domain.LinkRelatedTo}, {Kind: domain.LinkFollowUpOf}}
	return b
}

// TestTheCutOrderIsOneAndFixed: MCP-11 (04#8): within budget nothing is cut; over it the attachments'
// text goes first, then the oldest comments down to the latest 20, then the links; the task, its
// parents and dependencies are never cut, so a bundle may stay over the budget by those alone.
func TestTheCutOrderIsOneAndFixed(t *testing.T) {
	t.Parallel()
	whole := bigBundle(30) // 1 title + 1000 text + 3000 comments + 200 links + 200 parents and dependencies = 4401, and 10 a cut
	cases := []struct {
		name   string
		budget int
		cuts   []domain.Cut
		kept   int
	}{
		{"within", 6000, nil, 30},
		{"the text", 4000, []domain.Cut{{Section: domain.SectionAttachments, Omitted: 1, Of: 2}}, 30},
		{"the oldest comments", 3000, []domain.Cut{{Section: domain.SectionAttachments, Omitted: 1, Of: 2}, {Section: domain.SectionComments, Omitted: 5, Of: 30}}, 25},
		{"the links", 2300, []domain.Cut{
			{Section: domain.SectionAttachments, Omitted: 1, Of: 2}, {Section: domain.SectionComments, Omitted: 10, Of: 30}, {Section: domain.SectionLinks, Omitted: 2, Of: 2},
		}, 20},
		{"never the rest", 10, []domain.Cut{
			{Section: domain.SectionAttachments, Omitted: 1, Of: 2}, {Section: domain.SectionComments, Omitted: 10, Of: 30}, {Section: domain.SectionLinks, Omitted: 2, Of: 2},
		}, 20},
	}
	for _, c := range cases {
		got := domain.CutBundle(whole, c.budget, sized)
		if !equalCuts(got.Cuts, c.cuts) || len(got.Comments) != c.kept || len(got.Parents) != 1 || len(got.Dependencies) != 1 {
			t.Errorf("%s: cuts %+v, %d comments, %d parents; want %+v, %d", c.name, got.Cuts, len(got.Comments), len(got.Parents), c.cuts, c.kept)
		}
		if len(c.cuts) > 1 && len(got.Comments) > 0 && got.Comments[len(got.Comments)-1].Comment.Body != whole.Comments[29].Comment.Body {
			t.Errorf("%s: the latest comment was cut", c.name)
		}
	}
	if whole.Attachments[0].Text == nil || len(whole.Comments) != 30 || len(whole.Links) != 2 {
		t.Error("CutBundle changed the bundle it was given")
	}
}

func equalCuts(a, b []domain.Cut) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestTheEarlierAttemptsAreCutThird: after the text and the comments, the earlier attempts go down
// to the latest BundleAttemptsKept (newest first, so the first kept), and only then the links.
func TestTheEarlierAttemptsAreCutThird(t *testing.T) {
	t.Parallel()
	b := bigBundle(domain.BundleCommentsKept)
	for n := range 5 {
		b.EarlierAttempts = append(b.EarlierAttempts, domain.BundleAttempt{Attempt: domain.Attempt{Number: int64(5 - n)}})
	}
	size := func(b domain.Bundle) int { return sized(b) + 300*len(b.EarlierAttempts) }
	got := domain.CutBundle(b, size(b)-1571, size) // fits once the text (1000) and two attempts (600) go, less two cuts (20)
	want := []domain.Cut{{Section: domain.SectionAttachments, Omitted: 1, Of: 2}, {Section: domain.SectionEarlier, Omitted: 2, Of: 5}}
	if !equalCuts(got.Cuts, want) || len(got.EarlierAttempts) != 3 || got.EarlierAttempts[0].Attempt.Number != 5 || len(got.Links) != 2 {
		t.Errorf("cuts %+v, attempts %+v, %d links", got.Cuts, got.EarlierAttempts, len(got.Links))
	}
	if len(domain.CutBundle(b, 1, size).EarlierAttempts) != domain.BundleAttemptsKept || len(b.EarlierAttempts) != 5 {
		t.Error("the latest three were not kept, or the bundle given was changed")
	}
}

// TestAFewCommentsAreNeverCut: with at most 20 comments, the comments step cuts nothing.
func TestAFewCommentsAreNeverCut(t *testing.T) {
	t.Parallel()
	got := domain.CutBundle(bigBundle(domain.BundleCommentsKept), 1, sized)
	if len(got.Comments) != domain.BundleCommentsKept || len(got.Cuts) != 2 || got.Cuts[1].Section != domain.SectionLinks {
		t.Errorf("cuts %+v, %d comments", got.Cuts, len(got.Comments))
	}
}

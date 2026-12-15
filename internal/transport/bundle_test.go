package transport_test

import (
	"strings"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TestTheEarlierAttemptsOnTheWire: an ended attempt carries how it ended and its result; a list
// reported empty stays ([] says none), one not reported is left out; a cut names attempt_list on MCP
// and the attempts route on REST (W4-20).
func TestTheEarlierAttemptsOnTheWire(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	a := domain.Attempt{Number: 1, Outcome: new(domain.OutcomeDone), EndedAt: &ended}
	a.Summary, a.Changed = new("ported"), []domain.ChangedFile{}
	b := domain.Bundle{Task: domain.Task{Key: "ERG-9"}, EarlierAttempts: []domain.BundleAttempt{{Attempt: a, EndedBy: new("agent-1")}}}
	row := transport.BundleBody(ops.BundleRead{Bundle: b, Budget: 16384}, domain.SurfaceAPI).EarlierAttempts[0]
	_, findings := row["findings"]
	if row["number"] != int64(1) || row["summary"] != "ported" || row["ended_by"] != "agent-1" || row["ended_at"] != "2026-12-15T09:00:00.000000Z" || row["changed"] == nil || findings {
		t.Errorf("the row: %+v", row)
	}
	for surface, want := range map[domain.Surface]string{
		domain.SurfaceMCP: `attempt_list {"task":["ERG-9"]}`, domain.SurfaceAPI: "GET /api/v1/attempts?task=ERG-9",
	} {
		if got := transport.Fetch(surface, "ERG-9", domain.Cut{Section: domain.SectionEarlier}); got != want {
			t.Errorf("%s: %q, want %q", surface, got, want)
		}
	}
}

// TestTheBundleOnTheWire: links carry their direction, a file its fields and text, nothing null;
// a cut names the tool call that returns the rest on MCP and the route on REST (W3-04, 05#9.3).
func TestTheBundleOnTheWire(t *testing.T) {
	t.Parallel()
	b := domain.Bundle{
		Task:    domain.Task{Key: "ERG-9", Title: "t", Status: domain.StatusReady},
		Parents: []domain.BundleTask{{Key: "ERG-1", Title: "p"}},
		Links:   []domain.BundleLink{{Kind: domain.LinkRelatedTo, Inbound: true, Other: domain.BundleTask{Key: "ERG-2", Title: "o", Status: domain.StatusDone}}},
		Attachments: []domain.BundleAttachment{{
			Attachment: domain.Attachment{Kind: domain.AttachmentFile, Role: domain.RoleContext, FileName: new("a.txt"), SizeBytes: new(int64(5))},
			Text:       new(strings.Repeat("x", 40000)),
		}},
	}
	got := transport.BundleBody(ops.BundleRead{Bundle: b, Budget: 16384}, domain.SurfaceMCP)
	if got.Links[0]["direction"] != "in" || got.Parents[0]["goal"] != nil || got.Attachments[0]["file_name"] != "a.txt" || got.Attachments[0]["size_bytes"] != int64(5) {
		t.Errorf("rows: %+v %+v %+v", got.Links, got.Parents, got.Attachments)
	}
	if _, kept := got.Attachments[0]["text"]; kept || len(got.Truncated) != 1 || got.Truncated[0]["fetch"] != `attachment_download {"attachment":"<id>"}, for each attachment's id` {
		t.Errorf("the text cut: %+v", got.Truncated)
	}
	for surface, want := range map[domain.Surface]string{
		domain.SurfaceMCP: `task_get {"task":"ERG-9","include":["links"]}`, domain.SurfaceAPI: "GET /api/v1/tasks/ERG-9?include=links",
	} {
		if got := transport.Fetch(surface, "ERG-9", domain.Cut{Section: domain.SectionLinks}); got != want {
			t.Errorf("%s: %q, want %q", surface, got, want)
		}
	}
	if got := transport.Fetch(domain.SurfaceAPI, "ERG-9", domain.Cut{Section: domain.SectionAttachments}); !strings.HasPrefix(got, "GET /api/v1/attachments/") {
		t.Errorf("attachments on REST: %q", got)
	}
	if got := transport.Fetch(domain.SurfaceMCP, "ERG-9", domain.Cut{Section: domain.SectionComments}); got != `comment_list {"task":"ERG-9"}` {
		t.Errorf("comments on MCP: %q", got)
	}
}

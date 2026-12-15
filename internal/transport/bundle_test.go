package transport_test

import (
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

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

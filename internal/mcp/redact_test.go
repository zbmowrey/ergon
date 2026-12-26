package mcp_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestARedactedFileIsNotDownloaded: over MCP, a file whose bytes were redacted is not_found
// (W3-09a); admin.redact itself is not a tool (MCP-16).
func TestARedactedFileIsNotDownloaded(t *testing.T) {
	cs, h, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	call(t, cs, "task_create", map[string]any{"title": "One"})
	var up struct{ Attachment struct{ ID string } }
	remarshal(t, call(t, cs, "attachment_upload", map[string]any{"task": "ERG-1", "file_name": "a.txt", "text": "a secret"}).StructuredContent, &up)
	owner := domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceAPI}
	if _, err = h.Redact(context.Background(), owner, ops.RedactInput{Entity: domain.EntityAttachment, ID: up.Attachment.ID, Field: domain.FieldContent, Reason: new("pasted by mistake")}); err != nil {
		t.Fatal(err)
	}
	if code := toolCode(t, call(t, cs, "attachment_download", map[string]any{"attachment": up.Attachment.ID})); code != "not_found" {
		t.Errorf("download of a redacted file: %q", code)
	}
}

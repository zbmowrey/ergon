package mcp

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestAttachmentPageStaysWithin32KB: the page ends early at 32 KB and drops a longer description (05#9).
func TestAttachmentPageStaysWithin32KB(t *testing.T) {
	long := domain.Attachment{ID: uuid.New(), Kind: domain.AttachmentLink, Title: new(strings.Repeat("a", listBytes))}
	wordy := domain.Attachment{ID: uuid.New(), Kind: domain.AttachmentLink, Description: new(strings.Repeat("d", listBytes+1))}
	got := attachmentPage(ops.AttachmentPage{Attachments: []domain.Attachment{long, wordy}})
	if len(got.Items) != 1 || !got.Truncated || got.NextCursor != long.ID.String() {
		t.Fatalf("page: %d items, truncated %v, cursor %q", len(got.Items), got.Truncated, got.NextCursor)
	}
	more := attachmentPage(ops.AttachmentPage{Attachments: []domain.Attachment{wordy}, More: true})
	if _, ok := more.Items[0]["description"]; ok || more.NextCursor != wordy.ID.String() || more.Truncated {
		t.Errorf("a description over 32 KB: %+v", more)
	}
}

package mcp

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestCommentPageStaysWithin32KB: comment_list's page ends early at 32 KB with truncated and a
// cursor, and a body over 32 KB is cut on a character boundary (05#9).
func TestCommentPageStaysWithin32KB(t *testing.T) {
	long := domain.Comment{ID: uuid.New(), Kind: domain.CommentNote, Body: "é" + strings.Repeat("a", listBytes), Version: 1}
	next := domain.Comment{ID: uuid.New(), Kind: domain.CommentNote, Body: "short", Version: 1}
	got := commentPage(ops.CommentPage{Comments: []domain.Comment{long, next}})
	if len(got.Items) != 1 || !got.Truncated || got.NextCursor != long.ID.String() {
		t.Fatalf("page: %d items, truncated %v, cursor %q", len(got.Items), got.Truncated, got.NextCursor)
	}
	if body, _ := got.Items[0]["body"].(string); len(body) > listBytes || !strings.HasPrefix(body, "é") {
		t.Errorf("the body was not cut to 32 KB: %d bytes", len(body))
	}
	if all := commentPage(ops.CommentPage{Comments: []domain.Comment{next}}); len(all.Items) != 1 || all.Truncated || all.NextCursor != "" {
		t.Errorf("a short page: %+v", all)
	}
}

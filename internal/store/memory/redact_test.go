package memory_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// TestRedactingARowThatIsNotThereIsNotFound: the memory store answers as PostgreSQL does.
func TestRedactingARowThatIsNotThereIsNotFound(t *testing.T) {
	s := memory.New()
	ctx := context.Background()
	if err := s.RedactComment(ctx, domain.Comment{ID: uuid.Max}); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("a comment: %v", err)
	}
	if err := s.RedactAttachment(ctx, domain.Attachment{ID: uuid.Max}); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("an attachment: %v", err)
	}
}

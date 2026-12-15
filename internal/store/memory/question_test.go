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

// Writing over a question the store does not keep is ops.ErrNotFound; the core reads a question
// before it writes one, so the contract does not reach this.
func TestUpdatingAnUnknownQuestionIsNotFound(t *testing.T) {
	err := memory.New().UpdateQuestion(context.Background(), domain.Question{ID: uuid.Must(uuid.NewV7())})
	if !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("UpdateQuestion: %v", err)
	}
}

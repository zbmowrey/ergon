package domain_test

import (
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// A view after one at the greatest position shares it (ERG-1811).
func TestAViewAfterTheLastPositionSharesIt(t *testing.T) {
	last := []domain.View{{ID: uuid.New(), Slug: "last", Name: "Last", Position: math.MaxInt64}}
	got, err := domain.NewView(domain.ViewSave{Name: "New", Kind: domain.ViewList}, last, uuid.New(), time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC))
	if err != nil || got.Position != math.MaxInt64 {
		t.Errorf("position %d, %v", got.Position, err)
	}
}

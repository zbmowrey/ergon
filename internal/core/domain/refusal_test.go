package domain_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestRefusalErrorNamesTheCodeAndEveryField(t *testing.T) {
	cases := []struct {
		refusal domain.RefusalError
		want    string
	}{
		{domain.RefusalError{Code: domain.CodeNotFound, Detail: "no such probe"}, "not_found: no such probe"},
		{
			domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "bad input", Fields: []domain.FieldProblem{
				{Field: "label", Problem: "is required"}, {Field: "tags[0]", Problem: "is empty"},
			}},
			"validation_failed: bad input (label: is required; tags[0]: is empty)",
		},
	}
	for _, c := range cases {
		if got := c.refusal.Error(); got != c.want {
			t.Errorf("Error() = %q, want %q", got, c.want)
		}
	}
}

func TestRefusalOfFindsAWrappedRefusalOnly(t *testing.T) {
	r := &domain.RefusalError{Code: domain.CodeForbidden, Detail: "no"}
	if got, ok := domain.RefusalOf(fmt.Errorf("wrapped: %w", r)); !ok || got != r {
		t.Fatalf("RefusalOf(wrapped refusal) = %v, %v", got, ok)
	}
	if got, ok := domain.RefusalOf(errors.New("plain")); ok || got != nil {
		t.Fatalf("RefusalOf(plain error) = %v, %v", got, ok)
	}
}

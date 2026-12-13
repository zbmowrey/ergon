package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestTheOwnerTokenCanBeBootstrappedAgainOnceTheFirstExpires: an expired bootstrap token, which
// is not revoked, neither counts as held nor blocks the next one's name (W2-14e, W2-14b).
func TestTheOwnerTokenCanBeBootstrappedAgainOnceTheFirstExpires(t *testing.T) {
	ctx, h := context.Background(), harness.NewCore(t)
	if _, err := h.IssueOwnerToken(ctx, ownerOnUI); err != nil {
		t.Fatal(err)
	}
	h.Clock.Advance(domain.CredentialDefaultLife)
	if again, err := h.IssueOwnerToken(ctx, ownerOnUI); err != nil || !domain.SecretWellFormed(again.Secret) {
		t.Errorf("after the first expired: %v", err)
	}
}

package ops_test

import (
	"context"
	"errors"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

func TestIssueOwnerTokenOnlyWhileTheOwnerHoldsNone(t *testing.T) {
	ctx := context.Background()
	f := failing{fail: new(""), actors: new(0)}
	h := harness.NewCore(t, func(p *ops.Ports) {
		if s, ok := p.Credentials.(*memory.Store); ok {
			f.Store = s
		}
		p.Credentials = f
	})
	first, err := h.IssueOwnerToken(ctx, ownerOnUI)
	if err != nil || first.Credential.Actor != domain.OwnerActorID() || len(first.Credential.Scopes) != len(domain.AllCapabilities()) {
		t.Fatalf("the first owner token: %+v %v", first.Credential, err)
	}
	if _, err := h.IssueOwnerToken(ctx, ownerOnUI); codeOf(err) != domain.CodeDuplicate {
		t.Errorf("a second owner token: %v", err)
	}
	*f.fail = "Credentials"
	if _, err := h.IssueOwnerToken(ctx, ownerOnUI); !errors.Is(err, errBroken) {
		t.Errorf("with the store failing: %v", err)
	}
}

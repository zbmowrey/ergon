package ops_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// The credential family's unhappy cases (DOD-S-14) beside the model's (TS-2).

var ownerOnUI = domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI, RequestID: "r"}

func issueFor(ctx context.Context, h harness.Core, actor, name string, scopes ...domain.Capability) (ops.CredentialIssued, error) {
	return h.IssueCredential(ctx, ownerOnUI, ops.CredentialIssueInput{Credential: domain.CredentialIssue{Actor: actor, Name: name, Scopes: scopes}})
}

func TestCredentialIssueRefusesWhatTheModelForbids(t *testing.T) {
	ctx, h := context.Background(), harness.NewCore(t)
	agent := harness.Agent(1).Handle
	if _, err := issueFor(ctx, h, agent, "laptop", domain.CapRead); err != nil {
		t.Fatal(err)
	}
	high, _ := h.Store.HighWaterSeq(ctx)
	_, err := issueFor(ctx, h, agent, "laptop", domain.CapRead)
	refused(t, err, domain.CodeDuplicate)
	_, err = issueFor(ctx, h, agent, "admin", domain.CapAdmin)
	refused(t, err, domain.CodeValidationFailed)
	_, err = issueFor(ctx, h, "nobody", "x", domain.CapRead)
	refused(t, err, domain.CodeNotFound)
	if after, _ := h.Store.HighWaterSeq(ctx); after != high {
		t.Errorf("refused issues wrote %d events", after-high)
	}
}

// failing is the memory store with one credential or actor method failing, the actor read only
// from its second call on (the first is the pipeline's step 2).
type failing struct {
	*memory.Store
	fail   *string
	actors *int
}

func (f failing) Credentials(ctx context.Context, actor *uuid.UUID) ([]domain.Credential, error) {
	if *f.fail == "Credentials" {
		return nil, errBroken
	}
	return f.Store.Credentials(ctx, actor)
}

func (f failing) PutCredential(ctx context.Context, c domain.Credential) error {
	if *f.fail == "PutCredential" {
		return errBroken
	}
	return f.Store.PutCredential(ctx, c)
}

func (f failing) Actor(ctx context.Context, id uuid.UUID) (domain.Actor, error) {
	if *f.actors++; *f.fail == "Actor" && *f.actors > 1 {
		return domain.Actor{}, errBroken
	}
	return f.Store.Actor(ctx, id)
}

func TestACredentialStoreFailureIsAnInternalError(t *testing.T) {
	for _, c := range []struct{ fail, op string }{
		{"Credentials", "issue"},
		{"PutCredential", "issue"},
		{"Actor", "list"},
	} {
		ctx := context.Background()
		f := failing{fail: new(""), actors: new(0)}
		h := harness.NewCore(t, func(p *ops.Ports) {
			if s, ok := p.Credentials.(*memory.Store); ok {
				f.Store = s
			}
			p.Credentials, p.Actors = f, f
		})
		if _, err := issueFor(ctx, h, harness.Agent(1).Handle, "prior", domain.CapRead); err != nil {
			t.Fatal(err)
		}
		*f.fail, *f.actors = c.fail, 0
		var err error
		switch c.op {
		case "issue":
			_, err = issueFor(ctx, h, harness.Agent(1).Handle, "new", domain.CapRead)
		default:
			_, err = h.ListCredentials(ctx, ownerOnUI)
		}
		if !errors.Is(err, errBroken) {
			t.Errorf("%s with %s failing: want the store's error, got %v", c.op, c.fail, err)
		}
	}
}

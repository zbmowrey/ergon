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

func TestCredentialRevokeIsOwnOrAdmin(t *testing.T) {
	ctx, h := context.Background(), harness.NewCore(t)
	mine, err := issueFor(ctx, h, harness.Agent(1).Handle, "mine", domain.CapRead)
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := issueFor(ctx, h, harness.Agent(2).Handle, "theirs", domain.CapRead)
	if err != nil {
		t.Fatal(err)
	}
	agent := domain.Caller{ActorID: harness.Agent(1).ID, Surface: domain.SurfaceAPI, Scopes: []domain.Capability{domain.CapRead}}
	_, err = h.RevokeCredential(ctx, agent, ops.CredentialRevokeInput{ID: theirs.Credential.ID, Reason: "not mine"})
	refused(t, err, domain.CodeForbidden)
	_, err = h.RevokeCredential(ctx, agent, ops.CredentialRevokeInput{ID: uuid.Nil, Reason: "gone"})
	refused(t, err, domain.CodeNotFound)
	_, err = h.RevokeCredential(ctx, agent, ops.CredentialRevokeInput{ID: mine.Credential.ID})
	refused(t, err, domain.CodeValidationFailed)
	got, err := h.RevokeCredential(ctx, agent, ops.CredentialRevokeInput{ID: mine.Credential.ID, Reason: "rotated"})
	if err != nil || got.RevokedBy == nil || *got.RevokedBy != agent.ActorID {
		t.Fatalf("revoking its own: %+v %v", got, err)
	}
	high, _ := h.Store.HighWaterSeq(ctx)
	if again, aerr := h.RevokeCredential(ctx, ownerOnUI, ops.CredentialRevokeInput{ID: mine.Credential.ID, Reason: "again"}); aerr != nil || *again.RevokeReason != "rotated" {
		t.Errorf("revoking twice: %+v %v", again, aerr)
	}
	list, err := h.ListCredentials(ctx, agent)
	if after, _ := h.Store.HighWaterSeq(ctx); err != nil || len(list) != 1 || list[0].ID != mine.Credential.ID || after != high {
		t.Errorf("the agent lists %d credentials (%v), %d events after revoking twice", len(list), err, after-high)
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

func (f failing) Credential(ctx context.Context, id uuid.UUID) (domain.Credential, error) {
	if *f.fail == "Credential" {
		return domain.Credential{}, errBroken
	}
	return f.Store.Credential(ctx, id)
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
		{"Credential", "revoke"},
		{"PutCredential", "revoke"},
		{"Actor", "revoke"},
		{"Actor", "list"},
		{"Actor", "me"},
		{"Credential", "me"},
	} {
		ctx := context.Background()
		f := failing{fail: new(""), actors: new(0)}
		h := harness.NewCore(t, func(p *ops.Ports) {
			if s, ok := p.Credentials.(*memory.Store); ok {
				f.Store = s
			}
			p.Credentials, p.Actors = f, f
		})
		prior, err := issueFor(ctx, h, harness.Agent(1).Handle, "prior", domain.CapRead)
		if err != nil {
			t.Fatal(err)
		}
		*f.fail, *f.actors = c.fail, 0
		switch c.op {
		case "issue":
			_, err = issueFor(ctx, h, harness.Agent(1).Handle, "new", domain.CapRead)
		case "revoke":
			_, err = h.RevokeCredential(ctx, ownerOnUI, ops.CredentialRevokeInput{ID: prior.Credential.ID, Reason: "x"})
		case "me":
			_, err = h.Me(ctx, domain.Caller{ActorID: harness.Agent(1).ID, Credential: prior.Credential.ID})
		default:
			_, err = h.ListCredentials(ctx, ownerOnUI)
		}
		if !errors.Is(err, errBroken) {
			t.Errorf("%s with %s failing: want the store's error, got %v", c.op, c.fail, err)
		}
	}
}

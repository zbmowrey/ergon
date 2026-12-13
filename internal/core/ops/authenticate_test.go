package ops_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

var ownerUI = domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI, RequestID: "r"}

// issue issues a credential for agent-1 with read and consume, and returns it with its secret.
func issue(t *testing.T, h harness.Core, name string) ops.CredentialIssued {
	t.Helper()
	got, err := h.IssueCredential(context.Background(), ownerUI, ops.CredentialIssueInput{Credential: domain.CredentialIssue{
		Actor: harness.Agent(1).Handle, Name: name, Scopes: []domain.Capability{domain.CapRead, domain.CapConsume},
	}})
	if err != nil {
		t.Fatalf("credential.issue: %v", err)
	}
	return got
}

// notAuthenticated asserts err is the one refusal of a bad token and returns its detail.
func notAuthenticated(t *testing.T, err error) string {
	t.Helper()
	var na *domain.NotAuthenticatedError
	if !errors.As(err, &na) {
		t.Fatalf("want NotAuthenticatedError, got %v", err)
	}
	return na.Detail
}

func TestAuthenticateTurnsASecretIntoItsIdentity(t *testing.T) {
	h := harness.NewCore(t)
	issued := issue(t, h, "laptop")
	id, err := h.Authenticate(context.Background(), issued.Secret)
	want := domain.Identity{Actor: harness.Agent(1).ID, Credential: issued.Credential.ID, Scopes: issued.Credential.Scopes}
	if err != nil || !reflect.DeepEqual(id, want) {
		t.Fatalf("Authenticate: %+v %v; want %+v", id, err, want)
	}
}

// TestAuthenticateRefusesEveryBadTokenTheSameWay is S-02 criterion 5 in the core: malformed,
// unknown, expired, revoked and a disabled actor's token each get NotAuthenticatedError (the guard
// answers all of them 401 unauthenticated), with a detail of its own.
func TestAuthenticateRefusesEveryBadTokenTheSameWay(t *testing.T) {
	ctx := context.Background()
	h := harness.NewCore(t)
	revoked, expired := issue(t, h, "revoked"), issue(t, h, "expired")
	if _, err := h.RevokeCredential(ctx, ownerUI, ops.CredentialRevokeInput{ID: revoked.Credential.ID, Reason: "leaked"}); err != nil {
		t.Fatal(err)
	}
	details := map[string]bool{}
	check := func(secret string) {
		t.Helper()
		_, err := h.Authenticate(ctx, secret)
		details[notAuthenticated(t, err)] = true
	}
	check("ergon_nope")                  // malformed
	check(domain.NewSecret([32]byte{9})) // unknown
	check(revoked.Secret)
	h.Clock.Advance(domain.CredentialDefaultLife)
	check(expired.Secret)
	h2 := harness.NewCore(t)
	d := issue(t, h2, "disabled")
	if _, err := h2.DisableActor(ctx, ownerUI, ops.ActorDisableInput{Handle: harness.Agent(1).Handle}); err != nil {
		t.Fatal(err)
	}
	_, err := h2.Authenticate(ctx, d.Secret)
	details[notAuthenticated(t, err)] = true
	if len(details) != 5 {
		t.Errorf("want five details, one per kind: %v", details)
	}
}

func TestAuthenticateWritesLastUsedAtMostOnceAMinute(t *testing.T) {
	ctx := context.Background()
	h := harness.NewCore(t)
	issued := issue(t, h, "busy")
	lastUsed := func() *time.Time {
		t.Helper()
		if _, err := h.Authenticate(ctx, issued.Secret); err != nil {
			t.Fatal(err)
		}
		c, err := h.Store.Credential(ctx, issued.Credential.ID)
		if err != nil {
			t.Fatal(err)
		}
		return c.LastUsedAt
	}
	first := lastUsed()
	if first == nil || !first.Equal(h.Clock.Now()) {
		t.Fatalf("first use: last_used_at %v", first)
	}
	h.Clock.Advance(ops.LastUsedEvery - time.Second)
	if got := lastUsed(); !got.Equal(*first) {
		t.Errorf("used again within a minute: last_used_at moved to %v", got)
	}
	h.Clock.Advance(time.Second)
	if got := lastUsed(); !got.Equal(h.Clock.Now()) {
		t.Errorf("used a minute later: last_used_at %v, want %v", got, h.Clock.Now())
	}
}

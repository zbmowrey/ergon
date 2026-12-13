package harness

import (
	"context"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The tokens the refusal suite (TS-14) sends, made on a Core with its own clock.

var ownerUI = domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI, RequestID: "harness"} //nolint:gochecknoglobals // a fixed caller record

// BadTokens are a bearer of each kind that speaks for no one (S-02 criterion 5), by kind: missing
// (""), malformed, unknown, expired and revoked. Making the expired one moves h's clock two hours.
func BadTokens(t testing.TB, h Core) map[string]string {
	t.Helper()
	ctx := context.Background()
	expires := h.Clock.Now().Add(time.Hour)
	all := domain.AllCapabilities()
	expired := issue(t, h, domain.CredentialIssue{Actor: domain.OwnerHandle, Name: "expired", Scopes: all, ExpiresAt: &expires})
	revoked := issue(t, h, domain.CredentialIssue{Actor: domain.OwnerHandle, Name: "revoked", Scopes: all})
	cred, err := h.Authenticate(ctx, revoked)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.RevokeCredential(ctx, ownerUI, ops.CredentialRevokeInput{ID: cred.Credential, Reason: "TS-14"}); err != nil {
		t.Fatal(err)
	}
	h.Clock.Advance(2 * time.Hour)
	return map[string]string{
		"missing": "", "malformed": "ergon_not-a-token", "unknown": domain.NewSecret([32]byte{0xee}), "expired": expired, "revoked": revoked,
	}
}

// Token issues a token with scopes for a new agent handle holding caps (the owner's own when handle
// is the owner's) and returns its secret.
func Token(t testing.TB, h Core, handle string, caps, scopes []domain.Capability) string {
	t.Helper()
	if handle != domain.OwnerHandle {
		_, err := h.SaveActor(context.Background(), ownerUI, ops.ActorSaveInput{Actor: domain.ActorSave{
			Handle: handle, DisplayName: handle, Kind: domain.ActorAgent, AgentKind: new("test"), Capabilities: caps,
		}})
		if err != nil {
			t.Fatalf("harness: save %s: %v", handle, err)
		}
	}
	return issue(t, h, domain.CredentialIssue{Actor: handle, Name: "harness", Scopes: scopes})
}

// Lacking is, for each capability, a token whose actor lacks it and one whose scopes lack it.
func Lacking(t testing.TB, h Core) map[domain.Capability][2]string {
	t.Helper()
	out := map[domain.Capability][2]string{}
	for _, need := range domain.AllCapabilities() {
		out[need] = [2]string{
			Token(t, h, "lacks-"+string(need), Without(need), Without(need)),
			Token(t, h, "scope-"+string(need), domain.AllCapabilities(), Without(need)),
		}
	}
	return out
}

// Without is every capability but c.
func Without(c domain.Capability) []domain.Capability {
	var out []domain.Capability
	for _, x := range domain.AllCapabilities() {
		if x != c {
			out = append(out, x)
		}
	}
	return out
}

func issue(t testing.TB, h Core, in domain.CredentialIssue) string {
	t.Helper()
	got, err := h.IssueCredential(context.Background(), ownerUI, ops.CredentialIssueInput{Credential: in})
	if err != nil {
		t.Fatalf("harness: issue %s for %s: %v", in.Name, in.Actor, err)
	}
	return got.Secret
}

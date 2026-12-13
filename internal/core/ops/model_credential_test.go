package ops_test

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's credential family (TS-2, W2-14). It keeps every credential issued, by id; a call
// with a token is drawn with scopes, which narrow the actor (04#3.2).

// tokenCaller is setupCaller, sometimes with a token's scopes.
func tokenCaller(rt *rapid.T) domain.Caller {
	c := setupCaller(rt)
	if rapid.Bool().Draw(rt, "with a token") {
		c.Scopes = rapid.SliceOfNDistinct(rapid.SampledFrom(domain.AllCapabilities()), 1, 6, func(c domain.Capability) domain.Capability { return c }).Draw(rt, "scopes")
	}
	return c
}

// may is the refusal step 2 gives c for capability need, scopes included, or "".
func (m *model) may(rt *rapid.T, c domain.Caller, need domain.Capability) domain.Code {
	if code := m.admits(rt, c, need); code != "" || (c.Scopes != nil && !slices.Contains(c.Scopes, need)) {
		return domain.CodeForbidden
	}
	return ""
}

func (m *model) credentialIssue(rt *rapid.T) {
	c := tokenCaller(rt)
	in := ops.CredentialIssueInput{Credential: domain.CredentialIssue{
		Actor:  rapid.SampledFrom([]string{"agent-1", domain.OwnerHandle, "worker-1", domain.SystemHandle, "nobody", "Bad"}).Draw(rt, "actor"),
		Name:   rapid.SampledFrom([]string{"laptop", "ci", " "}).Draw(rt, "name"),
		Scopes: rapid.SliceOfDistinct(rapid.SampledFrom(domain.AllCapabilities()), func(c domain.Capability) domain.Capability { return c }).Draw(rt, "scopes"),
	}}
	if rapid.IntRange(0, 4).Draw(rt, "with an expiry") == 0 {
		in.Credential.ExpiresAt = new(m.h.Clock.Now().Add(rapid.SampledFrom([]time.Duration{time.Hour, -time.Hour, 401 * 24 * time.Hour}).Draw(rt, "life")))
	}
	known := m.actorsKnown(rt)
	before := m.written()
	got, err := m.h.IssueCredential(context.Background(), c, in)
	code := m.may(rt, c, domain.CapAdmin)
	if code == "" {
		code = codeOf(domain.CheckCredentialIssue(in.Credential))
	}
	a, ok := known[in.Credential.Actor]
	if code == "" && !ok {
		code = domain.CodeNotFound
	}
	var want domain.Credential
	if code == "" {
		secret := got.Secret
		if secret == "" { // refused: the rule needs a secret of the format, never this one
			secret = domain.NewSecret([32]byte{})
		}
		var refusal error
		want, refusal = domain.IssueCredential(a, in.Credential, domain.Issue{ID: got.Credential.ID, Secret: secret, By: c.ActorID, At: m.h.Clock.Now()})
		code = codeOf(refusal)
	}
	if code == "" && slices.ContainsFunc(m.creds, func(h domain.Credential) bool { return h.Actor == a.ID && h.Name == want.Name && h.RevokedAt == nil }) {
		code = domain.CodeDuplicate
	}
	switch {
	case code != "":
		refusedWith(rt, "credential.issue", err, code)
		m.nothingWritten(rt, before, "a refused credential.issue")
	case err != nil || !domain.SecretWellFormed(got.Secret) || !reflect.DeepEqual(got.Credential, want):
		rt.Fatalf("credential.issue answered %+v (error %v); want %+v and a secret", got, err, want)
	default:
		m.oneEvent(rt, before, ops.OpCredentialIssue, domain.EntityCredential)
		m.creds = append(m.creds, want)
	}
}

func (m *model) credentialList(rt *rapid.T) {
	c := tokenCaller(rt)
	before := m.written()
	got, err := m.h.ListCredentials(context.Background(), c)
	m.nothingWritten(rt, before, "credential.list")
	if code := m.may(rt, c, domain.CapRead); code != "" {
		refusedWith(rt, "credential.list", err, code)
		return
	}
	var want []uuid.UUID
	for _, x := range slices.Backward(m.creds) { // issued in id order, so newest first is the reverse
		if m.may(rt, c, domain.CapAdmin) == "" || x.Actor == c.ActorID {
			want = append(want, x.ID)
		}
	}
	ids := make([]uuid.UUID, 0, len(got))
	for _, x := range got {
		ids = append(ids, x.ID)
	}
	if err != nil || !slices.Equal(ids, want) {
		rt.Fatalf("credential.list answered %v (error %v); want %v", ids, err, want)
	}
}

func (m *model) credentialRevoke(rt *rapid.T) {
	c := tokenCaller(rt)
	id := uuid.Nil
	if len(m.creds) > 0 && rapid.IntRange(0, 4).Draw(rt, "a known credential") > 0 {
		id = m.creds[rapid.IntRange(0, len(m.creds)-1).Draw(rt, "credential")].ID
	}
	reason := rapid.SampledFrom([]string{"leaked", "rotated", " "}).Draw(rt, "reason")
	before := m.written()
	got, err := m.h.RevokeCredential(context.Background(), c, ops.CredentialRevokeInput{ID: id, Reason: reason})
	code := m.may(rt, c, domain.CapRead)
	if code == "" && reason == " " {
		code = domain.CodeValidationFailed
	}
	i := slices.IndexFunc(m.creds, func(x domain.Credential) bool { return x.ID == id })
	if code == "" && i < 0 {
		code = domain.CodeNotFound
	}
	if code == "" && m.may(rt, c, domain.CapAdmin) != "" && m.creds[i].Actor != c.ActorID {
		code = domain.CodeForbidden
	}
	var want domain.Credential
	var changed bool
	if code == "" {
		want, changed = domain.RevokeCredential(m.creds[i], c.ActorID, reason, m.h.Clock.Now())
	}
	switch {
	case code != "":
		refusedWith(rt, "credential.revoke", err, code)
		m.nothingWritten(rt, before, "a refused credential.revoke")
	case err != nil || !reflect.DeepEqual(got, want):
		rt.Fatalf("credential.revoke answered %+v (error %v); want %+v", got, err, want)
	case !changed:
		m.nothingWritten(rt, before, "revoking a revoked credential")
	default:
		m.oneEvent(rt, before, ops.OpCredentialRevoke, domain.EntityCredential)
		m.creds[i] = want
	}
}

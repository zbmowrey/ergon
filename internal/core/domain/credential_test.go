package domain_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

var credAt = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

func secretOf(b byte) string {
	var r [32]byte
	for i := range r {
		r[i] = b + byte(i)
	}
	return domain.NewSecret(r)
}

func TestSecretFormat(t *testing.T) {
	s := secretOf(7)
	if len(s) != domain.SecretLen || !strings.HasPrefix(s, "ergon_") || !domain.SecretWellFormed(s) {
		t.Fatalf("NewSecret = %q (len %d), well formed %v", s, len(s), domain.SecretWellFormed(s))
	}
	if secretOf(8) == s {
		t.Error("two random values made one secret")
	}
	typo := []byte(s)
	typo[10] ^= 1
	for _, bad := range []string{"", "ergon_", s[:len(s)-1], s + "x", "ERGON_" + s[6:], string(typo), strings.Replace(s, "_", "-", 1)} {
		if domain.SecretWellFormed(bad) {
			t.Errorf("SecretWellFormed(%q) = true", bad)
		}
	}
	if h := domain.SecretHash(s); len(h) != 64 || h == domain.SecretHash(secretOf(8)) || strings.Contains(h, s) {
		t.Errorf("SecretHash = %q", h)
	}
}

func TestCheckCredentialIssue(t *testing.T) {
	good := domain.CredentialIssue{Actor: "worker-1", Name: "worker-1 on the laptop", Scopes: []domain.Capability{domain.CapRead}}
	if err := domain.CheckCredentialIssue(good); err != nil {
		t.Fatalf("good input refused: %v", err)
	}
	for field, in := range map[string]domain.CredentialIssue{
		"actor":  {Actor: "Not A Handle", Name: "x", Scopes: good.Scopes},
		"name":   {Actor: "worker-1", Name: "two\nlines", Scopes: good.Scopes},
		"scopes": {Actor: "worker-1", Name: "x", Scopes: []domain.Capability{"everything"}},
	} {
		refusedOn(t, domain.CheckCredentialIssue(in), domain.CodeValidationFailed, field)
	}
	refusedOn(t, domain.CheckCredentialIssue(domain.CredentialIssue{Actor: "worker-1", Name: "x"}), domain.CodeValidationFailed, "scopes")
}

func credActor() domain.Actor {
	return domain.Actor{
		ID: uuid.Must(uuid.NewV7()), Handle: "worker-1", Kind: domain.ActorAgent,
		Capabilities: []domain.Capability{domain.CapRead, domain.CapConsume},
	}
}

func TestIssueCredential(t *testing.T) {
	a, id, by, secret := credActor(), uuid.Must(uuid.NewV7()), domain.OwnerActorID(), secretOf(1)
	is := domain.Issue{ID: id, Secret: secret, By: by, At: credAt}
	in := domain.CredentialIssue{Actor: a.Handle, Name: "w1", Scopes: []domain.Capability{domain.CapConsume, domain.CapRead, domain.CapRead}}
	c, err := domain.IssueCredential(a, in, is)
	want := domain.Credential{
		ID: id, Actor: a.ID, Name: "w1", Scopes: []domain.Capability{domain.CapRead, domain.CapConsume}, Prefix: secret[:12],
		SecretHash: domain.SecretHash(secret), CreatedAt: credAt, CreatedBy: by, ExpiresAt: credAt.Add(180 * 24 * time.Hour),
	}
	if err != nil || !reflect.DeepEqual(c, want) {
		t.Fatalf("IssueCredential:\n got %+v %v\nwant %+v", c, err, want)
	}
	if !c.Live(credAt) || c.Live(c.ExpiresAt) {
		t.Error("a new credential is live until it expires, and not at its expiry")
	}
	in.ExpiresAt = new(credAt.Add(400 * 24 * time.Hour))
	if c, ierr := domain.IssueCredential(a, in, is); ierr != nil || !c.ExpiresAt.Equal(*in.ExpiresAt) {
		t.Errorf("expiry at the limit: %v %v", c.ExpiresAt, ierr)
	}
	for _, at := range []time.Time{credAt, credAt.Add(-time.Second), credAt.Add(400*24*time.Hour + time.Microsecond)} {
		in.ExpiresAt = &at
		_, ierr := domain.IssueCredential(a, in, is)
		refusedOn(t, ierr, domain.CodeValidationFailed, "expires_at")
	}
	in.ExpiresAt = nil
	in.Scopes = []domain.Capability{domain.CapAdmin}
	_, err = domain.IssueCredential(a, in, is)
	refusedOn(t, err, domain.CodeValidationFailed, "scopes")
	in.Scopes = []domain.Capability{domain.CapRead}
	system := domain.BuiltinActors(credAt)[0]
	_, err = domain.IssueCredential(system, in, is)
	refusedOn(t, err, domain.CodeValidationFailed, "actor")
	a.DisabledAt = &credAt
	_, err = domain.IssueCredential(a, in, is)
	refusedOn(t, err, domain.CodeValidationFailed, "actor")
}

func TestRevokeCredential(t *testing.T) {
	secret := secretOf(2)
	in := domain.CredentialIssue{Name: "w", Scopes: []domain.Capability{domain.CapRead}}
	c, err := domain.IssueCredential(credActor(), in, domain.Issue{ID: uuid.Must(uuid.NewV7()), Secret: secret, By: domain.OwnerActorID(), At: credAt})
	if err != nil {
		t.Fatal(err)
	}
	later := credAt.Add(time.Hour)
	r, changed := domain.RevokeCredential(c, domain.OwnerActorID(), "leaked", later)
	if !changed || r.Live(later) || *r.RevokedBy != domain.OwnerActorID() || *r.RevokeReason != "leaked" || !r.RevokedAt.Equal(later) {
		t.Fatalf("revoked: %+v %v", r, changed)
	}
	if again, changed := domain.RevokeCredential(r, c.Actor, "again", later.Add(time.Hour)); changed || !reflect.DeepEqual(again, r) {
		t.Errorf("revoking twice changed it: %+v", again)
	}
	changes := domain.CredentialChanges(&c, r)
	names := make([]string, 0, len(changes))
	for _, ch := range changes {
		names = append(names, ch.Field)
	}
	if !reflect.DeepEqual(names, []string{"revoked_at", "revoked_by", "revoke_reason"}) {
		t.Errorf("revoke changes: %v", names)
	}
	for _, ch := range domain.CredentialChanges(nil, c) {
		if ch.Field == "secret_hash" || strings.Contains(string(ch.After), c.SecretHash) || strings.Contains(string(ch.After), secret) {
			t.Errorf("an event of a new credential holds its secret: %+v", ch)
		}
	}
}

func TestEffectiveCapabilities(t *testing.T) {
	a := credActor()
	got := domain.EffectiveCapabilities(a, []domain.Capability{domain.CapAdmin, domain.CapConsume})
	if !reflect.DeepEqual(got, []domain.Capability{domain.CapConsume}) {
		t.Errorf("EffectiveCapabilities = %v", got)
	}
}

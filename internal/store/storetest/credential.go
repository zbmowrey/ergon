package storetest

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var credentialCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"CredentialRoundTripsAndIsRevoked", credentialRoundTrip},
	{"CredentialHashAndLiveNameAreUnique", credentialUnique},
	{"CredentialListIsNewestFirst", credentialList},
	{"CredentialTouchMovesForward", credentialTouch},
	{"CredentialMissingIsNotFound", credentialMissing},
}

// credential is a made-up credential of actor, issued by the owner at the given minute.
func credential(actor uuid.UUID, name string, minute int, seed byte) domain.Credential {
	var r [32]byte
	r[0] = seed
	secret := domain.NewSecret(r)
	return domain.Credential{
		ID: uuid.Must(uuid.NewV7()), Actor: actor, Name: name, Scopes: []domain.Capability{domain.CapRead, domain.CapConsume},
		Prefix: secret[:domain.PrefixLen], SecretHash: domain.SecretHash(secret), CreatedAt: at.Add(time.Duration(minute) * time.Minute),
		CreatedBy: domain.OwnerActorID(), ExpiresAt: at.Add(domain.CredentialDefaultLife),
	}
}

func putCredential(t *testing.T, s Subject, c domain.Credential) error {
	t.Helper()
	return unit(t, s, func(ctx context.Context) error { return s.Credentials.PutCredential(ctx, c) })
}

func credentialRoundTrip(t *testing.T, s Subject) {
	c := credential(domain.OwnerActorID(), "laptop", 0, 1)
	if err := putCredential(t, s, c); err != nil {
		t.Fatalf("PutCredential: %v", err)
	}
	ctx := context.Background()
	for _, read := range []func() (domain.Credential, error){
		func() (domain.Credential, error) { return s.Credentials.Credential(ctx, c.ID) },
		func() (domain.Credential, error) { return s.Credentials.CredentialByHash(ctx, c.SecretHash) },
	} {
		if got, err := read(); err != nil || !reflect.DeepEqual(got, c) {
			t.Fatalf("read back:\n got %+v %v\nwant %+v", got, err, c)
		}
	}
	revoked, _ := domain.RevokeCredential(c, domain.OwnerActorID(), "leaked", at.Add(time.Hour))
	changed := revoked
	changed.Name, changed.Scopes, changed.ExpiresAt = "another name", []domain.Capability{domain.CapAdmin}, at
	if err := putCredential(t, s, changed); err != nil {
		t.Fatalf("PutCredential revoked: %v", err)
	}
	if got, err := s.Credentials.Credential(ctx, c.ID); err != nil || !reflect.DeepEqual(got, revoked) {
		t.Fatalf("revoked (what it was issued with kept):\n got %+v %v\nwant %+v", got, err, revoked)
	}
}

func credentialUnique(t *testing.T, s Subject) {
	c := credential(domain.OwnerActorID(), "laptop", 0, 1)
	if err := putCredential(t, s, c); err != nil {
		t.Fatal(err)
	}
	sameHash := credential(domain.OwnerActorID(), "other", 1, 1)
	if err := putCredential(t, s, sameHash); err == nil {
		t.Error("a second credential with a secret in use was stored")
	}
	if err := putCredential(t, s, credential(domain.OwnerActorID(), "laptop", 1, 2)); err == nil {
		t.Error("a second live credential with one name of one actor was stored")
	}
	revoked, _ := domain.RevokeCredential(c, domain.OwnerActorID(), "rotated", at)
	if err := putCredential(t, s, revoked); err != nil {
		t.Fatal(err)
	}
	if err := putCredential(t, s, credential(domain.OwnerActorID(), "laptop", 1, 3)); err != nil {
		t.Errorf("a name whose credential is revoked could not be used again: %v", err)
	}
	if err := putCredential(t, s, credential(domain.SystemActorID(), "system", 2, 4)); err == nil {
		t.Error("a credential for the system actor was stored (A-4)")
	}
}

func credentialList(t *testing.T, s Subject) {
	w := worker("worker-1")
	if err := putActor(t, s, w); err != nil {
		t.Fatal(err)
	}
	old, mid, last := credential(domain.OwnerActorID(), "a", 0, 1), credential(w.ID, "b", 1, 2), credential(domain.OwnerActorID(), "c", 2, 3)
	for _, c := range []domain.Credential{mid, last, old} {
		if err := putCredential(t, s, c); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	names := func(actor *uuid.UUID) []string {
		all, err := s.Credentials.Credentials(ctx, actor)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, c := range all {
			out = append(out, c.Name)
		}
		return out
	}
	owner := domain.OwnerActorID()
	if got := names(nil); !reflect.DeepEqual(got, []string{"c", "b", "a"}) {
		t.Errorf("every credential: %v", got)
	}
	if got := names(&owner); !reflect.DeepEqual(got, []string{"c", "a"}) {
		t.Errorf("the owner's: %v", got)
	}
}

func credentialTouch(t *testing.T, s Subject) {
	c := credential(domain.OwnerActorID(), "laptop", 0, 1)
	if err := putCredential(t, s, c); err != nil {
		t.Fatal(err)
	}
	touch := func(when time.Time) *time.Time {
		t.Helper()
		if err := unit(t, s, func(ctx context.Context) error { return s.Credentials.TouchCredential(ctx, c.ID, when) }); err != nil {
			t.Fatal(err)
		}
		got, err := s.Credentials.Credential(context.Background(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.LastUsedAt
	}
	later := at.Add(time.Hour)
	if got := touch(later); got == nil || !got.Equal(later) {
		t.Fatalf("first use: %v", got)
	}
	if got := touch(at); got == nil || !got.Equal(later) {
		t.Errorf("an older use moved last_used_at back: %v", got)
	}
}

func credentialMissing(t *testing.T, s Subject) {
	ctx := context.Background()
	if _, err := s.Credentials.Credential(ctx, uuid.Must(uuid.NewV7())); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("Credential: want ErrNotFound, got %v", err)
	}
	if _, err := s.Credentials.CredentialByHash(ctx, domain.SecretHash("nothing")); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("CredentialByHash: want ErrNotFound, got %v", err)
	}
}

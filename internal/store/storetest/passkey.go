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

var passkeyCases = []struct { //nolint:gochecknoglobals // the suite's table of cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"PasskeyKeepsItsKeyAndMovesItsCounter", passkeyRoundTrip},
	{"PasskeyChallengeIsUsedOnce", passkeyChallengeOnce},
	{"PasskeyDropsOldUnusedChallenges", passkeyDropsOld},
}

func laptop() domain.Passkey {
	return domain.Passkey{ID: uuid.New(), Name: "laptop", CredentialID: []byte("one"), PublicKey: bytesOf(4, 65), CreatedAt: setAt}
}

func bytesOf(b byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}

func inUnit(t *testing.T, s Subject, fn func(ctx context.Context) error) {
	t.Helper()
	if err := s.Unit.Do(context.Background(), fn); err != nil {
		t.Fatal(err)
	}
}

func passkeyRoundTrip(t *testing.T, s Subject) {
	k := laptop()
	other := domain.Passkey{ID: uuid.New(), Name: "phone", CredentialID: []byte("two"), PublicKey: bytesOf(5, 65), CreatedAt: setAt.Add(time.Hour)}
	inUnit(t, s, func(ctx context.Context) error {
		return errors.Join(s.Passkeys.PutPasskey(ctx, k), s.Passkeys.PutPasskey(ctx, other))
	})
	used, removed := setAt.Add(time.Minute), setAt.Add(2*time.Minute)
	changed := k
	changed.Name, changed.PublicKey = "another name", bytesOf(9, 65) // neither is ever written again
	changed.SignCount, changed.LastUsedAt, changed.RemovedAt = 7, &used, &removed
	inUnit(t, s, func(ctx context.Context) error { return s.Passkeys.PutPasskey(ctx, changed) })
	k.SignCount, k.LastUsedAt, k.RemovedAt = 7, &used, &removed
	inUnit(t, s, func(ctx context.Context) error {
		got, err := s.Passkeys.Passkeys(ctx)
		if want := []domain.Passkey{k, other}; !reflect.DeepEqual(got, want) {
			t.Errorf("passkeys = %+v, want %+v", got, want)
		}
		return err
	})
	twin := domain.Passkey{ID: uuid.New(), Name: "twin", CredentialID: []byte("one"), PublicKey: bytesOf(6, 65), CreatedAt: setAt}
	if err := s.Unit.Do(context.Background(), func(ctx context.Context) error { return s.Passkeys.PutPasskey(ctx, twin) }); err == nil {
		t.Error("a second passkey with one credential id was kept")
	}
}

func passkeyChallengeOnce(t *testing.T, s Subject) {
	k := laptop()
	c := domain.PasskeyChallenge{
		Challenge: bytesOf(1, 32), Nonce: bytesOf(2, 32), Op: "task.decide_approval", Entity: new(uuid.New()), CreatedAt: setAt, ExpiresAt: setAt.Add(time.Minute),
	}
	used := setAt.Add(time.Second)
	inUnit(t, s, func(ctx context.Context) error {
		return errors.Join(s.Passkeys.PutPasskey(ctx, k), s.Passkeys.InsertPasskeyChallenge(ctx, c))
	})
	inUnit(t, s, func(ctx context.Context) error {
		got, err := s.Passkeys.PasskeyChallenge(ctx, c.Challenge)
		if !reflect.DeepEqual(got, c) {
			t.Errorf("challenge = %+v, want %+v", got, c)
		}
		return errors.Join(err, s.Passkeys.UsePasskeyChallenge(ctx, c.Challenge, k.ID, used))
	})
	c.UsedAt, c.PasskeyID = &used, &k.ID
	inUnit(t, s, func(ctx context.Context) error {
		if got, err := s.Passkeys.PasskeyChallenge(ctx, c.Challenge); err != nil || !reflect.DeepEqual(got, c) {
			t.Errorf("used challenge = %+v, %v, want %+v", got, err, c)
		}
		if err := s.Passkeys.UsePasskeyChallenge(ctx, c.Challenge, k.ID, used); !errors.Is(err, ops.ErrNotFound) {
			t.Errorf("a second use: %v, want ErrNotFound", err)
		}
		if _, err := s.Passkeys.PasskeyChallenge(ctx, bytesOf(3, 32)); !errors.Is(err, ops.ErrNotFound) {
			t.Errorf("an unknown challenge: %v, want ErrNotFound", err)
		}
		return nil
	})
}

func passkeyDropsOld(t *testing.T, s Subject) {
	k := laptop()
	until := setAt.Add(time.Minute)
	of := func(b byte, op string, ends time.Time) domain.PasskeyChallenge {
		return domain.PasskeyChallenge{Challenge: bytesOf(b, 32), Nonce: []byte{}, Op: op, CreatedAt: setAt, ExpiresAt: ends}
	}
	inUnit(t, s, func(ctx context.Context) error {
		err := s.Passkeys.PutPasskey(ctx, k)
		for _, c := range []domain.PasskeyChallenge{of(1, "a", until), of(2, "a", until.Add(time.Second)), of(3, "b", until), of(4, "a", until)} {
			err = errors.Join(err, s.Passkeys.InsertPasskeyChallenge(ctx, c))
		}
		return errors.Join(err, s.Passkeys.UsePasskeyChallenge(ctx, bytesOf(4, 32), k.ID, setAt), s.Passkeys.DropPasskeyChallenges(ctx, "a", until))
	})
	inUnit(t, s, func(ctx context.Context) error {
		for b, kept := range map[byte]bool{1: false, 2: true, 3: true, 4: true} {
			if _, err := s.Passkeys.PasskeyChallenge(ctx, bytesOf(b, 32)); (err == nil) != kept || (err != nil && !errors.Is(err, ops.ErrNotFound)) {
				t.Errorf("challenge %d: %v, want kept %v", b, err, kept)
			}
		}
		return nil
	})
}

package storetest

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Subject is one store under test: its storage ports and the unit of work its rows join.
type Subject struct {
	Unit        ops.UnitOfWork
	Tasks       ops.TaskStore
	Actors      ops.ActorStore
	Lanes       ops.LaneStore
	Tags        ops.TagStore
	Attachments ops.AttachmentStore
	Blobs       ops.Blobs
	Links       ops.LinkStore
	Comments    ops.CommentStore
	Attempts    ops.AttemptStore
	Questions   ops.QuestionStore
	Queue       ops.Queue
	Events      ops.EventStore
	Idempotency ops.IdempotencyStore
	Settings    ops.SettingStore
	Credentials ops.CredentialStore
	Views       ops.ViewStore
	Runs        ops.RunStore
	Passkeys    ops.PasskeyStore
}

// Run runs the contract suite, its cases in parallel. newSubject returns a store with no rows; it is
// called once per case.
func Run(t *testing.T, newSubject func(t *testing.T) Subject) {
	t.Helper()
	cases := []struct {
		name string
		fn   func(t *testing.T, s Subject)
	}{
		{"UnitCommitsOnSuccess", unitCommits},
		{"UnitRollsBackOnError", unitRollsBack},
		{"UnitRollsBackOnPanic", unitRollsBackOnPanic},
		{"UnitReadsItsOwnWrites", unitReadsOwnWrites},
	}
	cases = append(cases, taskCases...)
	cases = append(cases, taskListCases...)
	cases = append(cases, searchCases...)
	cases = append(cases, actorCases...)
	cases = append(cases, laneCases...)
	cases = append(cases, tagCases...)
	cases = append(cases, attachmentCases...)
	cases = append(cases, linkCases...)
	cases = append(cases, commentCases...)
	cases = append(cases, attemptCases...)
	cases = append(cases, questionCases...)
	cases = append(cases, summaryCases...)
	cases = append(cases, credentialCases...)
	cases = append(cases, viewCases...)
	cases = append(cases, runCases...)
	cases = append(cases, passkeyCases...)
	cases = append(cases, eventCases...)
	cases = append(cases, coreCases...)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			c.fn(t, newSubject(t))
		})
	}
}

var errBoom = errors.New("storetest: the unit's function failed")

// The unit-of-work cases write settings: the one table whose rows a test may write freely.

var setAt = time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // a fixed test time; time.Time cannot be a const

func put(ctx context.Context, s Subject, key string) error {
	return s.Settings.PutSetting(ctx, key, json.RawMessage(`"v"`), setAt)
}

func committed(t *testing.T, s Subject, key string) {
	t.Helper()
	if err := s.Unit.Do(context.Background(), func(ctx context.Context) error { return put(ctx, s, key) }); err != nil {
		t.Fatalf("PutSetting: %v", err)
	}
}

func present(t *testing.T, s Subject, key string) bool {
	t.Helper()
	_, err := s.Settings.Setting(context.Background(), key)
	if err != nil && !errors.Is(err, ops.ErrNotFound) {
		t.Fatalf("Setting(%s): %v", key, err)
	}
	return err == nil
}

func unitCommits(t *testing.T, s Subject) {
	committed(t, s, "test.kept")
	if !present(t, s, "test.kept") {
		t.Fatal("a committed unit's row is missing")
	}
}

func unitRollsBack(t *testing.T, s Subject) {
	committed(t, s, "test.kept")
	err := s.Unit.Do(context.Background(), func(ctx context.Context) error {
		if err := put(ctx, s, "test.lost"); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("Do: want the function's error, got %v", err)
	}
	if present(t, s, "test.lost") {
		t.Fatal("a failed unit's row survived (rule OP-3)")
	}
	if !present(t, s, "test.kept") {
		t.Fatal("the row committed before was lost")
	}
}

func unitRollsBackOnPanic(t *testing.T, s Subject) {
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("Do swallowed the panic")
			}
		}()
		_ = s.Unit.Do(context.Background(), func(ctx context.Context) error {
			if err := put(ctx, s, "test.lost"); err != nil {
				return err
			}
			panic("storetest: the unit's function panicked")
		})
	}()
	if present(t, s, "test.lost") {
		t.Fatal("a panicking unit's row survived")
	}
}

func unitReadsOwnWrites(t *testing.T, s Subject) {
	err := s.Unit.Do(context.Background(), func(ctx context.Context) error {
		if err := put(ctx, s, "test.own"); err != nil {
			return err
		}
		_, err := s.Settings.Setting(ctx, "test.own")
		return err
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
}

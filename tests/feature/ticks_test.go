package feature_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"

	"github.com/zbmowrey/ergon/bootstrap"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// B4 (01#13, task W1-09): the lease-sweep tick runs every 30 s in the server only, housekeeping
// hourly in the worker only, each with a working query, each by name; the sweep (W4-01) reads
// no expired attempts during its grace after a start.

func TestTheTicksAreRegisteredWhereTheyRun(t *testing.T) {
	server := laravel.Host{Kind: laravel.HostServer}
	worker := laravel.Host{Kind: laravel.HostWorker, Connection: "database", Queues: []string{"default"}}
	command := laravel.Host{Kind: laravel.HostCommand, Command: "reverb:start"}

	ticks := map[string]laravel.Tick{}
	for _, tick := range bootstrap.Options().Ticks {
		ticks[tick.Name] = tick
	}
	cases := []struct {
		name  string
		every time.Duration
		runs  laravel.Host
		skips []laravel.Host
	}{
		{"lease-sweep", 30 * time.Second, server, []laravel.Host{worker, command}},
		{"housekeeping", time.Hour, worker, []laravel.Host{server, command}},
	}
	if len(ticks) != len(cases) {
		t.Errorf("want %d ticks, got %d", len(cases), len(ticks))
	}
	for _, c := range cases {
		tick, ok := ticks[c.name]
		if !ok {
			t.Errorf("tick %s is not registered", c.name)
			continue
		}
		if tick.Every != c.every {
			t.Errorf("%s runs every %s, want %s", c.name, tick.Every, c.every)
		}
		if !tick.When(c.runs) {
			t.Errorf("%s does not run in %+v", c.name, c.runs)
		}
		for _, h := range c.skips {
			if tick.When(h) {
				t.Errorf("%s runs in %+v too", c.name, h)
			}
		}
	}
}

// countingAttempts counts the sweep's reads of expired attempts and runs each on the real store.
type countingAttempts struct {
	ops.AttemptStore
	reads atomic.Int32
}

func (c *countingAttempts) ExpiredAttempts(ctx context.Context, now time.Time, limit int) ([]domain.Attempt, error) {
	c.reads.Add(1)
	return c.AttemptStore.ExpiredAttempts(ctx, now, limit)
}

func TestTheLeaseSweepWaitsOutItsGraceThenSweeps(t *testing.T) {
	client := tests.New(t)
	s := services.From(client.Context())
	attempts := &countingAttempts{AttemptStore: s.Ports.Attempts}
	s.Core = rebuild(t, s, func(p *ops.Ports) { p.Attempts = attempts })
	s.StartedAt = time.Now()

	if err := client.Tick("lease-sweep"); err != nil {
		t.Fatal(err)
	}
	if n := attempts.reads.Load(); n != 0 {
		t.Fatalf("the sweep read expired attempts %d times during its grace after a start; want none", n)
	}

	s.StartedAt = time.Now().Add(-301 * time.Second) // lease.heartbeat_seconds is 300
	if err := client.Tick("lease-sweep"); err != nil {
		t.Fatal(err)
	}
	if n := attempts.reads.Load(); n != 1 {
		t.Fatalf("after the grace the sweep read expired attempts %d times; want 1", n)
	}
}

// TestHousekeepingPrunesExpiredKeys: IK-7. A key past its retention leaves the database, a younger
// one stays.
func TestHousekeepingPrunesExpiredKeys(t *testing.T) {
	client := tests.New(t)
	ctx, keys := client.Context(), services.From(client.Context()).Ports.Idempotency
	owner, now := domain.OwnerActorID(), time.Now()
	for key, age := range map[string]time.Duration{"old": ops.IdempotencyRetention + time.Minute, "young": ops.IdempotencyRetention - time.Minute} {
		r := ops.IdempotencyRecord{Actor: owner, Key: key, Operation: ops.OpRunReport, Answer: []byte("{}"), CreatedAt: now.Add(-age)}
		if err := keys.PutIdempotencyRecord(ctx, r); err != nil {
			t.Fatal(err)
		}
	}

	if err := client.Tick("housekeeping"); err != nil {
		t.Fatal(err)
	}
	if _, err := keys.IdempotencyRecord(ctx, owner, "old"); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("the expired key: %v; want it deleted", err)
	}
	if _, err := keys.IdempotencyRecord(ctx, owner, "young"); err != nil {
		t.Errorf("the young key: %v", err)
	}
}

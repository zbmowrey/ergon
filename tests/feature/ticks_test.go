package feature_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"

	"github.com/zbmowrey/ergon/bootstrap"
	"github.com/zbmowrey/ergon/commands"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// B4 (01#13, task W1-09): the lease-sweep tick runs every 30 s in the server only, housekeeping
// hourly in the worker only, each with a working query, each by name; the sweep does nothing
// during its grace after a start.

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

// countingProbes counts the ticks' queries and runs each on the real store.
type countingProbes struct {
	ops.ProbeStore
	counts atomic.Int32
}

func (c *countingProbes) CountProbes(ctx context.Context) (int, error) {
	c.counts.Add(1)
	return c.ProbeStore.CountProbes(ctx)
}

func countTicks(t *testing.T, s *services.Services) *countingProbes {
	t.Helper()
	probes := &countingProbes{ProbeStore: s.Ports.Probes}
	s.Core = rebuild(t, s, func(p *ops.Ports) { p.Probes = probes })
	return probes
}

func TestTheLeaseSweepWaitsOutItsGraceThenRunsItsQuery(t *testing.T) {
	client := tests.New(t)
	probes := countTicks(t, services.From(client.Context()))
	writeProbe(t, client)

	if err := client.Tick("lease-sweep"); err != nil {
		t.Fatal(err)
	}
	if n := probes.counts.Load(); n != 0 {
		t.Fatalf("the sweep ran %d queries during its grace after a start; want none", n)
	}

	client.Travel(commands.SweepGrace + time.Second)
	if err := client.Tick("lease-sweep"); err != nil {
		t.Fatal(err)
	}
	if n := probes.counts.Load(); n != 1 {
		t.Fatalf("after the grace the sweep ran %d queries; want 1", n)
	}
}

func TestHousekeepingRunsItsQuery(t *testing.T) {
	client := tests.New(t)
	probes := countTicks(t, services.From(client.Context()))

	if err := client.Tick("housekeeping"); err != nil {
		t.Fatal(err)
	}
	if n := probes.counts.Load(); n != 1 {
		t.Fatalf("housekeeping ran %d queries; want 1", n)
	}
}

package ops_test

import (
	"context"
	"flag"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestPropertyModelCatchesPlantedBreaks is the model's canary (W2-41): each planted break of a rule
// of E2.3 must fail the short run, and the failure must name the rule (caught, a regexp: a break
// may first show in another way, such as a retry answered differently). The breaks are ports that misbehave, so the
// core under test is the one that ships.
func TestPropertyModelCatchesPlantedBreaks(t *testing.T) {
	setRapidFlags(t, map[string]string{"rapid.nofailfile": "true", "rapid.shrinktime": "1s", "rapid.seed": "82", "rapid.checks": "300"})
	cases := map[string]struct {
		change func(*ops.Ports)
		caught string
	}{
		"a transition outside the table": {
			func(p *ops.Ports) { p.Events = offTable{p.Events} }, "a transition outside the table",
		},
		"two events for one change": {
			func(p *ops.Ports) { p.Events = twice{p.Events} }, "wrote 2 events and 1 signals for one change",
		},
		"an event for a replayed call": {
			func(p *ops.Ports) { p.Idempotency = forgetful{p.Idempotency} },
			"a replayed task.create|want refusal idempotency_conflict", // an event, another answer, or no conflict
		},
		"an event for a refused call": {
			func(p *ops.Ports) { p.Unit = leaky{p.Unit, p.Events} }, "a refused [a-z._]+ wrote 1 events",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rec := &recorder{name: t.Name()}
			rapid.Check(rec, modelProperty(t, c.change))
			if !rec.failed || !regexp.MustCompile(c.caught).MatchString(rec.out.String()) {
				t.Errorf("the planted break was not caught with %q; the run said:\n%s", c.caught, rec.out.String())
			}
		})
	}
}

// setRapidFlags sets rapid's flags for this test only. The planted breaks write no fail files
// (a kept file would be replayed by the real model's runs) and shrink for a second at most: the
// canary needs the failure, not the smallest case. A fixed seed (and 300 checks, three times the
// default, as margin for a change of the model) makes the run the same every time: with rapid's
// random seed a short run sometimes never replayed a task.create and missed the planted break.
// A new action changes what a seed draws: seed 41 stopped replaying one once task.search joined (W3-06), 43 once
// attachment.update did (W3-05), 54 once the queue and attempt actions and attachment.remove joined (W4-01), 55 once attempt.get and attempt.list did 63 once attempt.finish also had (W4-05) 68 once the review actions did (W4-07) 79 once attempt.nudge, the question actions and W4-08 had joined (W4-09) 80 once attempt.record_usage, actor.hold and actor.unhold had (W4-11) and 82 once run.report had (ERG-1637).
func setRapidFlags(t *testing.T, values map[string]string) {
	t.Helper()
	for name, v := range values {
		f := flag.Lookup(name)
		if f == nil {
			t.Fatalf("rapid has no flag %s", name)
		}
		was := f.Value.String()
		if err := f.Value.Set(v); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Value.Set(was) })
	}
}

// recorder is the test rapid reports to: it keeps what rapid says and that it failed, so a
// planted break can fail the run without failing this test.
type recorder struct {
	name   string
	failed bool
	out    strings.Builder
}

func (r *recorder) Helper()                   {}
func (r *recorder) Name() string              { return r.name }
func (r *recorder) Logf(f string, a ...any)   { fmt.Fprintf(&r.out, f+"\n", a...) }
func (r *recorder) Log(a ...any)              { fmt.Fprintln(&r.out, a...) }
func (r *recorder) Skipf(f string, a ...any)  { r.Errorf("skipped: "+f, a...) }
func (r *recorder) Skip(a ...any)             { r.Error(append([]any{"skipped:"}, a...)...) }
func (r *recorder) SkipNow()                  { r.Error("skipped") }
func (r *recorder) Errorf(f string, a ...any) { r.failed = true; r.Logf(f, a...) }
func (r *recorder) Error(a ...any)            { r.failed = true; r.Log(a...) }
func (r *recorder) Fatalf(f string, a ...any) { r.Errorf(f, a...) }
func (r *recorder) Fatal(a ...any)            { r.Error(a...) }
func (r *recorder) FailNow()                  { r.failed = true }
func (r *recorder) Fail()                     { r.failed = true }
func (r *recorder) Failed() bool              { return r.failed }

// offTable records task.create as moving the task to ready: T-01 goes to inbox only.
type offTable struct{ ops.EventStore }

func (o offTable) AppendEvent(ctx context.Context, e domain.Event) (int64, error) {
	ready := domain.StatusReady
	e.ToStatus = &ready
	return o.EventStore.AppendEvent(ctx, e)
}

// twice records every event two times.
type twice struct{ ops.EventStore }

func (w twice) AppendEvent(ctx context.Context, e domain.Event) (int64, error) {
	if _, err := w.EventStore.AppendEvent(ctx, e); err != nil {
		return 0, err
	}
	return w.EventStore.AppendEvent(ctx, e)
}

// forgetful never finds a key's record, so a retry runs again.
type forgetful struct{ ops.IdempotencyStore }

func (forgetful) IdempotencyRecord(context.Context, uuid.UUID, string) (ops.IdempotencyRecord, error) {
	return ops.IdempotencyRecord{}, ops.ErrNotFound
}

// leaky commits a unit that was refused, with an event in it, and still answers the refusal.
type leaky struct {
	ops.UnitOfWork
	events ops.EventStore
}

func (l leaky) Do(ctx context.Context, fn func(context.Context) error) error {
	var refusal error
	err := l.UnitOfWork.Do(ctx, func(ctx context.Context) error {
		err := fn(ctx)
		if _, ok := domain.RefusalOf(err); !ok {
			return err
		}
		refusal = err
		_, err = l.events.AppendEvent(ctx, domain.Event{Action: ops.OpTaskCreate, Entity: domain.EntityTask})
		return err
	})
	if err != nil {
		return err
	}
	return refusal
}

package ops_test

import (
	"slices"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// W6-01 (O-08 criteria 1 and 3, core; P6-a): a claim with no heartbeat past lease.late_after_seconds
// reads stuck on task.get, task.list, task.search and task.bundle, with the reason in words; the
// attention filter finds it, and one heartbeat clears it.
func TestO08_AC1_AStalledClaimIsStuckOnEveryReadUntilItBeats(t *testing.T) {
	r := newQueueRig(t)
	quiet := r.ready("quiet one", "opus", domain.PriorityNormal)
	r.ready("busy one", "sonnet", domain.PriorityNormal)
	a := r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	r.h.Clock.Advance(14 * time.Minute)

	got, err := r.h.GetTaskWith(r.ctx, ownerOnUI, quiet.Key, nil)
	if err != nil || got.Flags.Attention != domain.AttentionStuck || got.Flags.Flags[0].Message != "no heartbeat for 14 min" {
		t.Fatalf("task.get: %+v (error %v); want stuck, \"no heartbeat for 14 min\"", got.Flags, err)
	}
	stuck := func() []string {
		t.Helper()
		page, lerr := r.h.ListTasks(r.ctx, ownerOnUI, ops.TaskList{Attention: []domain.Attention{domain.AttentionStuck}})
		if lerr != nil || len(page.Flags) != len(page.Tasks) {
			t.Fatalf("task.list attention=stuck: %+v, %v", page, lerr)
		}
		var keys []string
		for _, tk := range page.Tasks {
			keys = append(keys, tk.Key)
		}
		return keys
	}
	if keys := stuck(); !slices.Equal(keys, []string{quiet.Key}) {
		t.Errorf("task.list attention=stuck: %v; want [%s]", keys, quiet.Key)
	}
	hits, err := r.h.SearchTasks(r.ctx, ownerOnUI, ops.TaskSearch{Phrase: "quiet"})
	if err != nil || len(hits) != 1 || hits[0].Flags.Attention != domain.AttentionStuck {
		t.Errorf("task.search: %+v (error %v); want the stalled task, stuck", hits, err)
	}
	b, err := r.h.ReadBundle(r.ctx, r.one, ops.TaskBundle{Task: quiet.Key})
	if err != nil || b.Bundle.Flags.Attention != domain.AttentionStuck {
		t.Errorf("task.bundle: %+v (error %v); want stuck", b.Bundle.Flags, err)
	}

	if _, err := r.beat(r.one, *a.Attempt); err != nil {
		t.Fatal(err)
	}
	if keys := stuck(); len(keys) != 0 {
		t.Errorf("after one heartbeat, task.list attention=stuck: %v; want none", keys)
	}
}

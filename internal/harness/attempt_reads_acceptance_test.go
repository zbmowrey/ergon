package harness_test

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The attempt reads' acceptance criteria (C-13 criteria 1 and 4; W4-05) on REST and on MCP, on
// the same fresh core per surface as the queue's (claim_acceptance_test.go).

// attemptList calls attempt.list as the consumer: filters are lists of values, as MCP takes them
// and REST repeats them.
func (c *consumerOn) attemptList(args map[string]any) map[string]any {
	c.t.Helper()
	q := url.Values{}
	for k, v := range args {
		if list, ok := v.([]string); ok {
			for _, s := range list {
				q.Add(k, s)
			}
			continue
		}
		q.Set(k, fmt.Sprint(v))
	}
	o, got := c.s.ask(c.t, c.token, call{op: ops.OpAttemptList, method: http.MethodGet, path: "/attempts?" + q.Encode(), args: args})
	if !o.Accepted {
		c.t.Fatalf("attempt.list %v: %+v", args, o)
	}
	return got
}

func (c *consumerOn) attemptGet(id string) (outcome, map[string]any) {
	c.t.Helper()
	return c.s.ask(c.t, c.token, call{op: ops.OpAttemptGet, method: http.MethodGet, path: "/attempts/" + id, args: map[string]any{"attempt": id}})
}

// ids are the attempt ids of a page, in its order.
// text is the string at path in an answer.
func text(v any, path ...any) string {
	s, _ := at(v, path...).(string)
	return s
}

func ids(page map[string]any) []string {
	var out []string
	items, _ := page["items"].([]any)
	for i := range items {
		out = append(out, text(page, "items", i, "id"))
	}
	return out
}

// lateScene is four claims on one lane: the first and second never beat, the third beats at 6 minutes,
// the fourth is claimed at 6; at 13 minutes the first (13 minutes old) and the second (11) are late.
type lateScene struct{ first, second, third, fourth map[string]any }

func (s lateScene) id(a map[string]any) string { return text(a, "attempt", "id") }

func newLateScene(t *testing.T, c *consumerOn) lateScene {
	t.Helper()
	for _, title := range []string{"a", "b", "c", "d"} {
		c.ready(title, "opus", nil)
	}
	var s lateScene
	s.first = c.claimed(opus)
	c.s.h.Clock.Advance(2 * time.Minute)
	s.second = c.claimed(opus)
	c.s.h.Clock.Advance(2 * time.Minute)
	s.third = c.claimed(opus)
	c.s.h.Clock.Advance(2 * time.Minute)
	if o, _ := c.attempt(c.token, ops.OpAttemptHeartbeat, s.id(s.third), nil); !o.Accepted {
		t.Fatalf("heartbeat: %+v", o)
	}
	s.fourth = c.claimed(opus)
	c.s.h.Clock.Advance(7 * time.Minute)
	return s
}

// C-13 criterion 1: claims with heartbeats of various ages, listed by lease state late: each claim
// with no heartbeat for lease.late_after_seconds (10 minutes), oldest first, with holder and age.
func TestC13_AC1_LateClaimsAreListedOldestFirst(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		s := newLateScene(t, c)
		late := c.attemptList(map[string]any{"lease_state": []string{"late"}})
		want := []string{s.id(s.first), s.id(s.second)}
		if got := ids(late); !slices.Equal(got, want) {
			t.Errorf("late claims %v, want %v (oldest first)", got, want)
		}
		if text(late, "items", 0, "holder") != "agent-0" || text(late, "items", 0, "lease_state") != "late" || text(late, "items", 0, "lane") != "opus" {
			t.Errorf("a late claim shows its holder, lane and lease state: %v", at(late, "items", 0))
		}
		live := ids(c.attemptList(map[string]any{"lease_state": []string{"live"}, "holder": []string{"agent-0"}}))
		if !slices.Equal(live, []string{s.id(s.third), s.id(s.fourth)}) {
			t.Errorf("live claims %v, want the third (beat at 6) then the fourth (claimed at 6)", live)
		}
		lateReadsAndPages(t, c, s, want)
	})
}

// lateReadsAndPages: paging keeps the order and a task's filter finds its attempts.
func lateReadsAndPages(t *testing.T, c *consumerOn, s lateScene, want []string) {
	t.Helper()
	page := c.attemptList(map[string]any{"lease_state": []string{"late"}, "limit": 1})
	if got := ids(page); !slices.Equal(got, want[:1]) || page["next_cursor"] != want[0] {
		t.Errorf("the first page of late claims: %v", page)
	}
	rest := c.attemptList(map[string]any{"lease_state": []string{"late"}, "limit": 1, "cursor": want[0]})
	if got := ids(rest); !slices.Equal(got, want[1:]) || (at(rest, "next_cursor") != nil && at(rest, "next_cursor") != "") {
		t.Errorf("the second page of late claims: %v", rest)
	}
	if got := ids(c.attemptList(map[string]any{"task": []string{text(s.second, "task", "key")}})); !slices.Equal(got, want[1:]) {
		t.Errorf("the attempts of one task: %v", got)
	}
	lateGetAndRelease(t, c, s, want)
}

// lateGetAndRelease: attempt.get reads one at the clock, and a release ends its lease.
func lateGetAndRelease(t *testing.T, c *consumerOn, s lateScene, want []string) {
	t.Helper()
	o, got := c.attemptGet(want[0])
	if !o.Accepted || at(got, "lease_state") != "late" || at(got, "task", "key") != at(s.first, "task", "key") || at(got, "holder") != "agent-0" {
		t.Errorf("attempt.get of a late claim: %+v %v", o, got)
	}
	if o, _ := c.attemptGet(uuid.NewString()); o.Accepted || o.Code != string(domain.CodeNotFound) {
		t.Errorf("attempt.get of no attempt: %+v", o)
	}
	if o, _ := c.attempt(c.token, ops.OpAttemptRelease, want[1], map[string]any{"reason": "done with it"}); !o.Accepted {
		t.Fatalf("release: %+v", o)
	}
	if got := ids(c.attemptList(map[string]any{"lease_state": []string{"late"}})); !slices.Equal(got, want[:1]) {
		t.Errorf("late claims after a release: %v", got)
	}
	if got := ids(c.attemptList(map[string]any{"lease_state": []string{"none"}, "outcome": []string{"released"}})); !slices.Equal(got, want[1:]) {
		t.Errorf("released attempts: %v", got)
	}
}

// C-13 criterion 4: a task waiting for the owner never appears as late (C-10): its attempt's lease
// is stopped. The waiting state is set in the store until question.ask exists (W4-06).
func TestC13_AC4_AWaitingAttemptIsNeverLate(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		c.ready("waits", "opus", nil)
		got := c.claimed(opus)
		id := text(got, "attempt", "id")
		a, err := c.s.h.Store.Attempt(c.ctx, uuid.MustParse(id))
		if err != nil {
			t.Fatal(err)
		}
		a.State = domain.AttemptWaiting
		if err := c.s.h.Store.UpdateAttempt(c.ctx, a); err != nil {
			t.Fatal(err)
		}
		c.s.h.Clock.Advance(3 * time.Hour)
		if late := ids(c.attemptList(map[string]any{"lease_state": []string{"late"}})); len(late) != 0 {
			t.Errorf("a waiting attempt is listed late: %v", late)
		}
		if stopped := ids(c.attemptList(map[string]any{"lease_state": []string{"stopped"}})); len(stopped) != 1 || stopped[0] != id {
			t.Errorf("a waiting attempt's lease is stopped: %v", stopped)
		}
		if _, one := c.attemptGet(id); at(one, "lease_state") != "stopped" || at(one, "state") != "waiting" {
			t.Errorf("attempt.get of a waiting attempt: %v", one)
		}
	})
}

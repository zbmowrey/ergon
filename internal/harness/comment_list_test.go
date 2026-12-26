package harness_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// listed is comment.list over one surface: its answer's bodies and next_cursor. The arguments are
// named as both surfaces name them.
func listed(t *testing.T, s surface, args map[string]any) (outcome, []string, string) {
	t.Helper()
	q, in := url.Values{}, map[string]any{"task": "ERG-1"}
	for k, v := range args {
		q.Set(k, fmt.Sprint(v))
		in[k] = v
	}
	o, page := s.ask(t, agentToken, call{op: ops.OpCommentList, method: http.MethodGet, path: "/tasks/ERG-1/comments?" + q.Encode(), args: in})
	bodies := []string{}
	items, _ := page["items"].([]any)
	for _, i := range items {
		c, _ := i.(map[string]any)
		b, _ := c["body"].(string)
		bodies = append(bodies, b)
	}
	next, _ := page["next_cursor"].(string)
	return o, bodies, next
}

// TestCommentListReadsTheNewestAndTheLater: order and after mean the same on REST and MCP: newest
// first pages on with its cursor, after leaves out the comment added at that very time, and a value
// that is neither is refused by name (04#7, 05#7).
func TestCommentListReadsTheNewestAndTheLater(t *testing.T) {
	for _, mk := range []func(*testing.T) surface{restSurface, mcpSurface} {
		s := mk(t)
		t.Run(string(s.name), func(t *testing.T) {
			threeComments(t, s.h)
			readsByOrderAndTime(t, s)
			for name, want := range map[string]string{"after": "after:malformed", "order": "order:not_allowed"} {
				if o, _, _ := listed(t, s, map[string]any{name: "yesterday"}); o.Accepted || !reflect.DeepEqual(o.Fields, []string{want}) {
					t.Errorf("%s=yesterday: %+v, want %s", name, o, want)
				}
			}
		})
	}
}

// threeComments files ERG-1 with the comments one, two and three, a minute apart from the epoch on.
func threeComments(t *testing.T, h harness.Core) {
	t.Helper()
	ctx := context.Background()
	if _, err := h.CreateTask(ctx, acceptOwner, ops.TaskInput{Fields: domain.Input{"title": "Long", "goal": "g", "lane": "any"}}); err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{"one", "two", "three"} {
		h.Clock.Advance(time.Minute)
		if _, err := h.AddComment(ctx, acceptOwner, ops.CommentAdd{Task: "ERG-1", Comment: domain.CommentInput{Body: new(b)}}); err != nil {
			t.Fatal(err)
		}
	}
}

func readsByOrderAndTime(t *testing.T, s surface) {
	t.Helper()
	first := harness.Epoch.Add(time.Minute)
	_, got, next := listed(t, s, map[string]any{"order": "newest", "limit": 2})
	if !reflect.DeepEqual(got, []string{"three", "two"}) || next == "" {
		t.Fatalf("the newest two: %v, next %q", got, next)
	}
	for _, c := range []struct {
		args map[string]any
		want []string
	}{
		{map[string]any{"order": "newest", "limit": 2, "cursor": next}, []string{"one"}},
		{map[string]any{"after": first.Format(time.RFC3339)}, []string{"two", "three"}},
		{map[string]any{"after": first.In(time.FixedZone("", -5*3600)).Format(time.RFC3339), "order": "newest"}, []string{"three", "two"}},
		{map[string]any{"after": first.Add(time.Hour).Format(time.RFC3339)}, []string{}},
		{map[string]any{"order": "oldest"}, []string{"one", "two", "three"}},
	} {
		if o, got, next := listed(t, s, c.args); !o.Accepted || !reflect.DeepEqual(got, c.want) || next != "" {
			t.Errorf("%v: %+v %v, next %q, want %v", c.args, o, got, next, c.want)
		}
	}
}

// TestCommentListReadsOneAttemptsComments: attempt keeps the comments its holder wrote while
// working it, each naming it, on REST and MCP; an attempt that is not there is not_found, and one
// that is no id is refused by name.
func TestCommentListReadsOneAttemptsComments(t *testing.T) {
	for _, mk := range []func(*testing.T) surface{restSurface, mcpSurface} {
		s := mk(t)
		t.Run(string(s.name), func(t *testing.T) {
			attempt := claimedAndNoted(t, s.h)
			o, page := s.ask(t, agentToken, call{
				op: ops.OpCommentList, method: http.MethodGet, path: "/tasks/ERG-1/comments?attempt=" + attempt,
				args: map[string]any{"task": "ERG-1", "attempt": attempt},
			})
			if items, _ := page["items"].([]any); !o.Accepted || len(items) != 1 || at(items, 0, "body") != "worker" || at(items, 0, "attempt_id") != attempt {
				t.Errorf("the attempt's comments: %+v %v", o, page)
			}
			_, bundle := s.ask(t, agentToken, call{op: ops.OpTaskBundle, method: http.MethodGet, path: "/tasks/ERG-1/bundle", args: map[string]any{"task": "ERG-1"}})
			if text := fmt.Sprint(bundle["comments"]); strings.Count(text, "attempt_id:"+attempt) != 1 {
				t.Errorf("the bundle's comments: %s", text)
			}
			if o, _, _ := listed(t, s, map[string]any{"attempt": harness.CountingID(77).String()}); o.Code != string(domain.CodeNotFound) {
				t.Errorf("an unknown attempt: %+v", o)
			}
			if o, _, _ := listed(t, s, map[string]any{"attempt": "1"}); !reflect.DeepEqual(o.Fields, []string{"attempt:malformed"}) {
				t.Errorf("an attempt that is no id: %+v", o)
			}
		})
	}
}

// claimedAndNoted files ERG-1 with three comments, has agent-0 claim it, and adds one comment as
// agent-0 and one as the owner; it returns the attempt's id.
func claimedAndNoted(t *testing.T, h harness.Core) string {
	t.Helper()
	ctx, worker := context.Background(), domain.Caller{ActorID: harness.Agent(0).ID}
	threeComments(t, h)
	if _, err := h.ReadyTask(ctx, acceptOwner, ops.TaskReady{Task: "ERG-1"}); err != nil {
		t.Fatal(err)
	}
	got, err := h.ClaimTask(ctx, worker, ops.QueueClaim{Task: new("ERG-1")})
	if err != nil {
		t.Fatal(err)
	}
	for body, by := range map[string]domain.Caller{"worker": worker, "owner": acceptOwner} {
		if _, err := h.AddComment(ctx, by, ops.CommentAdd{Task: "ERG-1", Comment: domain.CommentInput{Body: &body}}); err != nil {
			t.Fatal(err)
		}
	}
	return got.Attempt.Attempt.ID.String()
}

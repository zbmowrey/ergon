package harness_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/rest"
)

// Retries, identity and logs across phase 4's writes (C-15, C-16, S-20; W4-13) on REST and on MCP:
// a claim, a note, a question and a result sent again with their key are done once; the same key
// with another body is refused; a call that got no answer is told from a refusal; each call is
// made under its own actor and session; no token or owner's words reach a log line.

// finishCall is a result call (C09_AC4's) for attempt id under key.
func finishCall(id, key string, args map[string]any) call {
	tool := map[string]any{"attempt": id}
	maps.Copy(tool, args)
	return call{op: ops.OpAttemptFinish, method: http.MethodPost, path: "/attempts/" + id + "/finish", body: jsonBody(args), args: tool, key: key}
}

func claimCall(args map[string]any, key string) call {
	return call{op: ops.OpQueueClaim, method: http.MethodPost, path: "/queue/claim", body: jsonBody(args), args: args, key: key}
}

func commentCall(task string, args map[string]any, key string) call {
	tool := map[string]any{"task": task}
	maps.Copy(tool, args)
	return call{op: ops.OpCommentAdd, method: http.MethodPost, path: "/tasks/" + task + "/comments", body: jsonBody(args), args: tool, key: key}
}

func questionCall(task string, args map[string]any, key string) call {
	tool := map[string]any{"task": task}
	maps.Copy(tool, args)
	return call{op: ops.OpQuestionAsk, method: http.MethodPost, path: "/tasks/" + task + "/questions", body: jsonBody(args), args: tool, key: key}
}

// eventsOf counts the events of action on a task.
func (c *consumerOn) eventsOf(task, action string) int {
	c.t.Helper()
	return len(slices.DeleteFunc(c.events(task), func(e domain.Event) bool { return e.Action != action }))
}

// C-15 criterion 1: a claim, a note and a question sent twice with the same key leave one claim,
// one note and one question, and both answers name the same task and the same attempt or question.
func TestC15_AC1_AClaimNoteAndQuestionSentTwiceAreDoneOnce(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		first, second := c.ready("first", "opus", nil), c.ready("second", "opus", nil)
		a, got1 := c.s.ask(t, c.token, claimCall(opus, "c15-claim"))
		b, got2 := c.s.ask(t, c.token, claimCall(opus, "c15-claim"))
		id := at(got1, "attempt", "id")
		if !a.Accepted || !b.Accepted || id == nil || id != at(got2, "attempt", "id") || at(got1, "task", "key") != at(got2, "task", "key") {
			t.Fatalf("a claim sent twice: %+v %v, then %+v %v", a, got1, b, got2)
		}
		held := first.Key
		if at(got1, "task", "key") != held {
			held = second.Key
		}
		other := strings.Replace(first.Key+second.Key, held, "", 1)
		if c.eventsOf(held, ops.OpQueueClaim) != 1 || c.eventsOf(other, ops.OpQueueClaim) != 0 || c.task(other).Status != domain.StatusReady {
			t.Errorf("the claim twice: %d claims of %s, %d of %s (%s)", c.eventsOf(held, ops.OpQueueClaim), held, c.eventsOf(other, ops.OpQueueClaim), other, c.task(other).Status)
		}

		c.noteAndQuestionTwice(held)
	})
}

// noteAndQuestionTwice sends a note and a question to task twice each, under one key each.
func (c asking) noteAndQuestionTwice(task string) {
	c.t.Helper()
	note := map[string]any{"kind": "tried", "body": "a note sent twice"}
	n1, _ := c.s.ask(c.t, c.token, commentCall(task, note, "c15-note"))
	n2, _ := c.s.ask(c.t, c.token, commentCall(task, note, "c15-note"))
	page, err := c.s.h.ListComments(c.ctx, acceptOwner, ops.CommentList{Task: task, Limit: 20})
	if !n1.Accepted || !n2.Accepted || err != nil || len(page.Comments) != 1 {
		c.t.Errorf("a note sent twice: %+v %+v, %d comments, %v", n1, n2, len(page.Comments), err)
	}
	q1, k1 := c.askKeyed("c15-question", task, choices)
	q2, k2 := c.askKeyed("c15-question", task, choices)
	if !q1.Accepted || !q2.Accepted || k1 == "" || k1 != k2 || len(c.questions(task)) != 1 {
		c.t.Errorf("a question sent twice: %+v %q, %+v %q, %d open", q1, k1, q2, k2, len(c.questions(task)))
	}
}

// askKeyed is question.ask under the key named.
func (c asking) askKeyed(key, task string, args map[string]any) (outcome, string) {
	c.t.Helper()
	o, got := c.s.ask(c.t, c.token, questionCall(task, args, key))
	return o, questionKey(got)
}

// C-15 criterion 2: a result sent twice with the same key is stored once; over REST the second
// answer says it was a repeat (Idempotent-Replay), over MCP it is the first answer again (05#5.3).
func TestC15_AC2_AResultSentTwiceIsStoredOnceAndTheSecondAnswerSaysRepeat(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task, worker := c.ready("work", "opus", nil), c.worker()
		id := c.claimAs(worker, opus)
		send := finishCall(id, "c15-result", result("done"))
		var first, second outcome
		var a, b map[string]any
		if c.s.name == domain.SurfaceAPI {
			api := rest.New(c.s.h.Core, configFor(c.s.h))
			r1, r2 := restDo(t, api, worker, send), restDo(t, api, worker, send)
			first.Accepted, second.Accepted = r1.Code < http.StatusBadRequest, r2.Code < http.StatusBadRequest
			_ = json.Unmarshal(r1.Body.Bytes(), &a)
			_ = json.Unmarshal(r2.Body.Bytes(), &b)
			if h1, h2 := r1.Header().Get(rest.IdempotentReplayHeader), r2.Header().Get(rest.IdempotentReplayHeader); h1 != "" || h2 != "true" {
				t.Errorf("Idempotent-Replay: %q then %q; want none, then true", h1, h2)
			}
		} else {
			first, a = c.s.ask(t, worker, send)
			second, b = c.s.ask(t, worker, send)
		}
		if !first.Accepted || !second.Accepted || c.eventsOf(task.Key, ops.OpAttemptFinish) != 1 || at(a, "attempt", "ended_at") != at(b, "attempt", "ended_at") || at(a, "attempt", "outcome") != at(b, "attempt", "outcome") {
			t.Errorf("a result sent twice: %+v %+v; %d finish events; answers %v and %v", first, second, c.eventsOf(task.Key, ops.OpAttemptFinish), a, b)
		}
	})
}

// C-15 criterion 3: a key reused with another body is refused as idempotency_conflict, for a claim,
// a note, a question and a result, and changes nothing.
func TestC15_AC3_TheSameKeyWithAnotherBodyIsRefused(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		task := c.ready("work", "opus", nil)
		worker := c.worker()
		id := c.claimAs(worker, opus)
		c.ready("in sonnet", "sonnet", nil)
		c.ready("in haiku", "haiku", nil)
		type step struct {
			name        string
			token       string
			first, then call
		}
		steps := []step{
			{"claim", c.another(), claimCall(map[string]any{"lane": "sonnet"}, "c15-conflict-claim"), claimCall(map[string]any{"lane": "haiku"}, "c15-conflict-claim")},
			{"note", worker, commentCall(task.Key, map[string]any{"kind": "tried", "body": "one"}, "c15-conflict-note"), commentCall(task.Key, map[string]any{"kind": "tried", "body": "another"}, "c15-conflict-note")},
			{"question", worker, questionCall(task.Key, map[string]any{"body": "Which one?", "blocking": false}, "c15-conflict-q"), questionCall(task.Key, map[string]any{"body": "Or which other?", "blocking": false}, "c15-conflict-q")},
			{"result", worker, finishCall(id, "c15-conflict-result", result("done")), finishCall(id, "c15-conflict-result", result("failed"))},
		}
		for _, s := range steps {
			if o, got := c.s.ask(t, s.token, s.first); !o.Accepted && s.name != "claim" {
				t.Fatalf("the first %s: %+v %v", s.name, o, got)
			}
			before := c.events(task.Key)
			if o, got := c.s.ask(t, s.token, s.then); o.Accepted || o.Code != string(domain.CodeIdempotencyConflict) {
				t.Errorf("the %s again with another body: %+v %v; want %s", s.name, o, got, domain.CodeIdempotencyConflict)
			}
			if after := c.events(task.Key); len(after) != len(before) {
				t.Errorf("the refused %s wrote %d events", s.name, len(after)-len(before))
			}
		}
	})
}

// C-15 criterion 4: Ergon not reachable is an error with no answer, never a refusal; a refusal is an
// answer with a code. Retried with the same key once Ergon is back, the claim exists once.
func TestC15_AC4_UnreachableIsToldApartFromRefusedAndTheRetryClaimsOnce(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task := c.ready("work", "opus", nil)
		worker := c.worker()
		send := claimCall(opus, "c15-down")
		unreachable := c.callToAnErgonThatIsDown(worker, send)
		if unreachable == nil {
			t.Fatal("a call to an Ergon that is down got an answer")
		}
		// A refusal is an answer, with a code.
		if o, _ := c.s.ask(t, worker, claimCall(map[string]any{"lane": "no-such-lane"}, "c15-refused")); o.Accepted || o.Code == "" {
			t.Errorf("a claim in no lane: %+v; want a refusal with a code", o)
		}
		if c.eventsOf(task.Key, ops.OpQueueClaim) != 0 {
			t.Fatal("the call that got no answer claimed")
		}
		a, _ := c.s.ask(t, worker, send)
		b, _ := c.s.ask(t, worker, send)
		if !a.Accepted || !b.Accepted || c.eventsOf(task.Key, ops.OpQueueClaim) != 1 {
			t.Errorf("the retry: %+v %+v, %d claims; want one", a, b, c.eventsOf(task.Key, ops.OpQueueClaim))
		}
	})
}

// callToAnErgonThatIsDown sends k as token to an Ergon that was started and stopped, and returns
// the error the client got, nil if it got an answer.
func (c *consumerOn) callToAnErgonThatIsDown(token string, k call) error {
	c.t.Helper()
	if c.s.name == domain.SurfaceAPI {
		down := httptest.NewServer(rest.New(c.s.h.Core, configFor(c.s.h)))
		url := down.URL
		down.Close()
		req, err := http.NewRequestWithContext(c.ctx, http.MethodPost, url+rest.Prefix+k.path, strings.NewReader(k.body))
		if err != nil {
			c.t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Idempotency-Key", k.key)
		res, err := http.DefaultClient.Do(req)
		if res != nil {
			_ = res.Body.Close()
		}
		return err
	}
	return c.connectFails(httptest.NewServer(mcp.New(c.s.h.Core, configFor(c.s.h))), token, true)
}

// connectFails opens an MCP session with token on srv (closed first when down) and returns its error.
func (c *consumerOn) connectFails(srv *httptest.Server, token string, down bool) error {
	c.t.Helper()
	url := srv.URL
	if down {
		srv.Close()
	} else {
		c.t.Cleanup(srv.Close)
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "c15", Version: "1"}, nil)
	cs, err := client.Connect(c.ctx, &sdk.StreamableClientTransport{Endpoint: url, HTTPClient: &http.Client{Transport: bearer{token: token}}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if cs != nil {
		_ = cs.Close()
	}
	return err
}

// sessionCall makes k as token stating the session s (04#3.3, MCP-13), on the surface c is.
func (c *consumerOn) sessionCall(token, ref, label string, k call) (accepted bool, got map[string]any) {
	c.t.Helper()
	if c.s.name == domain.SurfaceAPI {
		req := httptest.NewRequest(k.method, rest.Prefix+k.path, strings.NewReader(k.body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", k.key)
		req.Header.Set("Ergon-Session-Ref", ref)
		req.Header.Set("Ergon-Worker-Label", label)
		rec := httptest.NewRecorder()
		rest.New(c.s.h.Core, configFor(c.s.h)).ServeHTTP(rec, req)
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		return rec.Code < http.StatusBadRequest, got
	}
	srv := httptest.NewServer(mcp.New(c.s.h.Core, configFor(c.s.h)))
	c.t.Cleanup(srv.Close)
	client := sdk.NewClient(&sdk.Implementation{Name: "c16", Version: "1"}, nil)
	cs, err := client.Connect(c.ctx, &sdk.StreamableClientTransport{Endpoint: srv.URL, HTTPClient: &http.Client{Transport: stated{token, ref, label}}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	args := maps.Clone(k.args)
	args["idempotency_key"] = k.key
	res, err := cs.CallTool(c.ctx, &sdk.CallToolParams{Name: mcp.ToolName(k.op), Arguments: args})
	if err != nil {
		c.t.Fatal(err)
	}
	b, _ := json.Marshal(res.StructuredContent) //nolint:errchkjson // plain test values
	_ = json.Unmarshal(b, &got)
	return !res.IsError, got
}

// stated adds the bearer and a session context to each request.
type stated struct{ token, ref, label string }

func (s stated) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+s.token)
	r.Header.Set("Ergon-Session-Ref", s.ref)
	r.Header.Set("Ergon-Worker-Label", s.label)
	return http.DefaultTransport.RoundTrip(r)
}

// work claims, notes and finishes one task as token under the session stated; its key.
func (c *consumerOn) work(token, ref, label, title string) string {
	c.t.Helper()
	task := c.ready(title, "opus", nil)
	ok, got := c.sessionCall(token, ref, label, claimCall(map[string]any{"task": task.Key}, c.key()))
	id, _ := at(got, "attempt", "id").(string)
	if !ok || id == "" {
		c.t.Fatalf("claim of %s as %s: %v", task.Key, ref, got)
	}
	if ok, got = c.sessionCall(token, ref, label, commentCall(task.Key, map[string]any{"kind": "tried", "body": "a note"}, c.key())); !ok {
		c.t.Fatalf("note on %s: %v", task.Key, got)
	}
	if ok, got = c.sessionCall(token, ref, label, finishCall(id, c.key(), result("done"))); !ok {
		c.t.Fatalf("result of %s: %v", task.Key, got)
	}
	return task.Key
}

func (c *consumerOn) ofWork(task string) []domain.Event {
	c.t.Helper()
	return slices.DeleteFunc(c.events(task), func(e domain.Event) bool {
		return !slices.Contains([]string{ops.OpQueueClaim, ops.OpCommentAdd, ops.OpAttemptFinish}, e.Action)
	})
}

func strOf(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// C-16 criterion 1: the claim, the note and the result each name the acting identity, one per
// worker, and never the owner's or a shared account.
func TestC16_AC1_EachClaimNoteAndResultNamesItsActor(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		one, two := c.worker(), c.another()
		a, b := c.work(one, "s-1", "alpha", "by one"), c.work(two, "s-2", "beta", "by two")
		actors := map[string]bool{}
		for task, label := range map[string]string{a: "alpha", b: "beta"} {
			events := c.ofWork(task)
			if len(events) != 3 {
				t.Fatalf("%s: %d events of the work, want 3", task, len(events))
			}
			who := events[0].Actor
			actors[who.String()] = true
			for _, e := range events {
				if e.Actor != who || e.Actor == domain.OwnerActorID() || strOf(e.WorkerLabel) != label {
					t.Errorf("%s of %s: actor %v, worker %q; want one actor, not the owner, %q", e.Action, task, e.Actor, strOf(e.WorkerLabel), label)
				}
			}
		}
		if len(actors) != 2 {
			t.Errorf("%d actors for two workers: %v", len(actors), actors)
		}
	})
}

// C-16 criterion 2: a worker tab that starts a new session states the new session reference, and
// the claim, the note and the result of each session tell the two apart.
func TestC16_AC2_ANewSessionIsToldApartOnClaimNoteAndResult(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		worker := c.worker()
		first, second := c.work(worker, "session-1", "beta", "first session"), c.work(worker, "session-2", "beta", "second session")
		for task, ref := range map[string]string{first: "session-1", second: "session-2"} {
			events := c.ofWork(task)
			if len(events) != 3 {
				t.Fatalf("%s: %d events of the work, want 3", task, len(events))
			}
			for _, e := range events {
				if strOf(e.SessionRef) != ref || strOf(e.WorkerLabel) != "beta" {
					t.Errorf("%s of %s: session %q, worker %q; want %q, beta", e.Action, task, strOf(e.SessionRef), strOf(e.WorkerLabel), ref)
				}
			}
		}
		if c.ofWork(first)[0].Actor != c.ofWork(second)[0].Actor {
			t.Error("a new session made a new actor; it is the same actor with a new session reference")
		}
	})
}

// refuseAll sends each write with each kind of token that speaks for no one and fails when one is accepted.
func (c *consumerOn) refuseAll(writes []call) {
	t := c.t
	t.Helper()
	for kind, bad := range harness.BadTokens(t, c.s.h) {
		for _, w := range writes {
			if c.s.name == domain.SurfaceMCP { // no session opens with a token that speaks for no one (S03_AC1)
				if c.connectFails(httptest.NewServer(mcp.New(c.s.h.Core, configFor(c.s.h))), bad, false) == nil {
					t.Errorf("an MCP session opened with a %s token", kind)
				}
				break
			}
			if o, _ := c.s.ask(t, bad, w); o.Accepted {
				t.Errorf("%s with a %s token was accepted", w.op, kind)
			}
		}
	}
}

// C-16 criterion 3: with an unknown or missing identity every phase 4 write is refused and writes
// nothing, on each surface.
func TestC16_AC3_AnUnknownOrMissingIdentityMakesNoPhaseFourWrite(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		task := c.ready("work", "opus", nil)
		id := c.claimAs(c.worker(), opus)
		q := c.asked(c.token, task.Key, map[string]any{"body": "Which?", "blocking": false})
		before := len(c.events(task.Key))
		writes := []call{
			claimCall(opus, "c16-claim"),
			commentCall(task.Key, map[string]any{"kind": "tried", "body": "x"}, "c16-note"),
			questionCall(task.Key, map[string]any{"body": "Which?"}, "c16-question"),
			finishCall(id, "c16-result", result("done")),
			{op: ops.OpQuestionAnswer, method: http.MethodPost, path: "/questions/" + q + "/answer", body: jsonBody(map[string]any{"answer": "a"}), args: map[string]any{"question": q, "answer": "a"}, key: "c16-answer"},
			{op: ops.OpAttemptHeartbeat, method: http.MethodPost, path: "/attempts/" + id + "/heartbeat", body: "{}", args: map[string]any{"attempt": id}, key: "c16-beat"},
		}
		c.refuseAll(writes)
		if after := len(c.events(task.Key)); after != before {
			t.Errorf("refused writes made %d events", after-before)
		}
	})
}

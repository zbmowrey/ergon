package rest_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
)

// create sends body to task.create's route with the given header pairs.
func (a api) create(body string, header ...string) *reply {
	a.t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer t")
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	keyWrite(req)
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return replyOf(a.t, rec)
}

func TestTaskCreateAnswersWithTheTaskAndGetReadsItBack(t *testing.T) {
	a := newAPI(t)
	res := a.create(`{"title":"Fix the build","tags":["ci"],"effort":2,"due_at":"2026-12-20T10:00:00+01:00","reason":"asked"}`)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", res.StatusCode, res.Body)
	}
	task := decode(t, res)
	id, _ := task["id"].(string)
	for k, want := range map[string]any{
		"key": "ERG-1", "title": "Fix the build", "status": "inbox", "version": float64(1), "last_event_seq": float64(1),
		"effort": float64(2), "due_at": "2026-12-20T09:00:00.000000Z", "created_at": "2026-12-12T09:00:00.000000Z", "description": nil,
	} {
		if v, ok := task[k]; !ok || v != want {
			t.Errorf("%s: %v (present %v), want %v (nulls are sent, API-01)", k, v, ok, want)
		}
	}
	if res.Header.Get("Location") != "/api/v1/tasks/"+id {
		t.Errorf("Location %q", res.Header.Get("Location"))
	}
	for _, ref := range []string{id, "ERG-1", "erg-1"} {
		got := a.do(http.MethodGet, "/api/v1/tasks/"+ref, "", nil)
		if got.StatusCode != http.StatusOK || decode(t, got)["id"] != id {
			t.Errorf("GET %s: %d %s", ref, got.StatusCode, got.Body)
		}
	}
}

func TestTaskRoutesRefuseAsProblems(t *testing.T) {
	a := newAPI(t)
	a.create(`{"title":"one","external_ref":"gh-1"}`)
	for _, c := range []struct {
		name, body string
		status     int
		code       string
	}{
		{"no title", `{}`, 422, "validation_failed"},
		{"wrong type", `{"title":"x","effort":"high"}`, 422, "validation_failed"},
		{"unknown field", `{"title":"x","nope":1}`, 422, "validation_failed"},
		{"Ergon's field", `{"title":"x","status":"ready"}`, 422, "field_not_writable"},
		{"reason not text", `{"title":"x","reason":3}`, 400, "invalid_parameter"},
		{"not an object", `[1]`, 400, "invalid_parameter"},
		{"duplicate external_ref", `{"title":"two","external_ref":"gh-1"}`, 409, "duplicate"},
	} {
		t.Run(c.name, func(t *testing.T) { wantProblem(t, a.create(c.body), c.status, c.code) })
	}
	wantProblem(t, a.do(http.MethodGet, "/api/v1/tasks/ERG-99", "", nil), 404, "not_found")
	wantProblem(t, a.do(http.MethodGet, "/api/v1/tasks/"+uuid.Must(uuid.NewV7()).String(), "", nil), 404, "not_found")
	wantProblem(t, a.do(http.MethodPost, "/api/v1/tasks", "text/plain", strings.NewReader("{}")), 415, "unsupported_media_type")
}

func TestAKeyReplaysTheFirstAnswer(t *testing.T) {
	h := harness.NewCore(t)
	a := api{t: t, h: rest.New(h.Core, cfg)}
	first := decode(t, a.create(`{"title":"once"}`, "Idempotency-Key", "k-1"))
	again := a.create(`{"title":"once"}`, "Idempotency-Key", "k-1")
	if again.StatusCode != http.StatusCreated || decode(t, again)["id"] != first["id"] {
		t.Errorf("replay: %d %s", again.StatusCode, again.Body)
	}
	if n := len(h.Signals.Batches()); n != 1 {
		t.Errorf("%d signal batches, want 1: a replay writes no event", n)
	}
	if again.Header.Get(rest.IdempotentReplayHeader) != "true" {
		t.Errorf("the replay has no Idempotent-Replay: true header: %v", again.Header)
	}
	conflict := a.create(`{"title":"other"}`, "Idempotency-Key", "k-1")
	wantProblem(t, conflict, 422, "idempotency_conflict")
	if conflict.Header.Get(rest.IdempotentReplayHeader) != "" {
		t.Error("a conflict is not a replay, yet it has the Idempotent-Replay header")
	}
}

// TestARefusalIsReplayedForItsKey (IK-6): a domain refusal is final for its key, and its replay
// says so with the header; the first answer had none.
func TestARefusalIsReplayedForItsKey(t *testing.T) {
	a := newAPI(t)
	a.create(`{"title":"one","external_ref":"gh-7"}`)
	first := a.create(`{"title":"two","external_ref":"gh-7"}`, "Idempotency-Key", "k-dup")
	wantProblem(t, first, 409, "duplicate")
	again := a.create(`{"title":"two","external_ref":"gh-7"}`, "Idempotency-Key", "k-dup")
	wantProblem(t, again, 409, "duplicate")
	if first.Header.Get(rest.IdempotentReplayHeader) != "" || again.Header.Get(rest.IdempotentReplayHeader) != "true" {
		t.Errorf("Idempotent-Replay: first %q, replay %q; want none, then true",
			first.Header.Get(rest.IdempotentReplayHeader), again.Header.Get(rest.IdempotentReplayHeader))
	}
}

// busyKeys holds every key, as a call still running would (IK-5).
type busyKeys struct{ ops.IdempotencyStore }

func (busyKeys) TryLockIdempotencyKey(context.Context, uuid.UUID, string) (bool, error) {
	return false, nil
}

func TestAKeyInFlightIs409WithRetryAfter(t *testing.T) {
	a := newAPI(t, func(p *ops.Ports) { p.Idempotency = busyKeys{p.Idempotency} })
	res := a.create(`{"title":"x"}`, "Idempotency-Key", "k-1")
	wantProblem(t, res, http.StatusConflict, "idempotency_in_progress")
	if res.Header.Get("Retry-After") != "1" {
		t.Errorf("Retry-After %q", res.Header.Get("Retry-After"))
	}
}

// TestTaskUpdateNeedsTheVersionAndNamesWhatChanged (04#5): no expected_version is 428
// version_required; a stale one is 409 version_conflict with current_version and changed_fields.
func TestTaskUpdateNeedsTheVersionAndNamesWhatChanged(t *testing.T) {
	a := newAPI(t)
	a.create(`{"title":"one"}`)
	patch := func(body string) *reply {
		return a.do(http.MethodPatch, "/api/v1/tasks/ERG-1", "application/json", strings.NewReader(body))
	}
	wantProblem(t, patch(`{"title":"two"}`), http.StatusPreconditionRequired, "version_required")
	if res := patch(`{"title":"two","expected_version":1}`); res.StatusCode != http.StatusOK {
		t.Fatalf("update: %d %s", res.StatusCode, res.Body)
	}
	p := wantProblem(t, patch(`{"priority":"high","expected_version":1}`), http.StatusConflict, "version_conflict")
	if changed, _ := p["changed_fields"].([]any); p["current_version"] != float64(2) || len(changed) != 1 || changed[0] != "title" {
		t.Errorf("conflict members: %v", p)
	}
}

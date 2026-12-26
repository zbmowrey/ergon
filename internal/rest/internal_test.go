package rest_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// leakyActors fails the way a store can, with SQL, a path and a stack in its error.
type leakyActors struct{ ops.ActorStore }

const leak = `pq: SELECT * FROM actors WHERE id = $1: relation "actors" does not exist at /srv/ergon/db.go:42; goroutine 7 [running]`

func (leakyActors) Actor(context.Context, uuid.UUID) (domain.Actor, error) {
	return domain.Actor{}, errors.New(leak)
}

// S-07 criterion 3 on REST: an unexpected failure is internal with the request id and nothing
// else: no SQL, path, stack or storage detail, and the id is the one on the answer's header.
func TestS07_AC3_AnUnexpectedFailureIsInternalWithTheRequestIDOnly(t *testing.T) {
	h := harness.NewCore(t, func(p *ops.Ports) { p.Actors = leakyActors{p.Actors} })
	a := as(t, h, harness.NewCore(t), harness.CountingID(900)) // the call fails, not the guard's check
	res := a.do(http.MethodGet, "/api/v1/actors/me", "", nil)
	p := wantProblem(t, res, http.StatusInternalServerError, "internal")
	keys := make([]string, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if strings.Join(keys, " ") != "code detail instance request_id status title type" {
		t.Errorf("members %v: an internal error carries nothing past the request id", keys)
	}
	if p["request_id"] == "" || p["request_id"] != res.Header.Get("X-Request-Id") {
		t.Errorf("request_id %v, header %q", p["request_id"], res.Header.Get("X-Request-Id"))
	}
	for _, s := range []string{"SELECT", "relation", "/srv", "goroutine", "pq:"} {
		if strings.Contains(string(res.Body), s) {
			t.Errorf("the answer holds %q: %s", s, res.Body)
		}
	}
}

// waitAfterInsert inserts the task and then waits for the request's deadline, as a write that
// runs too long does.
type waitAfterInsert struct{ ops.TaskStore }

func (s waitAfterInsert) InsertTask(ctx context.Context, task domain.Task) error {
	if err := s.TaskStore.InsertTask(ctx, task); err != nil {
		return err
	}
	<-ctx.Done()
	return ctx.Err()
}

// S-08 criterion 3 on REST: a write still running at its deadline is answered 503 unavailable
// (retry with the same key) and its unit of work is rolled back: no task, no event.
func TestS08_AC3_AWriteOverItsDeadlineIsUnavailableAndNothingIsStored(t *testing.T) {
	var store ops.TaskStore
	a := newAPI(t, func(p *ops.Ports) { store = p.Tasks; p.Tasks = waitAfterInsert{p.Tasks} })
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(`{"title":"slow"}`))
	req.Header.Set("Idempotency-Key", "slow-write")
	req.Header.Set("Content-Type", "application/json")
	ctx, cancel := context.WithTimeout(req.Context(), 50e6)
	defer cancel()
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req.WithContext(ctx))
	wantProblem(t, replyOf(t, rec), http.StatusServiceUnavailable, "unavailable")
	if n, err := store.CountTasks(context.Background()); err != nil || n != 0 {
		t.Errorf("after the deadline %d tasks (%v), want none", n, err)
	}
}

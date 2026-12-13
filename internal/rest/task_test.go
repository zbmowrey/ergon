package rest_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
)

func TestTaskGetReadsATaskByIDOrKey(t *testing.T) {
	h := harness.NewCore(t)
	a := api{t: t, h: rest.New(h.Core, cfg)}
	filed, err := h.CreateTask(context.Background(), domain.Caller{ActorID: cfg.Actor, Surface: domain.SurfaceAPI},
		ops.TaskInput{Fields: domain.Input{"title": "Fix the build", "effort": int64(2)}})
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{filed.ID.String(), "ERG-1", "erg-1"} {
		res := a.do(http.MethodGet, "/api/v1/tasks/"+ref, "", nil)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %d %s", ref, res.StatusCode, res.Body)
		}
		task := decode(t, res)
		for k, want := range map[string]any{
			"id": filed.ID.String(), "key": "ERG-1", "title": "Fix the build", "status": "inbox", "version": float64(1),
			"last_event_seq": float64(1), "effort": float64(2), "created_at": "2026-12-12T09:00:00.000000Z", "description": nil,
		} {
			if v, ok := task[k]; !ok || v != want {
				t.Errorf("%s: %v (present %v), want %v (nulls are sent, API-01)", k, v, ok, want)
			}
		}
	}
	wantProblem(t, a.do(http.MethodGet, "/api/v1/tasks/ERG-99", "", nil), 404, "not_found")
	wantProblem(t, a.do(http.MethodGet, "/api/v1/tasks/"+uuid.Must(uuid.NewV7()).String(), "", nil), 404, "not_found")
}

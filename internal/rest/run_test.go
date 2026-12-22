package rest_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TestPostRunsTakesAReport: POST /runs answers 201 for a run's first report and 200 after, with
// UTC times and the verdict; a token that only reports can do nothing else, and one that reads and
// works cannot report (02#22).
func TestPostRunsTakesAReport(t *testing.T) {
	h := harness.NewCore(t)
	srv := rest.New(h.Core, transport.Config{Verify: h.Authenticate})
	as := func(handle string, caps ...domain.Capability) api {
		token := harness.Token(t, h, handle, caps, caps)
		return api{t: t, h: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Header.Set("Authorization", "Bearer "+token)
			srv.ServeHTTP(w, r)
		})}
	}
	a := as("sample-scheduler", domain.CapReport)
	post := func(a api, seq, state, ended string) *reply {
		return a.do(http.MethodPost, "/api/v1/runs", "application/json", strings.NewReader(
			`{"source":"sched-a","run_id":"run-1","seq":`+seq+`,"job":"sample-job","state":"`+state+`","started_at":"2026-01-05T04:00:00-05:00",`+
				`"ended_at":`+ended+`,"observed_at":"2026-01-05T09:30:00Z","outcome":"All well"}`))
	}
	first := post(a, "1", "running", "null")
	run, _ := decode(t, first)["run"].(map[string]any)
	if first.StatusCode != http.StatusCreated || run["started_at"] != "2026-01-05T09:00:00.000000Z" || run["ended_at"] != nil || run["title"] != nil {
		t.Fatalf("first report: %d %s", first.StatusCode, first.Body)
	}
	for _, c := range []struct{ seq, state, ended, verdict string }{
		{"3", "succeeded", `"2026-01-05T09:30:00Z"`, "applied"},
		{"3", "succeeded", `"2026-01-05T09:30:00Z"`, "duplicate"},
		{"2", "waiting", "null", "stale"},
		{"4", "running", "null", "ended"},
	} {
		res := post(a, c.seq, c.state, c.ended)
		got := decode(t, res)
		if run, _ := got["run"].(map[string]any); res.StatusCode != http.StatusOK || got["verdict"] != c.verdict || run["state"] != "succeeded" {
			t.Errorf("seq %s: %d %s", c.seq, res.StatusCode, res.Body)
		}
	}
	wantProblem(t, post(a, "3", "failed", `"2026-01-05T09:30:00Z"`), http.StatusUnprocessableEntity, "idempotency_conflict")
	wantProblem(t, post(a, "5", "succeeded", "null"), http.StatusUnprocessableEntity, "validation_failed")
	for _, path := range []string{"/tasks", "/events", "/attempts"} {
		wantProblem(t, a.do(http.MethodGet, "/api/v1"+path, "", nil), http.StatusForbidden, "forbidden")
	}
	worker := as("sample-worker", domain.CapRead, domain.CapProduce, domain.CapConsume, domain.CapDispatch, domain.CapRelay, domain.CapAdmin)
	wantProblem(t, post(worker, "9", "running", "null"), http.StatusForbidden, "forbidden")
	reader := as("sample-reader", domain.CapRead)
	page := decode(t, reader.do(http.MethodGet, "/api/v1/runs?source=sched-a&state=succeeded,failed&ended_from=2026-01-05T00:00:00Z&limit=1", "", nil))
	if items, _ := page["items"].([]any); len(items) != 1 || page["last_report_at"] == nil || page["last_report_age_seconds"] == nil || page["next_cursor"] != nil {
		t.Errorf("the list: %v", page)
	}
	for _, bad := range []string{"state=claimed", "limit=x", "ended_before=yesterday", "source=a&source=b"} {
		wantProblem(t, reader.do(http.MethodGet, "/api/v1/runs?"+bad, "", nil), http.StatusBadRequest, "invalid_parameter")
	}
	wantProblem(t, a.do(http.MethodGet, "/api/v1/runs", "", nil), http.StatusForbidden, "forbidden")
}

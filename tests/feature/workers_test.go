package feature_test

import (
	"net/url"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// The Workers page at /workers (07#3.4, O-18, W6-05): agents grouped by what their leases say, lanes
// with the marker for work nobody is pulling, and hold and unhold.

func workerRows(t *testing.T, props map[string]any) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	list := at(t, props, "workers", "workers")
	for i := range count(t, list) {
		row, _ := at(t, list, i).(map[string]any)
		handle, _ := row["handle"].(string)
		out[handle] = row
	}
	return out
}

func eligible(t *testing.T, v any) float64 {
	t.Helper()
	n, ok := v.(float64)
	if !ok {
		t.Fatalf("eligible is not a number: %v", v)
	}
	return n
}

func TestGuestsAreSentFromWorkersToLogin(t *testing.T) {
	tests.New(t).WithoutRedirects().Get("/workers").AssertRedirect("/login")
}

func TestO18_AC1_AWorkerShowsItsOpenAttemptAndALiveLeaseCountsAsWorking(t *testing.T) {
	client := ownerOnList(t)
	key := claimFor(t, client, "w605-busy", "Held by a worker")

	props := pageObject(t, client.Get("/workers").AssertOK().AssertInertia("Workers").Body).Props
	row := workerRows(t, props)["w605-busy"]
	if row == nil {
		t.Fatalf("no row for the worker: %v", props["workers"])
	}
	if row["group"] != "working" {
		t.Errorf("group: want working, got %v", row["group"])
	}
	if at(t, row, "attempts", 0, "task_key") != key || at(t, row, "attempts", 0, "lease_state") != "live" {
		t.Errorf("attempt: %v", at(t, row, "attempts", 0))
	}
}

func TestO18_AC2_ALaneWithReadyWorkAndNoOpenAttemptIsWaitingNobodyPulling(t *testing.T) {
	client := ownerOnList(t)
	core, ctx := services.From(client.Context()).Core, client.Context()
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "w605 waits", "goal": "wait", "lane": "any"}})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if _, err = core.ReadyTask(ctx, ownerCaller, ops.TaskReady{Task: task.Key}); err != nil {
		t.Fatalf("ReadyTask: %v", err)
	}

	props := pageObject(t, client.Get("/workers").AssertOK().AssertInertia("Workers").Body).Props
	lanes := at(t, props, "workers", "lanes")
	found := false
	for i := range count(t, lanes) {
		if at(t, lanes, i, "key") == "any" {
			found = true
			if at(t, lanes, i, "nobody_pulling") != true || eligible(t, at(t, lanes, i, "eligible")) < 1 {
				t.Errorf("the any lane: %v", at(t, lanes, i))
			}
		}
	}
	if !found {
		t.Errorf("no any lane: %v", lanes)
	}
}

func TestO18_AC3_AnAgentWithNothingOpenAndNothingRecentIsNotSeenRecently(t *testing.T) {
	client := ownerOnList(t)
	asActor(client.Context(), t, "w605-quiet", domain.CapRead)

	props := pageObject(t, client.Get("/workers").AssertOK().AssertInertia("Workers").Body).Props
	if row := workerRows(t, props)["w605-quiet"]; row == nil || row["group"] != "not_seen" {
		t.Errorf("want not_seen, got %v", row)
	}
}

func TestAWorkerCanBeHeldAndUnheldFromThePage(t *testing.T) {
	client := ownerOnList(t)
	asActor(client.Context(), t, "w605-borrowed", domain.CapRead)

	client.Post("/workers/w605-borrowed/hold", url.Values{"reason": {"lent to another project"}})
	props := pageObject(t, client.Get("/workers").AssertOK().AssertInertia("Workers").Body).Props
	held, _ := workerRows(t, props)["w605-borrowed"]["held"].(map[string]any)
	if held["reason"] != "lent to another project" {
		t.Fatalf("held: %v", held)
	}

	client.Post("/workers/w605-borrowed/unhold", url.Values{"reason": {"back"}})
	props = pageObject(t, client.Get("/workers").AssertOK().AssertInertia("Workers").Body).Props
	if workerRows(t, props)["w605-borrowed"]["held"] != nil {
		t.Errorf("still held after unhold")
	}
}

func TestAHoldNeedsAReasonAndAnUnknownWorkerIsRefusedInWords(t *testing.T) {
	client := ownerOnList(t).WithoutRedirects()
	asActor(client.Context(), t, "w605-nameless", domain.CapRead)

	client.Post("/workers/w605-nameless/hold", url.Values{"reason": {""}}).AssertStatus(302)
	client.Post("/workers/w605-nobody/hold", url.Values{"reason": {"x"}}).AssertRedirect("/workers")
	if held := workerRows(t, pageObject(t, client.Get("/workers").AssertOK().Body).Props)["w605-nameless"]["held"]; held != nil {
		t.Errorf("held without a reason: %v", held)
	}
}

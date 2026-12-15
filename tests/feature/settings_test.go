package feature_test

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// The Settings page at /settings (07#3.6, W6-06): every threshold of 07#11 in minutes, each
// changed by setting.set with a reason; a value not allowed is refused in words, the old value kept.

func thresholdValue(t *testing.T, props map[string]any, key string) any {
	t.Helper()
	items := at(t, props, "thresholds", "items")
	for i := range count(t, items) {
		if at(t, items, i, "key") == key {
			return at(t, items, i, "value")
		}
	}
	t.Fatalf("no threshold %s on the page", key)
	return nil
}

// W6-08: a threshold a status measures carries that status's stays of the last 30 days (too few
// when there are none); one no stay measures carries none.
func TestSettingsShowsTheMeasuredStayBesideItsThreshold(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	page := pageObject(t, client.ActingAs(&user).Get("/settings").AssertOK().AssertInertia("Settings").Body)
	items := at(t, page.Props, "thresholds", "items")
	byKey := map[string]any{}
	for i := range count(t, items) {
		key, _ := at(t, items, i, "key").(string)
		byKey[key] = at(t, items, i, "measured")
	}
	if byKey["lease.late_after_seconds"] != nil || byKey["flow.over_expected_factor"] != nil {
		t.Errorf("heartbeat and estimate are measured by no stay: %v, %v", byKey["lease.late_after_seconds"], byKey["flow.over_expected_factor"])
	}
	for key, status := range map[string]string{"flow.aging.in_progress.slow_seconds": "in_progress", "flow.start_after_seconds": "claimed"} {
		m, _ := byKey[key].(map[string]any)
		if m["status"] != status || m["too_few"] != true || m["n"] != float64(0) {
			t.Errorf("%s measured %v; want %s, too few, n = 0", key, byKey[key], status)
		}
	}
}

// W6-08: a stay that ended in the last 30 days is counted (one, under flow.min_samples: too few).
func TestSettingsMeasuresTheStaysOfTheLastThirtyDays(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	ctx := client.Context()
	core := services.From(ctx).Core
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "w608 stay", "goal": "g", "lane": domain.LaneAny}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = core.ReadyTask(ctx, ownerCaller, ops.TaskReady{Task: task.Key}); err != nil { // ends a stay in inbox
		t.Fatal(err)
	}
	page := pageObject(t, client.Get("/settings").AssertOK().Body)
	items := at(t, page.Props, "thresholds", "items")
	for i := range count(t, items) {
		if at(t, items, i, "key") != "flow.aging.inbox.slow_seconds" {
			continue
		}
		m := at(t, items, i, "measured")
		if n, _ := at(t, m, "n").(float64); at(t, m, "status") != "inbox" || at(t, m, "too_few") != true || n < 1 {
			t.Errorf("inbox measured %v; want at least one stay, too few", m)
		}
		return
	}
	t.Error("no inbox threshold on the page")
}

func TestSettingsListsEveryThresholdInMinutesAndLivesOnTheInstanceChannel(t *testing.T) {
	client := tests.New(t)
	client.WithoutRedirects().Get("/settings").AssertRedirect("/login")
	user := client.Create(factories.User)
	page := pageObject(t, client.ActingAs(&user).Get("/settings").AssertOK().AssertInertia("Settings").Body)

	if n := count(t, at(t, page.Props, "thresholds", "items")); n != 14 {
		t.Errorf("%d thresholds, want 14 (four flags and ten ageing)", n)
	}
	for key, want := range map[string]float64{
		"lease.late_after_seconds": 10, "flow.start_after_seconds": 5, "flow.over_expected_factor": 1.5,
		"flow.retried_after_attempts": 2, "flow.aging.blocked.stuck_seconds": 3 * 24 * 60,
	} {
		if got := thresholdValue(t, page.Props, key); got != want {
			t.Errorf("%s shows %v, want %v", key, got, want)
		}
	}
	if l := page.LiveProps["thresholds"].Listeners; len(l) != 1 || l[0].Channel.Name != "ergon.instance" {
		t.Errorf("thresholds listen on %+v; want ergon.instance", l)
	}
}

// O-13 criterion 3: each save is setting.set, recorded with who, when and why; each unit is said
// back in words, and 0 turns an ageing threshold off (RF-07).
func TestO13_AC3_ASavedThresholdIsAnAuditedSettingSet(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	for _, c := range []struct {
		key, value, says, stored string
		shows                    float64
	}{
		{"flow.aging.blocked.stuck_seconds", "90", "90 min", "5400", 90},
		{"flow.aging.inbox.slow_seconds", "0", "off", "0", 0},
		{"flow.over_expected_factor", "2.5", "2.5 times the estimate", "2.5", 2.5},
		{"flow.retried_after_attempts", "4", "4 attempts", "4", 4},
	} {
		page := pageObject(t, client.Post("/settings", url.Values{"key": {c.key}, "value": {c.value}, "reason": {"tuning " + c.key}}).AssertOK().Body)
		if done, _ := page.Flash["done"].(string); !strings.Contains(done, c.says) {
			t.Errorf("%s: done %q, want %q", c.key, done, c.says)
		}
		if got := thresholdValue(t, page.Props, c.key); got != c.shows {
			t.Errorf("%s shows %v, want %v", c.key, got, c.shows)
		}
		e := settingSetEvent(client.Context(), t, c.key)
		if e.Reason == nil || *e.Reason != "tuning "+c.key || e.Actor != domain.OwnerActorID() || e.Surface != domain.SurfaceUI {
			t.Errorf("%s: event by %v on %s, reason %v", c.key, e.Actor, e.Surface, e.Reason)
		}
		if len(e.Changes) != 1 || string(e.Changes[0].After) != c.stored {
			t.Errorf("%s: event changes %+v, want %s", c.key, e.Changes, c.stored)
		}
	}
}

func settingSetEvent(ctx context.Context, t *testing.T, key string) domain.Event {
	t.Helper()
	action := ops.OpSettingSet
	page, err := services.From(ctx).Core.ListEvents(ctx, ownerCaller, ops.EventFilter{Action: &action})
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	for _, e := range page.Events {
		if e.EntityID == domain.SettingID(key) {
			return e
		}
	}
	t.Fatalf("no setting.set event for %s", key)
	return domain.Event{}
}

// O-13 criterion 2: a value that is not allowed is refused with its reason; the old value stays.
func TestO13_AC2_AValueNotAllowedIsRefusedAndTheOldValueStays(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	client.WithoutRedirects().Post("/settings", url.Values{"value": {"5"}, "reason": {"why"}}).AssertStatus(302)
	for _, c := range []struct{ key, value, reason, says string }{
		{"lease.late_after_seconds", "7.5", "why", "whole number of minutes"},
		{"lease.late_after_seconds", "-3", "why", "must not be negative"},
		{"lease.late_after_seconds", "0", "why", "only an ageing threshold may be 0"},
		{"flow.over_expected_factor", "0.5", "why", "at least 1"},
		{"flow.over_expected_factor", "lots", "why", "must be a number"},
		{"flow.retried_after_attempts", "two", "why", "whole number of attempts"},
		{"lease.late_after_seconds", "12", " ", "give a reason"},
		{"lease.seconds", "12", "why", "not a threshold this page sets"},
	} {
		page := pageObject(t, client.Post("/settings", url.Values{"key": {c.key}, "value": {c.value}, "reason": {c.reason}}).AssertOK().Body)
		if problem, _ := page.Flash["problem"].(string); !strings.Contains(problem, c.says) {
			t.Errorf("%s = %q: problem %q, want %q", c.key, c.value, problem, c.says)
		}
		if got := thresholdValue(t, page.Props, "lease.late_after_seconds"); got != float64(10) {
			t.Errorf("after %s = %q the late threshold shows %v, want 10", c.key, c.value, got)
		}
	}
}

// A user whose actor may not read or change settings sees each refusal in words, not an error page.
func TestSettingsShowsARefusalInWords(t *testing.T) {
	client := tests.New(t)
	actor := blindActor(t, client).ID.String()
	blind := client.Create(factories.User, func(u *models.User) { u.ActorID = actor })
	client = client.ActingAs(&blind)
	client.WithoutRedirects().Post("/settings", url.Values{"key": {"lease.late_after_seconds"}, "value": {"20"}, "reason": {"why"}}).
		AssertRedirect("/settings")
	res := client.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Partial-Component", "Settings").
		WithHeader("X-Inertia-Partial-Data", "thresholds").Get("/settings")
	var page inertiaPage
	if err := json.Unmarshal([]byte(res.AssertOK().Body), &page); err != nil {
		t.Fatalf("the partial reload is not JSON: %v", err)
	}
	if problem, _ := at(t, page.Props, "thresholds", "problem").(string); problem == "" {
		t.Errorf("a blind actor reads thresholds: %v", page.Props["thresholds"])
	}
	if problem, _ := page.Flash["problem"].(string); !strings.Contains(problem, "forbidden") || !strings.Contains(problem, "old value stays") {
		t.Errorf("problem %q, want forbidden and the old value kept", problem)
	}
}

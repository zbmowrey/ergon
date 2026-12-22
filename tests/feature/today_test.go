package feature_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/handlers/today"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// The Today page at /today (07#3.8, ERG-1628): the tasks one local day finished, each once.

const newYork = "America/New_York"

type fixedClock time.Time

func (c fixedClock) Now() time.Time { return time.Time(c) }

func instant(t *testing.T, s string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// coreAt is the client's core with its clock stopped at an instant.
func coreAt(t *testing.T, client *laraveltest.Client, s string) *ops.Core {
	t.Helper()
	at := instant(t, s)
	return rebuild(t, services.From(client.Context()), func(p *ops.Ports) { p.Clock = fixedClock(at) })
}

func todayProp(t *testing.T, client *laraveltest.Client, query url.Values) map[string]any {
	t.Helper()
	page := pageObject(t, client.Get("/today?"+query.Encode()).AssertOK().AssertInertia("Today").Body)
	out, _ := page.Props["today"].(map[string]any)
	return out
}

// filed is when the tests file their tasks.
const filed = "2026-03-01T12:00:00Z"

func todayTask(t *testing.T, client *laraveltest.Client, in domain.Input) string {
	t.Helper()
	in["goal"], in["lane"] = "g", domain.LaneAny
	task, err := coreAt(t, client, filed).CreateTask(client.Context(), ownerCaller, ops.TaskInput{Fields: in})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	return task.Key
}

func closeAt(t *testing.T, client *laraveltest.Client, when, key string) {
	t.Helper()
	if _, err := coreAt(t, client, when).CloseTask(client.Context(), ownerCaller, ops.TaskClose{Task: key, Reason: new("did it")}); err != nil {
		t.Fatalf("CloseTask: %v", err)
	}
}

func TestADayIsMidnightToMidnightInItsZoneAlsoWhenTheClocksChange(t *testing.T) {
	now := instant(t, "2026-12-22T03:30:00Z") // still the 21st in New York
	for _, c := range []struct {
		query    url.Values
		from, to string
		today    bool
	}{
		{url.Values{}, "2026-12-21T05:00:00Z", "2026-12-22T05:00:00Z", true},
		{url.Values{"zone": {"UTC"}}, "2026-12-22T00:00:00Z", "2026-12-23T00:00:00Z", true},
		{url.Values{"date": {"2026-03-08"}}, "2026-03-08T05:00:00Z", "2026-03-09T04:00:00Z", false}, // 23 hours
		{url.Values{"date": {"2026-11-01"}}, "2026-11-01T04:00:00Z", "2026-11-02T05:00:00Z", false}, // 25 hours
		// Past years: a zone's rules for a coming change differ between copies of the zone data.
		{url.Values{"date": {"2024-09-08"}, "zone": {"America/Santiago"}}, "2024-09-08T04:00:00Z", "2024-09-09T03:00:00Z", false}, // no midnight
		{url.Values{"date": {"2024-09-07"}, "zone": {"America/Santiago"}}, "2024-09-07T04:00:00Z", "2024-09-08T04:00:00Z", false},
		{url.Values{"date": {"2024-11-03"}, "zone": {"America/Havana"}}, "2024-11-03T04:00:00Z", "2024-11-04T05:00:00Z", false}, // two midnights
	} {
		w, problem := today.WindowOf(c.query, newYork, now)
		if problem != "" || !w.From.Equal(instant(t, c.from)) || !w.To.Equal(instant(t, c.to)) || w.IsToday != c.today {
			t.Errorf("%v: %+v %v", c.query, w, problem)
		}
	}
	for _, q := range []url.Values{{"date": {"2026-12-22"}}, {"date": {"yesterday"}}, {"zone": {"Mars/Base"}}, {"zone": {"Local"}}} {
		if _, problem := today.WindowOf(q, newYork, now); problem == "" {
			t.Errorf("%v was not refused", q)
		}
	}
}

func TestTodayCountsATaskOnTheLocalDayItClosed(t *testing.T) {
	client := ownerOnList(t)
	before := todayTask(t, client, domain.Input{"title": "closed 23:59 the day before"})
	first := todayTask(t, client, domain.Input{"title": "closed at midnight"})
	last := todayTask(t, client, domain.Input{"title": "closed 23:59"})
	after := todayTask(t, client, domain.Input{"title": "closed at the next midnight"})
	group := todayTask(t, client, domain.Input{"title": "a group", "type": "group"})
	dropped := todayTask(t, client, domain.Input{"title": "dropped"})
	reopened := todayTask(t, client, domain.Input{"title": "closed, then reopened"})
	closeAt(t, client, "2026-03-08T04:59:59Z", before)
	closeAt(t, client, "2026-03-08T05:00:00Z", first)
	closeAt(t, client, "2026-03-08T15:00:00Z", group)
	closeAt(t, client, "2026-03-08T15:00:00Z", reopened)
	closeAt(t, client, "2026-03-09T03:59:59Z", last)
	closeAt(t, client, "2026-03-09T04:00:00Z", after)
	noon := coreAt(t, client, "2026-03-08T16:00:00Z")
	if _, err := noon.DropTask(client.Context(), ownerCaller, ops.TaskDrop{Task: dropped, Drop: domain.DropInput{Resolution: domain.ResolutionWontDo}, Reason: new("no")}); err != nil {
		t.Fatal(err)
	}
	if _, err := noon.ReopenTask(client.Context(), ownerCaller, ops.TaskReopen{Task: reopened, Reason: new("not yet")}); err != nil {
		t.Fatal(err)
	}

	got := todayProp(t, client, url.Values{"date": {"2026-03-08"}, "zone": {newYork}})
	if at(t, got, "done", "total") != float64(2) || at(t, got, "dropped") != float64(1) {
		t.Errorf("want 2 done and 1 dropped: %v", got)
	}
	if at(t, got, "done", "items", 0, "key") != last || at(t, got, "done", "items", 1, "key") != first {
		t.Errorf("want the latest first, %s then %s: %v", last, first, at(t, got, "done", "items"))
	}
	if at(t, got, "done", "items", 0, "result") != nil {
		t.Errorf("a task closed by hand shows a worker's result")
	}
	if at(t, got, "day", "previous") != "2026-03-07" || at(t, got, "day", "next") != "2026-03-09" {
		t.Errorf("the days beside it: %v", got["day"])
	}
}

// tryOnce claims the task for the holder today-worker and finishes the attempt.
func tryOnce(t *testing.T, client *laraveltest.Client, key, outcome, summary string) {
	t.Helper()
	ctx, core := client.Context(), coreAt(t, client, "2026-03-08T13:00:00Z")
	got, err := core.ClaimTask(ctx, ownerCaller, ops.QueueClaim{Task: &key, Holder: new("today-worker"), Model: new("opus")})
	if err != nil || !got.Claimed {
		t.Fatalf("ClaimTask: %+v %v", got, err)
	}
	in := ops.AttemptFinish{Attempt: got.Attempt.Attempt.ID.String(), Outcome: &outcome, Summary: &summary, Verified: new("ran it"), Reason: new("so far")}
	if _, err = core.FinishAttempt(ctx, ownerCaller, in); err != nil {
		t.Fatalf("FinishAttempt %s: %v", outcome, err)
	}
}

func TestTodayListsARetriedTaskOnceWithTheResultThatStands(t *testing.T) {
	client := ownerOnList(t)
	ctx := client.Context()
	asActor(ctx, t, "today-worker", domain.CapRead, domain.CapConsume)
	key := todayTask(t, client, domain.Input{"title": "tried twice"})
	core := coreAt(t, client, "2026-03-08T13:00:00Z")
	if _, err := core.ReadyTask(ctx, ownerCaller, ops.TaskReady{Task: key}); err != nil {
		t.Fatal(err)
	}
	for i, try := range []struct{ outcome, summary string }{{"partial", "half of it"}, {"done", strings.Repeat("all of it ", 60)}} {
		if i > 0 {
			if _, err := core.UnblockTask(ctx, ownerCaller, ops.TaskUnblock{Task: key}); err != nil {
				t.Fatal(err)
			}
		}
		tryOnce(t, client, key, try.outcome, try.summary)
	}
	got := todayProp(t, client, url.Values{"date": {"2026-03-08"}, "zone": {newYork}})
	if at(t, got, "done", "total") != float64(1) {
		t.Fatalf("want the task once: %v", got["done"])
	}
	row := rowsByKey(t, got["done"])[key]
	summary, _ := at(t, row, "result", "summary").(string)
	if row["attempts"] != float64(2) || at(t, row, "result", "outcome") != "done" || at(t, row, "result", "model") != "opus" {
		t.Errorf("row: %v", row)
	}
	if !strings.HasPrefix(summary, "all of it") || !strings.HasSuffix(summary, "…") || len(summary) > 300 {
		t.Errorf("the summary is not cut: %q", summary)
	}
}

func TestTodayNeedsASignInAndSaysWhatItCannotRead(t *testing.T) {
	tests.New(t).WithoutRedirects().Get("/today").AssertRedirect("/login")
	client := ownerOnList(t)
	got := todayProp(t, client, url.Values{"date": {"2999-01-01"}})
	if problem, _ := got["problem"].(string); !strings.Contains(problem, "has not begun") {
		t.Errorf("a day to come: %v", got)
	}
	client.WithoutRedirects().Get("/today?task=ERG-1").AssertRedirect("/t/ERG-1")
}

func TestTodayCountsPastOnePageAndListsTheLatest(t *testing.T) {
	client := ownerOnList(t)
	core := coreAt(t, client, "2026-03-08T16:00:00Z")
	const n = ops.PageMax + 5
	for i := range n {
		task, err := core.CreateTask(client.Context(), ownerCaller, ops.TaskInput{Fields: domain.Input{"title": fmt.Sprintf("bulk %d", i), "goal": "g"}})
		if err == nil {
			_, err = core.CloseTask(client.Context(), ownerCaller, ops.TaskClose{Task: task.Key, Reason: new("done")})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	got := todayProp(t, client, url.Values{"date": {"2026-03-08"}})
	if at(t, got, "done", "total") != float64(n) || count(t, at(t, got, "done", "items")) != today.ListRows {
		t.Errorf("want %d counted and %d listed: %v", n, today.ListRows, at(t, got, "done", "total"))
	}
	if at(t, got, "done", "items", 0, "title") != fmt.Sprintf("bulk %d", n-1) {
		t.Errorf("the latest is not first: %v", at(t, got, "done", "items", 0))
	}
}

func TestTodayShowsARefusalInWordsNotAnEmptyList(t *testing.T) {
	client := tests.New(t)
	actor := blindActor(t, client).ID.String()
	blind := client.Create(factories.User, func(u *models.User) { u.ActorID = actor })
	res := client.ActingAs(&blind).WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Partial-Component", "Today").
		WithHeader("X-Inertia-Partial-Data", "today").Get("/today")
	var page struct {
		Props map[string]any `json:"props"`
	}
	if err := json.Unmarshal([]byte(res.AssertOK().Body), &page); err != nil {
		t.Fatal(err)
	}
	if problem, _ := at(t, page.Props, "today", "problem").(string); problem == "" || at(t, page.Props, "today", "active") != nil {
		t.Errorf("%v; want a refusal and no lists", page.Props["today"])
	}

	refused, err := today.SectionOf(today.Section{Total: 3}, &domain.RefusalError{Code: domain.CodeForbidden, Detail: "no"})
	if err != nil || refused.Problem == "" || refused.Total != 0 || refused.Items == nil {
		t.Errorf("a refused list: %+v %v", refused, err)
	}
	if _, err = today.SectionOf(today.Section{}, errors.New("the store is down")); err == nil {
		t.Error("a failed read passed as a list")
	}
}

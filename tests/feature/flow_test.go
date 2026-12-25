package feature_test

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// The Flow page at /flow (07#3.5, O-20, W6-08): the numbers of a period for the List's filters, each
// with the keys of the tasks it counted, and the List opening exactly those tasks from keys=.

func flowProp(t *testing.T, client *laraveltest.Client, query url.Values) pageProps {
	t.Helper()
	page := pageObject(t, client.Get("/flow?"+query.Encode()).AssertOK().AssertInertia("Flow").Body)
	return pageProps{page}
}

type pageProps struct{ inertiaPage }

func (p pageProps) at(t *testing.T, path ...any) any {
	t.Helper()
	return at(t, p.Props, append([]any{"flow"}, path...)...)
}

func stringsOf(t *testing.T, v any) []string {
	t.Helper()
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, k := range list {
		s, _ := k.(string)
		out = append(out, s)
	}
	return out
}

func TestFlowPageNeedsASignInAndDoesNotFollowEverySignal(t *testing.T) {
	client := tests.New(t)
	client.WithoutRedirects().Get("/flow").AssertRedirect("/login")
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	ctx := client.Context()
	in := domain.Input{"title": "w608 tagged", "goal": "g", "lane": domain.LaneAny, "tags": []string{"w608-menu"}}
	if _, err := services.From(ctx).Core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: in}); err != nil {
		t.Fatal(err)
	}
	page := pageObject(t, client.Get("/flow").AssertOK().AssertInertia("Flow").Body)
	if got := at(t, page.Props, "flow", "period", "days"); got != float64(7) {
		t.Errorf("the default period is %v days, want 7", got)
	}
	if _, ok := page.Props["lanes"]; !ok {
		t.Error("no lanes for the filter bar")
	}
	if !strings.Contains(fmt.Sprint(page.Props["tags"]), "w608-menu") {
		t.Errorf("the tag menu %v lacks the tag in use", page.Props["tags"])
	}
	if l := page.LiveProps["flow"].Listeners; len(l) != 0 {
		t.Errorf("the numbers listen on %+v; 07#3.5 has them refresh at most once a minute, not on every signal", l)
	}
}

// O-20 criterion 1: tasks done per day for the period, with the cycle and lead time counts.
// Criterion 3: each number carries the tasks it counted, and the List opens exactly those.
func TestO20_AC3_EachNumberLinksToExactlyTheTasksItCounted(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	keys := flowTasks(t, client, "w608-links", 3, 2)
	done := keys[:2]

	p := flowProp(t, client, url.Values{"project": {"w608-links"}})
	if got := stringsOf(t, p.at(t, "done", "keys")); len(got) != 2 || !slices.Contains(got, done[0]) || !slices.Contains(got, done[1]) {
		t.Fatalf("done keys %v, want the two closed %v", got, done)
	}
	if n := count(t, p.at(t, "days")); n != 7 {
		t.Fatalf("%d days listed, want 7", n)
	}
	perDay := 0
	for i := range 7 {
		perDay += len(stringsOf(t, p.at(t, "days", i, "done", "keys")))
	}
	if perDay != 2 {
		t.Errorf("the days list %d done tasks, want 2 (the period total)", perDay)
	}
	if got := p.at(t, "measures", 0, "stat", "n"); got != float64(2) {
		t.Errorf("lead time counts %v tasks, want 2", got)
	}

	// The List opens exactly the tasks a number counted: two done tasks, closed, and no others.
	counted := stringsOf(t, p.at(t, "done", "keys"))
	list := listPage(t, client, url.Values{"keys": {strings.Join(counted, ",")}})
	if got := titles(t, list); len(got) != 2 {
		t.Fatalf("the List shows %v, want the two tasks counted", got)
	}
	for _, title := range titles(t, list) {
		if !strings.Contains(title, "task 0") && !strings.Contains(title, "task 1") {
			t.Errorf("the List shows %q, which was not counted", title)
		}
	}
}

// O-20 criterion 4: under flow.min_samples (5) a measure says too few and gives no value.
func TestO20_AC4_AMeasureOfFewerThanFiveValuesIsTooFew(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	flowTasks(t, client, "w608-few", 3, 2)

	p := flowProp(t, client, url.Values{"project": {"w608-few"}})
	for i, id := range []string{"lead", "cycle", "wait"} {
		if p.at(t, "measures", i, "id") != id {
			t.Fatalf("measure %d is %v, want %s", i, p.at(t, "measures", i, "id"), id)
		}
		if p.at(t, "measures", i, "stat", "too_few") != true {
			t.Errorf("%s is not marked too few: %v", id, p.at(t, "measures", i, "stat"))
		}
	}
}

// O-20 criterion 2: the period is 7, 30 or 90 days or a range, and the List's filters narrow it.
func TestO20_AC2_ThePeriodAndTheFiltersChooseWhatIsCounted(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	flowTasks(t, client, "w608-a", 2, 2)
	flowTasks(t, client, "w608-b", 3, 3)

	for days, want := range map[string]float64{"7": 7, "30": 30, "90": 90} {
		p := flowProp(t, client, url.Values{"project": {"w608-b"}, "days": {days}})
		if p.at(t, "period", "days") != want || p.at(t, "done", "n") != float64(3) {
			t.Errorf("days=%s: period %v, done %v; want that period and 3 done", days, p.at(t, "period"), p.at(t, "done", "n"))
		}
	}
	if p := flowProp(t, client, url.Values{"project": {"w608-a"}}); p.at(t, "done", "n") != float64(2) {
		t.Errorf("the filter keeps project a's 2 done, got %v", p.at(t, "done", "n"))
	}
	today := time.Now().UTC().Format("2006-01-02")
	from := time.Now().UTC().AddDate(0, 0, -2).Format("2006-01-02")
	p := flowProp(t, client, url.Values{"project": {"w608-b"}, "from": {from}, "to": {today}})
	if p.at(t, "period", "days") != float64(3) || p.at(t, "period", "first") != from {
		t.Errorf("a range of three days: period %v", p.at(t, "period"))
	}
}

// W6-08: the open tasks under each flag are counted and linked: an overdue task shows under overdue.
func TestFlowCountsOpenTasksByFlagWithTheirKeys(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	ctx := client.Context()
	in := domain.Input{"title": "w608 late", "goal": "g", "project": "w608-flags", "lane": domain.LaneAny, "due_at": time.Now().Add(-48 * time.Hour)}
	late, err := services.From(ctx).Core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: in})
	if err != nil {
		t.Fatal(err)
	}
	p := flowProp(t, client, url.Values{"project": {"w608-flags"}})
	if p.at(t, "flags", 0, "id") != "overdue" || p.at(t, "flags", 0, "n") != float64(1) ||
		strings.Join(stringsOf(t, p.at(t, "flags", 0, "keys")), ",") != late.Key {
		t.Errorf("flags %v; want one overdue task, %s", p.at(t, "flags"), late.Key)
	}
	for flag, want := range map[string]int{"overdue": 1, "retried": 0} {
		if n := count(t, listPage(t, client, url.Values{"project": {"w608-flags"}, "flag": {flag}})["items"]); n != want {
			t.Errorf("the List with flag=%s: %d tasks; want %d", flag, n, want)
		}
	}
}

func TestFlowSaysInWordsWhenThePeriodCannotBeRead(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	for _, q := range []url.Values{
		{"days": {"5"}},
		{"from": {"2026-12-10"}},
		{"from": {"2026-12-10"}, "to": {"2026-12-01"}},
		{"from": {"2024-01-01"}, "to": {"2026-12-01"}},
		{"status": {"nonsense"}},
		{"flag": {"overdue"}},
		{"holder": {"agent-1"}},
		{"waiting_on_owner": {"true"}},
	} {
		p := flowProp(t, client, q)
		if got, _ := p.at(t, "problem").(string); got == "" {
			t.Errorf("%v: no problem sentence", q)
		}
		if n := count(t, p.at(t, "days")); n != 0 {
			t.Errorf("%v: %d days shown beside a problem", q, n)
		}
	}
}

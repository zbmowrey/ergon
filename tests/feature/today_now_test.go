package feature_test

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/handlers/today"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// The Today page's sections about now (07#3.8, ERG-1628): open attempts, what waits, what is next.

func rowsByKey(t *testing.T, section any) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	items := at(t, section, "items")
	for i := range count(t, items) {
		row, _ := at(t, items, i).(map[string]any)
		key, _ := row["key"].(string)
		out[key] = row
	}
	return out
}

// mustDo fails the test on the first error of a list of steps.
func mustDo(t *testing.T, steps ...func() error) {
	t.Helper()
	for i, step := range steps {
		if err := step(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
}

func readyStep(ctx context.Context, core *ops.Core, key string) func() error {
	return func() error {
		_, err := core.ReadyTask(ctx, ownerCaller, ops.TaskReady{Task: key})
		return err
	}
}

func TestTodayShowsWhoWorksWhatWaitsAndWhatIsNextAndWritesNothing(t *testing.T) {
	client := ownerOnList(t)
	ctx, core := client.Context(), services.From(client.Context()).Core
	held := claimFor(t, client, "today-live", "Held now")
	stale := todayTask(t, client, domain.Input{"title": "claimed long ago"})
	long := coreAt(t, client, "2026-03-08T12:00:00Z")
	file := func(title, priority string) string {
		return todayTask(t, client, domain.Input{"title": title, "priority": priority})
	}
	blocked, asked, low, urgent := file("blocked", "normal"), file("asked about", "normal"), file("low", "low"), file("urgent", "urgent")
	ask := func() error {
		in := ops.QuestionAsk{Task: asked, Question: domain.QuestionInput{Body: new("Which one?"), Blocking: new(false)}}
		_, err := core.AskQuestion(ctx, ownerCaller, in)
		return err
	}
	mustDo(t, readyStep(ctx, long, stale), func() error {
		_, err := long.ClaimTask(ctx, ownerCaller, ops.QueueClaim{Task: &stale, Holder: new("today-live")})
		return err
	}, func() error {
		_, err := core.BlockTask(ctx, ownerCaller, ops.TaskBlock{Task: blocked, Reason: new("needs a key"), ReasonCode: new("manual"), BlockedOn: new("the vendor")})
		return err
	}, ask, ask, readyStep(ctx, core, low), readyStep(ctx, core, urgent))

	page := pageObject(t, client.Get("/today").AssertOK().AssertInertia("Today").Body)
	if len(page.LiveProps["today"].Listeners) == 0 {
		t.Error("the page does not follow the instance's signals")
	}
	got := page.Props["today"]
	active := rowsByKey(t, at(t, got, "active"))
	if active[held]["lease_state"] != "live" || active[held]["model"] != nil || active[held]["holder"] != "today-live" {
		t.Errorf("held now: %v", active[held])
	}
	if active[stale]["lease_state"] != "expired" {
		t.Errorf("a claim whose lease ran out: %v", active[stale])
	}
	waiting := rowsByKey(t, at(t, got, "waiting"))
	if len(waiting) != 1 || waiting[blocked]["blocked_on"] != "the vendor" {
		t.Errorf("waiting: %v", waiting)
	}
	if questions := rowsByKey(t, at(t, got, "asked")); len(questions) != 1 || count(t, questions[asked]["questions"]) != 2 {
		t.Errorf("asked: %v", questions)
	}
	next := at(t, got, "next", "items")
	if count(t, next) != 2 || at(t, next, 0, "key") != urgent || at(t, next, 1, "key") != low {
		t.Errorf("next: %v", next)
	}
	again := pageObject(t, client.Get("/today").AssertOK().Body)
	if again.Props["seq"] != page.Props["seq"] {
		t.Errorf("reading the page wrote an event: %v then %v", page.Props["seq"], again.Props["seq"])
	}
}

func TestAPastDayDoesNotShowHowThingsStandNow(t *testing.T) {
	past := todayProp(t, ownerOnList(t), url.Values{"date": {"2026-03-08"}})
	if past["active"] != nil || past["waiting"] != nil || past["next"] != nil {
		t.Errorf("a past day: %v", past)
	}
}

func TestTodaySaysItIsEmpty(t *testing.T) {
	got := todayProp(t, ownerOnList(t), url.Values{})
	for _, s := range []string{"done", "active", "waiting", "asked", "next"} {
		if at(t, got, s, "total") != float64(0) || at(t, got, s, "problem") != "" || count(t, at(t, got, s, "items")) != 0 {
			t.Errorf("%s: %v", s, got[s])
		}
	}
}

func TestMergeIsTheOneOrderEachTaskOnce(t *testing.T) {
	task := func(n int64, p domain.Priority) domain.Task {
		return domain.Task{ID: domain.SettingID(fmt.Sprint(n)), Key: fmt.Sprint(n), Number: n, Priority: p, Ordinal: "a"}
	}
	shared, high, low := task(1, domain.PriorityNormal), task(2, domain.PriorityHigh), task(3, domain.PriorityLow)
	lanes := []ops.LanePeek{
		{EligibleCount: 2, Next: []domain.Task{shared, low}},
		{EligibleCount: 2, Next: []domain.Task{high, shared}},
	}
	got, more := today.Merge(lanes, 10)
	if len(got) != 3 || got[0].Key != "2" || got[1].Key != "1" || got[2].Key != "3" || more {
		t.Errorf("merged %v, more %v", got, more)
	}
	if got, more = today.Merge(lanes, 2); len(got) != 2 || !more {
		t.Errorf("cut at 2: %v, more %v", got, more)
	}
}

func TestTodayLeavesOutADeletedTaskWithAnOpenQuestion(t *testing.T) {
	client := ownerOnList(t)
	ctx, core := client.Context(), services.From(client.Context()).Core
	key := todayTask(t, client, domain.Input{"title": "deleted with a question"})
	mustDo(t, func() error {
		_, err := core.AskQuestion(ctx, ownerCaller, ops.QuestionAsk{Task: key, Question: domain.QuestionInput{Body: new("Still?"), Blocking: new(false)}})
		return err
	}, func() error {
		_, err := core.CloseTask(ctx, ownerCaller, ops.TaskClose{Task: key, Reason: new("done")})
		return err
	}, func() error {
		_, err := core.DeleteTask(ctx, ownerCaller, ops.TaskDeletion{Task: key, Reason: new("a mistake")})
		return err
	})
	got := todayProp(t, client, url.Values{})
	if at(t, got, "asked", "total") != float64(0) || at(t, got, "done", "total") != float64(0) {
		t.Errorf("a deleted task shows: %v %v", got["asked"], got["done"])
	}
}

func TestShortCutsALongTextAtWholeCharacters(t *testing.T) {
	if got := today.Short(new(strings.Repeat("é", 400))); *got != strings.Repeat("é", 280)+"…" {
		t.Errorf("cut to %q", *got)
	}
	if got := today.Short(new(" fits ")); *got != "fits" || today.Short(nil) != nil {
		t.Errorf("a short text: %q", *got)
	}
}

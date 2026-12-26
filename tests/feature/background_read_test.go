package feature_test

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/handlers/taskpage"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// A refusal waits in the session for the editor's own page read. A live reload that lands first
// must leave it there: without it the editor closes as if it had saved and the text is lost.
func TestO15_AC3_ALiveReloadLeavesTheRefusalToTheEditor(t *testing.T) {
	for _, driver := range []string{"memory", "database"} {
		t.Run(driver, func(t *testing.T) {
			client := tests.New(t, laraveltest.Env(map[string]string{"SESSION_DRIVER": driver}))
			user := client.Create(factories.User)
			signedIn(t, client, &user)
			ctx := client.Context()
			task, err := services.From(ctx).Core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "edit me"}})
			if err != nil {
				t.Fatal(err)
			}
			path := "/t/" + task.Key
			client.Get(path).AssertOK()
			edit := func(title string) {
				client.WithoutRedirects().Post(path+"/fields", url.Values{
					"field": {"title"}, "value": {title}, "version": {strconv.FormatInt(task.Version, 10)},
				}).AssertStatus(302)
			}
			edit("saved first")
			client.Get(path).AssertOK()

			edit("stale")
			client.WithHeader(services.BackgroundHeader, "1").Get(path).AssertOK()
			client.WithHeader(services.BackgroundHeader, "1").Get("/frame/since?seq=0").AssertOK()

			if got := refusalOf(t, client.Get(path).AssertOK().Body, "edit_title"); got != taskpage.StaleEdit {
				t.Errorf("the editor's own read got the refusal %q, want %q", got, taskpage.StaleEdit)
			}
			if got := refusalOf(t, client.Get(path).AssertOK().Body, "edit_title"); got != "" {
				t.Errorf("the refusal came back on a later read: %q", got)
			}
		})
	}
}

// An open page only makes background reads, and its owner must not be signed out for it.
func TestO15_AC3_ABackgroundReadKeepsTheSessionInUse(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SESSION_DRIVER": "database"}))
	user := client.Create(factories.User)
	signedIn(t, client, &user)
	ctx := client.Context()
	client.Get("/tasks").AssertOK()

	type row struct {
		Payload      string
		LastActivity time.Time
	}
	read := func() row {
		rows, err := db.Table("sessions").Select("payload", "last_activity").Get[row](ctx)
		if err != nil || len(rows) != 1 {
			t.Fatalf("sessions %v, error %v; want one", rows, err)
		}
		return rows[0]
	}
	idle := time.Now().Add(-time.Hour)
	if _, err := db.Table("sessions").Update(ctx, db.Values{"last_activity": idle}); err != nil {
		t.Fatal(err)
	}
	before := read()
	client.WithHeader(services.BackgroundHeader, "1").Get("/tasks").AssertOK()
	after := read()
	if after.Payload != before.Payload {
		t.Error("a background read changed the session")
	}
	if used := after.LastActivity.Sub(before.LastActivity); used < 59*time.Minute || used > 70*time.Minute {
		t.Errorf("last use moved by %s, want about an hour", used)
	}
}

// A signed-out tab's live reload is sent to the login page; the session keeps the page it was on.
func TestO15_AC3_ABackgroundReadOfAGuestKeepsItsPage(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SESSION_DRIVER": "database"}))
	client.Get("/login").AssertOK()
	client.WithoutRedirects().WithHeader(services.BackgroundHeader, "1").Get("/t/ERG-1").AssertRedirect("/login")
	kept, err := db.Table("sessions").Where("payload", "like", `%"intended":"%/t/ERG-1"%`).Count(client.Context())
	if err != nil || kept != 1 {
		t.Errorf("%d sessions keep the page to return to, error %v; want 1", kept, err)
	}
}

// refusalOf reads the refusal under key from a page's errors, or "".
func refusalOf(t *testing.T, body, key string) string {
	t.Helper()
	errs, _ := pageObject(t, body).Props["errors"].(map[string]any)
	words, _ := errs[key].(string)
	return words
}

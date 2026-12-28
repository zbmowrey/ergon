package feature_test

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/handlers/taskpage"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// Field edits in the task page (roadmap row W5-07): a field with the version the page showed, a
// stale edit refused in words, tags and links.

func TestO15_AC1_TheTaskPageEditsFields(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	ctx := client.Context()
	core := services.From(ctx).Core
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "edit me", "goal": "old goal"}})
	if err != nil {
		t.Fatal(err)
	}
	props := pageObject(t, client.Get("/t/"+task.Key).AssertOK().Body).Props
	if count(t, props["editable"]) == 0 || count(t, props["link_kinds"]) != len(taskpage.LinkKinds()) {
		t.Fatalf("editable %v link_kinds %v", props["editable"], props["link_kinds"])
	}

	post := client.WithoutRedirects()
	v := strconv.FormatInt(task.Version, 10)
	post.Post("/t/"+task.Key+"/fields", url.Values{"field": {"goal"}, "value": {"new goal"}, "version": {v}}).AssertRedirect("/t/" + task.Key)
	got, _ := core.GetTask(ctx, ownerCaller, task.Key)
	if got.Goal == nil || *got.Goal != "new goal" || got.Version != task.Version+1 {
		t.Fatalf("goal %v version %d", got.Goal, got.Version)
	}
	// The same version again is stale: refused, nothing written.
	post.Post("/t/"+task.Key+"/fields", url.Values{"field": {"goal"}, "value": {"stale goal"}, "version": {v}}).AssertStatus(302)
	// An empty value clears a field; a field the page does not edit and a bad version are refused.
	next := strconv.FormatInt(got.Version, 10)
	post.Post("/t/"+task.Key+"/fields", url.Values{"field": {"goal"}, "value": {"  "}, "version": {next}}).AssertRedirect("/t/" + task.Key)
	post.Post("/t/"+task.Key+"/fields", url.Values{"field": {"status"}, "value": {"done"}, "version": {next}}).AssertStatus(302)
	post.Post("/t/"+task.Key+"/fields", url.Values{"field": {"title"}, "value": {"x"}, "version": {"nope"}}).AssertStatus(302)
	post.Post("/t/"+task.Key+"/fields", url.Values{"field": {"priority"}, "value": {"someday"}, "version": {strconv.FormatInt(got.Version+1, 10)}}).AssertStatus(302)
	got, _ = core.GetTask(ctx, ownerCaller, task.Key)
	if got.Goal != nil || got.Version != task.Version+2 || got.Priority != domain.PriorityNormal {
		t.Errorf("after clear: goal %v version %d priority %s", got.Goal, got.Version, got.Priority)
	}
}

func TestO06_AC5_O15_AC3_StaleEditSaysSo(t *testing.T) {
	err := &domain.RefusalError{Code: domain.CodeVersionConflict}
	if w, _ := taskpage.Words(err); w == taskpage.StaleEdit || len(taskpage.StaleEdit) == 0 {
		t.Error("the stale edit has its own words")
	}
	if lane := taskpage.EditableFields([]string{"any"})[3]; lane.Name != "lane" || !slices.Equal(lane.Options, []string{"any"}) {
		t.Errorf("lane editor %v", lane)
	}
}

// ERG-2370: type, repo, area, estimates, due and not before are edited too: the text becomes the
// field's type, a time is read in the instance's zone, and a text that is neither is refused in words.
func TestO15_AC1_TheTaskPageEditsFactsEstimatesAndTimes(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	ctx := client.Context()
	core := services.From(ctx).Core
	if _, err := core.SetSetting(ctx, ownerCaller, ops.SettingSetInput{Key: "instance.time_zone", Value: []byte(`"America/New_York"`)}); err != nil {
		t.Fatal(err)
	}
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "correct my facts"}})
	if err != nil {
		t.Fatal(err)
	}
	post, zone := client.WithoutRedirects(), "America/New_York"
	now := func() domain.Task {
		got, _ := core.GetTask(ctx, ownerCaller, task.Key)
		return got
	}
	save := func(field, value string, version int64) string {
		t.Helper()
		post.Post("/t/"+task.Key+"/fields", url.Values{"field": {field}, "value": {value}, "version": {strconv.FormatInt(version, 10)}, "zone": {zone}}).AssertStatus(302)
		return fmt.Sprint(pageObject(t, client.Get("/t/"+task.Key).AssertOK().Body).Props["errors"])
	}
	for _, f := range [][3]string{ // field, value, and the words of its refusal; none: it is stored
		{"type", "bug", ""},
		{"type", "", "may not be null"},
		{"repo", "ergon", ""},
		{"area", "dashboard", ""},
		{"effort", "3", ""},
		{"effort", "", ""},
		{"effort", "2", ""},
		{"effort", "much", "whole number"},
		{"effort", "6", "from 1 to 5"},
		{"impact", "4", ""},
		{"confidence", "5", ""},
		{"expected_minutes", "45", ""},
		{"not_before", "2026-01-05T09:00:30", ""},
		{"due_at", "2026-01-01T00:00", "before not_before"},
		{"due_at", "2026-08-01T17:00", ""},
		{"due_at", "", ""},
		{"due_at", "2026-07-01T17:00", ""},
		{"due_at", "soon", "a date and a time"},
	} {
		before := now().Version
		errs := save(f[0], f[1], before)
		if stored := now().Version == before+1; stored != (f[2] == "") || !strings.Contains(errs, f[2]) || strings.Contains(errs, "_changed") {
			t.Errorf("%s = %q: stored %t, errors %s", f[0], f[1], stored, errs)
		}
	}
	got := now()
	facts := fmt.Sprintf("%s %s %s %d %d %d %d", got.Type, *got.Repo, *got.Area, *got.Effort, *got.Impact, *got.Confidence, *got.ExpectedMinutes)
	times := got.DueAt.UTC().Format(time.RFC3339) + " " + got.NotBefore.UTC().Format(time.RFC3339)
	if facts != "bug ergon dashboard 2 4 5 45" || times != "2026-07-01T21:00:00Z 2026-01-05T14:00:30Z" {
		t.Errorf("stored %s, due and not before %s", facts, times)
	}
	// Only a stale edit names the fields changed meanwhile; a time is read in the zone its editor named.
	if errs := save("due_at", "2026-08-01T17:00", got.Version-1); !strings.Contains(errs, taskpage.StaleEdit) || !strings.Contains(errs, "edit_due_at_changed") {
		t.Errorf("stale: %s", errs)
	}
	zone = "Mars/Base"
	if errs := save("due_at", "2026-08-01T17:00", got.Version); !strings.Contains(errs, "no time zone Ergon knows") {
		t.Errorf("unknown zone: %s", errs)
	}
	zone = "UTC"
	if save("due_at", "2026-08-01T17:00", got.Version); now().DueAt.UTC().Hour() != 17 {
		t.Errorf("due %v, entered as 17:00 UTC", now().DueAt)
	}
	if shown := pageObject(t, client.Get("/t/"+task.Key).AssertOK().Body).Props["zone"]; shown != "America/New_York" {
		t.Errorf("zone %v", shown)
	}
}

func TestO15_AC1_AFieldTextThatIsNoValueIsRefusedInWords(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ field, posted, words string }{
		{"effort", "2.5", "whole number"},
		{"expected_minutes", "an hour", "whole number"},
		{"not_before", "2026-03-31", "a date and a time"},
		{"due_at", "0026-03-31T17:00", "a date and a time"},
		{"due_at", "2026-03-29T02:30", "Europe/Paris skip that time"}, // the clocks go from 02:00 to 03:00
	} {
		if v, problem := taskpage.FieldValue(c.field, c.posted, paris); v != nil || !strings.Contains(problem, c.words) {
			t.Errorf("%s %q: %v, %q", c.field, c.posted, v, problem)
		}
	}
}

func TestTheTaskPageEditsTagsAndLinks(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user).WithoutRedirects()
	ctx := client.Context()
	core := services.From(ctx).Core
	file := func(title string) domain.Task {
		got, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": title}})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	a, b := file("tagged and linked"), file("the other end")

	client.Post("/t/"+a.Key+"/tags", url.Values{"op": {"tag"}, "names": {"UI, w5 edits"}}).AssertRedirect("/t/" + a.Key)
	client.Post("/t/"+a.Key+"/tags", url.Values{"op": {"untag"}, "names": {"w5"}}).AssertRedirect("/t/" + a.Key)
	client.Post("/t/"+a.Key+"/tags", url.Values{"op": {"tag"}, "names": {"Not A Tag!"}}).AssertStatus(302)
	if got, _ := core.GetTask(ctx, ownerCaller, a.Key); !slices.Equal(got.Tags, []string{"edits", "ui"}) {
		t.Errorf("tags %v", got.Tags)
	}

	client.Post("/t/"+a.Key+"/links", url.Values{"other": {b.Key}, "kind": {"depends_on"}, "note": {"needs it"}}).AssertRedirect("/t/" + a.Key)
	client.Post("/t/"+a.Key+"/links", url.Values{"other": {b.Key}, "kind": {"related_to"}, "inbound": {"1"}}).AssertRedirect("/t/" + a.Key)
	client.Post("/t/"+a.Key+"/links", url.Values{"other": {a.Key}, "kind": {"related_to"}}).AssertStatus(302) // to itself: refused
	client.Post("/t/"+a.Key+"/links", url.Values{"other": {b.Key}, "kind": {"sideways"}}).AssertStatus(302)
	with, err := core.GetTaskWith(ctx, ownerCaller, a.Key, []string{ops.IncludeLinks})
	if err != nil || len(with.Links) != 2 {
		t.Fatalf("links %v %v", with.Links, err)
	}
	for _, l := range with.Links {
		client.Post("/t/"+a.Key+"/links/remove", url.Values{"link": {l.Link.ID.String()}}).AssertRedirect("/t/" + a.Key)
	}
	client.Post("/t/"+a.Key+"/links/remove", url.Values{"link": {with.Links[0].Link.ID.String()}}).AssertStatus(302) // gone: refused
	client.Post("/t/"+a.Key+"/links/remove", url.Values{}).AssertStatus(302)
	if with, _ = core.GetTaskWith(ctx, ownerCaller, a.Key, []string{ops.IncludeLinks}); len(with.Links) != 0 {
		t.Errorf("links left %v", with.Links)
	}
}

// W5-14: the page edits the owner's own comment with the comment's version: the words change, the
// old words stay in the history, a stale version is refused in words and writes nothing, and the
// timeline offers the edit on the owner's comments only.
func TestO14_AC5_TheTaskPageEditsOwnComments(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	ctx := client.Context()
	core := services.From(ctx).Core
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "talk"}})
	if err != nil {
		t.Fatal(err)
	}
	post := client.WithoutRedirects()
	post.Post("/t/"+task.Key+"/comments", url.Values{"body": {"first words"}}).AssertRedirect("/t/" + task.Key)
	page, _ := core.ListComments(ctx, ownerCaller, ops.CommentList{Task: task.Key, Limit: 5})
	if len(page.Comments) != 1 {
		t.Fatalf("comments %v", page.Comments)
	}
	id := page.Comments[0].ID.String()
	props := pageObject(t, client.Get("/t/"+task.Key).AssertOK().Body).Props
	if entries := fmt.Sprint(props["timeline"]); !strings.Contains(entries, "mine:true") || !strings.Contains(entries, id) {
		t.Errorf("the timeline does not offer the edit: %s", entries)
	}
	edit := func(body, version string) {
		post.Post("/t/"+task.Key+"/comments/edit", url.Values{"comment": {id}, "body": {body}, "version": {version}}).AssertStatus(302)
	}
	edit("better words", "1")
	got, _ := core.ListComments(ctx, ownerCaller, ops.CommentList{Task: task.Key, Limit: 5})
	if c := got.Comments[0]; c.Body != "better words" || c.Version != 2 || c.EditedAt == nil {
		t.Fatalf("after the edit: %+v", c)
	}
	checkRefusedEdits(t, client, task.Key, id, edit)
	edit("", "2")                                                                                                                  // no words: refused by the form
	post.Post("/t/"+task.Key+"/comments/edit", url.Values{"comment": {"nope"}, "body": {"x"}, "version": {"2"}}).AssertStatus(302) // no such comment
	if after := fmt.Sprint(pageObject(t, client.Get("/t/"+task.Key).AssertOK().Body).Props["timeline"]); !strings.Contains(after, "edited_at:") {
		t.Errorf("the timeline does not say the comment was edited: %s", after)
	}
	got, _ = core.ListComments(ctx, ownerCaller, ops.CommentList{Task: task.Key, Limit: 5})
	if c := got.Comments[0]; c.Body != "better words" || c.Version != 2 {
		t.Errorf("a refused edit wrote: %+v", c)
	}
	history, _ := core.TaskHistory(ctx, ownerCaller, task.Key, ops.Page{Limit: 20})
	var kept bool
	for _, e := range history.Events {
		kept = kept || (e.Action == ops.OpCommentEdit && strings.Contains(string(e.Changes[0].Before), "first words"))
	}
	if !kept {
		t.Error("the old words are not in the history")
	}
}

// checkRefusedEdits holds that a stale version and an invalid one are each refused in their own words.
func checkRefusedEdits(t *testing.T, client *laraveltest.Client, key, id string, edit func(body, version string)) {
	t.Helper()
	edit("stale words", "1") // the version the page showed before: refused, nothing written
	conflict := "comment_" + id + "_stale"
	errors := func() string {
		return fmt.Sprint(pageObject(t, client.Get("/t/"+key).AssertOK().Body).Props["errors"])
	}
	if got := errors(); !strings.Contains(got, conflict) {
		t.Errorf("missing comment conflict: %s", got)
	}
	edit("words", "nope")
	if got := errors(); strings.Contains(got, conflict) || !strings.Contains(got, "comment_"+id) {
		t.Errorf("invalid version must be a field error: %s", got)
	}
}

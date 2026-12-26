package feature_test

import (
	"net/url"
	"regexp"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// The owner's answers from the dashboard (roadmap row W5-09): questions listed with an answer form on
// Waiting on me and in the task page, and accept or request changes on a task in review.

// askOn files a task and asks a blocking question of it with two options, so the task waits in
// needs_owner (T-12), and returns the task's key and the question's key.
func askOn(t *testing.T, client *laraveltest.Client) (task, question string) {
	t.Helper()
	ctx := client.Context()
	core := services.From(ctx).Core
	got, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "asks a question"}})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	res, err := core.AskQuestion(ctx, ownerCaller, ops.QuestionAsk{Task: got.Key, Question: domain.QuestionInput{
		Body:    new("Which way?"),
		Options: []domain.QuestionOption{{Key: "a", Label: "Left"}, {Key: "b", Label: "Right"}},
	}})
	if err != nil {
		t.Fatalf("AskQuestion: %v", err)
	}
	return got.Key, res.Question.Question.Key
}

// inReview files a task that asks for review, claims it as the owner and finishes it done: it waits
// in in_review (T-16). It returns the task's key.
func inReview(t *testing.T, client *laraveltest.Client) string {
	t.Helper()
	ctx := client.Context()
	core := services.From(ctx).Core
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{
		"title": "reviewed", "goal": "do it", "lane": "any", "review_required": true,
	}})
	if err == nil {
		_, err = core.ReadyTask(ctx, ownerCaller, ops.TaskReady{Task: task.Key})
	}
	if err != nil {
		t.Fatalf("file and ready: %v", err)
	}
	claim, err := core.ClaimTask(ctx, ownerCaller, ops.QueueClaim{Task: &task.Key})
	if err != nil || !claim.Claimed {
		t.Fatalf("ClaimTask: %+v, %v", claim, err)
	}
	_, err = core.FinishAttempt(ctx, ownerCaller, ops.AttemptFinish{
		Attempt: claim.Attempt.Attempt.ID.String(), Outcome: new("done"), Summary: new("did it"),
	})
	if err != nil {
		t.Fatalf("FinishAttempt: %v", err)
	}
	got, _ := core.GetTask(ctx, ownerCaller, task.Key)
	if got.Status != domain.StatusInReview {
		t.Fatalf("finished task is %s, want in_review", got.Status)
	}
	return task.Key
}

func TestO10_AC5_WaitingListsQuestionsAndAnswersOne(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	core := services.From(client.Context()).Core
	task, question := askOn(t, client)

	page := pageObject(t, client.Get("/waiting").AssertOK().AssertInertia("Waiting").Body)
	if at(t, page.Props, "questions", "items", 0, "key") != question || at(t, page.Props, "questions", "items", 0, "task", "key") != task {
		t.Errorf("questions %v; want %s on %s", page.Props["questions"], question, task)
	}
	if l := page.LiveProps["questions"].Listeners; len(l) != 1 || l[0].Channel.Name != "ergon.instance" {
		t.Errorf("questions listen on %+v", l)
	}

	// An empty answer is refused by the core, in words, under the question's own key.
	client.WithoutRedirects().Post("/questions/"+question+"/answer", url.Values{"answer": {" "}, "back": {"waiting"}}).AssertStatus(302)
	client.WithoutRedirects().Post("/questions/"+question+"/answer", url.Values{"answer": {"Go left."}, "chosen_option": {"a"}, "back": {"task"}}).
		AssertRedirect("/t/" + task)

	got, err := core.ListQuestions(client.Context(), ownerCaller, ops.QuestionList{Tasks: []string{task}, States: []string{"answered"}})
	if err != nil || len(got.Questions) != 1 || *got.Questions[0].Question.Answer != "Go left." || *got.Questions[0].Question.ChosenOption != "a" {
		t.Errorf("answered: %+v, %v", got, err)
	}
	if tk, _ := core.GetTask(client.Context(), ownerCaller, task); tk.Status == domain.StatusNeedsOwner {
		t.Errorf("the task still waits after its only question was answered")
	}

	// The task page lists the question with its answer.
	page = pageObject(t, client.Get("/t/"+task).AssertOK().Body)
	if at(t, page.Props, "questions", "items", 0, "state") != "answered" || page.Props["review"] != false {
		t.Errorf("task page questions %v, review %v", page.Props["questions"], page.Props["review"])
	}
	// A second answer without revision is refused; the page goes back with the refusal.
	client.WithoutRedirects().Post("/questions/"+question+"/answer", url.Values{"answer": {"again"}, "back": {"bogus"}}).AssertStatus(302)
}

func TestWithdrawAQuestionFromTheDashboard(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	core := services.From(client.Context()).Core
	task, question := askOn(t, client)
	path := "/questions/" + question + "/withdraw"
	form := func(note, back string) url.Values { return url.Values{"note": {note}, "back": {back}} }

	// Without a note, or a known place to go back to, nothing changes and the task still waits.
	client.WithoutRedirects().Post(path, form(" ", "waiting")).AssertStatus(302)
	errs, _ := pageObject(t, client.Get("/waiting").Body).Props["errors"].(map[string]any)
	if msg, _ := errs["withdraw_"+question].(string); msg == "" {
		t.Errorf("no refusal in words under the form's key: %v", errs)
	}
	client.WithoutRedirects().Post(path, form("moot", "bogus")).AssertStatus(302)
	if tk, _ := core.GetTask(client.Context(), ownerCaller, task); tk.Status != domain.StatusNeedsOwner {
		t.Errorf("a refused withdrawal moved the task to %s", tk.Status)
	}

	client.WithoutRedirects().Post(path, form("Settled in the plan.", "waiting")).AssertRedirect("/waiting")
	if tk, _ := core.GetTask(client.Context(), ownerCaller, task); tk.Status == domain.StatusNeedsOwner {
		t.Errorf("the task still waits after its only question was withdrawn")
	}
	page := pageObject(t, client.Get("/t/"+task).AssertOK().Body)
	if at(t, page.Props, "questions", "items", 0, "state") != "withdrawn" || at(t, page.Props, "questions", "items", 0, "withdrawn_note") != "Settled in the plan." {
		t.Errorf("task page questions %v; want it withdrawn with its note", page.Props["questions"])
	}

	// A question that is closed already is refused, and its note stays.
	client.WithoutRedirects().Post(path, form("again", "task")).AssertStatus(302)
	got, err := core.ListQuestions(client.Context(), ownerCaller, ops.QuestionList{Tasks: []string{task}, States: []string{"withdrawn"}})
	if err != nil || len(got.Questions) != 1 || *got.Questions[0].Question.WithdrawnNote != "Settled in the plan." {
		t.Errorf("withdrawn: %+v, %v", got, err)
	}
}

// lateRefusal sends one of the two forms to a closed question and returns the refusal shown on
// Waiting on me. Each form reads its own field and leaves the other's.
func lateRefusal(t *testing.T, client *laraveltest.Client, verb, question, task string) string {
	t.Helper()
	client.WithoutRedirects().Post("/questions/"+question+"/"+verb, url.Values{
		"answer": {"Too late."}, "note": {"Too late."}, "task": {task}, "back": {"waiting"},
	}).AssertStatus(302)
	errs, _ := pageObject(t, client.Get("/waiting").Body).Props["errors"].(map[string]any)
	msg, _ := errs[verb+"_"+question].(string)
	return msg
}

// relayActor registers an agent that may speak for the owner, and is the caller it makes doing so.
func relayActor(t *testing.T, client *laraveltest.Client) domain.Caller {
	t.Helper()
	saved, err := services.From(client.Context()).Core.SaveActor(client.Context(), domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI}, ops.ActorSaveInput{Actor: domain.ActorSave{
		Handle: "relay", DisplayName: "Relay", Kind: domain.ActorAgent, AgentKind: new("claude-code"),
		Capabilities: []domain.Capability{domain.CapRead, domain.CapProduce, domain.CapRelay},
	}})
	if err != nil {
		t.Fatalf("SaveActor: %v", err)
	}
	return domain.Caller{ActorID: saved.Actor.ID, Surface: domain.SurfaceMCP, OnBehalfOf: domain.OwnerHandle}
}

// closeElsewhere closes a question without the dashboard: answered by the caller, or withdrawn by
// the owner with a note.
func closeElsewhere(t *testing.T, client *laraveltest.Client, by domain.Caller, question, state string) {
	t.Helper()
	core := services.From(client.Context()).Core
	var err error
	if state == "answered" {
		_, err = core.AnswerQuestion(client.Context(), by, ops.QuestionAnswer{Question: question, Answer: new("Left.")})
	} else {
		_, err = core.WithdrawQuestion(client.Context(), ownerCaller, ops.QuestionWithdraw{Question: question, Note: new("Moot <now>.")})
	}
	if err != nil {
		t.Fatalf("close %s: %v", question, err)
	}
}

// ERG-2510: a form sent after its question was closed elsewhere is refused with how it was closed.
func TestARefusalOfAClosedQuestionSaysHowItWasClosed(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	relay := relayActor(t, client)
	const at = ` at \d{4}-\d\d-\d\d \d\d:\d\d UTC`
	answered, withdrawn := regexp.MustCompile(`Answered by relay for owner`+at+`\.$`), regexp.MustCompile(`Withdrawn`+at+`: Moot <now>\.$`)
	for _, c := range []struct {
		verb, state string
		want        *regexp.Regexp
	}{
		{"answer", "answered", answered},
		{"answer", "withdrawn", withdrawn},
		{"withdraw", "answered", answered},
		{"withdraw", "withdrawn", withdrawn},
	} {
		t.Run(c.verb+" after it was "+c.state, func(t *testing.T) {
			task, question := askOn(t, client)
			closeElsewhere(t, client, relay, question, c.state)
			if msg := lateRefusal(t, client, c.verb, question, task); !c.want.MatchString(msg) {
				t.Errorf("refusal %q; want it to match %s", msg, c.want)
			}
			// Without the task, with another one or with one that is not there, the plain refusal shows.
			other, _ := askOn(t, client)
			plain := lateRefusal(t, client, c.verb, question, "")
			wrong, unknown := lateRefusal(t, client, c.verb, question, other), lateRefusal(t, client, c.verb, question, "ERG-999999")
			if plain == "" || c.want.MatchString(plain) || wrong != plain || unknown != plain {
				t.Errorf("refusals %q, %q and %q; want the plain one", plain, wrong, unknown)
			}
		})
	}
}

func TestAcceptAndRequestChangesFromTheDashboard(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	core := services.From(client.Context()).Core
	accept, back := inReview(t, client), inReview(t, client)

	page := pageObject(t, client.Get("/t/"+accept).AssertOK().Body)
	if page.Props["review"] != true {
		t.Errorf("a task in review: review prop %v", page.Props["review"])
	}

	client.WithoutRedirects().Post("/t/"+accept+"/review", url.Values{"decision": {"accept"}, "note": {"good"}, "back": {"task"}}).
		AssertRedirect("/t/" + accept)
	// Request changes needs a note: without one the core refuses and nothing moves.
	client.WithoutRedirects().Post("/t/"+back+"/review", url.Values{"decision": {"request_changes"}, "back": {"waiting"}}).AssertStatus(302)
	if got, _ := core.GetTask(client.Context(), ownerCaller, back); got.Status != domain.StatusInReview {
		t.Errorf("a refused request moved the task to %s", got.Status)
	}
	client.WithoutRedirects().Post("/t/"+back+"/review", url.Values{"decision": {"request_changes"}, "note": {"redo it"}, "back": {"waiting"}}).
		AssertRedirect("/waiting")

	if got, _ := core.GetTask(client.Context(), ownerCaller, accept); got.Status != domain.StatusDone {
		t.Errorf("accepted task is %s, want done", got.Status)
	}
	if got, _ := core.GetTask(client.Context(), ownerCaller, back); got.Status != domain.StatusReady {
		t.Errorf("returned task is %s, want ready", got.Status)
	}
	// A decision that is neither word is a validation failure.
	client.WithoutRedirects().Post("/t/"+accept+"/review", url.Values{"decision": {"maybe"}, "back": {"task"}}).AssertStatus(302)
}

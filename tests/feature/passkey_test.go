package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/commands"
	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// Risky approvals need the owner's passkey (02#11.1, decision ERG-2543), through the whole
// application: the console's code, the pages, REST, and PostgreSQL.

func passkeyApp(t *testing.T) (*laraveltest.Client, *harness.Authenticator) {
	t.Helper()
	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_URL": "https://ergon.test", services.EnvApprovalPasskey: "on",
	}))
	user := client.Create(factories.User)
	return client.ActingAs(&user), harness.NewAuthenticator(t, harness.PasskeySite())
}

// prompted posts a form for a challenge and returns the challenge, or the refusal's words.
func prompted(t *testing.T, client *laraveltest.Client, path string, form url.Values) ([]byte, string) {
	t.Helper()
	var got struct {
		Challenge []byte `json:"challenge"`
		Problem   string `json:"problem"`
	}
	if err := json.Unmarshal([]byte(client.Post(path, form).AssertOK().Body), &got); err != nil {
		t.Fatal(err)
	}
	return got.Challenge, got.Problem
}

func passkeyField(t *testing.T, device *harness.Authenticator, challenge []byte) string {
	t.Helper()
	a := device.Sign(t, challenge)
	b, err := json.Marshal(map[string][]byte{"id": a.CredentialID, "client_data": a.ClientData, "auth_data": a.AuthData, "signature": a.Signature})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// addPasskey runs passkey:enrol and gives its code to the page with the device's new key.
func addPasskey(t *testing.T, client *laraveltest.Client, device *harness.Authenticator) {
	t.Helper()
	code := strings.TrimSpace(client.Command("passkey:enrol").AssertSuccessful().Stdout)
	challenge, problem := prompted(t, client, "/passkeys/prompt", url.Values{"code": {code}})
	if problem != "" {
		t.Fatal(problem)
	}
	k := device.Register(t, code, "laptop", challenge)
	body, err := json.Marshal(map[string]any{"code": k.Code, "name": k.Name, "client_data": k.ClientData, "auth_data": k.AuthData, "public_key": k.PublicKey})
	if err != nil {
		t.Fatal(err)
	}
	client.WithoutRedirects().PostJSON("/passkeys", json.RawMessage(body)).AssertRedirect("/passkeys")
}

func TestAnApprovalNeedsThePasskeyThroughThePage(t *testing.T) {
	client, device := passkeyApp(t)
	core, ctx := services.From(client.Context()).Core, client.Context()
	client.Get("/passkeys").AssertOK().AssertInertia("Passkeys")
	key := fileApproval(t, client, "delete the old backups")
	form := func(more ...string) url.Values {
		task, err := core.GetTask(ctx, ownerCaller, key)
		if err != nil {
			t.Fatal(err)
		}
		v := url.Values{"decision": {"approved"}, "note": {"go"}, "version": {strconv.FormatInt(task.Version, 10)}}
		if len(more) > 0 {
			v.Set("passkey", more[0])
		}
		return v
	}
	waits := func(what string) {
		t.Helper()
		if got, err := core.GetTask(ctx, ownerCaller, key); err != nil || got.ApprovedAt != nil || got.Status != domain.StatusNeedsOwner {
			t.Errorf("%s: the task is %s, approved at %v, %v", what, got.Status, got.ApprovedAt, err)
		}
	}

	if _, problem := prompted(t, client, "/waiting/"+key+"/passkey", form()); !strings.Contains(problem, "passkey:enrol") {
		t.Errorf("a prompt before a passkey is registered: %q", problem)
	}
	if _, problem := prompted(t, client, "/passkeys/prompt", url.Values{"code": {"AAAA"}}); problem == "" {
		t.Error("a guessed code got a challenge")
	}
	addPasskey(t, client, device)

	client.WithoutRedirects().Post("/waiting/"+key+"/decide", form()).AssertRedirect("/waiting")
	waits("the session alone")
	client.WithoutRedirects().Post("/waiting/"+key+"/decide", form("{")).AssertRedirect("/waiting")
	waits("a broken answer")
	client.WithoutRedirects().Post("/board/"+key+"/move", url.Values{"to": {"ready"}, "op": {ops.OpTaskDecideApproval}})
	waits("a move on the board")

	other := fileApproval(t, client, "something harmless")
	otherTask, err := core.GetTask(ctx, ownerCaller, other)
	if err != nil {
		t.Fatal(err)
	}
	harmless := form()
	harmless.Set("version", strconv.FormatInt(otherTask.Version, 10))
	challenge, _ := prompted(t, client, "/waiting/"+other+"/passkey", harmless)
	client.WithoutRedirects().Post("/waiting/"+key+"/decide", form(passkeyField(t, device, challenge))).AssertRedirect("/waiting")
	waits("the answer for another task")

	page := pageObject(t, client.Get("/waiting").AssertOK().Body)
	if shown := fmt.Sprint(page.Props["approvals"]); !strings.Contains(shown, "goal:approve me") {
		t.Errorf("the page does not show what is approved: %s", shown)
	}
	challenge, problem := prompted(t, client, "/waiting/"+key+"/passkey", form())
	if problem != "" {
		t.Fatal(problem)
	}
	client.WithoutRedirects().Post("/waiting/"+key+"/decide", form(passkeyField(t, device, challenge))).AssertRedirect("/waiting")
	if got, err := core.GetTask(ctx, ownerCaller, key); err != nil || got.ApprovedAt == nil || got.Status != domain.StatusReady {
		t.Errorf("the owner's passkey: %s, approved at %v, %v", got.Status, got.ApprovedAt, err)
	}
}

func TestARiskyAnswerNeedsThePasskeyThroughThePage(t *testing.T) {
	client, device := passkeyApp(t)
	core, ctx := services.From(client.Context()).Core, client.Context()
	addPasskey(t, client, device)
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "asks"}})
	if err != nil {
		t.Fatal(err)
	}
	asked, err := core.AskQuestion(ctx, ownerCaller, ops.QuestionAsk{Task: task.Key, Question: domain.QuestionInput{Body: new("May I?"), Risky: true}})
	if err != nil {
		t.Fatal(err)
	}
	key := asked.Question.Question.Key
	props := partialReload(t, client, "/waiting", "Waiting", "questions,approvals").Props
	if at(t, props, "questions", "items", 0, "passkey") != true || at(t, props, "approvals", "passkey") != true {
		t.Errorf("the page does not say a passkey is needed: %v", props)
	}
	form := url.Values{"version": {strconv.FormatInt(asked.Task.Version, 10)}, "answer": {"yes"}, "back": {"waiting"}}
	client.WithoutRedirects().Post("/questions/"+key+"/answer", form)
	if q, err := core.ListQuestions(ctx, ownerCaller, ops.QuestionList{Tasks: []string{task.Key}}); err != nil || len(q.Questions) != 1 {
		t.Errorf("the session alone answered: %+v, %v", q, err)
	}
	challenge, problem := prompted(t, client, "/questions/"+key+"/passkey", form)
	if problem != "" {
		t.Fatal(problem)
	}
	form.Set("passkey", passkeyField(t, device, challenge))
	client.WithoutRedirects().Post("/questions/"+key+"/answer", form).AssertRedirect("/waiting")
	if q, err := core.ListQuestions(ctx, ownerCaller, ops.QuestionList{Tasks: []string{task.Key}}); err != nil || len(q.Questions) != 0 {
		t.Errorf("the owner's passkey: still open: %+v, %v", q, err)
	}
}

// The owner's token with every scope, admin and relay included, is refused on REST.
func TestNoTokenApprovesOverREST(t *testing.T) {
	client, _ := passkeyApp(t)
	ctx, s := client.Context(), services.From(client.Context())
	key := fileApproval(t, client, "risky")
	issued, err := s.Core.IssueCredential(ctx, ownerCaller, ops.CredentialIssueInput{Credential: domain.CredentialIssue{
		Actor: domain.OwnerHandle, Name: "script", Scopes: domain.AllCapabilities(),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if code := send(ctx, s.REST, issued.Secret, call{http.MethodPost, "/tasks/" + key + "/decide_approval", `{"decision":"approved","expected_version":2}`}); code != http.StatusForbidden {
		t.Errorf("the owner's token approves: %d, want 403", code)
	}
	if got, err := s.Core.GetTask(ctx, ownerCaller, key); err != nil || got.ApprovedAt != nil {
		t.Errorf("approved at %v, %v", got.ApprovedAt, err)
	}
}

// The page refuses a key that is not whole, and says so.
func TestThePasskeyPageRefusesABrokenKey(t *testing.T) {
	client, _ := passkeyApp(t)
	client.PostJSON("/passkeys/prompt", map[string]string{}).AssertUnprocessable()
	client.PostJSON("/passkeys", map[string]string{"code": "A"}).AssertUnprocessable()
	code := strings.TrimSpace(client.Command("passkey:enrol").AssertSuccessful().Stdout)
	client.WithoutRedirects().PostJSON("/passkeys", map[string]string{"code": code, "name": "laptop", "client_data": "not base64!"}).AssertRedirect("/passkeys")
	if got := partialReload(t, client, "/passkeys", "Passkeys", "views").Flash["problem"]; got == nil {
		t.Error("the page says nothing about a refused key")
	}
	keys, err := services.From(client.Context()).Core.ListPasskeys(client.Context(), domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceSystem})
	if err != nil || len(keys) != 0 {
		t.Errorf("passkeys: %+v, %v", keys, err)
	}
}

func TestThePasskeyCommands(t *testing.T) {
	client, device := passkeyApp(t)
	addPasskey(t, client, device)
	for _, c := range []interface{ Description() string }{&commands.PasskeyEnrol{}, &commands.PasskeyList{}, &commands.PasskeyRemove{}} {
		if c.Description() == "" {
			t.Errorf("%T has no description for its help", c)
		}
	}
	keys, err := services.From(client.Context()).Core.ListPasskeys(client.Context(), domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceSystem})
	if err != nil || len(keys) != 1 {
		t.Fatalf("passkeys: %+v, %v", keys, err)
	}
	id := keys[0].ID.String()
	list := client.Command("passkey:list").AssertSuccessful()
	if out := list.Stdout + list.Stderr; !strings.Contains(out, id) || !strings.Contains(out, "is on") {
		t.Errorf("passkey:list says %q", out)
	}
	client.CommandArgs([]string{"passkey:remove", id}).AssertSuccessful()
	client.CommandArgs([]string{"passkey:remove", id}).AssertFailed()
}

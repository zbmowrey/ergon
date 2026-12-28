package ops_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// Risky approvals need the owner's passkey (02#11.1, decision ERG-2543).

var (
	browser   = domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI}
	onConsole = domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceSystem}
	producer  = domain.Caller{ActorID: harness.Agent(0).ID, Surface: domain.SurfaceAPI}
)

// enrolled is a core with the setting on and one passkey of the owner's.
func enrolled(t *testing.T) (harness.Core, *harness.Authenticator) {
	t.Helper()
	h := harness.NewCore(t, harness.PasskeyOn)
	return h, enrol(t, h)
}

func enrol(t *testing.T, h harness.Core) *harness.Authenticator {
	t.Helper()
	ctx, device := context.Background(), harness.NewAuthenticator(t, harness.PasskeySite())
	code, err := h.EnrolPasskey(ctx, onConsole)
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.PromptEnrolment(ctx, browser, strings.ToLower(code))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h.RegisterPasskey(ctx, browser, device.Register(t, code, "laptop", p.Challenge)); err != nil {
		t.Fatal(err)
	}
	return device
}

// edited updates the task as it stands and says which field a refusal named.
func edited(t *testing.T, h harness.Core, key string, f domain.Input) (ops.TaskUpdated, string) {
	t.Helper()
	now, err := h.GetTask(context.Background(), browser, key)
	if err != nil {
		t.Fatal(err)
	}
	got, err := h.UpdateTask(context.Background(), producer, ops.TaskUpdate{Task: key, ExpectedVersion: &now.Version, Fields: f})
	r, refused := domain.RefusalOf(err)
	if err != nil && (!refused || len(r.Fields) != 1) {
		t.Fatal(err)
	}
	if refused {
		return got, r.Fields[0].Field
	}
	return got, ""
}

func approveOf(task domain.Task) ops.TaskDecideApproval {
	return ops.TaskDecideApproval{Task: task.Key, ExpectedVersion: &task.Version, Decision: ops.DecisionApproved, Note: new("go")}
}

// signed is the owner's browser with the device's answer for one approval of t as it stands.
func signed(t *testing.T, h harness.Core, device *harness.Authenticator, in ops.TaskDecideApproval) domain.Caller {
	t.Helper()
	p, err := h.PromptApproval(context.Background(), browser, in)
	if err != nil {
		t.Fatal(err)
	}
	c := browser
	c.Passkey = device.Sign(t, p.Challenge)
	return c
}

// attempted is one decision that must be refused, with words in the refusal.
type attempted struct {
	what, words string
	by          domain.Caller
	in          ops.TaskDecideApproval
}

func refusedApproval(t *testing.T, h harness.Core, a attempted) {
	t.Helper()
	what, words, in := a.what, a.words, a.in
	_, err := h.DecideApproval(context.Background(), a.by, in)
	if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeForbidden || !strings.Contains(r.Detail, words) {
		t.Errorf("%s: %v; want forbidden with %q", what, err, words)
	}
	got, err := h.GetTask(context.Background(), browser, in.Task)
	if err != nil || got.ApprovedAt != nil || got.Status != domain.StatusNeedsOwner {
		t.Errorf("%s: the task is %s, approved at %v, %v", what, got.Status, got.ApprovedAt, err)
	}
}

// relayActor files an actor with relay and returns it as a caller that speaks for the owner.
func relayActor(t *testing.T, h harness.Core) domain.Caller {
	t.Helper()
	a := harness.Agent(9)
	a.Capabilities = append(a.Capabilities, domain.CapRelay)
	if err := h.Store.PutActor(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	return domain.Caller{ActorID: a.ID, Surface: domain.SurfaceAPI, Credential: uuid.New(), Scopes: a.Capabilities, OnBehalfOf: domain.OwnerHandle}
}

func TestWithPasskeysOnNoTokenApproves(t *testing.T) {
	h, device := enrolled(t)
	task := waitingTask(t, h, producer)
	in := approveOf(task)
	good := signed(t, h, device, in)

	admin := domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceAPI, Credential: uuid.New(), Scopes: domain.AllCapabilities()}
	refusedApproval(t, h, attempted{"the owner's admin token", "no token can", admin, in})
	admin.Passkey = good.Passkey
	refusedApproval(t, h, attempted{"an admin token with the owner's answer", "no token can", admin, in})
	admin.Surface = domain.SurfaceUI
	refusedApproval(t, h, attempted{"a token that says it is the page", "no token can", admin, in})
	refusedApproval(t, h, attempted{"a relay token", "no token can", relayActor(t, h), in})
	refusedApproval(t, h, attempted{"the owner's session alone", "needs your passkey", browser, in})

	got, err := h.DecideApproval(context.Background(), good, in)
	if err != nil || got.Status != domain.StatusReady || got.ApprovedAt == nil || *got.ApprovedBy != domain.OwnerActorID() {
		t.Fatalf("the owner's passkey: %+v, %v", got, err)
	}
	keys, err := h.ListPasskeys(context.Background(), onConsole)
	if err != nil || len(keys) != 1 || keys[0].LastUsedAt == nil {
		t.Errorf("after the approval: %+v, %v", keys, err)
	}
}

func TestAPasskeysAnswerFitsOneRequestAndOneDecision(t *testing.T) {
	h, device := enrolled(t)
	task, other := waitingTask(t, h, producer), waitingTask(t, h, producer)
	in := approveOf(task)
	const another = "another request or another decision"

	c := signed(t, h, device, in)
	refusedApproval(t, h, attempted{"the answer for another task", another, c, approveOf(other)})
	decline := in
	decline.Decision = ops.DecisionDeclined
	refusedApproval(t, h, attempted{"approve turned into decline", another, c, decline})
	note := in
	note.Note = new("and delete the backups")
	refusedApproval(t, h, attempted{"another note", another, c, note})

	// The task changed after the owner signed: what was signed is not what would be approved.
	if _, refused := edited(t, h, task.Key, domain.Input{"goal": "something else"}); refused != "" {
		t.Fatalf("a new goal while it waits: refused on %s", refused)
	}
	if _, err := h.DecideApproval(context.Background(), c, in); codeOf(err) != domain.CodeVersionConflict {
		t.Fatalf("changed task: %v", err)
	}
	current, err := h.GetTask(context.Background(), browser, task.Key)
	if err != nil {
		t.Fatal(err)
	}
	refusedApproval(t, h, attempted{"a changed task with a substituted version", another, c, approveOf(current)})
	if _, err := h.PromptApproval(context.Background(), browser, in); codeOf(err) != domain.CodeVersionConflict {
		t.Errorf("asking to sign a version that has moved: %v", err)
	}

	// Used once: a second decision with the same answer is refused, also on a new wait.
	c = signed(t, h, device, approveOf(other))
	if _, err := h.DecideApproval(context.Background(), c, approveOf(other)); err != nil {
		t.Fatal(err)
	}
	third := waitingTask(t, h, producer)
	refusedApproval(t, h, attempted{"a used answer", "unknown, used or too old", c, approveOf(third)})
}

func TestAWrongPasskeyAnswerIsRefused(t *testing.T) {
	h, device := enrolled(t)
	task := waitingTask(t, h, producer)
	in := approveOf(task)
	try := func(what, words string, change func(d *harness.Authenticator)) {
		t.Helper()
		d := *device
		change(&d)
		refusedApproval(t, h, attempted{what, words, signed(t, h, &d, in), in})
	}
	try("no user verification", "did not verify", func(d *harness.Authenticator) { d.Flags = 0x01 })
	try("no user presence", "did not verify", func(d *harness.Authenticator) { d.Flags = 0x04 })
	try("another origin", "on another site", func(d *harness.Authenticator) { d.Site.Origin = "https://evil.test" })
	try("a frame of another site", "on another site", func(d *harness.Authenticator) { d.Cross = true })
	try("another site's key", "for another site", func(d *harness.Authenticator) { d.Site.ID = "evil.test" })
	try("a registration's answer", "something else", func(d *harness.Authenticator) { d.Kind = "webauthn.create" })
	try("an unknown key", "not one of the owner's", func(d *harness.Authenticator) { d.ID = []byte("nobody") })
	stranger := harness.NewAuthenticator(t, harness.PasskeySite())
	stranger.ID = device.ID
	refusedApproval(t, h, attempted{"another key under the owner's key id", "signature is wrong", signed(t, h, stranger, in), in})

	c := signed(t, h, device, in)
	h.Clock.Advance(domain.PasskeyTTL)
	refusedApproval(t, h, attempted{"a late answer", "too old", c, in})
	c.Passkey = &domain.PasskeyAssertion{ClientData: []byte("{")}
	refusedApproval(t, h, attempted{"no statement", "cannot be read", c, in})
	c.Passkey = &domain.PasskeyAssertion{ClientData: []byte(`{"challenge":"AA"}`)}
	refusedApproval(t, h, attempted{"a short challenge", "cannot be read", c, in})

	device.Count = 5
	c = signed(t, h, device, in)
	if _, err := h.DecideApproval(context.Background(), c, in); err != nil {
		t.Fatal(err)
	}
	again := waitingTask(t, h, producer)
	refusedApproval(t, h, attempted{"a counter that stands still", "copied", signed(t, h, device, approveOf(again)), approveOf(again)})
}

// askQuestion asks a question of a new task and returns its key.
func askQuestion(t *testing.T, h harness.Core, in domain.QuestionInput) ops.QuestionResult {
	t.Helper()
	task := filed(t, h, producer, domain.Input{"title": "asks"})
	in.Body = new("May I?")
	got, err := h.AskQuestion(context.Background(), producer, ops.QuestionAsk{Task: task.Key, Question: in})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func approvalOptions() []domain.QuestionOption {
	return []domain.QuestionOption{{Key: domain.OptionApprove, Label: "Approve"}, {Key: domain.OptionDecline, Label: "Decline"}}
}

func TestARiskyQuestionNeedsThePasskeyAndAPlainOneDoesNot(t *testing.T) {
	h, device := enrolled(t)
	relay := relayActor(t, h)
	lettered := []domain.QuestionOption{{Key: "A", Label: "Approve the deletion"}, {Key: "B", Label: "Keep it"}}
	for what, in := range map[string]domain.QuestionInput{
		"marked risky": {Risky: true}, "an unmarked approval": {Options: approvalOptions()}, "an approval by its label": {Options: lettered},
		"an approval in other words": {Options: []domain.QuestionOption{{Key: "A", Label: "**Yes, approved**"}, {Key: "B", Label: "No"}}},
	} {
		t.Run(what, func(t *testing.T) { riskyAnswer(t, h, device, relay, askQuestion(t, h, in)) })
	}
	plain := askQuestion(t, h, domain.QuestionInput{})
	if got, err := h.AnswerQuestion(context.Background(), relay, ops.QuestionAnswer{Question: plain.Question.Question.Key, Answer: new("left")}); err != nil || got.Question.Question.Risky {
		t.Errorf("a plain question, relayed: %+v, %v", got.Question, err)
	}
}

// riskyAnswer answers one risky question: only the owner's passkey does, for the words it signed.
func riskyAnswer(t *testing.T, h harness.Core, device *harness.Authenticator, relay domain.Caller, asked ops.QuestionResult) {
	t.Helper()
	ctx, answer := context.Background(), ops.QuestionAnswer{Question: asked.Question.Question.Key, ExpectedVersion: &asked.Task.Version, Answer: new("yes")}
	refused := func(who string, c domain.Caller, in ops.QuestionAnswer) {
		t.Helper()
		if _, err := h.AnswerQuestion(ctx, c, in); codeOf(err) != domain.CodeForbidden {
			t.Errorf("%s: %v; want forbidden", who, err)
		}
	}
	refused("a relay token", relay, answer)
	refused("the session alone", browser, answer)
	p, err := h.PromptAnswer(ctx, browser, answer)
	if err != nil {
		t.Fatal(err)
	}
	c := browser
	c.Passkey = device.Sign(t, p.Challenge)
	refused("other words than were signed", c, ops.QuestionAnswer{Question: asked.Question.Question.Key, ExpectedVersion: &asked.Task.Version, Answer: new("yes, and more")})
	got, err := h.AnswerQuestion(ctx, c, answer)
	if err != nil || !got.Question.Question.Risky {
		t.Errorf("the owner's passkey: %+v, %v", got.Question, err)
	}
	refused("a relayed revision", relay, ops.QuestionAnswer{Question: asked.Question.Question.Key, ExpectedVersion: &got.Task.Version, Answer: new("no"), Revision: true})
}

func TestWithPasskeysOffRelayNeedsReviewedVersion(t *testing.T) {
	h := harness.NewCore(t)
	ctx, relay := context.Background(), relayActor(t, h)
	task := waitingTask(t, h, producer)
	if got, err := h.DecideApproval(ctx, relay, approveOf(task)); err != nil || got.Status != domain.StatusReady {
		t.Errorf("a relayed approval: %+v, %v", got, err)
	}
	asked := askQuestion(t, h, domain.QuestionInput{Options: approvalOptions(), Risky: true})
	if _, err := h.AnswerQuestion(ctx, relay, ops.QuestionAnswer{Question: asked.Question.Question.Key, ExpectedVersion: &asked.Task.Version, Answer: new("yes"), ChosenOption: new("approve")}); err != nil {
		t.Errorf("a relayed answer to a risky question: %v", err)
	}
	waiting := waitingTask(t, h, producer)
	if _, refused := edited(t, h, waiting.Key, domain.Input{"requires_approval": false}); refused != "" {
		t.Errorf("turning requires_approval off: refused on %s", refused)
	}
	if h.PasskeyRequired() {
		t.Error("the setting is on by default")
	}
}

func TestWithPasskeysOnTheApprovalStaysWithWhatWasApproved(t *testing.T) {
	h, device := enrolled(t)
	ctx := context.Background()
	task := waitingTask(t, h, producer)
	if _, refused := edited(t, h, task.Key, domain.Input{"requires_approval": false}); refused != "requires_approval" {
		t.Errorf("turning requires_approval off: refused on %q", refused)
	}
	if _, err := h.DecideApproval(ctx, signed(t, h, device, approveOf(task)), approveOf(task)); err != nil {
		t.Fatal(err)
	}
	if got, refused := edited(t, h, task.Key, domain.Input{"priority": "high"}); refused != "" || got.ApprovalCleared {
		t.Errorf("a new priority: cleared %v, refused on %q", got.ApprovalCleared, refused)
	}
	claim, err := h.ClaimTask(ctx, producer, ops.QueueClaim{Task: &task.Key})
	if err != nil {
		t.Fatal(err)
	}
	if _, refused := edited(t, h, task.Key, domain.Input{"prohibited": "nothing"}); refused != "prohibited" {
		t.Errorf("a new brief under a claim: refused on %q", refused)
	}
	if _, err = h.ReleaseAttempt(ctx, producer, ops.AttemptRelease{Attempt: claim.Attempt.Attempt.ID.String(), Reason: new("later")}); err != nil {
		t.Fatal(err)
	}
	got, refused := edited(t, h, task.Key, domain.Input{"prohibited": "nothing"})
	if refused != "" || !got.ApprovalCleared || got.Task.Status != domain.StatusNeedsOwner {
		t.Errorf("a new brief after a claim: %s, cleared %v, refused on %q", got.Task.Status, got.ApprovalCleared, refused)
	}
}

func TestOnlyTheConsoleLetsAPasskeyIn(t *testing.T) {
	h, device := enrolled(t)
	ctx := context.Background()
	if _, err := h.EnrolPasskey(ctx, browser); codeOf(err) != domain.CodeForbidden {
		t.Errorf("a code for the session: %v", err)
	}
	code, err := h.EnrolPasskey(ctx, onConsole)
	if err != nil {
		t.Fatal(err)
	}
	fresh := harness.NewAuthenticator(t, harness.PasskeySite())
	challenge := domain.EnrolmentChallenge(code)
	register := func(c domain.Caller, d *harness.Authenticator, code string) error {
		_, refusal := h.RegisterPasskey(ctx, c, d.Register(t, code, "phone", challenge))
		return refusal
	}
	token := domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceAPI, Credential: uuid.New(), Scopes: domain.AllCapabilities()}
	for what, err := range map[string]error{
		"a token":            register(token, fresh, code),
		"a guessed code":     register(browser, fresh, "AAAA-BBBB"),
		"a key known before": register(browser, device, code),
	} {
		if codeOf(err) != domain.CodeForbidden {
			t.Errorf("%s: %v; want forbidden", what, err)
		}
	}
	if _, err = h.PromptEnrolment(ctx, token, code); codeOf(err) != domain.CodeForbidden {
		t.Errorf("a prompt for a token: %v", err)
	}
	if _, err = h.PromptEnrolment(ctx, browser, "AAAA"); codeOf(err) != domain.CodeForbidden {
		t.Errorf("a prompt for a guessed code: %v", err)
	}
	if err = register(browser, fresh, code); err != nil {
		t.Fatal(err)
	}
	if err = register(browser, harness.NewAuthenticator(t, harness.PasskeySite()), code); codeOf(err) != domain.CodeForbidden {
		t.Errorf("a code used twice: %v", err)
	}
	late, err := h.EnrolPasskey(ctx, onConsole)
	if err != nil {
		t.Fatal(err)
	}
	h.Clock.Advance(domain.EnrolmentTTL)
	if _, err = h.PromptEnrolment(ctx, browser, late); codeOf(err) != domain.CodeForbidden {
		t.Errorf("a code too old: %v", err)
	}
}

func TestARemovedPasskeySignsNothing(t *testing.T) {
	h, device := enrolled(t)
	ctx := context.Background()
	task := waitingTask(t, h, producer)
	c := signed(t, h, device, approveOf(task))
	keys, err := h.ListPasskeys(ctx, onConsole)
	if err != nil || len(keys) != 1 {
		t.Fatalf("passkeys: %+v, %v", keys, err)
	}
	id := keys[0].ID.String()
	if err = h.RemovePasskey(ctx, browser, id); codeOf(err) != domain.CodeForbidden {
		t.Errorf("the session removes a passkey: %v", err)
	}
	if err = h.RemovePasskey(ctx, onConsole, id); err != nil {
		t.Fatal(err)
	}
	if err = h.RemovePasskey(ctx, onConsole, id); codeOf(err) != domain.CodeNotFound {
		t.Errorf("removing it twice: %v", err)
	}
	refusedApproval(t, h, attempted{"a removed passkey", "not one of the owner's", c, approveOf(task)})
	if _, err = h.PromptApproval(ctx, browser, approveOf(task)); codeOf(err) != domain.CodeForbidden {
		t.Errorf("a prompt with no passkey: %v", err)
	}
	if _, err = h.ListPasskeys(ctx, browser); codeOf(err) != domain.CodeForbidden {
		t.Errorf("the session lists passkeys: %v", err)
	}
}

func TestAPromptIsForTheOwnersPageAndAValidDecision(t *testing.T) {
	h, _ := enrolled(t)
	ctx := context.Background()
	task := waitingTask(t, h, producer)
	bad := approveOf(task)
	bad.Decision = "maybe"
	if _, err := h.PromptApproval(ctx, browser, bad); codeOf(err) != domain.CodeValidationFailed {
		t.Errorf("a decision that is neither word: %v", err)
	}
	if _, err := h.PromptApproval(ctx, relayActor(t, h), approveOf(task)); codeOf(err) != domain.CodeForbidden {
		t.Errorf("a prompt for a relay token: %v", err)
	}
	if _, err := h.PromptApproval(ctx, producer, approveOf(task)); codeOf(err) != domain.CodeForbidden {
		t.Errorf("a prompt for a producer: %v", err)
	}
	asked := askQuestion(t, h, domain.QuestionInput{Options: approvalOptions()})
	if _, err := h.PromptAnswer(ctx, browser, ops.QuestionAnswer{Question: asked.Question.Question.Key}); codeOf(err) != domain.CodeValidationFailed {
		t.Errorf("a prompt for no answer: %v", err)
	}
	if _, err := h.PromptAnswer(ctx, browser, ops.QuestionAnswer{Question: asked.Question.Question.Key, ExpectedVersion: &asked.Task.Version, Answer: new("x"), ChosenOption: new("z")}); codeOf(err) != domain.CodeValidationFailed {
		t.Errorf("a prompt for an option not offered: %v", err)
	}
}

func TestPasskeysNeedAnAddress(t *testing.T) {
	h := harness.NewCore(t)
	if _, err := h.EnrolPasskey(context.Background(), onConsole); !errors.Is(err, domain.ErrNoRelyingParty) {
		t.Errorf("a code on an instance with no address: %v", err)
	}
	var ports ops.Ports
	harness.NewCore(t, func(p *ops.Ports) { ports = *p })
	ports.PasskeyRequired = true
	if _, err := ops.New(ports); !errors.Is(err, domain.ErrNoRelyingParty) {
		t.Errorf("the setting on with no address: %v", err)
	}
	if domain.PasskeyTTL > 5*time.Minute {
		t.Error("a decision's challenge lives longer than a few minutes")
	}
}

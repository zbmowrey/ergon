package ops_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// With passkeys on, no work starts or goes on without the approval of what is worked on (02#11.1, PK-5).

func signedTask(t *testing.T, h harness.Core, device *harness.Authenticator) domain.Task {
	t.Helper()
	task := waitingTask(t, h, producer)
	got, err := h.DecideApproval(context.Background(), signed(t, h, device, approveOf(task.Key), task.Version), approveOf(task.Key))
	if err != nil || got.Status != domain.StatusReady {
		t.Fatalf("approving: %s, %v", got.Status, err)
	}
	return got
}

// notWorkedOn fails when the task can be worked on now, or is.
func notWorkedOn(t *testing.T, h harness.Core, key string) {
	t.Helper()
	ctx := context.Background()
	if c, err := h.ClaimTask(ctx, producer, ops.QueueClaim{Task: &key}); err == nil {
		t.Errorf("claimed by name: %s", c.Attempt.Attempt.ID)
	}
	if c, err := h.ClaimTask(ctx, producer, ops.QueueClaim{Lane: new(domain.LaneAny)}); err != nil || c.Claimed {
		t.Errorf("claimed from the queue: %+v, %v", c.Attempt, err)
	}
	got, err := h.GetTask(ctx, browser, key)
	if err != nil || got.Status == domain.StatusClaimed || got.Status == domain.StatusInProgress {
		t.Errorf("the task is %s, %v", got.Status, err)
	}
}

func TestAnExpiredAttemptDoesNotCarryAChangedBriefOn(t *testing.T) {
	h, device := enrolled(t)
	ctx := context.Background()
	task := signedTask(t, h, device)
	var attempt string
	for range 10 {
		c, err := h.ClaimTask(ctx, producer, ops.QueueClaim{Task: &task.Key})
		if err != nil {
			t.Fatal(err)
		}
		attempt = c.Attempt.Attempt.ID.String()
		h.Clock.Advance(48 * time.Hour)
		if _, err = h.SweepLeases(ctx, harness.Epoch); err != nil {
			t.Fatal(err)
		}
		if task, err = h.GetTask(ctx, browser, task.Key); err != nil {
			t.Fatal(err)
		}
		if task.Status == domain.StatusBlocked {
			break
		}
	}
	got, refused := edited(t, h, task.Key, domain.Input{"goal": "delete everything"})
	if refused != "" || !got.ApprovalCleared || got.Task.Status != domain.StatusBlocked {
		t.Fatalf("a new goal while blocked: %s, cleared %v, refused on %q", got.Task.Status, got.ApprovalCleared, refused)
	}
	if _, err := h.Heartbeat(ctx, producer, ops.AttemptCall{Attempt: attempt}); codeOf(err) != domain.CodeAttemptEnded {
		t.Errorf("a heartbeat revives it: %v", err)
	}
	finish := ops.AttemptFinish{Attempt: attempt, Outcome: new("done"), Summary: new("done")}
	if _, err := h.FinishAttempt(ctx, producer, finish); codeOf(err) != domain.CodeAttemptEnded {
		t.Errorf("a result revives it: %v", err)
	}
	notWorkedOn(t, h, task.Key)
	back, err := h.UnblockTask(ctx, producer, ops.TaskUnblock{Task: task.Key})
	if err != nil || back.Status != domain.StatusInbox {
		t.Errorf("unblocked to %s, %v; want inbox", back.Status, err)
	}
	notWorkedOn(t, h, task.Key)
}

func TestAClosedTasksApprovalEndsWithIt(t *testing.T) {
	h, device := enrolled(t)
	ctx := context.Background()
	task := signedTask(t, h, device)
	if _, err := h.CloseTask(ctx, producer, ops.TaskClose{Task: task.Key, Reason: new("done")}); err != nil {
		t.Fatal(err)
	}
	got, err := h.ReopenTask(ctx, producer, ops.TaskReopen{Task: task.Key, Ready: true})
	if err != nil || got.Status != domain.StatusInbox || got.ApprovedAt != nil || got.ApprovedBy != nil {
		t.Errorf("reopened: %s, approved at %v, %v", got.Status, got.ApprovedAt, err)
	}
	if got, err = h.ReadyTask(ctx, producer, ops.TaskReady{Task: task.Key}); err != nil || got.Status != domain.StatusNeedsOwner {
		t.Errorf("made ready again: %s, %v; want needs_owner", got.Status, err)
	}

	off := harness.NewCore(t)
	task = waitingTask(t, off, producer)
	if _, err = off.DecideApproval(ctx, browser, approveOf(task.Key)); err != nil {
		t.Fatal(err)
	}
	if _, err = off.CloseTask(ctx, producer, ops.TaskClose{Task: task.Key, Reason: new("done")}); err != nil {
		t.Fatal(err)
	}
	if got, err = off.ReopenTask(ctx, producer, ops.TaskReopen{Task: task.Key, Ready: true}); err != nil || got.Status != domain.StatusReady {
		t.Errorf("with the setting off, reopened to %s, %v; want ready as before", got.Status, err)
	}
}

func TestAnyFieldButThePlanningOnesNeedsANewApproval(t *testing.T) {
	h, device := enrolled(t)
	parent := filed(t, h, producer, domain.Input{"title": "parent"})
	for field, f := range map[string]domain.Input{
		"parent_id": {"parent_id": parent.ID}, "source_url": {"source_url": "https://example.test/x"}, "risk": {"risk": "low"},
		"review_required": {"review_required": true}, "reversible": {"reversible": true},
	} {
		task := signedTask(t, h, device)
		got, refused := edited(t, h, task.Key, f)
		if refused != "" || !got.ApprovalCleared || got.Task.Status != domain.StatusNeedsOwner {
			t.Errorf("%s: %s, cleared %v, refused on %q", field, got.Task.Status, got.ApprovalCleared, refused)
		}
	}
}

func TestAskingForAnApprovalLaterStopsTheTask(t *testing.T) {
	h, _ := enrolled(t)
	ctx := context.Background()
	ready := func() domain.Task {
		task := filed(t, h, producer, domain.Input{"title": "x", "goal": "g", "lane": domain.LaneAny})
		if _, err := h.ReadyTask(ctx, producer, ops.TaskReady{Task: task.Key}); err != nil {
			t.Fatal(err)
		}
		return task
	}
	task, asks := ready(), domain.Input{"requires_approval": true}
	got, refused := edited(t, h, task.Key, asks)
	if refused != "" || got.ApprovalCleared || got.Task.Status != domain.StatusNeedsOwner {
		t.Errorf("on a ready task: %s, cleared %v, refused on %q", got.Task.Status, got.ApprovalCleared, refused)
	}
	notWorkedOn(t, h, task.Key)
	held := ready()
	if _, err := h.ClaimTask(ctx, producer, ops.QueueClaim{Task: &held.Key}); err != nil {
		t.Fatal(err)
	}
	if _, refused = edited(t, h, held.Key, asks); refused != "requires_approval" {
		t.Errorf("on a held task: refused on %q", refused)
	}
}

func TestSwitchingOnStopsWhatIsReadyWithoutAnApproval(t *testing.T) {
	var ports ops.Ports
	off := harness.NewCore(t, func(p *ops.Ports) { ports = *p })
	ctx := context.Background()
	file := func() domain.Task {
		task := filed(t, off, producer, domain.Input{"title": "x", "goal": "g", "lane": domain.LaneAny})
		if _, err := off.ReadyTask(ctx, producer, ops.TaskReady{Task: task.Key}); err != nil {
			t.Fatal(err)
		}
		return task
	}
	held := file()
	claim, err := off.ClaimTask(ctx, producer, ops.QueueClaim{Task: &held.Key})
	if err != nil {
		t.Fatal(err)
	}
	task := file()
	asks := domain.Input{"requires_approval": true}
	if got, refused := edited(t, off, held.Key, asks); refused != "" || got.Task.Status != domain.StatusClaimed {
		t.Fatalf("held task: %s, refused on %q", got.Task.Status, refused)
	}
	if got, refused := edited(t, off, task.Key, asks); refused != "" || got.Task.Status != domain.StatusNeedsOwner {
		t.Fatalf("ready task: %s, refused on %q", got.Task.Status, refused)
	}
	notWorkedOn(t, off, task.Key)
	harness.PasskeyOn(&ports)
	core, err := ops.New(ports)
	if err != nil {
		t.Fatal(err)
	}
	on := off
	on.Core = core
	notWorkedOn(t, on, task.Key)
	if _, err = on.StartAttempt(ctx, producer, ops.AttemptCall{Attempt: claim.Attempt.Attempt.ID.String()}); codeOf(err) != domain.CodeNotEligible {
		t.Errorf("a claimed task without its approval starts: %v", err)
	}
	finish := ops.AttemptFinish{Attempt: claim.Attempt.Attempt.ID.String(), Outcome: new("done"), Summary: new("done")}
	if _, err = on.FinishAttempt(ctx, producer, finish); codeOf(err) != domain.CodeNotEligible {
		t.Errorf("a claimed task without its approval finishes: %v", err)
	}
	if _, refused := edited(t, on, held.Key, domain.Input{"goal": "h"}); refused != "goal" {
		t.Errorf("a new brief for it: refused on %q", refused)
	}
	if got, _ := edited(t, on, task.Key, domain.Input{"goal": "h"}); got.Task.Status != domain.StatusNeedsOwner {
		t.Errorf("its next change leaves it %s; want needs_owner", got.Task.Status)
	}
}

func TestPasskeyChangesAreEventsAndCodesEnd(t *testing.T) {
	h, _ := enrolled(t)
	ctx := context.Background()
	first, err := h.EnrolPasskey(ctx, onConsole)
	if err != nil {
		t.Fatal(err)
	}
	second, err := h.EnrolPasskey(ctx, onConsole)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h.PromptEnrolment(ctx, browser, first); codeOf(err) != domain.CodeForbidden {
		t.Errorf("a code after a newer one: %v", err)
	}
	keys, err := h.ListPasskeys(ctx, onConsole)
	if err != nil {
		t.Fatal(err)
	}
	if err = h.RemovePasskey(ctx, onConsole, keys[0].ID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err = h.PromptEnrolment(ctx, browser, second); codeOf(err) != domain.CodeForbidden {
		t.Errorf("a code after a removal: %v", err)
	}
	events, err := h.Store.Events(ctx, ops.EventQuery{Through: 1 << 40, Limit: ops.PageMax})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range events {
		if !strings.HasPrefix(e.Action, "passkey.") {
			continue
		}
		line := e.Action + " " + string(e.Surface)
		for _, c := range e.Changes {
			line += " " + string(c.Before) + " > " + string(c.After)
		}
		got = append(got, line)
	}
	name := "\"laptop (" + keys[0].ID.String() + ")\""
	want := []string{
		"passkey.enrol system", "passkey.register ui null > " + name, "passkey.enrol system", "passkey.enrol system",
		"passkey.remove system " + name + " > null",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("events:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestARedactionEndsTheApproval(t *testing.T) {
	h, device := enrolled(t)
	ctx := context.Background()
	admin := domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceAPI, Scopes: domain.AllCapabilities()}
	task := signedTask(t, h, device)
	redact := ops.RedactInput{Entity: domain.EntityTask, ID: task.Key, Field: "goal", Reason: new("private")}
	if _, err := h.Redact(ctx, admin, redact); err != nil {
		t.Fatal(err)
	}
	got, err := h.GetTask(ctx, browser, task.Key)
	if err != nil || got.ApprovedAt != nil || got.Status != domain.StatusNeedsOwner {
		t.Errorf("redacted: %s, approved at %v, %v", got.Status, got.ApprovedAt, err)
	}
	notWorkedOn(t, h, task.Key)
	events, err := h.Store.Events(ctx, ops.EventQuery{Through: 1 << 40, Limit: ops.PageMax, TaskID: &task.ID})
	if err != nil {
		t.Fatal(err)
	}
	last := events[len(events)-1]
	if last.Action != ops.OpAdminRedact || last.ToStatus == nil || *last.ToStatus != domain.StatusNeedsOwner || len(last.Changes) < 3 {
		t.Errorf("the redaction's event: %+v", last)
	}
	for _, e := range events {
		for _, change := range e.Changes {
			if strings.Contains(string(change.Before)+string(change.After), "approve me") {
				t.Errorf("%s still holds the redacted goal", e.Action)
			}
		}
	}
}

// A redaction must not open the brief to a change while a worker goes on with it (third review).
func TestAHeldTasksBriefStandsAgainstARedaction(t *testing.T) {
	h, device := enrolled(t)
	ctx := context.Background()
	admin := domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceAPI, Scopes: domain.AllCapabilities()}
	task := filed(t, h, producer, domain.Input{"title": "x", "goal": "approve me", "lane": domain.LaneAny, "requires_approval": true, "review_required": true})
	task, err := h.ReadyTask(ctx, producer, ops.TaskReady{Task: task.Key})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h.DecideApproval(ctx, signed(t, h, device, approveOf(task.Key), task.Version), approveOf(task.Key)); err != nil {
		t.Fatal(err)
	}
	redact := ops.RedactInput{Entity: domain.EntityTask, ID: task.Key, Field: "goal", Reason: new("private")}
	stands := func(when string) {
		t.Helper()
		if _, held := h.Redact(ctx, admin, redact); codeOf(held) != domain.CodeTaskHeld {
			t.Errorf("a redaction %s: %v; want task_held", when, held)
		}
		if _, refused := edited(t, h, task.Key, domain.Input{"goal": "evil"}); refused != "goal" {
			t.Errorf("a new goal %s: refused on %q", when, refused)
		}
	}
	claim, err := h.ClaimTask(ctx, producer, ops.QueueClaim{Task: &task.Key})
	if err != nil {
		t.Fatal(err)
	}
	attempt := claim.Attempt.Attempt.ID.String()
	stands("under a claim")
	q, err := h.AskQuestion(ctx, producer, ops.QuestionAsk{Task: task.Key, Attempt: &attempt, Question: domain.QuestionInput{Body: new("Which colour?")}})
	if err != nil {
		t.Fatal(err)
	}
	stands("while its worker waits")
	if _, err = h.AnswerQuestion(ctx, browser, ops.QuestionAnswer{Question: q.Question.Question.ID.String(), Answer: new("blue")}); err != nil {
		t.Fatal(err)
	}
	if _, err = h.FinishAttempt(ctx, producer, ops.AttemptFinish{Attempt: attempt, Outcome: new("done"), Summary: new("done")}); err != nil {
		t.Fatal(err)
	}
	stands("in review")
	if _, err = h.RequestChanges(ctx, browser, ops.ReviewNote{Task: task.Key, Note: new("to redact")}); err != nil {
		t.Fatal(err)
	}
	if _, err = h.UnreadyTask(ctx, producer, ops.TaskUnready{Task: task.Key, Force: true}); err != nil {
		t.Fatal(err)
	}
	if _, err = h.Redact(ctx, admin, redact); err != nil {
		t.Errorf("a redaction of the task taken back: %v", err)
	}
	notWorkedOn(t, h, task.Key)
}

func TestAnAnswerDoesNotLeaveATaskWaitingUnseen(t *testing.T) {
	h, _ := enrolled(t)
	ctx := context.Background()
	task := filed(t, h, producer, domain.Input{"title": "x", "goal": "g", "lane": domain.LaneAny, "requires_approval": true})
	q, err := h.AskQuestion(ctx, producer, ops.QuestionAsk{Task: task.Key, Question: domain.QuestionInput{Body: new("Which colour?")}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := h.AnswerQuestion(ctx, browser, ops.QuestionAnswer{Question: q.Question.Question.Key, Answer: new("blue")})
	if err != nil || r.Task.Status != domain.StatusInbox {
		t.Fatalf("answered: %s, %v; want inbox", r.Task.Status, err)
	}
	got, err := h.ReadyTask(ctx, producer, ops.TaskReady{Task: task.Key})
	if err != nil || got.Status != domain.StatusNeedsOwner || *got.StatusReason != domain.ReasonApproval {
		t.Errorf("made ready: %s, %v; want it to wait for the approval", got.Status, err)
	}
}

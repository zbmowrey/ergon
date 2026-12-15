package feature_test

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/handlers/taskpage"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// W6-10 (O-17, E6.3): the task page takes a task back from its holder. Release ends the claim and
// returns the task to ready; Stop blocks it with force; the former holder's next call is refused
// with the owner's words and recorded; a claim someone else ended first is reported, not acted on.

// heldBy files a ready task, claims it for a new agent and returns the task's key, the attempt and
// a caller that speaks as the holder.
func heldBy(t *testing.T, client *laraveltest.Client, holder string) (string, string, domain.Caller) {
	t.Helper()
	ctx := client.Context()
	core := services.From(ctx).Core
	_, actor := asActor(ctx, t, holder, domain.CapRead, domain.CapConsume)
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "take back " + holder, "goal": "hold me", "lane": "any", "project": "w610"}})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if _, err = core.ReadyTask(ctx, ownerCaller, ops.TaskReady{Task: task.Key}); err != nil {
		t.Fatalf("ReadyTask: %v", err)
	}
	got, err := core.ClaimTask(ctx, ownerCaller, ops.QueueClaim{Task: new(task.Key), Holder: new(holder)})
	if err != nil || !got.Claimed {
		t.Fatalf("ClaimTask: %+v %v", got, err)
	}
	now, err := core.GetTask(ctx, ownerCaller, task.Key)
	if err != nil || now.CurrentAttemptID == nil {
		t.Fatalf("GetTask: %+v %v", now, err)
	}
	return task.Key, now.CurrentAttemptID.String(), domain.Caller{ActorID: actor.ID, Surface: domain.SurfaceAPI, RequestID: "w610"}
}

// takeBackForm is the page's take-back form.
func takeBackForm(action, reason string) url.Values {
	return url.Values{"action": {action}, "reason": {reason}}
}

func TestO17_AC1_ReleaseReturnsTheTaskToReady(t *testing.T) {
	client := ownerOnList(t)
	key, _, _ := heldBy(t, client, "w610-ac1")
	ctx := client.Context()
	core := services.From(ctx).Core

	client.WithoutRedirects().Post("/t/"+key+"/takeback", takeBackForm(taskpage.TakeRelease, "")).AssertStatus(302) // BG-1: a reason is required
	if got, _ := core.GetTask(ctx, ownerCaller, key); got.Status != domain.StatusClaimed {
		t.Fatalf("released without a reason: %s", got.Status)
	}
	client.WithoutRedirects().Post("/t/"+key+"/takeback", takeBackForm(taskpage.TakeRelease, "   ")).AssertStatus(302) // blank is no reason
	client.WithoutRedirects().Post("/t/W610-NONE/takeback", takeBackForm(taskpage.TakeRelease, "no such task")).AssertStatus(302)
	// A reason the core refuses (over a markdown field's size) comes back in words; nothing changes.
	client.WithoutRedirects().Post("/t/"+key+"/takeback", takeBackForm(taskpage.TakeStop, strings.Repeat("x", domain.MarkdownMax+1))).AssertStatus(302)
	if got, _ := core.GetTask(ctx, ownerCaller, key); got.Status != domain.StatusClaimed {
		t.Fatalf("taken back with a refused reason: %s", got.Status)
	}
	client.WithoutRedirects().Post("/t/"+key+"/takeback", takeBackForm(taskpage.TakeRelease, "worker is stuck")).AssertRedirect("/t/" + key)
	got, err := core.GetTask(ctx, ownerCaller, key)
	if err != nil || got.Status != domain.StatusReady || got.CurrentAttemptID != nil {
		t.Errorf("after release: %s attempt %v %v", got.Status, got.CurrentAttemptID, err)
	}
	if _, err := core.ClaimTask(ctx, ownerCaller, ops.QueueClaim{Task: new(key), Holder: new("w610-ac1")}); err != nil {
		t.Errorf("claimable again: %v", err)
	}
}

func TestO17_AC2_StopBlocksTheTask(t *testing.T) {
	client := ownerOnList(t)
	key, _, _ := heldBy(t, client, "w610-ac2")
	ctx := client.Context()
	core := services.From(ctx).Core

	client.WithoutRedirects().Post("/t/"+key+"/takeback", takeBackForm(taskpage.TakeStop, "wrong approach")).AssertRedirect("/t/" + key)
	got, err := core.GetTask(ctx, ownerCaller, key)
	if err != nil || got.Status != domain.StatusBlocked || got.CurrentAttemptID != nil {
		t.Fatalf("after stop: %s attempt %v %v", got.Status, got.CurrentAttemptID, err)
	}
	if claim, err := core.ClaimTask(ctx, ownerCaller, ops.QueueClaim{Task: new(key), Holder: new("w610-ac2")}); err == nil && claim.Claimed {
		t.Errorf("a stopped task was handed out again: %+v", claim)
	}
}

// O-17 criterion 3 and E6.3: the former holder's very next call (a heartbeat, so within one
// heartbeat interval) is refused attempt_ended with the owner's words, and the refusal is an
// attempt.stale_call event in the history.
func TestO17_AC3_TheFormerHolderIsRefusedWithTheOwnersWords(t *testing.T) {
	client := ownerOnList(t)
	key, attempt, holder := heldBy(t, client, "w610-ac3")
	ctx := client.Context()
	core := services.From(ctx).Core

	client.WithoutRedirects().Post("/t/"+key+"/takeback", takeBackForm(taskpage.TakeRelease, "the owner took it back")).AssertRedirect("/t/" + key)
	_, err := core.Heartbeat(ctx, holder, ops.AttemptCall{Attempt: attempt})
	ref, ok := domain.RefusalOf(err)
	if !ok || ref.Code != domain.CodeAttemptEnded || ref.EndNote == nil || *ref.EndNote != "the owner took it back" || ref.EndedBy == "" || ref.EndedBy == "w610-ac3" {
		t.Fatalf("next heartbeat: %+v %v", ref, err)
	}
	page, err := core.ListEvents(ctx, ownerCaller, ops.EventFilter{Task: &key})
	if err != nil || !slices.ContainsFunc(page.Events, func(e domain.Event) bool { return e.Action == ops.OpAttemptStaleCall }) {
		t.Errorf("no attempt.stale_call in the history: %v", err)
	}
}

func TestO17_AC4_SomeoneGotThereFirst(t *testing.T) {
	client := ownerOnList(t)
	key, attempt, _ := heldBy(t, client, "w610-ac4")
	ctx := client.Context()
	core := services.From(ctx).Core
	if _, err := core.ReleaseAttempt(ctx, ownerCaller, ops.AttemptRelease{Attempt: attempt, Reason: new("first"), Force: true}); err != nil {
		t.Fatalf("first release: %v", err)
	}
	before, _ := core.GetTask(ctx, ownerCaller, key)
	client.WithoutRedirects().Post("/t/"+key+"/takeback", takeBackForm(taskpage.TakeStop, "too late")).AssertStatus(302)
	after, _ := core.GetTask(ctx, ownerCaller, key)
	if after.Status != domain.StatusReady || after.Version != before.Version {
		t.Errorf("a late stop changed the task: %s v%d -> v%d", after.Status, before.Version, after.Version)
	}
	if words := taskpage.NoLongerClaimed(after); words != key+" is no longer claimed: it is now ready. Nothing was changed; the page shows it as it is." {
		t.Errorf("words: %q", words)
	}
}

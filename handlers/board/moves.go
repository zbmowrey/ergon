package board

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/handlers/taskpage"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// Moving a card (07#9.3, W5-13: FT-m's drag in full). A drag, the keys Alt+Up and Alt+Down, and the
// card's "Move to…" menu all send this one form. A drop in the card's own column reorders it next
// to a neighbour (task.move); a drop on another column is the one operation 9.3 names for that
// pair of statuses. A refusal comes back in words under KeyMove, and the card stays where it was.

// KeyMove is the error key of a card move.
const KeyMove = "board"

// Targets are, for each status, the columns a card may be dropped on besides its own (07#9.3), in
// the Board's column order. Claimed, in progress and needs owner are never targets: those are the
// Consumer's acts.
func Targets() map[string][]string {
	moves := moveOps()
	out := map[string][]string{}
	for _, from := range order() {
		tos := []string{}
		for _, to := range order() {
			if _, ok := moves[step{from, to}]; ok {
				tos = append(tos, string(to))
			}
		}
		out[string(from)] = tos
	}
	return out
}

// step is a move from one column to another.
type step struct{ from, to domain.Status }

// mover is the one operation of a step, called with the task and the form.
type mover func(ctx context.Context, core *ops.Core, caller domain.Caller, t domain.Task, f MoveForm) error

// moveOps is 07#9.3's table: the operation of each step the Board offers.
func moveOps() map[step]mover {
	m := map[step]mover{
		{domain.StatusInbox, domain.StatusReady}:      readyOp,
		{domain.StatusReady, domain.StatusInbox}:      unreadyOp,
		{domain.StatusBlocked, domain.StatusReady}:    unblockOp,
		{domain.StatusBlocked, domain.StatusInbox}:    unblockOp,
		{domain.StatusInReview, domain.StatusDone}:    acceptOp,
		{domain.StatusInReview, domain.StatusReady}:   requestChangesOp,
		{domain.StatusNeedsOwner, domain.StatusReady}: approveOp,
		{domain.StatusClaimed, domain.StatusReady}:    releaseOp,
		{domain.StatusInProgress, domain.StatusReady}: releaseOp,
		{domain.StatusDone, domain.StatusInbox}:       reopenOp,
		{domain.StatusDropped, domain.StatusInbox}:    reopenOp,
	}
	for _, from := range []domain.Status{domain.StatusInbox, domain.StatusReady, domain.StatusClaimed, domain.StatusInProgress} {
		m[step{from, domain.StatusBlocked}] = blockOp
	}
	for _, from := range order() {
		if from != domain.StatusDone && from != domain.StatusDropped {
			m[step{from, domain.StatusDropped}] = dropOp
		}
	}
	return m
}

// MoveForm is one card move: the column it goes to, the neighbour it lands before or after (a
// reorder), and what some moves ask for: a reason, a resolution (drop), the version the card showed.
type MoveForm struct {
	To         string `json:"to"`
	Before     string `json:"before"`
	After      string `json:"after"`
	Reason     string `json:"reason"`
	Resolution string `json:"resolution"`
	Version    string `json:"version"`
	By         string `json:"by"`
}

// Rules requires a status to go to.
func (f *MoveForm) Rules() validation.Rules {
	statuses := []string{}
	for _, s := range order() {
		statuses = append(statuses, string(s))
	}
	return validation.For(f, rule.Field(&f.To, rule.Required, rule.In(statuses...)))
}

// Move moves one card and goes back to the Board as it was (swimlanes kept).
func Move(r *web.Request) *web.Response {
	form, err := r.Validate[MoveForm]()
	if err != nil {
		return web.Fail(err)
	}
	core, caller, ctx := services.From(r).Core, frame.Caller(r), r.Context()
	t, err := core.GetTask(ctx, caller, r.PathValue("key"))
	if err == nil {
		if form.To == string(t.Status) {
			err = reorder(ctx, core, caller, t, form)
		} else {
			err = change(ctx, core, caller, t, form)
		}
	}
	if err != nil {
		return refused(err)
	}
	if form.By == "lane" || form.By == "holder" {
		return web.Redirect("/board?by=" + form.By)
	}
	return web.Redirect("/board")
}

// reorder puts the task just before or after the neighbour under the drop (O-16 criterion 2).
func reorder(ctx context.Context, core *ops.Core, caller domain.Caller, t domain.Task, f MoveForm) error {
	var place domain.MoveInput
	switch {
	case strings.TrimSpace(f.Before) != "":
		before := strings.TrimSpace(f.Before)
		place.Before = &before
	case strings.TrimSpace(f.After) != "":
		after := strings.TrimSpace(f.After)
		place.After = &after
	default:
		return say("Drop the card next to another card to reorder it.")
	}
	version, err := strconv.ParseInt(f.Version, 10, 64)
	if err != nil {
		version = t.Version // a card carries no version: the move is relative to its neighbours (O-16 criterion 2)
	}
	in := ops.TaskMove{Task: t.Key, Move: place, ExpectedVersion: &version}
	_, err = core.MoveTask(ctx, caller, in)
	return err
}

// change is the operation of 07#9.3 for the card's status and the column it was dropped on.
func change(ctx context.Context, core *ops.Core, caller domain.Caller, t domain.Task, f MoveForm) error {
	op, ok := moveOps()[step{t.Status, domain.Status(f.To)}]
	if !ok {
		return say("A card cannot be moved from " + string(t.Status) + " to " + f.To + " on the board.")
	}
	return op(ctx, core, caller, t, f)
}

func held(t domain.Task) bool {
	return t.Status == domain.StatusClaimed || t.Status == domain.StatusInProgress
}

func readyOp(ctx context.Context, core *ops.Core, caller domain.Caller, t domain.Task, f MoveForm) error {
	_, err := core.ReadyTask(ctx, caller, ops.TaskReady{Task: t.Key, Reason: text(f.Reason)})
	return err
}

func unreadyOp(ctx context.Context, core *ops.Core, caller domain.Caller, t domain.Task, f MoveForm) error {
	_, err := core.UnreadyTask(ctx, caller, ops.TaskUnready{Task: t.Key, Reason: text(f.Reason)})
	return err
}

func unblockOp(ctx context.Context, core *ops.Core, caller domain.Caller, t domain.Task, f MoveForm) error {
	_, err := core.UnblockTask(ctx, caller, ops.TaskUnblock{Task: t.Key, Reason: text(f.Reason)})
	return err
}

func blockOp(ctx context.Context, core *ops.Core, caller domain.Caller, t domain.Task, f MoveForm) error {
	_, err := core.BlockTask(ctx, caller, ops.TaskBlock{Task: t.Key, Reason: text(f.Reason), Force: held(t)})
	return err
}

func dropOp(ctx context.Context, core *ops.Core, caller domain.Caller, t domain.Task, f MoveForm) error {
	drop := domain.DropInput{Resolution: domain.Resolution(f.Resolution)}
	_, err := core.DropTask(ctx, caller, ops.TaskDrop{Task: t.Key, Drop: drop, Reason: text(f.Reason), Force: held(t)})
	return err
}

func reopenOp(ctx context.Context, core *ops.Core, caller domain.Caller, t domain.Task, f MoveForm) error {
	_, err := core.ReopenTask(ctx, caller, ops.TaskReopen{Task: t.Key, Reason: text(f.Reason)})
	return err
}

func acceptOp(ctx context.Context, core *ops.Core, caller domain.Caller, t domain.Task, f MoveForm) error {
	_, err := core.AcceptReview(ctx, caller, ops.ReviewNote{Task: t.Key, Note: text(f.Reason)})
	return err
}

func requestChangesOp(ctx context.Context, core *ops.Core, caller domain.Caller, t domain.Task, f MoveForm) error {
	_, err := core.RequestChanges(ctx, caller, ops.ReviewNote{Task: t.Key, Note: text(f.Reason)})
	return err
}

// approveOp approves a task waiting on the owner's approval; one waiting on a question is not offered.
func approveOp(ctx context.Context, core *ops.Core, caller domain.Caller, t domain.Task, f MoveForm) error {
	if t.StatusReason == nil || *t.StatusReason != domain.ReasonApproval {
		return say("This task waits on an answer, not an approval: answer it in Waiting on me.")
	}
	version, err := strconv.ParseInt(f.Version, 10, 64)
	if err != nil {
		return say("Review the current brief before approving.")
	}
	_, err = core.DecideApproval(ctx, caller, ops.TaskDecideApproval{Task: t.Key, ExpectedVersion: &version, Decision: ops.DecisionApproved, Note: text(f.Reason)})
	if ref, ok := domain.RefusalOf(err); ok && ref.Code == domain.CodeVersionConflict {
		return say(ref.Detail)
	}
	return err
}

// releaseOp takes the task back from its holder (attempt.release with force, O-17 criterion 1).
func releaseOp(ctx context.Context, core *ops.Core, caller domain.Caller, t domain.Task, f MoveForm) error {
	if t.CurrentAttemptID == nil {
		return say("Nobody holds this task now; reload the board.")
	}
	in := ops.AttemptRelease{Attempt: t.CurrentAttemptID.String(), Reason: text(f.Reason), Force: true}
	_, err := core.ReleaseAttempt(ctx, caller, in)
	return err
}

// sayError is a refusal the Board words itself.
type sayError string

func (e sayError) Error() string { return string(e) }

func say(words string) error { return sayError(words) }

func refused(err error) *web.Response {
	words, ok := taskpage.Words(err)
	if s, mine := err.(sayError); mine { //nolint:errorlint // the board's own sentence, never wrapped
		words, ok = string(s), true
	}
	if !ok {
		return web.Fail(err)
	}
	return web.Fail(&web.InputError{Fields: validation.Errors{{Field: KeyMove, Messages: []string{words}}}})
}

func text(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return &s
}

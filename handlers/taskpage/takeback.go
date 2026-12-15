package taskpage

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// Take-back (roadmap row W6-10; story O-17): Release gives a claimed task back to the queue
// (attempt.release with force), Stop blocks it for the owner (task.block with force, reason code
// manual). Both need a reason. If someone got there first the page says the task is no longer
// claimed and shows where it stands (BG-5, O17_AC4).

// KeyTakeBack is the error key of the take-back form.
const KeyTakeBack = "takeback"

// The two take-back actions.
const (
	TakeRelease = "release"
	TakeStop    = "stop"
)

// TakeBackForm is the take-back form: release or stop, and the reason.
type TakeBackForm struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

// Rules requires an action and a reason (BG-1).
func (f *TakeBackForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Action, rule.Required, rule.In(TakeRelease, TakeStop)),
		rule.Field(&f.Reason, rule.Required),
	)
}

// TakeBack takes a claimed or running task back from its holder.
func TakeBack(r *web.Request) *web.Response {
	form, err := r.Validate[TakeBackForm]()
	if err != nil {
		return web.Fail(err)
	}
	core, caller, ctx, key := services.From(r).Core, frame.Caller(r), r.Context(), r.PathValue("key")
	t, err := core.GetTask(ctx, caller, key)
	if err != nil {
		return refused(KeyTakeBack, err)
	}
	if t.CurrentAttemptID == nil || (t.Status != domain.StatusClaimed && t.Status != domain.StatusInProgress) {
		return say(KeyTakeBack, NoLongerClaimed(t))
	}
	reason := text(form.Reason)
	if form.Action == TakeRelease {
		_, err = core.ReleaseAttempt(ctx, caller, ops.AttemptRelease{Attempt: t.CurrentAttemptID.String(), Reason: reason, Force: true})
	} else {
		_, err = core.BlockTask(ctx, caller, ops.TaskBlock{Task: key, Reason: reason, ReasonCode: new(string(domain.ReasonManual)), Force: true})
	}
	if err != nil {
		if ref, ok := domain.RefusalOf(err); ok && (ref.Code == domain.CodeAttemptEnded || ref.Code == domain.CodeInvalidTransition) {
			if now, gerr := core.GetTask(ctx, caller, key); gerr == nil {
				return say(KeyTakeBack, NoLongerClaimed(now))
			}
		}
		return refused(KeyTakeBack, err)
	}
	return web.Redirect("/t/" + key)
}

// NoLongerClaimed is what the page says when someone ended the claim first (O17_AC4).
func NoLongerClaimed(t domain.Task) string {
	return t.Key + " is no longer claimed: it is now " + string(t.Status) + ". Nothing was changed; the page shows it as it is."
}

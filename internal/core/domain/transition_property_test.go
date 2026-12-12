package domain_test

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// splitmix is a small seeded generator, so the property runs the same cases every time (03#5:
// deterministic or deleted) and a failure names the seed and the case that reproduce it.
type splitmix uint64

func (s *splitmix) next() uint64 {
	*s += 0x9e3779b97f4a7c15
	z := uint64(*s)
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (s *splitmix) bool() bool { return s.next()&1 == 1 }

func pick[T any](s *splitmix, from []T) T { return from[s.next()%uint64(len(from))] }

// maybe returns a pointer to v or nil, one time in two.
func maybe[T any](s *splitmix, v T) *T {
	if s.bool() {
		return &v
	}
	return nil
}

// arbitrary makes any task state and any move: statuses and operations from the table and
// outside it, every flag either way.
func arbitrary(s *splitmix) (domain.Task, domain.Move) {
	statuses := []domain.Status{
		domain.StatusNew, "inbox", "ready", "claimed", "in_progress", "needs_owner",
		"blocked", "in_review", "done", "dropped", "paused",
	}
	ops := []string{
		"task.create", "task.ready", "task.unready", "task.decide_approval", "task.block",
		"task.unblock", "task.drop", "task.close", "task.reopen", "task.update", "queue.claim", "attempt.start",
		"attempt.finish", "review.accept", "task.get", "",
	}
	task := domain.Task{
		Status: pick(s, statuses), Title: pick(s, []string{"t", ""}), Goal: maybe(s, "g"), Lane: maybe(s, "opus"),
		Type:             pick(s, []domain.TaskType{"task", "group"}),
		RequiresApproval: s.bool(), ApprovedAt: maybe(s, fixedNow()), AttemptCount: int64(s.next() % 2),
		ResumeStatus: maybe(s, pick(s, statuses)), CurrentAttemptID: maybe(s, uuid.Nil),
	}
	move := domain.Move{
		Op: pick(s, ops), Note: maybe(s, "why"), BlockedOn: maybe(s, "vendor"),
		Code:       pick(s, []domain.StatusReason{"", "manual", "no_response", "question"}),
		Resolution: pick(s, []domain.Resolution{"", "completed", "wont_do", "duplicate", "superseded", "obsolete", "later"}),
		Approved:   s.bool(), Ready: s.bool(), Force: s.bool(), ByHolder: s.bool(),
		Facts: domain.ReadyFacts{LaneArchived: s.bool(), HasChildren: s.bool(), OpenBlockingQuestions: int(s.next() % 2)},
	}
	return task, move
}

// TS-1 property (E2.3, the table): for any task and any move, a move the table has no row for is
// refused with invalid_transition and the operations allowed from the status, and every move
// that is accepted is a row of the table, lands in one of the row's targets with one of its
// reasons, and leaves the task with a reason its new status takes.
func TestPropertyNoTransitionOutsideTheTable(t *testing.T) {
	const seed, runs = 20261212, 20000
	gen := splitmix(seed)
	for i := range runs {
		task, move := arbitrary(&gen)
		if msg := checkMove(task, move); msg != "" {
			t.Fatalf("seed %d, run %d: %s\ntask %+v\nmove %+v", seed, i, msg, task, move)
		}
	}
}

func checkMove(task domain.Task, move domain.Move) string {
	rows := slices.DeleteFunc(domain.Transitions(), func(r domain.Transition) bool {
		return r.Op != move.Op || !slices.Contains(r.From, task.Status)
	})
	step, err := domain.Transit(&task, move)
	if len(rows) == 0 {
		r, ok := domain.RefusalOf(err)
		if !ok || r.Code != domain.CodeInvalidTransition || r.Status != task.Status ||
			!slices.Equal(r.Allowed, domain.AllowedFrom(task.Status)) {
			return "a move with no row was not refused with invalid_transition: " + errString(err)
		}
		return ""
	}
	if err != nil {
		return checkRefusal(err)
	}
	return checkAccepted(task, step, rows)
}

// checkAccepted holds an accepted step to its row: target, reason, and the reason's fit with
// the status the task lands in.
func checkAccepted(task domain.Task, step domain.Step, rows []domain.Transition) string {
	i := slices.IndexFunc(rows, func(r domain.Transition) bool { return r.ID == step.Transition })
	if i < 0 || !slices.Contains(rows[i].To, step.To) || step.From != task.Status {
		return "accepted a move outside the table: " + step.Transition + " to " + string(step.To)
	}
	if (len(rows[i].Reasons) == 0) != (step.Reason == nil) || (step.Reason != nil && !slices.Contains(rows[i].Reasons, *step.Reason)) {
		return "the reason is not one of row " + step.Transition + "'s"
	}
	domain.ApplyStep(&task, step, fixedNow())
	allowed, nullOK := domain.ReasonsFor(task.Status)
	if task.StatusReason == nil && !nullOK || task.StatusReason != nil && !slices.Contains(allowed, *task.StatusReason) {
		return "the task's status does not take its reason"
	}
	return ""
}

// checkRefusal accepts the refusals a move with a row may get, and nothing else.
func checkRefusal(err error) string {
	r, ok := domain.RefusalOf(err)
	if !ok {
		return "not a refusal: " + errString(err)
	}
	expected := []domain.Code{
		domain.CodeNotReady, domain.CodeTaskHeld, domain.CodeValidationFailed,
		domain.CodeInvalidTransition,
	}
	if !slices.Contains(expected, r.Code) {
		return "an unexpected refusal: " + errString(err)
	}
	return ""
}

func errString(err error) string {
	if err == nil {
		return "no error"
	}
	return err.Error()
}

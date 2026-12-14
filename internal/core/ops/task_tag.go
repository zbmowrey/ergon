package ops

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// task.tag and task.untag add tags to a task and take them away, one call at a time, so two
// writers cannot overwrite each other's set (02#6, P-06).
const (
	OpTaskTag   = "task.tag"
	OpTaskUntag = "task.untag"
)

// TaskTagInput is what task.tag and task.untag take: the task by id or key, the tag names
// (1 to 30; case and the spaces around a name do not matter) and the event's reason.
type TaskTagInput struct {
	Task   string   `json:"task"`
	Names  []string `json:"names"`
	Reason *string  `json:"reason,omitempty"`
}

// TagTask adds tags to a task; a tag no task has used yet is created (02#6). Names the task
// already holds change nothing, and a call that changes nothing writes no event (04#5, E-2).
// A change is one event with the tag set before and after, and the version up by one
// (decision W2-27b). A task holds at most domain.TagsMax tags.
func (c *Core) TagTask(ctx context.Context, caller domain.Caller, in TaskTagInput) (domain.Task, error) {
	return c.retag(ctx, caller, OpTaskTag, in)
}

// UntagTask takes tags away from a task; names it does not hold change nothing.
func (c *Core) UntagTask(ctx context.Context, caller domain.Caller, in TaskTagInput) (domain.Task, error) {
	return c.retag(ctx, caller, OpTaskUntag, in)
}

func (c *Core) retag(ctx context.Context, caller domain.Caller, op string, in TaskTagInput) (domain.Task, error) {
	out, err := write(ctx, c, caller, writeOp[TaskTagInput, *domain.Task]{
		op: op, in: in,
		validate: func(in TaskTagInput) error {
			return errors.Join(domain.CheckTagNames(in.Names), domain.CheckReason(in.Reason))
		},
		body: func(ctx context.Context, in TaskTagInput, now time.Time) (*domain.Task, []effect, error) {
			before, err := c.taskForUpdate(ctx, in.Task)
			if err != nil {
				return nil, nil, err
			}
			t := before
			t.Tags = domain.TagTask(before.Tags, in.Names, op == OpTaskTag)
			if slices.Equal(t.Tags, before.Tags) {
				return &before, nil, nil
			}
			if len(t.Tags) > domain.TagsMax {
				return nil, nil, &domain.RefusalError{
					Code: domain.CodeLimitExceeded, Detail: "the task would hold more tags than it may",
					Limit: "tags_per_task", Max: domain.TagsMax,
				}
			}
			if err = c.addTags(ctx, t.Tags, now); err != nil {
				return nil, nil, err
			}
			t.Version, t.UpdatedAt, t.LastActivityAt = before.Version+1, now, now
			if err = c.ports.Tasks.UpdateTask(ctx, t); err != nil {
				return nil, nil, err
			}
			e := &domain.Event{Action: op, Entity: domain.EntityTask, EntityID: t.ID, Changes: domain.TaskChanges(&before, &t), Reason: in.Reason}
			return &t, []effect{{event: e, task: &t}}, nil
		},
	})
	if err != nil {
		return domain.Task{}, err
	}
	return *out, nil
}

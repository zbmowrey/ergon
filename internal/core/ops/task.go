package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// TaskInput is what task.create takes: the task's fields by name and the reason stored on the
// event (OP-7). ready, inherit, links and attachments come with the tasks that build them.
type TaskInput struct {
	Fields domain.Input `json:"fields"`
	Reason *string      `json:"reason,omitempty"`
}

// CreateTask files one task (T-01) and returns it as stored, with its key, version 1 and the
// seq of its one event (OP-9).
func (c *Core) CreateTask(ctx context.Context, caller domain.Caller, in TaskInput) (domain.Task, error) {
	t, err := write(ctx, c, caller, writeOp[TaskInput, *domain.Task]{
		op: OpTaskCreate, in: in, validate: checkTaskInput, body: c.createTask(caller.ActorID),
	})
	if err != nil {
		return domain.Task{}, err
	}
	return *t, nil
}

func checkTaskInput(in TaskInput) error {
	if err := domain.CheckNewTask(in.Fields, domain.WriterProducer); err != nil {
		return err
	}
	return domain.CheckReason(in.Reason)
}

func (c *Core) createTask(by uuid.UUID) func(context.Context, TaskInput, time.Time) (*domain.Task, []effect, error) {
	return func(ctx context.Context, in TaskInput, now time.Time) (*domain.Task, []effect, error) {
		number, err := c.ports.Tasks.NextTaskNumber(ctx)
		if err != nil {
			return nil, nil, err
		}
		t, err := domain.NewTask(domain.Filing{ID: c.ports.IDs.New(), Number: number, By: by}, in.Fields, domain.WriterProducer, now)
		if err != nil {
			return nil, nil, err
		}
		if t.ExternalRef != nil {
			other, lookupErr := c.ports.Tasks.TaskIDByExternalRef(ctx, *t.ExternalRef)
			switch {
			case lookupErr == nil:
				return nil, nil, &domain.RefusalError{
					Code: domain.CodeDuplicate, Detail: "external_ref is already on task " + other.String(),
					Fields: []domain.FieldProblem{{Field: "external_ref", Problem: "is already on task " + other.String()}},
				}
			case !errors.Is(lookupErr, ErrNotFound):
				return nil, nil, lookupErr
			}
		}
		last, err := c.ports.Tasks.LastOrdinal(ctx, t.Priority)
		if err != nil {
			return nil, nil, err
		}
		t.Ordinal = domain.OrdinalAfter(last)
		if t.Key, err = c.taskKey(ctx, t.Number); err != nil {
			return nil, nil, err
		}
		if err := c.ports.Tasks.InsertTask(ctx, t); err != nil {
			return nil, nil, err
		}
		status := t.Status
		e := &domain.Event{
			Action: OpTaskCreate, Entity: domain.EntityTask, EntityID: t.ID,
			Changes: domain.TaskChanges(nil, &t), ToStatus: &status, Reason: in.Reason,
		}
		return &t, []effect{{event: e, task: &t}}, nil
	}
}

// taskKey is the key of task number n under the prefix setting (02#4.1).
func (c *Core) taskKey(ctx context.Context, n int64) (string, error) {
	prefix, err := c.keyPrefix(ctx)
	return domain.TaskKey(prefix, n), err
}

func (c *Core) keyPrefix(ctx context.Context) (string, error) {
	raw, err := c.ports.Settings.Setting(ctx, domain.SettingKeyPrefix)
	if errors.Is(err, ErrNotFound) {
		return domain.DefaultKeyPrefix, nil
	}
	if err != nil {
		return "", err
	}
	var prefix string
	if err := json.Unmarshal(raw, &prefix); err != nil {
		return "", fmt.Errorf("ops: setting %s is not a string: %w", domain.SettingKeyPrefix, err)
	}
	return prefix, nil
}

package ops

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The view family (07#8, 02#16.2): the writes on the dashboard only, the read on REST too, so a
// caller can link to a view by name; none on MCP (F-04, MCP-16).
const (
	OpViewSave = "view.save"
	OpViewList = "view.list"
)

// ViewSaveInput is what view.save takes: the view's fields and the reason.
type ViewSaveInput struct {
	View   domain.ViewSave `json:"view"`
	Reason *string         `json:"reason,omitempty"`
}

// ViewSaved is view.save's answer: the view as stored, and whether the call created it.
type ViewSaved struct {
	View    domain.View
	Created bool
}

// SaveView creates a view, or replaces the one with the input's id when the version read is still
// its version (O-12 criterion 2). A name another view has is refused duplicate, so the page can
// offer to replace that view or choose another name (criterion 4). The query is kept exactly as
// sent, so the view reopens the same address (O-19 criterion 2).
func (c *Core) SaveView(ctx context.Context, caller domain.Caller, in ViewSaveInput) (ViewSaved, error) {
	return write(ctx, c, caller, writeOp[ViewSaveInput, ViewSaved]{
		op: OpViewSave, in: in,
		validate: func(in ViewSaveInput) error {
			return errors.Join(domain.CheckViewSave(in.View), domain.CheckReason(in.Reason))
		},
		body: func(ctx context.Context, in ViewSaveInput, now time.Time) (ViewSaved, []effect, error) {
			views, err := c.lockedViews(ctx)
			if err != nil {
				return ViewSaved{}, nil, err
			}
			if in.View.ID == nil {
				return c.createView(ctx, in, views, now)
			}
			return c.replaceView(ctx, in, views, now)
		},
	})
}

func (c *Core) createView(ctx context.Context, in ViewSaveInput, views []domain.View, now time.Time) (ViewSaved, []effect, error) {
	v, err := domain.NewView(in.View, views, c.ports.IDs.New(), now)
	if err == nil {
		err = c.ports.Views.PutView(ctx, v)
	}
	if err != nil {
		return ViewSaved{}, nil, err
	}
	return ViewSaved{View: v, Created: true}, []effect{viewEvent(OpViewSave, nil, &v, in.Reason)}, nil
}

func (c *Core) replaceView(ctx context.Context, in ViewSaveInput, views []domain.View, now time.Time) (ViewSaved, []effect, error) {
	before, err := viewIn(views, *in.View.ID)
	if err != nil {
		return ViewSaved{}, nil, err
	}
	after, changed, err := domain.ReplaceView(before, in.View, views, now)
	if err != nil || !changed {
		return ViewSaved{View: after}, nil, err
	}
	if err = c.ports.Views.PutView(ctx, after); err != nil {
		return ViewSaved{}, nil, err
	}
	return ViewSaved{View: after}, []effect{viewEvent(OpViewSave, &before, &after, in.Reason)}, nil
}

// ViewInput names one view, by id, for view.delete and view.set_default, with the reason.
type ViewInput struct {
	ID     uuid.UUID `json:"id"`
	Reason *string   `json:"reason,omitempty"`
}

// ListViews reads the saved views and the built-in ones in menu order (07#8), hidden ones too,
// marked, so the menu can offer to show them again.
func (c *Core) ListViews(ctx context.Context, caller domain.Caller) ([]domain.View, error) {
	return read(ctx, c, caller, OpViewList, func(ctx context.Context) ([]domain.View, error) {
		return c.ports.Views.Views(ctx)
	})
}

// lockedViews takes the views lock and reads every view, so a rule across views (one name, one
// default) is decided on views no other call is changing.
func (c *Core) lockedViews(ctx context.Context) ([]domain.View, error) {
	if err := c.ports.Views.LockViews(ctx); err != nil {
		return nil, err
	}
	return c.ports.Views.Views(ctx)
}

func viewIn(views []domain.View, id uuid.UUID) (domain.View, error) {
	i := slices.IndexFunc(views, func(v domain.View) bool { return v.ID == id })
	if i < 0 {
		return domain.View{}, &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityView, Detail: "no view " + id.String()}
	}
	return views[i], nil
}

func viewEvent(op string, before, after *domain.View, reason *string) effect {
	id := before
	if id == nil {
		id = after
	}
	return effect{event: &domain.Event{
		Action: op, Entity: domain.EntityView, EntityID: id.ID, Changes: domain.ViewChanges(before, after), Reason: reason,
	}}
}

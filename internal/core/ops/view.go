package ops

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The view family (07#8, 02#16.2): the writes on the dashboard; view.save and the read on REST
// too, so an agent can save a view and a caller can link to one by name; none on MCP (F-04,
// MCP-16, W6-03d).
const (
	OpViewSave       = "view.save"
	OpViewDelete     = "view.delete"
	OpViewSetDefault = "view.set_default"
	OpViewMove       = "view.move"
	OpViewList       = "view.list"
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

// ViewDeleted is view.delete's answer: the view as it was, and whether it is now hidden (a
// built-in view) rather than gone.
type ViewDeleted struct {
	View   domain.View
	Hidden bool
}

// DeleteView removes a saved view, and no other view changes (O-12 criterion 2). A built-in view
// is hidden instead, never removed (SV-4); hiding a hidden one changes nothing.
func (c *Core) DeleteView(ctx context.Context, caller domain.Caller, in ViewInput) (ViewDeleted, error) {
	return write(ctx, c, caller, writeOp[ViewInput, ViewDeleted]{
		op: OpViewDelete, in: in,
		validate: func(in ViewInput) error { return domain.CheckReason(in.Reason) },
		body: func(ctx context.Context, in ViewInput, now time.Time) (ViewDeleted, []effect, error) {
			views, err := c.lockedViews(ctx)
			if err != nil {
				return ViewDeleted{}, nil, err
			}
			before, err := viewIn(views, in.ID)
			if err != nil {
				return ViewDeleted{}, nil, err
			}
			if before.Builtin {
				after, changed, _ := domain.HideView(before, now)
				if !changed {
					return ViewDeleted{View: after, Hidden: true}, nil, nil
				}
				if err := c.ports.Views.PutView(ctx, after); err != nil {
					return ViewDeleted{}, nil, err
				}
				return ViewDeleted{View: after, Hidden: true}, []effect{viewEvent(OpViewDelete, &before, &after, in.Reason)}, nil
			}
			if err := c.ports.Views.DeleteView(ctx, before.ID); err != nil {
				return ViewDeleted{}, nil, err
			}
			return ViewDeleted{View: before}, []effect{viewEvent(OpViewDelete, &before, nil, in.Reason)}, nil
		},
	})
}

// SetDefaultView makes a view the one / opens (O-12 criterion 3). The view that was the default
// stops being it, in the same unit, with an event of its own: at most one view is the default.
func (c *Core) SetDefaultView(ctx context.Context, caller domain.Caller, in ViewInput) (domain.View, error) {
	return write(ctx, c, caller, writeOp[ViewInput, domain.View]{
		op: OpViewSetDefault, in: in,
		validate: func(in ViewInput) error { return domain.CheckReason(in.Reason) },
		body: func(ctx context.Context, in ViewInput, now time.Time) (domain.View, []effect, error) {
			views, err := c.lockedViews(ctx)
			if err != nil {
				return domain.View{}, nil, err
			}
			before, err := viewIn(views, in.ID)
			if err != nil {
				return domain.View{}, nil, err
			}
			after, changed, err := domain.MakeDefault(before, now)
			if err != nil || !changed {
				return after, nil, err
			}
			effects, err := c.clearDefault(ctx, views, before.ID, now, in.Reason)
			if err == nil {
				err = c.ports.Views.PutView(ctx, after)
			}
			if err != nil {
				return domain.View{}, nil, err
			}
			return after, append(effects, viewEvent(OpViewSetDefault, &before, &after, in.Reason)), nil
		},
	})
}

// clearDefault takes the default mark from any view but keep, with an event for each it changes.
func (c *Core) clearDefault(ctx context.Context, views []domain.View, keep uuid.UUID, now time.Time, reason *string) ([]effect, error) {
	var effects []effect
	for _, old := range views {
		if !old.IsDefault || old.ID == keep {
			continue
		}
		cleared, _ := domain.UnsetDefault(old, now)
		if err := c.ports.Views.PutView(ctx, cleared); err != nil {
			return nil, err
		}
		effects = append(effects, viewEvent(OpViewSetDefault, &old, &cleared, reason))
	}
	return effects, nil
}

// ViewMoveInput is what view.move takes: the view, its new position in the menu, and the reason.
type ViewMoveInput struct {
	ID       uuid.UUID `json:"id"`
	Position int64     `json:"position"`
	Reason   *string   `json:"reason,omitempty"`
}

// MoveView puts a view at a new position in the menu; no other view changes.
func (c *Core) MoveView(ctx context.Context, caller domain.Caller, in ViewMoveInput) (domain.View, error) {
	return write(ctx, c, caller, writeOp[ViewMoveInput, domain.View]{
		op: OpViewMove, in: in,
		validate: func(in ViewMoveInput) error {
			if in.Position < 0 {
				return &domain.RefusalError{
					Code: domain.CodeValidationFailed, Detail: "position must be at least 0",
					Fields: []domain.FieldProblem{{Field: "position", Code: domain.FieldOutOfRange, Problem: "must be at least 0"}},
				}
			}
			return domain.CheckReason(in.Reason)
		},
		body: func(ctx context.Context, in ViewMoveInput, now time.Time) (domain.View, []effect, error) {
			views, err := c.lockedViews(ctx)
			if err != nil {
				return domain.View{}, nil, err
			}
			before, err := viewIn(views, in.ID)
			if err != nil {
				return domain.View{}, nil, err
			}
			after, changed, err := domain.MoveView(before, in.Position, now)
			if err != nil || !changed {
				return after, nil, err
			}
			if err := c.ports.Views.PutView(ctx, after); err != nil {
				return domain.View{}, nil, err
			}
			return after, []effect{viewEvent(OpViewMove, &before, &after, in.Reason)}, nil
		},
	})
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

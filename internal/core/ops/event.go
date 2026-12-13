package ops

import (
	"context"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Page limits (04#7.1): 50 events unless asked, at most 200 (the dashboard's resync asks for
// 200, RT-08).
const (
	PageDefault = domain.PageDefault
	PageMax     = domain.PageMax
)

// Page asks for the events after a seq: After is the cursor, the last seq the caller has, and
// Limit is how many to return (0 for PageDefault).
type Page struct {
	After int64 `json:"after_seq"`
	Limit int   `json:"limit"`
}

func (p Page) check() (int, error) {
	var problems []domain.FieldProblem
	if p.After < 0 {
		problems = append(problems, domain.FieldProblem{Field: "after_seq", Code: domain.FieldOutOfRange, Problem: "must be at least 0"})
	}
	if p.Limit < 0 || p.Limit > PageMax {
		problems = append(problems, domain.FieldProblem{Field: "limit", Code: domain.FieldOutOfRange, Problem: "must be from 1 to 200"})
	}
	if len(problems) > 0 {
		return 0, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the page is not valid", Fields: problems}
	}
	if p.Limit == 0 {
		return PageDefault, nil
	}
	return p.Limit, nil
}

// EventPage is a page of events in seq order. More says that events after the last one
// returned were left out: ask again with its seq as the cursor (S-12 criterion 3).
// HighWaterSeq is the highest seq committed when the page was read (04#7.5).
type EventPage struct {
	Events       []domain.Event
	HighWaterSeq int64
	More         bool
}

// EventFilter is what event.list takes: a page, and the filters of 04#7.5.
type EventFilter struct {
	Page
	Task   *string        `json:"task,omitempty"`
	Action *string        `json:"action,omitempty"`
	Entity *domain.Entity `json:"entity,omitempty"`
}

// ListEvents reads the events after a seq, in seq order (S-12). Once it has returned seq S, no
// event at or below S appears later: units that write events commit in seq order (AR-08), and
// the page ends at the high-water seq it read first.
func (c *Core) ListEvents(ctx context.Context, caller domain.Caller, f EventFilter) (EventPage, error) {
	return read(ctx, c, caller, OpEventList, func(ctx context.Context) (EventPage, error) {
		limit, err := f.check()
		if err != nil {
			return EventPage{}, err
		}
		if e, _ := domain.EnumNamed("entity"); f.Entity != nil && !e.Has(string(*f.Entity)) {
			return EventPage{}, &domain.RefusalError{
				Code: domain.CodeValidationFailed, Detail: "the filter is not valid",
				Fields: []domain.FieldProblem{{Field: "entity", Code: domain.FieldNotAllowed, Problem: "is not a value of entity"}},
			}
		}
		q := EventQuery{After: f.After, Action: f.Action, Entity: f.Entity}
		if f.Task != nil {
			t, err := c.task(ctx, *f.Task)
			if err != nil {
				return EventPage{}, err
			}
			q.TaskID = &t.ID
		}
		return c.events(ctx, q, limit)
	})
}

// events reads one page: the high-water seq first, then at most limit events up to it, so the
// page describes one moment without a transaction (decision W2-11e).
func (c *Core) events(ctx context.Context, q EventQuery, limit int) (EventPage, error) {
	high, err := c.ports.Events.HighWaterSeq(ctx)
	if err != nil {
		return EventPage{}, err
	}
	q.Through, q.Limit = high, limit+1
	events, err := c.ports.Events.Events(ctx, q)
	if err != nil {
		return EventPage{}, err
	}
	more := len(events) > limit
	if more {
		events = events[:limit]
	}
	if events == nil {
		events = []domain.Event{}
	}
	return EventPage{Events: events, HighWaterSeq: high, More: more}, nil
}

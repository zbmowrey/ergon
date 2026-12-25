package ops

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// fieldCursor names the cursor member of a page, as a refusal does.
const fieldCursor = "cursor"

// The two reads of an attempt (02#16.2, O-05, C-13), by their catalogue names.
const (
	OpAttemptGet  = "attempt.get"
	OpAttemptList = "attempt.list"
)

// The orders attempt.list takes: by the last heartbeat (the claim when there is none) or by the
// claim, oldest first (C-13 criterion 1).
const (
	AttemptOrderHeartbeat = "last_heartbeat_at"
	AttemptOrderClaimed   = "claimed_at"
)

// AttemptGot is attempt.get's answer: the attempt as the surfaces show it, and its task.
type AttemptGot struct {
	Attempt AttemptView
	Task    domain.Task
}

// AttemptList is what attempt.list takes (F-13, FX-25): each filter holds any of its values and the
// filters combine with AND. Tasks are ids or keys, Holders and ClaimedBy actor handles; Lanes are
// the lane the attempt claimed from; LeaseStates are read at the clock (never stored, CL-8).
type AttemptList struct {
	Tasks       []string
	Holders     []string
	ClaimedBy   []string
	Lanes       []string
	States      []string
	Outcomes    []string
	LeaseStates []string
	Order       string
	Cursor      string
	Limit       int
}

// AttemptPage is a page of attempts; More says that later ones were left out: ask again with the
// last one's id as the cursor.
type AttemptPage struct {
	Attempts []AttemptView
	More     bool
}

// AttemptQuery is what the store filters by: the stored fields, each any of its values, nil for
// no filter. It returns the attempts oldest claim first.
type AttemptQuery struct {
	Tasks     []uuid.UUID
	Holders   []uuid.UUID
	ClaimedBy []uuid.UUID
	Lanes     []string
	States    []string
	Outcomes  []string
}

// GetAttempt is attempt.get (O-05): one attempt by its id, with its lease state at the clock.
func (c *Core) GetAttempt(ctx context.Context, caller domain.Caller, ref string) (AttemptGot, error) {
	return read(ctx, c, caller, OpAttemptGet, func(ctx context.Context) (AttemptGot, error) {
		id, err := attemptID(ref, "the call is not valid")
		if err != nil {
			return AttemptGot{}, err
		}
		a, err := c.ports.Attempts.Attempt(ctx, id)
		if err != nil {
			return AttemptGot{}, notFoundAttempt(err, ref)
		}
		t, err := c.ports.Tasks.Task(ctx, a.TaskID)
		if err != nil {
			return AttemptGot{}, err
		}
		if t.Key, err = c.taskKey(ctx, t.Number); err != nil {
			return AttemptGot{}, err
		}
		terms, err := c.leaseTerms(ctx, a.TaskLane)
		if err != nil {
			return AttemptGot{}, err
		}
		return AttemptGot{Attempt: c.attemptView(ctx, a, c.now(), terms), Task: t}, nil
	})
}

// attemptID is ref as an attempt's id, or the refusal that says detail and names the argument.
func attemptID(ref, detail string) (uuid.UUID, error) {
	id, err := uuid.Parse(ref)
	if err != nil {
		return id, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: detail, Fields: []domain.FieldProblem{
			{Field: fieldAttemptArg, Code: domain.FieldMalformed, Problem: "must be an attempt's id"},
		}}
	}
	return id, nil
}

func notFoundAttempt(err error, ref string) error {
	if errors.Is(err, ErrNotFound) {
		return &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityAttempt, Detail: "no attempt " + ref}
	}
	return err
}

// ListAttempts is attempt.list (C-13, F-13): the attempts the filters keep, oldest heartbeat first
// by default, so "every late claim, oldest first" is lease_state late. The lease state is read at
// the clock over the stored rows, never stored (CL-8).
func (c *Core) ListAttempts(ctx context.Context, caller domain.Caller, in AttemptList) (AttemptPage, error) {
	return read(ctx, c, caller, OpAttemptList, func(ctx context.Context) (AttemptPage, error) {
		limit, err := Page{Limit: in.Limit}.check()
		if err == nil {
			err = checkAttemptList(in)
		}
		if err != nil {
			return AttemptPage{}, err
		}
		q, err := c.attemptQuery(ctx, in)
		if err != nil {
			return AttemptPage{}, err
		}
		rows, err := c.ports.Attempts.ListAttempts(ctx, q)
		if err != nil {
			return AttemptPage{}, err
		}
		views, err := c.attemptViews(ctx, rows, in)
		if err != nil {
			return AttemptPage{}, err
		}
		views, err = pageAttempts(views, in.Cursor)
		if err != nil {
			return AttemptPage{}, err
		}
		return AttemptPage{Attempts: views[:min(len(views), limit)], More: len(views) > limit}, nil
	})
}

var (
	attemptStates   = []string{"claimed", "running", "waiting", "ended"}                                                    //nolint:gochecknoglobals // a read-only list of names
	attemptOutcomes = []string{"done", "partial", "blocked", "failed", "released", "expired", "cancelled"}                  //nolint:gochecknoglobals // a read-only list of names
	leaseStates     = []string{"live", "late", "expired", "stopped", "none"}                                                //nolint:gochecknoglobals // a read-only list of names
	openStates      = []string{string(domain.AttemptClaimed), string(domain.AttemptRunning), string(domain.AttemptWaiting)} //nolint:gochecknoglobals // a read-only list of names
)

func checkAttemptList(in AttemptList) error {
	var p []domain.FieldProblem
	for _, f := range []struct {
		field  string
		values []string
		of     []string
	}{{"state", in.States, attemptStates}, {"outcome", in.Outcomes, attemptOutcomes}, {"lease_state", in.LeaseStates, leaseStates}} {
		for _, v := range f.values {
			if !slices.Contains(f.of, v) {
				p = append(p, domain.FieldProblem{Field: f.field, Code: domain.FieldNotAllowed, Problem: "must be any of " + strings.Join(f.of, ", ")})
				break
			}
		}
	}
	if in.Order != "" && in.Order != AttemptOrderHeartbeat && in.Order != AttemptOrderClaimed {
		p = append(p, domain.FieldProblem{Field: "order", Code: domain.FieldNotAllowed, Problem: "must be " + AttemptOrderHeartbeat + " or " + AttemptOrderClaimed})
	}
	if len(p) == 0 {
		return nil
	}
	return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: filterNotValid, Fields: p}
}

// attemptQuery turns the filters' tasks and handles into ids; one that names nothing is not_found.
func (c *Core) attemptQuery(ctx context.Context, in AttemptList) (AttemptQuery, error) {
	q := AttemptQuery{Lanes: in.Lanes, States: in.States, Outcomes: in.Outcomes}
	for _, ref := range in.Tasks {
		t, err := c.task(ctx, ref)
		if err != nil {
			return q, err
		}
		q.Tasks = append(q.Tasks, t.ID)
	}
	for _, f := range []struct {
		handles []string
		into    *[]uuid.UUID
	}{{in.Holders, &q.Holders}, {in.ClaimedBy, &q.ClaimedBy}} {
		for _, h := range f.handles {
			a, err := c.actorByHandle(ctx, h, true)
			if err != nil {
				return q, err
			}
			*f.into = append(*f.into, a.ID)
		}
	}
	if len(in.LeaseStates) > 0 && len(in.States) == 0 && !slices.Contains(in.LeaseStates, string(domain.LeaseNone)) {
		q.States = openStates // only an open attempt has a lease
	}
	return q, nil
}

// attemptViews are the rows as the surfaces show them at the clock, the lease states asked for kept,
// in the order asked for, oldest first, the id breaking a tie.
func (c *Core) attemptViews(ctx context.Context, rows []domain.Attempt, in AttemptList) ([]AttemptView, error) {
	now := c.now()
	terms := map[string]leaseTerms{}
	var out []AttemptView
	for _, a := range rows {
		t, ok := terms[a.TaskLane]
		if !ok {
			var err error
			if t, err = c.leaseTerms(ctx, a.TaskLane); err != nil {
				return nil, err
			}
			terms[a.TaskLane] = t
		}
		v := c.attemptView(ctx, a, now, t)
		if len(in.LeaseStates) == 0 || slices.Contains(in.LeaseStates, string(v.LeaseState)) {
			out = append(out, v)
		}
	}
	at := func(v AttemptView) time.Time {
		if in.Order != AttemptOrderClaimed && v.Attempt.LastHeartbeatAt != nil {
			return *v.Attempt.LastHeartbeatAt
		}
		return v.Attempt.ClaimedAt
	}
	slices.SortStableFunc(out, func(a, b AttemptView) int {
		if d := at(a).Compare(at(b)); d != 0 {
			return d
		}
		return strings.Compare(a.Attempt.ID.String(), b.Attempt.ID.String())
	})
	return out, nil
}

// pageAttempts drops what the cursor (the id of the last attempt of the page before) has passed.
func pageAttempts(views []AttemptView, cursor string) ([]AttemptView, error) {
	if cursor == "" {
		return views, nil
	}
	id, err := uuid.Parse(cursor)
	i := slices.IndexFunc(views, func(v AttemptView) bool { return v.Attempt.ID == id })
	if err != nil || i < 0 {
		return nil, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: pageNotValid, Fields: []domain.FieldProblem{{
			Field: fieldCursor, Code: domain.FieldMalformed, Problem: "must be the next_cursor of a page of this list",
		}}}
	}
	return views[i+1:], nil
}

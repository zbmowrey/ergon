package memory

import (
	"bytes"
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/flow"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// StatusMoves reads the status events of the live tasks q selects, by task id, oldest first.
func (s *Store) StatusMoves(_ context.Context, q ops.MoveQuery) ([]ops.TaskMoves, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	by := map[uuid.UUID]*ops.TaskMoves{}
	exited := map[uuid.UUID]bool{}
	for _, e := range s.rows.events {
		t, ok := s.moved(e, q)
		if !ok {
			continue
		}
		from := domain.StatusNew
		if e.FromStatus != nil {
			from = *e.FromStatus
			exited[t.ID] = exited[t.ID] || !e.OccurredAt.Before(q.ExitedSince)
		}
		if by[t.ID] == nil {
			by[t.ID] = &ops.TaskMoves{Task: t.ID, Parent: s.parent(t)}
		}
		by[t.ID].Moves = append(by[t.ID].Moves, flow.Move{At: e.OccurredAt, From: from, To: *e.ToStatus})
	}
	out := make([]ops.TaskMoves, 0, len(by))
	for id, m := range by {
		if q.ExitedSince.IsZero() || exited[id] {
			out = append(out, *m)
		}
	}
	slices.SortFunc(out, func(a, b ops.TaskMoves) int { return bytes.Compare(a.Task[:], b.Task[:]) })
	return out, nil
}

// moved is the live task a status event of e moved, when q selects it.
func (s *Store) moved(e domain.Event, q ops.MoveQuery) (domain.Task, bool) {
	if e.TaskID == nil || e.ToStatus == nil {
		return domain.Task{}, false
	}
	t, ok := s.rows.tasks[*e.TaskID]
	return t, ok && t.DeletedAt == nil && (q.Tasks == nil || slices.Contains(q.Tasks, t.ID))
}

// parent is a group or a task with a live child (DV-10).
func (s *Store) parent(t domain.Task) bool {
	if t.Type == domain.TypeGroup {
		return true
	}
	for _, c := range s.rows.tasks {
		if c.ParentID != nil && *c.ParentID == t.ID && c.DeletedAt == nil {
			return true
		}
	}
	return false
}

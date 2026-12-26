package memory

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// NextTaskNumber takes the next number. A rolled-back unit does not give its number back.
func (s *Store) NextTaskNumber(context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.number++
	return s.number, nil
}

// LastOrdinal is the greatest ordinal of the band, "" when it is empty.
func (s *Store) LastOrdinal(_ context.Context, p domain.Priority) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	last := ""
	for _, t := range s.rows.tasks {
		if t.Priority == p && t.Ordinal > last {
			last = t.Ordinal
		}
	}
	return last, nil
}

// OrdinalNext is the neighbour of of in band p, but for task except; "" when there is none.
func (s *Store) OrdinalNext(_ context.Context, p domain.Priority, of string, above bool, except uuid.UUID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := ""
	for _, t := range s.rows.tasks {
		o := t.Ordinal
		switch {
		case t.Priority != p || t.ID == except:
		case above && o > of && (next == "" || o < next):
			next = o
		case !above && (of == "" || o < of) && o > next:
			next = o
		}
	}
	return next, nil
}

// LockOrder does nothing: units of this store run one at a time.
func (s *Store) LockOrder(context.Context) error { return nil }

// InsertTask stores a copy of t. Like the database it refuses a second id, number or
// external_ref, and a parent that does not exist; the key is not kept.
func (s *Store) InsertTask(_ context.Context, t domain.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, other := range s.rows.tasks {
		switch {
		case other.ID == t.ID, other.Number == t.Number,
			t.ExternalRef != nil && other.ExternalRef != nil && *other.ExternalRef == *t.ExternalRef:
			return fmt.Errorf("%w: task %s", ErrDuplicate, t.ID)
		}
	}
	if t.ParentID != nil {
		if _, ok := s.rows.tasks[*t.ParentID]; !ok {
			return fmt.Errorf("memory: task %s names no parent %s", t.ID, *t.ParentID)
		}
	}
	t.Key = ""
	s.rows.tasks[t.ID] = cloneTask(t)
	return nil
}

// Task returns a copy of the task, or ops.ErrNotFound.
func (s *Store) Task(_ context.Context, id uuid.UUID) (domain.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.rows.tasks[id]
	if !ok {
		return domain.Task{}, ops.ErrNotFound
	}
	return cloneTask(t), nil
}

// TaskForUpdate is Task: units of this store run one at a time, so the row needs no lock.
func (s *Store) TaskForUpdate(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	return s.Task(ctx, id)
}

// LockTaskKey does nothing, for the same reason.
func (s *Store) LockTaskKey(context.Context, uuid.UUID) error { return nil }

// ParentTask is Task, for the same reason.
func (s *Store) ParentTask(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	return s.Task(ctx, id)
}

// UpdateTask writes a copy of t over the stored task with its id. Like the database it refuses
// an external_ref another task holds; the key is not kept.
func (s *Store) UpdateTask(_ context.Context, t domain.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rows.tasks[t.ID]; !ok {
		return ops.ErrNotFound
	}
	for _, other := range s.rows.tasks {
		if other.ID != t.ID && t.ExternalRef != nil && other.ExternalRef != nil && *other.ExternalRef == *t.ExternalRef {
			return fmt.Errorf("%w: task %s", ErrDuplicate, t.ID)
		}
	}
	t.Key = ""
	s.rows.tasks[t.ID] = cloneTask(t)
	return nil
}

// CountTasks counts the tasks not deleted.
func (s *Store) CountTasks(context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, t := range s.rows.tasks {
		if t.DeletedAt == nil {
			n++
		}
	}
	return n, nil
}

// CountTasksByStatus counts the tasks not deleted in each status; a status with none is absent.
func (s *Store) CountTasksByStatus(context.Context) (map[domain.Status]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[domain.Status]int{}
	for _, t := range s.rows.tasks {
		if t.DeletedAt == nil {
			out[t.Status]++
		}
	}
	return out, nil
}

// besideMatching are copies of the tasks that pass f's filters on their open attempt and questions
// (domain.TaskFilter.RelationsMatch). The caller holds the lock.
func (s *Store) besideMatching(f domain.TaskFilter) []domain.Task {
	holder, asked := map[uuid.UUID]string{}, map[uuid.UUID]bool{}
	for _, a := range s.rows.attempts {
		if a.Open() {
			holder[a.TaskID] = s.rows.actors[a.Holder].Handle
		}
	}
	for _, q := range s.rows.questions {
		if q.State == domain.QuestionOpen {
			asked[q.TaskID] = true
		}
	}
	tasks := make([]domain.Task, 0, len(s.rows.tasks))
	for _, t := range s.rows.tasks {
		if f.RelationsMatch(t.Status, holder[t.ID], asked[t.ID]) {
			tasks = append(tasks, cloneTask(t))
		}
	}
	return tasks
}

// ListTasks runs the domain's rule over copies of the tasks (domain.ListTasks).
func (s *Store) ListTasks(_ context.Context, q ops.TaskListQuery) ([]domain.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return domain.ListTasks(s.besideMatching(q.Query.Filter), q.Query, q.After, q.Limit), nil
}

// SearchTasks runs the domain's rule over copies of the tasks and their comments
// (domain.SearchTasks).
func (s *Store) SearchTasks(_ context.Context, q ops.TaskSearchQuery) ([]domain.SearchHit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tasks := s.besideMatching(q.Filter)
	comments := map[[16]byte][]string{}
	for _, c := range s.rows.comments {
		comments[c.TaskID] = append(comments[c.TaskID], c.Body)
	}
	return domain.SearchTasks(tasks, comments, q.Phrase, q.Filter, q.Limit), nil
}

// TaskIDByNumber finds a task by its number.
func (s *Store) TaskIDByNumber(_ context.Context, n int64) (uuid.UUID, error) {
	return s.findTask(func(t domain.Task) bool { return t.Number == n })
}

// TaskIDByExternalRef finds a task by its external_ref.
func (s *Store) TaskIDByExternalRef(_ context.Context, ref string) (uuid.UUID, error) {
	return s.findTask(func(t domain.Task) bool { return t.ExternalRef != nil && *t.ExternalRef == ref })
}

// NearestTaskNumbers returns the numbers of the live tasks nearest to n, nearest first (a tie:
// the lower number first), as the database orders them.
func (s *Store) NearestTaskNumbers(_ context.Context, n int64, limit int) ([]int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []int64{}
	for _, t := range s.rows.tasks {
		if t.DeletedAt == nil {
			out = append(out, t.Number)
		}
	}
	distance := func(m int64) int64 { return max(m-n, n-m) }
	slices.SortFunc(out, func(a, b int64) int { return cmp.Or(cmp.Compare(distance(a), distance(b)), cmp.Compare(a, b)) })
	return out[:min(len(out), limit, domain.PageMax)], nil
}

func (s *Store) findTask(match func(domain.Task) bool) (uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, t := range s.rows.tasks {
		if match(t) {
			return id, nil
		}
	}
	return uuid.Nil, ops.ErrNotFound
}

// AppendEvent numbers e with the next seq, keeps it, and sets last_event_seq on its task.
func (s *Store) AppendEvent(_ context.Context, e domain.Event) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.TaskID != nil {
		t, ok := s.rows.tasks[*e.TaskID]
		if !ok {
			return 0, fmt.Errorf("memory: event %s names no task %s", e.ID, *e.TaskID)
		}
		t.LastEventSeq = int64(len(s.rows.events)) + 1
		s.rows.tasks[t.ID] = t
	}
	e.Seq = int64(len(s.rows.events)) + 1
	s.rows.events = append(s.rows.events, cloneEvent(e))
	return e.Seq, nil
}

// Events returns copies of the events q selects, in seq order.
func (s *Store) Events(_ context.Context, q ops.EventQuery) ([]domain.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.Event
	for _, e := range s.rows.events {
		if len(out) == q.Limit {
			break
		}
		if e.Seq > q.After && e.Seq <= q.Through && matches(e, q) {
			out = append(out, cloneEvent(e))
		}
	}
	return out, nil
}

func matches(e domain.Event, q ops.EventQuery) bool {
	return (q.TaskID == nil || (e.TaskID != nil && *e.TaskID == *q.TaskID)) &&
		(q.Action == nil || e.Action == *q.Action) &&
		(q.Entity == nil || e.Entity == *q.Entity)
}

// HighWaterSeq is the seq of the last event kept.
func (s *Store) HighWaterSeq(context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return int64(len(s.rows.events)), nil
}

// TryLockIdempotencyKey always succeeds: units of this store run one at a time, so no other
// unit can hold a key.
func (s *Store) TryLockIdempotencyKey(context.Context, uuid.UUID, string) (bool, error) {
	return true, nil
}

// IdempotencyRecord returns the record of the actor's key, or ops.ErrNotFound.
func (s *Store) IdempotencyRecord(_ context.Context, actor uuid.UUID, key string) (ops.IdempotencyRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rows.keys[keyOf{actor, key}]
	if !ok {
		return ops.IdempotencyRecord{}, ops.ErrNotFound
	}
	r.Answer = bytes.Clone(r.Answer)
	return r, nil
}

// PutIdempotencyRecord keeps r in place of any record of the same actor and key.
func (s *Store) PutIdempotencyRecord(_ context.Context, r ops.IdempotencyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.Answer = bytes.Clone(r.Answer)
	r.CreatedAt = domain.StorageTime(r.CreatedAt)
	s.rows.keys[keyOf{r.Actor, r.Key}] = r
	return nil
}

// DeleteIdempotencyRecords deletes at most limit records created at or before through, oldest first.
func (s *Store) DeleteIdempotencyRecords(_ context.Context, through time.Time, limit int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var old []ops.IdempotencyRecord
	for _, r := range s.rows.keys {
		if !r.CreatedAt.After(through) {
			old = append(old, r)
		}
	}
	slices.SortFunc(old, func(a, b ops.IdempotencyRecord) int { return a.CreatedAt.Compare(b.CreatedAt) })
	old = old[:min(len(old), limit)]
	for _, r := range old {
		delete(s.rows.keys, keyOf{r.Actor, r.Key})
	}
	return len(old), nil
}

// Setting returns a setting's value, or ops.ErrNotFound when it was never set.
func (s *Store) Setting(_ context.Context, key string) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.rows.settings[key]
	if !ok {
		return nil, ops.ErrNotFound
	}
	return bytes.Clone(v.Value), nil
}

// Settings returns every setting that was set, by key.
func (s *Store) Settings(_ context.Context) ([]ops.StoredSetting, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ops.StoredSetting, 0, len(s.rows.settings))
	for _, key := range slices.Sorted(maps.Keys(s.rows.settings)) {
		v := s.rows.settings[key]
		v.Value = bytes.Clone(v.Value)
		out = append(out, v)
	}
	return out, nil
}

// PutSetting keeps a setting's value as of at.
func (s *Store) PutSetting(_ context.Context, key string, value json.RawMessage, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows.settings[key] = ops.StoredSetting{Key: key, Value: bytes.Clone(value), UpdatedAt: domain.StorageTime(at)}
	return nil
}

func cloneTask(t domain.Task) domain.Task {
	t.Tags = append([]string{}, t.Tags...)
	t.Custom = bytes.Clone(t.Custom)
	return t
}

func cloneEvent(e domain.Event) domain.Event {
	e.Changes = slices.Clone(e.Changes)
	for i, c := range e.Changes {
		e.Changes[i] = domain.Change{Field: c.Field, Before: bytes.Clone(c.Before), After: bytes.Clone(c.After)}
	}
	return e
}

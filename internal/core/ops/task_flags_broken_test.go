package ops_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// flagStore is the memory store with one read the flags make failing: Task only for the
// dependency dep, so the task itself still reads.
type flagStore struct {
	*memory.Store
	fail string
	dep  uuid.UUID
}

func (s *flagStore) on(name string) error {
	if s.fail == name {
		return errBroken
	}
	return nil
}

func (s *flagStore) Settings(ctx context.Context) ([]ops.StoredSetting, error) {
	return failOr(s.on("Settings"), func() ([]ops.StoredSetting, error) { return s.Store.Settings(ctx) })
}

func (s *flagStore) Setting(ctx context.Context, key string) (json.RawMessage, error) {
	return failOr(s.on("Setting"), func() (json.RawMessage, error) { return s.Store.Setting(ctx, key) })
}

func (s *flagStore) ListAttempts(ctx context.Context, q ops.AttemptQuery) ([]domain.Attempt, error) {
	return failOr(s.on("ListAttempts"), func() ([]domain.Attempt, error) { return s.Store.ListAttempts(ctx, q) })
}

func (s *flagStore) DependsOnOf(ctx context.Context, tasks []uuid.UUID) ([]domain.Link, error) {
	return failOr(s.on("DependsOnOf"), func() ([]domain.Link, error) { return s.Store.DependsOnOf(ctx, tasks) })
}

func (s *flagStore) ListTasks(ctx context.Context, q ops.TaskListQuery) ([]domain.Task, error) {
	return failOr(s.on("ListTasks"), func() ([]domain.Task, error) { return s.Store.ListTasks(ctx, q) })
}

func (s *flagStore) LastComments(ctx context.Context, task uuid.UUID, n int) ([]domain.Comment, error) {
	return failOr(s.on("LastComments"), func() ([]domain.Comment, error) { return s.Store.LastComments(ctx, task, n) })
}

func (s *flagStore) ListQuestions(ctx context.Context, q ops.QuestionQuery) ([]domain.Question, error) {
	return failOr(s.on("ListQuestions"), func() ([]domain.Question, error) { return s.Store.ListQuestions(ctx, q) })
}

func (s *flagStore) Task(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	if id == s.dep {
		return failOr(s.on("Task"), func() (domain.Task, error) { return s.Store.Task(ctx, id) })
	}
	return s.Store.Task(ctx, id)
}

func failOr[T any](err error, read func() (T, error)) (T, error) {
	if err != nil {
		var zero T
		return zero, err
	}
	return read()
}

// W6-01: whatever store read a task's flags make fails, task.get, task.list, task.search and
// task.bundle answer that error, not a refusal (PL-5).
func TestAStoreFailureOnAFlagReadIsTheStoresError(t *testing.T) {
	for _, method := range []string{"Settings", "Setting", "ListAttempts", "DependsOnOf", "Task", "ListTasks", "LastComments", "ListQuestions"} {
		t.Run(method, func(t *testing.T) {
			var s *flagStore
			h := harness.NewCore(t, func(p *ops.Ports) {
				st, _ := p.Tasks.(*memory.Store)
				s = &flagStore{Store: st}
				p.Tasks, p.Attempts, p.Links, p.Settings, p.Comments, p.Questions = s, s, s, s, s, s
			})
			ctx := context.Background()
			a, aerr := h.CreateTask(ctx, ownerOnUI, ops.TaskInput{Fields: domain.Input{"title": "alpha"}})
			b, berr := h.CreateTask(ctx, ownerOnUI, ops.TaskInput{Fields: domain.Input{"title": "beta"}})
			_, lerr := h.AddLink(ctx, ownerOnUI, ops.LinkAdd{Link: domain.LinkInput{From: a.Key, To: b.Key, Kind: "depends_on"}})
			if err := errors.Join(aerr, berr, lerr); err != nil {
				t.Fatal(err)
			}
			s.fail, s.dep = method, b.ID
			failed := false
			for _, read := range []func() error{
				func() error { _, err := h.GetTaskWith(ctx, ownerOnUI, a.Key, nil); return err },
				func() error { _, err := h.SummarizeTask(ctx, ownerOnUI, a.Key); return err },
				func() error { _, err := h.ListTasks(ctx, ownerOnUI, ops.TaskList{}); return err },
				func() error {
					_, err := h.ListTasks(ctx, ownerOnUI, ops.TaskList{Attention: []domain.Attention{domain.AttentionStuck}})
					return err
				},
				func() error { _, err := h.SearchTasks(ctx, ownerOnUI, ops.TaskSearch{Phrase: "alpha"}); return err },
				func() error { _, err := h.ReadBundle(ctx, ownerOnUI, ops.TaskBundle{Task: a.Key}); return err },
				func() error { _, err := h.SummarizeFlow(ctx, ownerOnUI, ops.FlowQuery{}); return err },
			} {
				switch err := read(); {
				case errors.Is(err, errBroken):
					failed = true
				case err != nil && !isRefusal(err):
					t.Errorf("an error that is not the store's: %v", err)
				}
			}
			if !failed {
				t.Errorf("no read reached %s", method)
			}
		})
	}
}

// W6-01c: the attention filter reads the store page by page until its page is full, so a match
// past the first PageMax tasks is found.
func TestTheAttentionFilterReadsPastOneStorePage(t *testing.T) {
	h, ctx := harness.NewCore(t), context.Background()
	for range ops.PageMax {
		if _, err := h.CreateTask(ctx, ownerOnUI, ops.TaskInput{Fields: domain.Input{"title": "old"}}); err != nil {
			t.Fatal(err)
		}
	}
	h.Clock.Advance(3 * 24 * time.Hour) // every inbox task is slow (2 d)
	fresh, err := h.CreateTask(ctx, ownerOnUI, ops.TaskInput{Fields: domain.Input{"title": "new"}})
	if err != nil {
		t.Fatal(err)
	}
	page, err := h.ListTasks(ctx, ownerOnUI, ops.TaskList{Attention: []domain.Attention{domain.AttentionNone}, Limit: 1})
	if err != nil || len(page.Tasks) != 1 || page.Tasks[0].ID != fresh.ID || page.More {
		t.Fatalf("attention none: %+v (error %v); want only the fresh task", page.Tasks, err)
	}
	slow, err := h.ListTasks(ctx, ownerOnUI, ops.TaskList{Attention: []domain.Attention{domain.AttentionSlow}, Limit: 3})
	if err != nil || len(slow.Tasks) != 3 || !slow.More || slow.Flags[0].Attention != domain.AttentionSlow {
		t.Fatalf("attention slow, 3: %d tasks, more %v (error %v); want 3 and more", len(slow.Tasks), slow.More, err)
	}
	summaryPastOnePage(t, h)
}

// summaryPastOnePage: flow.summary counts every open task, past the first store page (W6-04).
func summaryPastOnePage(t *testing.T, h harness.Core) {
	t.Helper()
	sum, err := h.SummarizeFlow(context.Background(), ownerOnUI, ops.FlowQuery{})
	if err != nil || sum.ByStatus[domain.StatusInbox] != ops.PageMax+1 || sum.Slow != ops.PageMax || len(sum.Attention) != ops.FlowAttentionMax {
		t.Fatalf("flow.summary past one page: %v, slow %d, %d rows (error %v)", sum.ByStatus, sum.Slow, len(sum.Attention), err)
	}
}

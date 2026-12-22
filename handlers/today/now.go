package today

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// NextRows is how many tasks the queue's section lists.
const NextRows = 10

// now reads how things stand: each list on its own, so one that is refused leaves the others.
func (rd reader) now(ctx context.Context, out *Page) error {
	active, aerr := SectionOf(rd.active(ctx))
	held, asked, werr := rd.waiting(ctx)
	waiting, herr := SectionOf(held, werr)
	questions, qerr := SectionOf(asked, werr)
	next, nerr := SectionOf(rd.next(ctx))
	out.Active, out.Waiting, out.Asked, out.Next = &active, &waiting, &questions, &next
	return errors.Join(aerr, herr, qerr, nerr)
}

// active lists the open attempts, the oldest claim first, with the lease state the server reads at
// the clock: only a live lease says a worker is at work.
func (rd reader) active(ctx context.Context) (Section, error) {
	page, err := rd.core.ListAttempts(ctx, rd.caller, ops.AttemptList{
		States: []string{"claimed", "running", "waiting"}, Order: ops.AttemptOrderClaimed, Limit: ops.PageMax,
	})
	out := Section{Total: len(page.Attempts), More: page.More}
	for _, v := range page.Attempts {
		t, terr := rd.core.GetTask(ctx, rd.caller, v.Attempt.TaskID.String())
		if terr != nil {
			return out, terr
		}
		a, row := v.Attempt, taskRow(t)
		row["holder"], row["worker_label"], row["model"], row["state"] = v.Holder, a.WorkerLabel, a.Model, a.State
		row["lease_state"], row["claimed_at"], row["last_heartbeat_at"] = v.LeaseState, a.ClaimedAt, a.LastHeartbeatAt
		row["number"], row["progress_note"] = a.Number, Short(a.ProgressNote)
		out.Items = append(out.Items, row)
	}
	return out, err
}

// waiting lists the tasks that do not move, because they need the owner, are in review or are
// blocked, the longest wait first, each with its open questions; and apart from them the tasks
// that have an open question but wait for nothing, a closed one among them (Q-8).
func (rd reader) waiting(ctx context.Context) (held, asked Section, err error) {
	page, err := rd.core.ListQuestions(ctx, rd.caller, ops.QuestionList{Limit: ops.PageMax})
	if err != nil {
		return held, asked, err
	}
	open := map[string][]string{} // question keys by task id
	since := map[string]time.Time{}
	var order []string
	for _, v := range page.Questions {
		id := v.Question.TaskID.String()
		if _, ok := open[id]; !ok {
			since[id], order = v.Question.CreatedAt, append(order, id)
		}
		open[id] = append(open[id], v.Question.Key)
	}
	in := ops.TaskList{Limit: ops.PageMax, Query: domain.TaskQuery{
		Filter: domain.TaskFilter{Statuses: []domain.Status{domain.StatusNeedsOwner, domain.StatusBlocked, domain.StatusInReview}},
		Sort:   domain.TaskSort{Key: domain.SortStatusChangedAt},
	}}
	if err = rd.eachTask(ctx, in, func(t domain.Task) bool {
		id := t.ID.String()
		held.add(waitRow(t, open[id], t.StatusChangedAt))
		delete(open, id)
		return true
	}); err != nil {
		return held, asked, err
	}
	asked.More = page.More
	for _, id := range order {
		keys, left := open[id]
		if !left {
			continue
		}
		t, err := rd.core.GetTask(ctx, rd.caller, id)
		if err != nil {
			return held, asked, err
		}
		if t.DeletedAt == nil { // task.get still reads a deleted task (DL-2)
			asked.add(waitRow(t, keys, since[id]))
		}
	}
	return held, asked, nil
}

// add counts a row, and lists it while there is room.
func (s *Section) add(row map[string]any) {
	s.Total++
	if len(s.Items) < ListRows {
		s.Items = append(s.Items, row)
	}
}

func waitRow(t domain.Task, questions []string, since time.Time) map[string]any {
	row := taskRow(t)
	row["reason"], row["note"], row["blocked_on"] = t.StatusReason, Short(t.StatusNote), Short(t.BlockedOn)
	row["questions"], row["since"] = append([]string{}, questions...), since
	return row
}

// next lists the tasks a claim would take first: queue.peek's answer for every lane, in the one
// order (02#13.5).
func (rd reader) next(ctx context.Context) (Section, error) {
	lanes, err := rd.core.PeekQueue(ctx, rd.caller, ops.QueuePeek{Limit: NextRows})
	tasks, more := Merge(lanes, NextRows)
	out := Section{Total: len(tasks), More: more}
	for _, t := range tasks {
		row := taskRow(t)
		row["ready_at"] = t.ReadyAt
		out.Items = append(out.Items, row)
	}
	return out, err
}

// Merge is the first n eligible tasks over the lanes in the one order, each once (a task of lane any
// is in every lane's answer), and whether more are eligible.
func Merge(lanes []ops.LanePeek, n int) ([]domain.Task, bool) {
	var out []domain.Task
	seen := map[string]bool{} // by task id
	more := false
	for _, l := range lanes {
		more = more || l.EligibleCount > len(l.Next)
		for _, t := range l.Next {
			if id := t.ID.String(); !seen[id] {
				seen[id] = true
				out = append(out, t)
			}
		}
	}
	order := domain.TaskSort{Key: domain.SortOrder}
	slices.SortFunc(out, func(a, b domain.Task) int { return order.Compare(order.PositionOf(a), order.PositionOf(b)) })
	return out[:min(len(out), n)], more || len(out) > n
}

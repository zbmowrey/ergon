// Package flow computes the flow numbers of docs/07-dashboard-views.md section 10 from tasks and
// their status events (rule E-6): pure functions with no store and no clock (W6-02). Nothing is
// stored or typed in; the operation flow.summary (W6-04) reads them.
package flow

import (
	"slices"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Move is one status event of a task: when, and the status it left and entered. A new task
// moves from domain.StatusNew.
type Move struct {
	At       time.Time
	From, To domain.Status
}

// Task is what the flow numbers read of one task: its fields now and its moves, oldest first.
// Parent marks a task of type group or with children, which no flow number counts (DV-10).
type Task struct {
	Key            string
	Status         domain.Status
	CreatedAt      time.Time
	FirstReadyAt   *time.Time
	FirstClaimedAt *time.Time
	FirstStartedAt *time.Time
	Parent         bool
	Moves          []Move
}

// Period is Days whole days from the day First falls on, counted in Location (instance.time_zone,
// DV-11).
type Period struct {
	First    time.Time
	Days     int
	Location *time.Location
}

// day is the midnight that starts day i of the period.
func (p Period) day(i int) time.Time {
	y, m, d := p.First.In(p.Location).Date()
	return time.Date(y, m, d+i, 0, 0, 0, 0, p.Location)
}

// Stat is one number's median and 85th percentile by the nearest-rank method, over N values from
// the tasks Keys (O-20 criterion 3). TooFew is set, and no value given, under flow.min_samples
// (O-20 criterion 4).
type Stat struct {
	N           int
	Median, P85 time.Duration
	TooFew      bool
	Keys        []string
}

// Day is one day of the period: the tasks done on it and those in claimed or in_progress at its
// end (WIP per day).
type Day struct {
	Start time.Time
	Done  []string
	WIP   []string
}

// Summary is the flow numbers of one period over leaf tasks.
type Summary struct {
	Days                 []Day
	Done                 []string
	Dropped              []string
	ClosedWithoutAttempt []string
	Lead, Cycle, Wait    Stat
	TimeInStatus         map[domain.Status]Stat
	WIPNow               map[domain.Status]int
	WIPKeys              map[domain.Status][]string // the tasks WIPNow counts, by status (W6-08)
	ActiveWIP            int
}

// Stay is the time a task spent in one status: from a move into it to the next move out of it.
type Stay struct {
	Status   domain.Status
	From, To time.Time
}

// Stays lists the task's completed stays, oldest first.
func Stays(t Task) []Stay {
	var out []Stay
	for i := 1; i < len(t.Moves); i++ {
		prev, next := t.Moves[i-1], t.Moves[i]
		if next.From == prev.To {
			out = append(out, Stay{Status: prev.To, From: prev.At, To: next.At})
		}
	}
	return out
}

// TimeIn is the task's time in status s up to now: the sum of its stays there, the open one too.
func TimeIn(t Task, s domain.Status, now time.Time) time.Duration {
	var sum time.Duration
	for _, st := range Stays(t) {
		if st.Status == s {
			sum += st.To.Sub(st.From)
		}
	}
	if n := len(t.Moves); n > 0 && t.Moves[n-1].To == s {
		sum += now.Sub(t.Moves[n-1].At)
	}
	return sum
}

// Summarize works the numbers of 07#10 for the period, now and flow.min_samples.
func Summarize(tasks []Task, p Period, now time.Time, minSamples int) Summary {
	start, end := p.day(0), p.day(p.Days)
	w := work{start: start, end: end, doneAt: map[string]time.Time{}, stays: map[domain.Status]*samples{}}
	w.s = Summary{TimeInStatus: map[domain.Status]Stat{}, WIPNow: map[domain.Status]int{}, WIPKeys: map[domain.Status][]string{}}
	var leaves []Task
	for _, t := range tasks {
		if !t.Parent {
			leaves = append(leaves, t)
			w.count(t)
		}
	}
	s := w.s
	s.ActiveWIP = s.WIPNow[domain.StatusClaimed] + s.WIPNow[domain.StatusInProgress]
	s.Lead, s.Cycle, s.Wait = w.lead.stat(minSamples), w.cycle.stat(minSamples), w.wait.stat(minSamples)
	for st, x := range w.stays {
		s.TimeInStatus[st] = x.stat(minSamples)
	}
	for i := range p.Days {
		s.Days = append(s.Days, day(leaves, w.doneAt, p.day(i), p.day(i+1), now))
	}
	return s
}

// work gathers one period's numbers task by task.
type work struct {
	start, end        time.Time
	s                 Summary
	lead, cycle, wait samples
	stays             map[domain.Status]*samples
	doneAt            map[string]time.Time
}

func (w *work) count(t Task) {
	if t.Status.Open() {
		w.s.WIPNow[t.Status]++
		w.s.WIPKeys[t.Status] = append(w.s.WIPKeys[t.Status], t.Key)
	}
	if at, ok := closedIn(t, domain.StatusDone, w.start, w.end); ok {
		w.s.Done, w.doneAt[t.Key] = append(w.s.Done, t.Key), at
		w.lead.add(t.Key, at.Sub(t.CreatedAt))
		if f := t.FirstStartedAt; f != nil && !f.After(at) {
			w.cycle.add(t.Key, at.Sub(*f))
		} else {
			w.s.ClosedWithoutAttempt = append(w.s.ClosedWithoutAttempt, t.Key)
		}
	}
	if _, ok := closedIn(t, domain.StatusDropped, w.start, w.end); ok {
		w.s.Dropped = append(w.s.Dropped, t.Key)
	}
	if c, r := t.FirstClaimedAt, t.FirstReadyAt; c != nil && r != nil && within(*c, w.start, w.end) {
		w.wait.add(t.Key, c.Sub(*r))
	}
	for _, st := range Stays(t) {
		if !within(st.To, w.start, w.end) {
			continue
		}
		if w.stays[st.Status] == nil {
			w.stays[st.Status] = &samples{}
		}
		w.stays[st.Status].add(t.Key, st.To.Sub(st.From))
	}
}

// day is one day's done tasks and its WIP at the day's end, or now for a day not over yet.
func day(leaves []Task, doneAt map[string]time.Time, from, to, now time.Time) Day {
	d := Day{Start: from}
	for _, t := range leaves {
		if at, ok := doneAt[t.Key]; ok && within(at, from, to) {
			d.Done = append(d.Done, t.Key)
		}
		if s := statusAt(t, earlier(to, now)); s == domain.StatusClaimed || s == domain.StatusInProgress {
			d.WIP = append(d.WIP, t.Key)
		}
	}
	return d
}

// closedIn is the task's last entry into s within [start, end), when it is still in s at end: a
// task done, reopened and done again in one period counts once (07#10, Done).
func closedIn(t Task, s domain.Status, start, end time.Time) (time.Time, bool) {
	var at time.Time
	ok := false
	if statusAt(t, end) != s {
		return at, ok
	}
	for _, m := range t.Moves {
		if m.To == s && within(m.At, start, end) {
			at, ok = m.At, true
		}
	}
	return at, ok
}

// statusAt is the task's status just before the instant at: a move at that instant is after it.
func statusAt(t Task, at time.Time) domain.Status {
	s := domain.StatusNew
	for _, m := range t.Moves {
		if !m.At.Before(at) {
			break
		}
		s = m.To
	}
	return s
}

func within(t, from, to time.Time) bool { return !t.Before(from) && t.Before(to) }

func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// samples gathers one number's values and the tasks they came from, each task once.
type samples struct {
	keys []string
	vals []time.Duration
}

func (x *samples) add(key string, d time.Duration) {
	if !slices.Contains(x.keys, key) {
		x.keys = append(x.keys, key)
	}
	x.vals = append(x.vals, d)
}

func (x *samples) stat(minSamples int) Stat {
	st := Stat{N: len(x.vals), Keys: x.keys, TooFew: len(x.vals) < max(minSamples, 1)}
	if !st.TooFew {
		v := slices.Sorted(slices.Values(x.vals))
		st.Median, st.P85 = rank(v, 50), rank(v, 85)
	}
	return st
}

// rank is the nearest-rank percentile p of sorted values: the value at rank ceil(p/100 * n).
func rank(sorted []time.Duration, p int) time.Duration {
	return sorted[(p*len(sorted)+99)/100-1]
}

package postgres_test

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// e24Writers is E2.4's writer count; each makes e24Changes() calls (W2-42a).
const e24Writers, e24Hot = 8, 4

// e24Changes is the calls each writer makes: ERGON_E24_CHANGES (`just property-long` sets 1000),
// else the scaled-down 25 that `just test` runs.
func e24Changes(t *testing.T) int {
	t.Helper()
	s := os.Getenv("ERGON_E24_CHANGES")
	if s == "" {
		return 25
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		t.Fatalf("ERGON_E24_CHANGES=%q is not a positive count", s)
	}
	return n
}

// e24Seed is a fresh seed for the run's generators.
func e24Seed() uint64 {
	var b [8]byte
	_, _ = cryptorand.Read(b[:]) // crypto/rand.Read never fails (it panics instead)
	return binary.LittleEndian.Uint64(b[:])
}

// TestE24WritersReplaysAndOrder is E2.4 (TS-4, W2-42): 8 writers on the store's own pool, at the
// same time, each making its calls: files a task, changes one of four shared tasks with the
// version it read, changes one with a version it knows is stale, or replays a key any writer
// already had answered. A reader follows event.list throughout. Every stale write is refused and
// none is lost, each replay answers as the first call did and writes no event, the reader never
// sees a seq go back or skip, and at the end the seqs are 1 to N with N the events written.
func TestE24WritersReplaysAndOrder(t *testing.T) {
	changes, seed := e24Changes(t), e24Seed()
	if s, err := strconv.ParseUint(os.Getenv("ERGON_E24_SEED"), 10, 64); err == nil {
		seed = s
	}
	t.Logf("E2.4: %d writers x %d calls, seed %d (ERGON_E24_SEED replays it)", e24Writers, changes, seed)
	r := &e24{t: t, core: newCore(t, scratchSchema(t)), accepted: map[string]map[int64]string{}}
	ctx := context.Background()
	for i := range e24Hot {
		task, err := r.core.CreateTask(ctx, r.caller(r.key(), nil), ops.TaskInput{Fields: domain.Input{"title": fmt.Sprintf("hot %d", i)}})
		if err != nil {
			t.Fatal(err)
		}
		r.hot = append(r.hot, task.Key)
		r.accepted[task.Key] = map[int64]string{}
	}
	r.events = e24Hot
	stop, readerDone := make(chan struct{}), make(chan error)
	go func() { readerDone <- follow(ctx, r.core, r.caller("", nil), stop) }()
	var wg sync.WaitGroup
	for w := range e24Writers {
		wg.Go(func() {
			rng := rand.New(rand.NewPCG(seed, uint64(w))) //nolint:gosec // G404: a seeded source makes the run repeatable
			for i := range changes {
				r.step(ctx, rng, w, i)
			}
		})
	}
	wg.Wait()
	close(stop)
	if err := <-readerDone; err != nil {
		t.Error(err)
	}
	r.check(ctx)
}

// e24 is the run's shared record: the shared tasks, per task the version each accepted change was
// based on with the title it sent, the calls already answered (for replays), and the counts.
type e24 struct {
	t        *testing.T
	core     *ops.Core
	hot      []string
	mu       sync.Mutex
	keys     int
	accepted map[string]map[int64]string
	answered []e24Call
	events   int // events the run should have written
	stale    int // stale writes refused
	replays  int
}

// e24Call is one call made with a key and its first answer, as JSON (value or refusal).
type e24Call struct {
	key    string
	create *ops.TaskInput
	update *ops.TaskUpdate
	answer string
}

func (r *e24) key() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.keys++
	return fmt.Sprintf("e24-%d", r.keys)
}

// caller is the owner over the API with the key (IK-1: every write sends one).
func (r *e24) caller(key string, replayed *bool) domain.Caller {
	return domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI, IdempotencyKey: key, Replayed: replayed}
}

// step is one call: 10% a new task, 10% a replay, 10% a stale version, the rest a change with the
// version just read.
func (r *e24) step(ctx context.Context, rng *rand.Rand, w, i int) {
	switch roll := rng.IntN(10); {
	case roll == 0:
		r.create(ctx, w, i)
	case roll == 1 && r.replay(ctx, rng):
	default:
		r.update(ctx, r.hot[rng.IntN(len(r.hot))], fmt.Sprintf("writer %d change %d", w, i), roll == 2)
	}
}

func (r *e24) create(ctx context.Context, w, i int) {
	in := ops.TaskInput{Fields: domain.Input{"title": fmt.Sprintf("writer %d task %d", w, i)}}
	key := r.key()
	task, err := r.core.CreateTask(ctx, r.caller(key, nil), in)
	if err != nil {
		r.t.Errorf("writer %d: create: %v", w, err)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events++
	r.answered = append(r.answered, e24Call{key: key, create: &in, answer: e24Answer(task, nil)})
}

// update reads the task and changes its title with the version read, or with one below it when
// stale (a version the task has moved past, so the write must be refused).
func (r *e24) update(ctx context.Context, key, title string, stale bool) {
	read, err := r.core.GetTask(ctx, r.caller("", nil), key)
	if err != nil {
		r.t.Error(err)
		return
	}
	v := read.Version
	if stale && v > 1 {
		v--
	}
	in := ops.TaskUpdate{Task: key, Fields: domain.Input{"title": title}, ExpectedVersion: &v}
	idem := r.key()
	out, err := r.core.UpdateTask(ctx, r.caller(idem, nil), in)
	r.mu.Lock()
	defer r.mu.Unlock()
	refusal, refused := domain.RefusalOf(err)
	switch {
	case refused && refusal.Code == domain.CodeVersionConflict && refusal.Version > v:
		r.stale++
	case err != nil:
		r.t.Errorf("%s at version %d: %v", key, v, err)
		return
	case v < read.Version:
		r.t.Errorf("%s: a write at stale version %d (read %d) was accepted", key, v, read.Version)
	case r.accepted[key][v] != "":
		r.t.Errorf("%s: two writes based on version %d were both accepted: one was lost", key, v)
	default:
		r.accepted[key][v] = title
		r.events++
	}
	r.answered = append(r.answered, e24Call{key: idem, update: &in, answer: e24Answer(out, err)})
}

// replay sends an answered call again with its key and holds the answer to the first one. It is
// false when no call has been answered yet. A replay that meets the same key in flight (another
// writer replaying it) waits and tries again (IK-5).
func (r *e24) replay(ctx context.Context, rng *rand.Rand) bool {
	r.mu.Lock()
	if len(r.answered) == 0 {
		r.mu.Unlock()
		return false
	}
	call := r.answered[rng.IntN(len(r.answered))]
	r.mu.Unlock()
	for {
		replayed := false
		var got string
		var err error
		if call.create != nil {
			var task domain.Task
			task, err = r.core.CreateTask(ctx, r.caller(call.key, &replayed), *call.create)
			got = e24Answer(task, err)
		} else {
			var out ops.TaskUpdated
			out, err = r.core.UpdateTask(ctx, r.caller(call.key, &replayed), *call.update)
			got = e24Answer(out, err)
		}
		if errors.Is(err, ops.ErrIdempotencyInFlight) {
			time.Sleep(time.Millisecond)
			continue
		}
		if !replayed || got != call.answer {
			r.t.Errorf("replay of %s (replayed %v): answered %s, first %s", call.key, replayed, got, call.answer)
		}
		r.mu.Lock()
		r.replays++
		r.mu.Unlock()
		return true
	}
}

// e24Answer is a call's answer as JSON: the value, or the refusal.
func e24Answer(v any, err error) string {
	if refusal, ok := domain.RefusalOf(err); ok {
		v = refusal
	} else if err != nil {
		return "error: " + err.Error()
	}
	b, jerr := json.Marshal(v)
	if jerr != nil {
		return "unmarshalable: " + jerr.Error()
	}
	return string(b)
}

// check holds the final state to the record: the events are 1 to N with N the changes accepted
// (none for a refusal or a replay), and each shared task's version and history are its accepted
// changes, in version order, each with the title it sent.
func (r *e24) check(ctx context.Context) {
	var all []domain.Event
	for {
		page, err := r.core.ListEvents(ctx, r.caller("", nil), ops.EventFilter{After: int64(len(all)), Limit: ops.PageMax})
		if err != nil {
			r.t.Fatal(err)
		}
		for _, e := range page.Events {
			if e.Seq != int64(len(all)+1) {
				r.t.Fatalf("after seq %d came %d", len(all), e.Seq)
			}
			all = append(all, e)
		}
		if !page.More {
			break
		}
	}
	if len(all) != r.events {
		r.t.Errorf("%d events at the end; the run accepted %d changes", len(all), r.events)
	}
	for _, key := range r.hot {
		r.checkTask(ctx, key)
	}
	r.t.Logf("E2.4: %d events, seq 1 to %d with no gap; %d stale writes refused; %d replays answered as the first call", len(all), len(all), r.stale, r.replays)
}

// lastSeq is the seq of the last event read, 0 before any.
func lastSeq(events []domain.Event) int64 {
	if len(events) == 0 {
		return 0
	}
	return events[len(events)-1].Seq
}

func (r *e24) checkTask(ctx context.Context, key string) {
	accepted := r.accepted[key]
	final, err := r.core.GetTask(ctx, r.caller("", nil), key)
	if err != nil || final.Version != int64(len(accepted))+1 {
		r.t.Errorf("%s: version %d after %d accepted changes (%v)", key, final.Version, len(accepted), err)
		return
	}
	var history []domain.Event
	for {
		page, err := r.core.TaskHistory(ctx, r.caller("", nil), key, ops.Page{After: lastSeq(history), Limit: ops.PageMax})
		if err != nil {
			r.t.Fatal(err)
		}
		history = append(history, page.Events...)
		if !page.More {
			break
		}
	}
	if len(history) != len(accepted)+1 {
		r.t.Errorf("%s: %d events for %d accepted changes and the create", key, len(history), len(accepted))
		return
	}
	for _, e := range history[1:] {
		want := accepted[*e.TaskVersion-1]
		if len(e.Changes) != 1 || string(e.Changes[0].After) != fmt.Sprintf("%q", want) {
			r.t.Errorf("%s: the event for version %d holds %v, want the title %q", key, *e.TaskVersion, e.Changes, want)
		}
	}
}

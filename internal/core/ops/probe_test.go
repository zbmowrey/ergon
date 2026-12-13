package ops_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TS-1 on the probe: the pipeline's order (01#6) over the memory store, the test clock,
// counting ids and the signal recorder.

var owner = domain.Caller{ActorID: harness.CountingID(1000), Surface: domain.SurfaceAPI, RequestID: "req-1"}

func input() domain.ProbeInput {
	seen := harness.Epoch.Add(-time.Hour)
	return domain.ProbeInput{
		Label: "first", Tags: []string{"a", "b"}, Payload: json.RawMessage(`{"k":[1,2]}`),
		Bytes: []byte{0, 255}, SeenAt: &seen,
	}
}

func refusal(t *testing.T, err error, code domain.Code) {
	t.Helper()
	r, ok := domain.RefusalOf(err)
	if !ok || r.Code != code {
		t.Fatalf("want refusal %s, got %v", code, err)
	}
}

func TestProbeWriteStoresTheRowAndSignalsItOnce(t *testing.T) {
	h := harness.NewCore(t)
	h.Clock.Advance(1500 * time.Nanosecond) // cut to the microsecond on the way in

	p, err := h.ProbeWrite(context.Background(), owner, input())
	if err != nil {
		t.Fatalf("ProbeWrite: %v", err)
	}
	if p.ID != harness.CountingID(1) {
		t.Errorf("id: got %s, want the first counting id", p.ID)
	}
	if want := harness.Epoch.Add(time.Microsecond); !p.CreatedAt.Equal(want) {
		t.Errorf("created_at: got %v, want %v", p.CreatedAt, want)
	}
	got, err := h.ProbeRead(context.Background(), owner, p.ID)
	if err != nil {
		t.Fatalf("ProbeRead: %v", err)
	}
	if !reflect.DeepEqual(got, p) {
		t.Errorf("read back %+v, wrote %+v", got, p)
	}
	want := [][]ops.Signal{{{Action: ops.SignalProbeWritten, TaskID: &p.ID}}}
	if b := h.Signals.Batches(); !reflect.DeepEqual(b, want) {
		t.Errorf("signals: got %v, want %v", b, want)
	}
}

func TestProbeWriteChecksTheCallerBeforeTheInput(t *testing.T) {
	h := harness.NewCore(t)
	_, err := h.ProbeWrite(context.Background(), domain.Caller{Surface: domain.SurfaceAPI}, domain.ProbeInput{})
	refusal(t, err, domain.CodeForbidden)
	nothingHappened(t, h)
}

func TestProbeWriteRefusesAnInvalidInputBeforeTheUnitOfWork(t *testing.T) {
	h := harness.NewCore(t)
	in := input()
	in.Label = strings.Repeat("x", domain.ProbeLabelMax+1)
	_, err := h.ProbeWrite(context.Background(), owner, in)
	refusal(t, err, domain.CodeValidationFailed)
	nothingHappened(t, h)
}

// nothingHappened: no signal, no row, and no id taken (the unit of work never began).
func nothingHappened(t *testing.T, h harness.Core) {
	t.Helper()
	if b := h.Signals.Batches(); len(b) != 0 {
		t.Errorf("signals sent for a refused call: %v", b)
	}
	if _, err := h.Store.Probe(context.Background(), harness.CountingID(1)); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("a refused call stored a row: %v", err)
	}
	if id := h.IDs.New(); id != harness.CountingID(1) {
		t.Errorf("a refused call took an id: next is %s", id)
	}
}

type failingProbes struct{ ops.ProbeStore }

var errDisk = errors.New("the store failed")

func (failingProbes) InsertProbe(context.Context, domain.Probe) error { return errDisk }

func TestProbeWriteSendsNoSignalWhenTheStoreFails(t *testing.T) {
	h := harness.NewCore(t, func(p *ops.Ports) { p.Probes = failingProbes{p.Probes} })
	_, err := h.ProbeWrite(context.Background(), owner, input())
	if !errors.Is(err, errDisk) {
		t.Fatalf("want the store's error, got %v", err)
	}
	if _, ok := domain.RefusalOf(err); ok {
		t.Fatal("a store failure became a refusal (PL-5: anything else is an internal error)")
	}
	if b := h.Signals.Batches(); len(b) != 0 {
		t.Errorf("signals sent for a failed write: %v", b)
	}
}

// retryOnce runs fn, rolls the run back as a deadlock would, then runs it again: what the
// bridge does after a deadlock (PL-3).
type retryOnce struct {
	inner ops.UnitOfWork
	runs  int
}

var errDeadlock = errors.New("deadlock detected")

func (u *retryOnce) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	err := u.inner.Do(ctx, func(ctx context.Context) error {
		u.runs++
		if err := fn(ctx); err != nil {
			return err
		}
		return errDeadlock
	})
	if !errors.Is(err, errDeadlock) {
		return err
	}
	return u.inner.Do(ctx, func(ctx context.Context) error { u.runs++; return fn(ctx) })
}

func TestProbeWriteSignalsOnceWhenTheUnitRunsTwice(t *testing.T) {
	unit := &retryOnce{}
	h := harness.NewCore(t, func(p *ops.Ports) { unit.inner = p.Unit; p.Unit = unit })
	p, err := h.ProbeWrite(context.Background(), owner, input())
	if err != nil {
		t.Fatalf("ProbeWrite: %v", err)
	}
	if unit.runs != 2 {
		t.Fatalf("the unit ran the operation %d times, want 2", unit.runs)
	}
	if p.ID != harness.CountingID(2) {
		t.Errorf("result: got %s, want the committed run's id (2)", p.ID)
	}
	if _, err := h.Store.Probe(context.Background(), harness.CountingID(1)); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("the rolled-back run's row survived: %v", err)
	}
	want := [][]ops.Signal{{{Action: ops.SignalProbeWritten, TaskID: &p.ID}}}
	if b := h.Signals.Batches(); !reflect.DeepEqual(b, want) {
		t.Errorf("signals: got %v, want one batch for the committed run %v", b, want)
	}
}

func TestProbeReadOfAMissingRowIsNotFound(t *testing.T) {
	h := harness.NewCore(t)
	_, err := h.ProbeRead(context.Background(), owner, uuid.Must(uuid.NewV7()))
	refusal(t, err, domain.CodeNotFound)
}

func TestProbeReadChecksTheCaller(t *testing.T) {
	h := harness.NewCore(t)
	_, err := h.ProbeRead(context.Background(), domain.Caller{}, harness.CountingID(1))
	refusal(t, err, domain.CodeForbidden)
}

func TestNewNamesEveryMissingPort(t *testing.T) {
	_, err := ops.New(ops.Ports{})
	if err == nil {
		t.Fatal("ops.New accepted no ports")
	}
	for _, port := range []string{"Clock", "IDs", "Unit", "Signals", "Tasks", "Events", "Idempotency", "Settings", "Probes", "ProbeFiles", "Blobs", "Media"} {
		if !strings.Contains(err.Error(), "port "+port+" ") {
			t.Errorf("error does not name port %s: %v", port, err)
		}
	}
}

func TestCatalogueListsTheProbeOnceEach(t *testing.T) {
	seen := map[string]ops.Kind{}
	for _, e := range ops.Catalogue() {
		if _, dup := seen[e.Name]; dup {
			t.Errorf("operation %s listed twice", e.Name)
		}
		seen[e.Name] = e.Kind
	}
	if seen[ops.OpProbeWrite] != ops.KindWrite || seen[ops.OpProbeRead] != ops.KindRead {
		t.Errorf("catalogue: %v", seen)
	}
}

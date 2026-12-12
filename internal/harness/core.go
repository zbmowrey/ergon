package harness

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// Clock is a clock the test moves (01#11). Lease, heartbeat and age tests never sleep.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

// NewClock returns a clock stopped at t.
func NewClock(t time.Time) *Clock { return &Clock{now: t} }

// Now returns the clock's time.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock forward by d.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// CountingIDs makes ids 1, 2, 3, ... in UUIDv7 form, so golden files are stable.
type CountingIDs struct {
	mu sync.Mutex
	n  uint64
}

// New returns the next id.
func (c *CountingIDs) New() uuid.UUID {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	return CountingID(c.n)
}

// CountingID is the id CountingIDs makes n-th.
func CountingID(n uint64) uuid.UUID {
	return uuid.MustParse(fmt.Sprintf("00000000-0000-7000-8000-%012x", n))
}

// Recorder is the signals port in tests: it keeps every batch it is given, in order.
type Recorder struct {
	mu      sync.Mutex
	batches [][]ops.Signal
}

// Committed records one batch.
func (r *Recorder) Committed(_ context.Context, signals []ops.Signal) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.batches = append(r.batches, append([]ops.Signal(nil), signals...))
}

// Batches returns a copy of what was recorded.
func (r *Recorder) Batches() [][]ops.Signal {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([][]ops.Signal, len(r.batches))
	copy(out, r.batches)
	return out
}

// Media is the media sniffer in tests (01#6 ports table): a table of a few first bytes.
type Media struct{}

// Detect names a PNG, a PDF or UTF-8 text by their first bytes; anything else is
// application/octet-stream.
func (Media) Detect(head []byte) string {
	switch {
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(head, []byte("%PDF-")):
		return "application/pdf"
	case len(head) > 0 && utf8.Valid(head):
		return "text/plain; charset=utf-8"
	}
	return "application/octet-stream"
}

// Epoch is where the test clock starts.
var Epoch = time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // the fixed test epoch; time.Time cannot be a const

// Core is a core over the memory store with a test clock, counting ids and a recorder: what
// TS-1 starts (01#11).
type Core struct {
	*ops.Core
	Clock   *Clock
	IDs     *CountingIDs
	Signals *Recorder
	Store   *memory.Store
}

// NewCore builds a Core. Each change func may replace ports before the core is built.
func NewCore(t testing.TB, change ...func(*ops.Ports)) Core {
	t.Helper()
	h := Core{Clock: NewClock(Epoch), IDs: &CountingIDs{}, Signals: &Recorder{}, Store: memory.New()}
	ports := ops.Ports{
		Clock: h.Clock, IDs: h.IDs, Unit: h.Store, Signals: h.Signals,
		Tasks: h.Store, Events: h.Store, Idempotency: h.Store, Settings: h.Store,
		Probes: h.Store, ProbeFiles: h.Store, Blobs: h.Store, Media: Media{},
	}
	for _, c := range change {
		c(&ports)
	}
	core, err := ops.New(ports)
	if err != nil {
		t.Fatalf("ops.New: %v", err)
	}
	h.Core = core
	return h
}

package harness

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// MediaTypes is the production media sniffer, the standard library's (01#4), for a test's core.
func MediaTypes() ops.MediaTypes { return ops.MediaTypeFunc(http.DetectContentType) }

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

// CountingSecrets makes the random bytes of secrets 1, 2, 3, ... so a test can know them.
type CountingSecrets struct {
	mu sync.Mutex
	n  byte
}

// Random returns the next value: 32 bytes, each the count.
func (c *CountingSecrets) Random() [32]byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	var r [32]byte
	for i := range r {
		r[i] = c.n
	}
	return r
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

// Epoch is where the test clock starts.
var Epoch = time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // the fixed test epoch; time.Time cannot be a const

// agents is how many test agents a Core's store holds.
const agents = 10

// Agent is the n-th of the test agents every Core's store holds besides the built-in actors: id
// CountingID(900+n), handle agent-n, with read, produce and consume (no admin, no relay). A test
// that needs admin calls as the owner (domain.OwnerActorID).
func Agent(n uint64) domain.Actor {
	return domain.Actor{
		ID: CountingID(900 + n), Handle: fmt.Sprintf("agent-%d", n), DisplayName: "Test agent", Kind: domain.ActorAgent,
		AgentKind: new("test"), Capabilities: []domain.Capability{domain.CapRead, domain.CapProduce, domain.CapConsume},
		CreatedAt: Epoch,
	}
}

// Core is a core over the memory store with a test clock, counting ids and a recorder: what
// TS-1 starts (01#11).
type Core struct {
	*ops.Core
	Clock   *Clock
	IDs     *CountingIDs
	Signals *Recorder
	Store   *memory.Store
	Secrets *CountingSecrets
}

// NewCore builds a Core. Each change func may replace ports before the core is built.
func NewCore(t testing.TB, change ...func(*ops.Ports)) Core {
	t.Helper()
	h := Core{Clock: NewClock(Epoch), IDs: &CountingIDs{}, Signals: &Recorder{}, Store: memory.New(), Secrets: &CountingSecrets{}}
	ports := ops.Ports{
		Clock: h.Clock, IDs: h.IDs, Unit: h.Store, Signals: h.Signals,
		Tasks: h.Store, Actors: h.Store, Lanes: h.Store, Tags: h.Store, Attachments: h.Store, Links: h.Store, Comments: h.Store, Attempts: h.Store, Questions: h.Store, Queue: h.Store, Events: h.Store, Idempotency: h.Store,
		Settings: h.Store, Credentials: h.Store, Views: h.Store, Runs: h.Store, Passkeys: h.Store, Secrets: h.Secrets, Blobs: h.Store, Media: MediaTypes(),
	}
	for n := range uint64(agents) {
		if err := h.Store.PutActor(context.Background(), Agent(n)); err != nil {
			t.Fatalf("harness: put agent %d: %v", n, err)
		}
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

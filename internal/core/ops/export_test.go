package ops

import (
	"context"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// NoChange runs, through the pipeline, a write whose body changes nothing and answers n: the
// shape every later operation's no-op takes (E-2), testable before such an operation exists.
func NoChange(ctx context.Context, c *Core, caller domain.Caller, n int) (int, error) {
	return write(ctx, c, caller, writeOp[int, int]{
		op: OpTaskCreate, in: n, validate: func(int) error { return nil },
		body: func(context.Context, int, time.Time) (int, []effect, error) { return n, nil, nil },
	})
}

// Record runs, through the pipeline, a write whose body files task (when it is not nil) and
// records e about it: the events-last step (4.5) before an operation of the catalogue uses it.
func Record(ctx context.Context, c *Core, caller domain.Caller, e domain.Event, task *domain.Task) (*domain.Task, error) {
	return write(ctx, c, caller, writeOp[domain.Event, *domain.Task]{
		op: OpTaskCreate, in: e, validate: func(domain.Event) error { return nil },
		body: func(ctx context.Context, e domain.Event, _ time.Time) (*domain.Task, []effect, error) {
			if task != nil {
				if err := c.ports.Tasks.InsertTask(ctx, *task); err != nil {
					return nil, nil, err
				}
			}
			return task, []effect{{event: &e, task: task}}, nil
		},
	})
}

// OpRelayTest is a write that lists relay and needs admin, as question.answer will: step 2's relay
// rules are tested on it before an operation of the catalogue lists relay (decision W2-14f).
const OpRelayTest = "test.relay"

// WithRelayOp puts OpRelayTest in the catalogue for the test. Not for a parallel test: the
// catalogue is the package's.
func WithRelayOp(t *testing.T) {
	t.Helper()
	n := len(catalogue)
	catalogue = append(catalogue[:n:n], Entry{Name: OpRelayTest, Kind: KindWrite, Needs: domain.CapAdmin, Relay: true})
	t.Cleanup(func() { catalogue = catalogue[:n] })
}

// Relay runs OpRelayTest: it records one event, about the owner, with the owner's words as its
// reason.
func Relay(ctx context.Context, c *Core, caller domain.Caller, words string) error {
	_, err := write(ctx, c, caller, writeOp[string, string]{
		op: OpRelayTest, in: words, validate: func(string) error { return nil },
		body: func(context.Context, string, time.Time) (string, []effect, error) {
			e := &domain.Event{Action: OpRelayTest, Entity: domain.EntityActor, EntityID: domain.OwnerActorID(), Reason: &words}
			return words, []effect{{event: e}}, nil
		},
	})
	return err
}

// Authorize is step 2 of the pipeline for op, as every operation runs it.
func Authorize(ctx context.Context, c *Core, caller domain.Caller, op string) error {
	return c.authorize(ctx, caller, op)
}

// ReceiveFile runs the first half of attachment.upload in one unit, before the operation is in the
// catalogue (W3-05): the bytes streamed into a blob with their checks, then the task locked. It
// answers the task and what was learned of the file. again runs it as a second run of the unit,
// after the body was read.
func ReceiveFile(ctx context.Context, c *Core, in AttachmentUpload, again bool) (domain.Task, domain.StoredFile, error) {
	var (
		t domain.Task
		f domain.StoredFile
	)
	err := c.ports.Unit.Do(ctx, func(ctx context.Context) error {
		var err error
		t, f, err = c.receiveFile(ctx, in, &onceReader{r: in.Body, read: again})
		return err
	})
	return t, f, err
}

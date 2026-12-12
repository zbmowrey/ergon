package ops

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// SignalProbeWritten is the action of the probe's one signal.
const SignalProbeWritten = "probe.written"

// ProbeWrite stores one probe row and, once it is committed, signals it.
func (c *Core) ProbeWrite(ctx context.Context, caller domain.Caller, in domain.ProbeInput) (domain.Probe, error) {
	return write(ctx, c, caller, writeOp[domain.ProbeInput, domain.Probe]{
		op: OpProbeWrite, in: in, validate: domain.ValidateProbe,
		keyless: true,
		body: func(ctx context.Context, in domain.ProbeInput, now time.Time) (domain.Probe, []effect, error) {
			p := domain.NewProbe(c.ports.IDs.New(), now, in)
			if err := c.ports.Probes.InsertProbe(ctx, p); err != nil {
				return domain.Probe{}, nil, err
			}
			return p, []effect{{probe: &Signal{Action: SignalProbeWritten, TaskID: &p.ID}}}, nil
		},
	})
}

// ProbeRead reads one probe row. A missing row is the refusal not_found.
func (c *Core) ProbeRead(ctx context.Context, caller domain.Caller, id uuid.UUID) (domain.Probe, error) {
	return read(ctx, c, caller, OpProbeRead, func(ctx context.Context) (domain.Probe, error) {
		p, err := c.ports.Probes.Probe(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return domain.Probe{}, &domain.RefusalError{Code: domain.CodeNotFound, Detail: "no probe " + id.String()}
		}
		return p, err
	})
}

// ProbeCount counts the probe rows. It stands in for the number of tasks on the live page and
// for the ticks' queries until phase 2 (docs/11-roadmap.md section 4.2).
func (c *Core) ProbeCount(ctx context.Context, caller domain.Caller) (int, error) {
	return read(ctx, c, caller, OpProbeCount, c.ports.Probes.CountProbes)
}

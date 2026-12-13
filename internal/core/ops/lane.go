package ops

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The set-up writes on lanes (02#6, 02#16.2): admin only, on REST and the dashboard (MCP-16).
const (
	OpLaneSave    = "lane.save"
	OpLaneArchive = "lane.archive"
)

// LaneSaveInput is what lane.save takes: the lane's writable fields, keyed by key, and the reason.
type LaneSaveInput struct {
	Lane   domain.LaneSave `json:"lane"`
	Reason *string         `json:"reason,omitempty"`
}

// LaneSaved is lane.save's answer: the lane as stored, and whether the call created it.
type LaneSaved struct {
	Lane    domain.Lane
	Created bool
}

// SaveLane creates the lane with the input's key, or changes its writable fields, under the lanes
// lock, so rule LN-3 is decided on lanes no other call is changing. No change writes no event.
func (c *Core) SaveLane(ctx context.Context, caller domain.Caller, in LaneSaveInput) (LaneSaved, error) {
	return write(ctx, c, caller, writeOp[LaneSaveInput, LaneSaved]{
		op: OpLaneSave, in: in,
		validate: func(in LaneSaveInput) error {
			return errors.Join(domain.CheckLaneSave(in.Lane), domain.CheckReason(in.Reason))
		},
		body: func(ctx context.Context, in LaneSaveInput, _ time.Time) (LaneSaved, []effect, error) {
			before, others, err := c.lockedLane(ctx, in.Lane.Key)
			if err != nil {
				return LaneSaved{}, nil, err
			}
			after, err := domain.SaveLane(before, in.Lane, others, c.ports.IDs.New())
			if err != nil {
				return LaneSaved{}, nil, err
			}
			changes := domain.LaneChanges(before, after)
			if len(changes) == 0 {
				return LaneSaved{Lane: after}, nil, nil
			}
			if err := c.ports.Lanes.PutLane(ctx, after); err != nil {
				return LaneSaved{}, nil, err
			}
			e := &domain.Event{Action: OpLaneSave, Entity: domain.EntityLane, EntityID: after.ID, Changes: changes, Reason: in.Reason}
			return LaneSaved{Lane: after, Created: before == nil}, []effect{{event: e}}, nil
		},
	})
}

// LaneArchiveInput is what lane.archive takes: the lane's key and the reason.
type LaneArchiveInput struct {
	Key    string  `json:"key"`
	Reason *string `json:"reason,omitempty"`
}

// ArchiveLane sets the lane's archived_at: it takes no new task (S-32 criterion 2; claims come
// with phase 4) and its tasks stay readable. Archiving it again changes nothing.
func (c *Core) ArchiveLane(ctx context.Context, caller domain.Caller, in LaneArchiveInput) (domain.Lane, error) {
	return write(ctx, c, caller, writeOp[LaneArchiveInput, domain.Lane]{
		op: OpLaneArchive, in: in,
		validate: func(in LaneArchiveInput) error { return domain.CheckReason(in.Reason) },
		body: func(ctx context.Context, in LaneArchiveInput, now time.Time) (domain.Lane, []effect, error) {
			before, _, err := c.lockedLane(ctx, in.Key)
			switch {
			case err != nil:
				return domain.Lane{}, nil, err
			case before == nil:
				return domain.Lane{}, nil, &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityLane, Detail: fmt.Sprintf("no lane %q", in.Key)}
			}
			after, changed, err := domain.ArchiveLane(*before, now)
			if err != nil || !changed {
				return after, nil, err
			}
			if err := c.ports.Lanes.PutLane(ctx, after); err != nil {
				return domain.Lane{}, nil, err
			}
			e := &domain.Event{
				Action: OpLaneArchive, Entity: domain.EntityLane, EntityID: after.ID,
				Changes: domain.LaneChanges(before, after), Reason: in.Reason,
			}
			return after, []effect{{event: e}}, nil
		},
	})
}

// lockedLane takes the lanes lock and reads the lane with key (nil when there is none) and every
// other lane by key.
func (c *Core) lockedLane(ctx context.Context, key string) (*domain.Lane, map[string]domain.Lane, error) {
	if err := c.ports.Lanes.LockLanes(ctx); err != nil {
		return nil, nil, err
	}
	lanes, err := c.ports.Lanes.Lanes(ctx)
	if err != nil {
		return nil, nil, err
	}
	var found *domain.Lane
	others := map[string]domain.Lane{}
	for _, l := range lanes {
		if l.Key == key {
			found = &l
			continue
		}
		others[l.Key] = l
	}
	return found, others, nil
}

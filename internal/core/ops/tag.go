package ops

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpTagUpdate describes a tag (02#16.2): produce, on REST and the dashboard (MCP-16).
const OpTagUpdate = "tag.update"

// TagUpdateInput is what tag.update takes: the tag's name, its description and color (each set
// when present, cleared when null) and the reason.
type TagUpdateInput struct {
	Name   string          `json:"name"`
	Patch  domain.TagPatch `json:"patch"`
	Reason *string         `json:"reason,omitempty"`
}

// UpdateTag sets a used tag's description and color. A tag no task has used is not_found: a tag
// is created by its first use (02#6). No change writes no event.
func (c *Core) UpdateTag(ctx context.Context, caller domain.Caller, in TagUpdateInput) (domain.Tag, error) {
	return write(ctx, c, caller, writeOp[TagUpdateInput, domain.Tag]{
		op: OpTagUpdate, in: in,
		validate: func(in TagUpdateInput) error {
			return errors.Join(domain.CheckTagPatch(in.Patch), domain.CheckReason(in.Reason))
		},
		body: func(ctx context.Context, in TagUpdateInput, _ time.Time) (domain.Tag, []effect, error) {
			before, err := c.ports.Tags.Tag(ctx, domain.TagName(in.Name))
			if errors.Is(err, ErrNotFound) {
				return domain.Tag{}, nil, &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityTag, Detail: fmt.Sprintf("no task uses the tag %q", in.Name)}
			}
			if err != nil {
				return domain.Tag{}, nil, err
			}
			after := domain.UpdateTag(before, in.Patch)
			changes := domain.TagChanges(before, after)
			if len(changes) == 0 {
				return after, nil, nil
			}
			if err := c.ports.Tags.PutTag(ctx, after); err != nil {
				return domain.Tag{}, nil, err
			}
			e := &domain.Event{Action: OpTagUpdate, Entity: domain.EntityTag, EntityID: after.ID, Changes: changes, Reason: in.Reason}
			return after, []effect{{event: e}}, nil
		},
	})
}

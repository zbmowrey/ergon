package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var _ ops.TagStore = (*Store)(nil)

// Tag reads one tag by name, or returns ops.ErrNotFound.
func (s *Store) Tag(ctx context.Context, name string) (domain.Tag, error) {
	r, err := s.q(ctx).GetTag(ctx, name)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Tag{}, ops.ErrNotFound
	}
	if err != nil {
		return domain.Tag{}, err
	}
	return tagOf(r), nil
}

// Tags reads a page of tags by name, each with the number of tasks that hold it.
func (s *Store) Tags(ctx context.Context, q ops.TagQuery) ([]ops.TagUse, error) {
	rows, err := s.q(ctx).ListTags(ctx, sqlcdb.ListTagsParams{After: q.After, MaxRows: int32(min(q.Limit, 1<<20))}) // #nosec G115 -- bounded above
	if err != nil {
		return nil, err
	}
	out := make([]ops.TagUse, 0, len(rows))
	for _, r := range rows {
		out = append(out, ops.TagUse{Tag: tagOf(r.Tag), Uses: int(r.Uses)})
	}
	return out, nil
}

// PutTag writes the description and color of the stored tag with t's id, or a new tag.
func (s *Store) PutTag(ctx context.Context, t domain.Tag) error {
	return s.q(ctx).PutTag(ctx, sqlcdb.PutTagParams{
		ID: t.ID, Name: t.Name, Description: nstr(t.Description), Color: nstr(t.Color), CreatedAt: t.CreatedAt,
	})
}

// AddTags writes each tag whose name is not there yet.
func (s *Store) AddTags(ctx context.Context, tags []domain.Tag) error {
	q := s.q(ctx)
	for _, t := range tags {
		if err := q.AddTag(ctx, sqlcdb.AddTagParams{ID: t.ID, Name: t.Name, CreatedAt: t.CreatedAt}); err != nil {
			return err
		}
	}
	return nil
}

func tagOf(r sqlcdb.Tag) domain.Tag {
	return domain.Tag{
		ID: r.ID, Name: r.Name, Description: pstr[string](r.Description), Color: pstr[string](r.Color),
		CreatedAt: r.CreatedAt.UTC(),
	}
}

package ops_test

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's tags (TS-2, W2-13): a tag exists once a filed task used it; the model keeps its
// description and color, and counts its use from the tasks it filed.

func (m *model) tagList(rt *rapid.T) {
	c := caller(rt)
	q := ops.TagPageQuery{After: rapid.SampledFrom([]string{"", "bug", "c"}).Draw(rt, "after"), Limit: rapid.IntRange(0, 2).Draw(rt, "limit")}
	before := m.written()
	page, err := m.h.ListTags(context.Background(), c, q)
	m.nothingWritten(rt, before, "tag.list")
	if c.ActorID == uuid.Nil {
		refusedWith(rt, "tag.list", err, domain.CodeForbidden)
		return
	}
	var names []string
	for n := range m.tags {
		if n > q.After {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	limit := q.Limit
	if limit == 0 {
		limit = ops.PageDefault
	}
	if err != nil || len(page.Tags) != min(limit, len(names)) || page.More != (len(names) > limit) {
		rt.Fatalf("tag.list after %q answered %+v (error %v); the model holds %v", q.After, page, err, names)
	}
	for i, u := range page.Tags {
		want := m.tags[names[i]]
		if u.Tag.Name != names[i] || u.Uses != m.uses(names[i]) || !slices.Equal(texts(u.Tag), texts(want)) {
			rt.Fatalf("tag.list's tag %d is %+v used %d times; want %+v used %d times", i, u.Tag, u.Uses, want, m.uses(names[i]))
		}
	}
}

// uses is how many filed tasks hold the tag.
func (m *model) uses(name string) int {
	n := 0
	for _, t := range m.tasks {
		if slices.Contains(t.Tags, name) {
			n++
		}
	}
	return n
}

// texts is a tag's description and color, "" for null.
func texts(t domain.Tag) []string {
	out := []string{"", ""}
	if t.Description != nil {
		out[0] = *t.Description
	}
	if t.Color != nil {
		out[1] = *t.Color
	}
	return out
}

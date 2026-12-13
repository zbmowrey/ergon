package ops_test

import (
	"context"
	"slices"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's tag.update (TS-2, W2-13).

var tagNames = []string{"bug", "ci", "never-used"}

func (m *model) tagUpdate(rt *rapid.T) {
	c := caller(rt)
	if rapid.IntRange(0, 3).Draw(rt, "as the owner") == 0 {
		c = setupCaller(rt)
	}
	name := rapid.SampledFrom(tagNames).Draw(rt, "tag")
	patch := domain.TagPatch{}
	if rapid.Bool().Draw(rt, "with description") {
		patch["description"] = rapid.SampledFrom([]*string{nil, new("Broken"), new("a\nb")}).Draw(rt, "description")
	}
	if rapid.Bool().Draw(rt, "with color") {
		patch["color"] = rapid.SampledFrom([]*string{nil, new("#ff0000"), new("red")}).Draw(rt, "color")
	}
	before := m.written()
	got, err := m.h.UpdateTag(context.Background(), c, ops.TagUpdateInput{Name: name, Patch: patch})
	code := m.admits(rt, c, domain.CapProduce)
	if code == "" {
		code = codeOf(domain.CheckTagPatch(patch))
	}
	prev, used := m.tags[name]
	if code == "" && !used {
		code = domain.CodeNotFound
	}
	want := domain.UpdateTag(prev, patch)
	switch {
	case code != "":
		refusedWith(rt, "tag.update", err, code)
		m.nothingWritten(rt, before, "a refused tag.update")
	case err != nil || got.Name != name || !slices.Equal(texts(got), texts(want)):
		rt.Fatalf("tag.update %s answered %+v (error %v); want %+v", name, got, err, want)
	case len(domain.TagChanges(prev, want)) == 0:
		m.nothingWritten(rt, before, "a tag.update that changes nothing")
	default:
		m.oneEvent(rt, before, ops.OpTagUpdate, domain.EntityTag)
		m.tags[name] = got
	}
}

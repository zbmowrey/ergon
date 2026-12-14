package ops_test

import (
	"context"
	"strings"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's task.search (TS-2, W3-06): words of the drawn titles, one too short, or words no
// task holds. It writes nothing, and finds only tasks the model filed, at most the limit, each
// naming the field it matched; words no task holds find none.
func (m *model) search(rt *rapid.T) {
	c := caller(rt)
	in := ops.TaskSearch{
		Phrase: rapid.SampledFrom([]string{"report", "file the report", "x", "  ", "zirconium"}).Draw(rt, "phrase"),
		Limit:  rapid.IntRange(0, 3).Draw(rt, "limit"),
	}
	code := m.admits(rt, c, domain.CapRead)
	if code == "" && len(strings.TrimSpace(in.Phrase)) < domain.SearchPhraseMin {
		code = domain.CodeValidationFailed
	}
	before := m.written()
	hits, err := m.h.SearchTasks(context.Background(), c, in)
	m.nothingWritten(rt, before, ops.OpTaskSearch)
	if code != "" {
		refusedWith(rt, ops.OpTaskSearch, err, code)
		return
	}
	limit := in.Limit
	if limit == 0 {
		limit = ops.SearchDefault
	}
	filed := map[string]bool{}
	for _, t := range m.tasks {
		filed[t.Key] = true
	}
	if err != nil || len(hits) > limit || (in.Phrase == "zirconium" && len(hits) > 0) {
		rt.Fatalf("task.search %+v answered %d hits (error %v)", in, len(hits), err)
	}
	for _, h := range hits {
		if !filed[h.Task.Key] || h.Field == "" {
			rt.Fatalf("task.search %+v found %q (field %q), which the model did not file", in, h.Task.Key, h.Field)
		}
	}
}

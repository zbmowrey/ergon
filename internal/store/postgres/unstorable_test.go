package postgres_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Custom text PostgreSQL cannot store is the caller's fault, never its error, and what it can
// store is still taken (ERG-1770).
func TestCustomTextPostgresCannotStoreIsRefused(t *testing.T) {
	core := newCore(t, scratchSchema(t))
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	esc := string(rune(92)) + "u"
	for custom, refused := range map[string]bool{
		`{"k":1e400}`:                            false,
		`{"k":"` + esc + `d83d` + esc + `de80"}`: false,
		`{"k":"` + esc + `0000","k":"ok"}`:       true,
		`{"a":{"k":"` + esc + `0000","k":"ok"}}`: true,
		`{"k":"` + esc + `d800"}`:                true,
		`{"` + esc + `dc00":1}`:                  true,
	} {
		_, err := core.CreateTask(context.Background(), c, ops.TaskInput{Fields: domain.Input{"title": "t", "custom": json.RawMessage(custom)}})
		ref, ok := domain.RefusalOf(err)
		if refused && (!ok || ref.Code != domain.CodeValidationFailed) || !refused && err != nil {
			t.Errorf("%s: refused %v, got %v", custom, refused, err)
		}
	}
}

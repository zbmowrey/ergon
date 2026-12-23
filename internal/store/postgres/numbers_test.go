package postgres_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The core refuses exactly the custom numbers PostgreSQL cannot hold, and never passes its error on
// (ERG-1784).
func TestCustomNumbersAreRefusedWherePostgresRefusesThem(t *testing.T) {
	pool := scratchSchema(t)
	core := newCore(t, pool)
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	for _, n := range []string{
		"1e200000", "1e131071", "1e131072", "-1e131072", "10e131071", "0.001e131074", "0.001e131075",
		"1E+131072",
		"1e-16383", "1e-16384", "1.0e-16383", "100e-16385", "1e-20000",
		"0e200000", "0e-20000", "0.0000e-20000", "0e1000000000", "0e1073741823", "0e1073741824", "0e2000000000",
		"1e99999999999999999999", "1e400",
	} {
		custom := `{"k":[` + n + `]}`
		var held bool
		want := pool.QueryRowContext(context.Background(), "select $1::text::jsonb is null", custom).Scan(&held)
		_, err := core.CreateTask(context.Background(), c, ops.TaskInput{Fields: domain.Input{"title": "t", "custom": json.RawMessage(custom)}})
		ref, ok := domain.RefusalOf(err)
		if want != nil && (!ok || ref.Code != domain.CodeValidationFailed) || want == nil && err != nil {
			t.Errorf("%.40s (%d bytes): PostgreSQL %v, core %v", n, len(n), want, err)
		}
	}
}

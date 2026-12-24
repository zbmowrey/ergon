package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The core refuses exactly the custom numbers PostgreSQL cannot hold (ERG-1784), or gives back
// written out past the limit on custom (ERG-1794), and never passes its error on.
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
		"1e16375", "1e16376", "-1e16374", "-1e16375", "10.50e16374", "10.50e16375", "0.01e16377", "0.01e16378",
		"1e-16374", "1e-16375", "1.50e-16372", "1.50e-16373", "-0e-16373", "0e-16374", "0e-16375",
		"1.5e3,1E2,0.10,-0.0,12e-1,1e16350", "1.5e3,1E2,0.10,-0.0,12e-1,1e16360",
	} {
		custom := `{"k":[` + n + `]}`
		var size int
		want := pool.QueryRowContext(context.Background(), "select length(replace($1::text::jsonb::text, ' ', ''))", custom).Scan(&size)
		if want == nil && size > domain.CustomMax {
			want = fmt.Errorf("reads back as %d bytes", size)
		}
		_, err := core.CreateTask(context.Background(), c, ops.TaskInput{Fields: domain.Input{"title": "t", "custom": json.RawMessage(custom)}})
		ref, ok := domain.RefusalOf(err)
		if want != nil && (!ok || ref.Code != domain.CodeValidationFailed) || want == nil && err != nil {
			t.Errorf("%.40s (%d bytes): PostgreSQL %v, core %v", n, len(n), want, err)
		}
	}
}

// A custom stored before the limit counted its numbers written out still reads, its task still
// takes other changes, and custom can be replaced (ERG-1794).
func TestACustomStoredOverTheLimitStillReads(t *testing.T) {
	pool := scratchSchema(t)
	core := newCore(t, pool)
	ctx, c := context.Background(), domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	made, err := core.CreateTask(ctx, c, ops.TaskInput{Fields: domain.Input{"title": "t"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.ExecContext(ctx, `update tasks set custom = '{"k":1e100000}' where id = $1`, made.ID); err != nil {
		t.Fatal(err)
	}
	got, err := core.GetTask(ctx, c, made.Key)
	if err != nil || len(got.Custom) < 100000 {
		t.Fatalf("read: %v, %d bytes", err, len(got.Custom))
	}
	version := got.Version
	for _, fields := range []domain.Input{{"title": "u"}, {"custom": json.RawMessage("{}")}} {
		changed, err := core.UpdateTask(ctx, c, ops.TaskUpdate{Task: made.Key, ExpectedVersion: &version, Fields: fields})
		if err != nil {
			t.Fatalf("%v: %v", fields, err)
		}
		version = changed.Task.Version
	}
}

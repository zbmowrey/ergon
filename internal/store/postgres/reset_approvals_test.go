package postgres_test

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres"
)

func TestUpgradeResetsOnlyOpenApprovals(t *testing.T) {
	ctx, pool := t.Context(), scratchSchema(t)
	core := newCore(t, pool)
	owner := domain.Caller{ActorID: actor, Surface: domain.SurfaceUI}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	approve := func() domain.Task {
		t.Helper()
		x, err := core.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "upgrade", "goal": "old", "lane": domain.LaneAny, "requires_approval": true}})
		must(err)
		x, err = core.ReadyTask(ctx, owner, ops.TaskReady{Task: x.Key})
		must(err)
		x, err = core.DecideApproval(ctx, owner, ops.TaskDecideApproval{Task: x.Key, ExpectedVersion: &x.Version, Decision: ops.DecisionApproved})
		must(err)
		return x
	}
	read := func(key string) domain.Task { t.Helper(); x, err := core.GetTask(ctx, owner, key); must(err); return x }
	ready, held, closed := approve(), approve(), approve()
	done, deleted := approve(), approve()
	_, err := core.CloseTask(ctx, owner, ops.TaskClose{Task: done.Key, Reason: new("done elsewhere")})
	must(err)
	// Only closed work can be deleted.
	_, err = core.CloseTask(ctx, owner, ops.TaskClose{Task: deleted.Key, Reason: new("filed twice")})
	must(err)
	_, err = core.DeleteTask(ctx, owner, ops.TaskDeletion{Task: deleted.Key, Reason: new("filed twice")})
	must(err)
	kept := []string{resetRow(t, pool, done), resetRow(t, pool, deleted)}
	claim, err := core.ClaimTask(ctx, owner, ops.QueueClaim{Task: &held.Key})
	must(err)
	if !claim.Claimed {
		t.Fatal("fixture was not claimed")
	}
	_, err = core.DropTask(ctx, owner, ops.TaskDrop{Task: closed.Key, Drop: domain.DropInput{Resolution: domain.ResolutionObsolete}, Reason: new("obsolete")})
	must(err)
	closed = read(closed.Key)
	held = read(held.Key)
	applyApprovalReset(t, pool)
	checkKeptAndRunsOnce(t, pool, []domain.Task{done, deleted}, kept)
	x := read(ready.Key)
	if !domain.ApprovalWait(&x) || x.ApprovedAt != nil || x.ApprovedBy != nil {
		t.Fatal("ready approval survived upgrade")
	}
	checkResetEvent(t, pool, ready, x)
	if x.Version != ready.Version+1 || x.LastEventSeq <= ready.LastEventSeq {
		t.Fatal("missing audit update")
	}
	if got := read(closed.Key); got.Version != closed.Version || got.ApprovedAt == nil {
		t.Fatal("closed approval changed")
	}
	if got := read(held.Key); !sameResetClaim(held, got) {
		t.Fatal("held approval survived or lease changed")
	}
	_, err = core.ReleaseAttempt(ctx, owner, ops.AttemptRelease{Attempt: claim.Attempt.Attempt.ID.String(), Reason: new("return")})
	must(err)
	if got := read(held.Key); !domain.ApprovalWait(&got) {
		t.Fatal("release bypassed reapproval")
	}
}

// checkKeptAndRunsOnce holds that the reset left done and deleted tasks alone, then runs it again.
func checkKeptAndRunsOnce(t *testing.T, pool *sql.DB, closed []domain.Task, kept []string) {
	t.Helper()
	for i, task := range closed {
		if got := resetRow(t, pool, task); got != kept[i] || !strings.Contains(got, "approved") {
			t.Fatalf("%s approval changed: %s, was %s", task.Key, got, kept[i])
		}
	}
	once := resetLedger(t, pool)
	applyApprovalReset(t, pool)
	if again := resetLedger(t, pool); again != once {
		t.Fatalf("second run changed rows: %s, was %s", again, once)
	}
}

// resetRow is what the reset must leave alone on a done or deleted task.
func resetRow(t *testing.T, pool *sql.DB, task domain.Task) string {
	t.Helper()
	var row string
	err := pool.QueryRowContext(t.Context(), `SELECT concat_ws(' ', status, version, last_event_seq,
		CASE WHEN approved_at IS NOT NULL AND approved_by IS NOT NULL THEN 'approved' END)
		FROM tasks WHERE id=$1`, task.ID).Scan(&row)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// resetLedger changes whenever a run of the reset touches a task or records an event.
func resetLedger(t *testing.T, pool *sql.DB) string {
	t.Helper()
	var ledger string
	err := pool.QueryRowContext(t.Context(), `SELECT concat_ws(' ',
		(SELECT sum(version) FROM tasks), (SELECT count(*) FROM events), (SELECT seq FROM event_counter))`).Scan(&ledger)
	if err != nil {
		t.Fatal(err)
	}
	return ledger
}

func sameResetClaim(before, after domain.Task) bool {
	return after.ApprovedAt == nil && after.ApprovedBy == nil && before.CurrentAttemptID != nil && after.CurrentAttemptID != nil && *before.CurrentAttemptID == *after.CurrentAttemptID && after.Status == before.Status
}

func applyApprovalReset(t *testing.T, pool *sql.DB) {
	t.Helper()
	for _, f := range postgres.Schema() {
		if f.Name == "0030_reset_open_approvals" {
			if _, err := pool.ExecContext(t.Context(), f.SQL); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("missing approval reset migration")
}

func checkResetEvent(t *testing.T, pool *sql.DB, before, after domain.Task) {
	t.Helper()
	var count int
	err := pool.QueryRowContext(t.Context(), `SELECT count(*) FROM events
		WHERE seq=$1 AND task_id=$2 AND task_version=$3 AND from_status=$4 AND to_status=$5
		AND changes @> '[{"field":"approved_at","after":null}]'::jsonb`,
		after.LastEventSeq, after.ID, after.Version, before.Status, after.Status).Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("reset events: %d, %v", count, err)
	}
}

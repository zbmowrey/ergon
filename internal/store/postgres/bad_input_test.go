package postgres_test

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

var badInputOwner = domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceAPI}

// onBothStores runs a test against a core over the memory store and one over PostgreSQL.
func onBothStores(t *testing.T, test func(t *testing.T, core *ops.Core)) {
	t.Helper()
	t.Run("memory", func(t *testing.T) { test(t, harness.NewCore(t).Core) })
	t.Run("postgres", func(t *testing.T) { test(t, newCore(t, scratchSchema(t))) })
}

// Input that made PostgreSQL or Go fail is refused with the field named, on every store (ERG-1811).
func TestInputNoStoreCanTakeNamesItsField(t *testing.T) {
	long := strings.Repeat("1", 17000)
	early := time.Date(0, 1, 1, 0, 0, 0, 0, time.FixedZone("east", 3600))
	late := time.Date(9999, 12, 31, 23, 59, 59, 0, time.FixedZone("west", -3600))
	onBothStores(t, func(t *testing.T, core *ops.Core) {
		ctx := context.Background()
		set := func(value string) error {
			_, err := core.SetSetting(ctx, badInputOwner, ops.SettingSetInput{Key: "flow.over_expected_factor", Value: json.RawMessage(value)})
			return err
		}
		file := func(field string, at time.Time) error {
			_, err := core.CreateTask(ctx, badInputOwner, ops.TaskInput{Fields: domain.Input{"title": "t", field: at}})
			return err
		}
		report := func(started, observed time.Time, ended ...time.Time) error {
			in := domain.RunReport{Source: "s", RunID: "r", Seq: 1, Job: "j", State: domain.RunRunning, StartedAt: started, ObservedAt: observed}
			if len(ended) > 0 {
				in.EndedAt = &ended[0]
			}
			_, err := core.ReportRun(ctx, badInputOwner, ops.RunReportInput{Report: in})
			return err
		}
		reason := strings.Repeat("é", domain.LineMax+1)
		_, held := core.HoldActor(ctx, badInputOwner, ops.ActorHoldInput{Handle: domain.OwnerHandle, Reason: &reason})
		for _, c := range []struct {
			name, field string
			code        domain.FieldCode
			err         error
		}{
			{"a setting with 17,000 decimals", "value", domain.FieldOutOfRange, set("2." + long)},
			{"a setting with 17,000 zeros", "value", domain.FieldOutOfRange, set("2." + strings.Repeat("0", 17000))},
			{"due before year 0", "due_at", domain.FieldOutOfRange, file("due_at", early)},
			{"due after year 9999", "due_at", domain.FieldOutOfRange, file("due_at", late)},
			{"not before a time after year 9999", "not_before", domain.FieldOutOfRange, file("not_before", late)},
			{"a run started before year 0", "started_at", domain.FieldOutOfRange, report(early, harness.Epoch)},
			{"a run observed after year 9999", "observed_at", domain.FieldOutOfRange, report(harness.Epoch, late)},
			{"a run observed before year 0", "observed_at", domain.FieldOutOfRange, report(harness.Epoch, early)},
			{"a running run ended after year 9999", "ended_at", domain.FieldOutOfRange, report(harness.Epoch, harness.Epoch, late)},
			{"a hold's reason of 501 characters", "reason", domain.FieldTooLong, held},
		} {
			ref, ok := domain.RefusalOf(c.err)
			if !ok || ref.Code != domain.CodeValidationFailed || len(ref.Fields) != 1 || ref.Fields[0].Field != c.field || ref.Fields[0].Code != c.code {
				t.Errorf("%s: %.300v; want validation_failed, %s %s", c.name, c.err, c.field, c.code)
			}
		}
	})
}

// Input at the limits is still taken (ERG-1811).
func TestInputAtTheLimitsIsTaken(t *testing.T) {
	fits := strings.Repeat("é", domain.LineMax)
	last := time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
	worker := domain.ActorSave{Handle: "held", DisplayName: "Held", Kind: domain.ActorAgent, AgentKind: new("test"), Capabilities: []domain.Capability{domain.CapRead}}
	onBothStores(t, func(t *testing.T, core *ops.Core) {
		ctx := context.Background()
		_, saved := core.SaveActor(ctx, badInputOwner, ops.ActorSaveInput{Actor: worker})
		_, held := core.HoldActor(ctx, badInputOwner, ops.ActorHoldInput{Handle: worker.Handle, Reason: &fits})
		_, set := core.SetSetting(ctx, badInputOwner, ops.SettingSetInput{Key: "flow.over_expected_factor", Value: json.RawMessage("2." + strings.Repeat("1", 16383))})
		_, filed := core.CreateTask(ctx, badInputOwner, ops.TaskInput{Fields: domain.Input{"title": "t", "due_at": last}})
		for what, err := range map[string]error{"an agent": saved, "a hold's reason of 500 characters": held, "a setting with 16,383 decimals": set, "due in the last second of year 9999": filed} {
			if err != nil {
				t.Errorf("%s: %.300v", what, err)
			}
		}
	})
}

// A lane at the greatest position leaves room for the next one (ERG-1811).
func TestALaneAfterTheLastPositionIsSaved(t *testing.T) {
	onBothStores(t, func(t *testing.T, core *ops.Core) {
		for _, l := range []domain.LaneSave{{Key: "last", Name: "Last", Position: new(int64(math.MaxInt64))}, {Key: "new", Name: "New"}} {
			got, err := core.SaveLane(context.Background(), badInputOwner, ops.LaneSaveInput{Lane: l})
			if err != nil || got.Lane.Position != math.MaxInt64 {
				t.Errorf("%s: position %d, %v", l.Key, got.Lane.Position, err)
			}
		}
	})
}

// A file name longer than a title is kept whole, and the title it gives is cut (ERG-1811).
func TestALongFileNameMakesACutTitle(t *testing.T) {
	accents := strings.Repeat("é", domain.FileNameMax)
	onBothStores(t, func(t *testing.T, core *ops.Core) {
		ctx := context.Background()
		task, err := core.CreateTask(ctx, badInputOwner, ops.TaskInput{Fields: domain.Input{"title": "t"}})
		if err != nil {
			t.Fatal(err)
		}
		for name, title := range map[string]string{accents: accents[:2*domain.TitleMax], strings.Repeat(" ", domain.TitleMax) + "a.txt": "a.txt"} {
			got, err := core.UploadAttachment(ctx, badInputOwner, ops.AttachmentUpload{Task: task.Key, File: domain.FileInput{FileName: name, Size: -1}, Body: strings.NewReader(title)})
			if err != nil || *got.Attachment.FileName != name || *got.Attachment.Title != title {
				t.Errorf("%q: %+v, %v", name, got, err)
			}
		}
	})
}

package feature_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/broadcasttest"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/realtime"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// S-13, realtime signals carry no content: the allow-list check (criteria 1 and 3; 06#4.1, RT-03,
// RT-E1). Criterion 2, the beat, is S13_AC2 in internal/harness (the core sends it) and here (it fits the allow-list, W4-09).

// signalFields is the signal's allow-list: the four fields of rule E-8, in their order on the wire.
var signalFields = []string{"task_id", "action", "seq", "task_version"}

// allowListed checks one serialised signal against the allow-list: it names no other field, and
// it names all four (null where 06#4.1 allows it).
func allowListed(payload []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		return fmt.Errorf("the signal is not a JSON object: %w", err)
	}
	var extra []string
	for name := range fields {
		if !slices.Contains(signalFields, name) {
			extra = append(extra, name)
		}
	}
	if len(extra) > 0 {
		slices.Sort(extra)
		return fmt.Errorf("the signal names fields outside the allow-list: %s", strings.Join(extra, ", "))
	}
	for _, name := range signalFields {
		if _, ok := fields[name]; !ok {
			return fmt.Errorf("the signal lacks the allowed field %s", name)
		}
	}
	return nil
}

func TestS13_AC1_EverySignalCarriesOnlyTheAllowedFields(t *testing.T) {
	client := tests.New(t)
	broadcasts := broadcasttest.New(client)
	ctx := client.Context()
	core := services.From(ctx).Core
	stamp := client.Now().Format("150405.000000")

	// Events about a task and events about no task: a task filed, a lane changed, a credential
	// issued and revoked (revoked, so the owner holds no token after the test; W2-14e).
	task := fileTask(t, client)
	if _, err := core.SaveLane(ctx, ownerCaller, ops.LaneSaveInput{Lane: domain.LaneSave{Key: "s13-lane", Name: "S13 " + stamp}}); err != nil {
		t.Fatalf("lane.save: %v", err)
	}
	issued, err := core.IssueCredential(ctx, ownerCaller, ops.CredentialIssueInput{Credential: domain.CredentialIssue{
		Actor: domain.OwnerHandle, Name: "s13-ac1-" + stamp, Scopes: []domain.Capability{domain.CapRead},
	}})
	if err != nil {
		t.Fatalf("credential.issue: %v", err)
	}
	if _, err := core.RevokeCredential(ctx, ownerCaller, ops.CredentialRevokeInput{ID: issued.Credential.ID, Reason: "the test ended"}); err != nil {
		t.Fatalf("credential.revoke: %v", err)
	}

	sent := broadcasts.Named(realtime.EventName)
	if len(sent) < 4 {
		t.Fatalf("want a signal for each of the 4 events, got %d", len(sent))
	}
	about := map[string]int{}
	for _, b := range sent {
		about[aboutWhat(t, b.Data, task)]++
	}
	if aboutTask, aboutNone := about["task"], about["none"]; aboutTask == 0 || aboutNone < 3 {
		t.Errorf("signals about the task: %d (want 1 or more), about no task: %d (want 3 or more)", aboutTask, aboutNone)
	}
}

// S-13 criterion 2, the signal's side: a beat is a signal of the heartbeat with no seq, and it fits the
// allow-list (06#4.3, RT-04).
func TestS13_AC2_ABeatFitsTheAllowListWithNoSeq(t *testing.T) {
	id, version := domain.OwnerActorID(), int64(3)
	envelope := realtime.EnvelopeOf(ops.Signal{TaskID: &id, Action: ops.OpAttemptHeartbeat, TaskVersion: &version})
	built, err := json.Marshal(realtime.Signal{Envelope: envelope}.BroadcastWith())
	if err != nil {
		t.Fatal(err)
	}
	if refused := allowListed(built); refused != nil || envelope.Seq != nil || !strings.Contains(string(built), `"seq":null`) {
		t.Errorf("a beat as built: %s (%v)", built, refused)
	}
}

// aboutWhat checks one signal against the allow-list and says what it is about: "task" for the
// task filed, "none" for an event about no task (task_id and task_version null together).
func aboutWhat(t *testing.T, data []byte, task string) string {
	t.Helper()
	if err := allowListed(data); err != nil {
		t.Errorf("%s: %v", data, err)
		return "refused"
	}
	var s struct {
		TaskID      *string `json:"task_id"`
		TaskVersion *int64  `json:"task_version"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	switch {
	case s.TaskID == nil && s.TaskVersion == nil:
		return "none"
	case s.TaskID != nil && *s.TaskID == task && s.TaskVersion != nil:
		return "task"
	default:
		t.Errorf("%s: want the task's id and version, or both null", data)
		return "wrong"
	}
}

// A test that adds a field to the signal fails the allow-list check (06#10's canary): a signal
// with a fifth field is refused by the field's name, while the signal as built passes; and the
// envelope type names exactly the allow-list, so a field added to it fails here too.
func TestS13_AC3_AFieldAddedToTheSignalFailsTheAllowList(t *testing.T) {
	id, seq, version := "0193b6c2-7a1e-7c3d-9a51-2f0c8e4d1b77", int64(7), int64(1)
	envelope := realtime.Envelope{TaskID: &id, Action: ops.OpTaskCreate, Seq: &seq, TaskVersion: &version}

	widened, err := json.Marshal(struct {
		realtime.Envelope
		Title string `json:"title"`
	}{envelope, "a title the owner wrote"})
	if err != nil {
		t.Fatal(err)
	}
	if refused := allowListed(widened); refused == nil || !strings.Contains(refused.Error(), "title") {
		t.Errorf("a signal with a fifth field: got %v, want the allow-list check to name title", refused)
	}
	if allowListed([]byte(`{"task_id":null,"action":"lane.save","seq":1}`)) == nil {
		t.Error("a signal without task_version passed the allow-list check")
	}

	built, err := json.Marshal(realtime.Signal{Envelope: envelope}.BroadcastWith())
	if err != nil {
		t.Fatal(err)
	}
	if refused := allowListed(built); refused != nil {
		t.Errorf("the signal as built: %v", refused)
	}

	typ := reflect.TypeFor[realtime.Envelope]()
	names := make([]string, 0, typ.NumField())
	for f := range typ.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		names = append(names, name)
	}
	if !slices.Equal(names, signalFields) {
		t.Error(errors.New("realtime.Envelope names " + strings.Join(names, ", ") + "; the allow-list is " + strings.Join(signalFields, ", ")))
	}
}

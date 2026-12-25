package ops_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TS-2, the property model (E2.3, W2-41). rapid draws sequences of every operation of the catalogue,
// with good and bad callers, inputs, pages and idempotency keys, against a core over the memory store.
// The model says what each call must answer; after every step the invariants hold: no transition
// outside the table of 02#13, exactly one event per change, none for a refused or replayed call.
// `just test` runs rapid's default count, `just property-long` 10,000 (P2-k). A failing case is
// kept: commit rapid's fail file (testdata/rapid/TestPropertyModel/) with the fix, and every run
// replays it before drawing new cases.
func TestPropertyModel(t *testing.T) {
	rapid.Check(t, modelProperty(t))
}

// TestPropertyModelCoversTheCatalogue holds rule 2 of 11#5.1.1: an operation enters the
// catalogue with its action in the model.
func TestPropertyModelCoversTheCatalogue(t *testing.T) {
	actions := (&model{}).actions()
	for _, e := range ops.Catalogue() {
		if _, ok := actions[e.Name]; !ok {
			t.Errorf("%s is in the catalogue but not in the property model (TS-2): add its action to model.actions", e.Name)
		}
	}
}

// modelProperty is one drawn sequence on a new core; change replaces ports, as for harness.NewCore.
func modelProperty(tb testing.TB, change ...func(*ops.Ports)) func(*rapid.T) {
	tb.Helper()
	return func(rt *rapid.T) {
		m := &model{
			h: harness.NewCore(tb, change...), keys: map[keyID]keyed{}, tags: map[string]domain.Tag{},
			lanes: map[string]domain.Lane{domain.LaneAny: domain.BuiltinLane()}, views: domain.BuiltinViews(domain.ViewsBuiltAt()),
			runs: map[string]domain.ScheduledRun{},
		}
		m.seed(rt)
		rt.Repeat(m.actions())
	}
}

// model is what the core must hold: the tasks filed, as task.create answered them, the events
// in seq order, and the first answer of every idempotency key.
type model struct {
	h      harness.Core
	tasks  []domain.Task
	events []modelEvent
	keys   map[keyID]keyed
	sent   []sent
	actors map[string]domain.Actor // by handle; see model_actor_read_test.go
	lanes  map[string]domain.Lane  // by key; see model_lane_test.go
	tags   map[string]domain.Tag   // by name, once a filed task used it; see model_tag_test.go
	creds  []domain.Credential     // in the order issued; see model_credential_test.go
	links  []domain.Link           // as stored; see model_link_test.go
	// comments are those added, in order; see model_comment_test.go.
	comments []domain.Comment
	// attachments are those added, in order; see model_attachment_read_test.go.
	attachments []domain.Attachment
	// settings is each setting set, as its JSON value, by key; see model_meta_test.go.
	settings map[string]string
	// attempts are the attempts claims made, in order; see model_queue_test.go.
	attempts []uuid.UUID
	// questions are those asked, as stored; see model_question_test.go.
	questions []domain.Question
	// views are the views as stored, the built-in ones first; see model_view_test.go.
	views []domain.View
	// runs are the runs reported, by run id; see model_run_test.go.
	runs map[string]domain.ScheduledRun
}

// sent is a write call made, which the model may send again: a retry with the same key.
type sent struct {
	c  domain.Caller
	in ops.TaskInput
}

type modelEvent struct {
	task   uuid.UUID
	action string
	entity domain.Entity
}

type keyID struct {
	actor uuid.UUID
	key   string
}

// keyed is a key's first call (its input as JSON) and its answer: the task, or the refusal's code.
type keyed struct {
	call   []byte
	answer *domain.Task
	code   domain.Code
	at     time.Time
}

// actions are the steps rapid draws from, one per operation of the catalogue, and the clock.
func (m *model) actions() map[string]func(*rapid.T) {
	a := map[string]func(*rapid.T){
		"":                         m.check,
		ops.OpTaskCreate:           m.create,
		ops.OpTaskCreateBatch:      m.createBatch,
		ops.OpTaskUpdate:           m.update,
		ops.OpTaskTag:              m.tag,
		ops.OpTaskUntag:            m.untag,
		"task.create sent again":   m.resend,
		ops.OpAttachmentAdd:        m.attachmentAdd,
		ops.OpAttachmentGet:        m.attachmentGet,
		ops.OpAttachmentList:       m.attachmentList,
		ops.OpAttachmentUpload:     m.attachmentUpload,
		ops.OpAttachmentDownload:   m.attachmentDownload,
		ops.OpAttachmentUpdate:     m.attachmentUpdate,
		ops.OpAttachmentRemove:     m.attachmentRemove,
		ops.OpCommentAdd:           m.commentAdd,
		ops.OpCommentEdit:          m.commentEdit,
		ops.OpCommentList:          m.commentList,
		ops.OpTaskGet:              m.get,
		ops.OpTaskHistory:          m.history,
		ops.OpTaskList:             m.taskList,
		ops.OpTaskSearch:           m.search,
		ops.OpTaskBundle:           m.bundle,
		ops.OpEventList:            m.list,
		ops.OpTaskCount:            m.count,
		ops.OpFlowSummary:          m.flowSummary,
		ops.OpLinkAdd:              m.linkAdd,
		ops.OpLinkRemove:           m.linkRemove,
		ops.OpTaskReady:            m.ready,
		ops.OpTaskUnready:          m.unready,
		ops.OpTaskBlock:            m.block,
		ops.OpTaskUnblock:          m.unblock,
		ops.OpTaskDecideApproval:   m.decideApproval,
		ops.OpReviewAccept:         m.reviewAccept,
		ops.OpReviewRequestChanges: m.reviewChanges,
		ops.OpTaskClose:            m.close,
		ops.OpTaskReopen:           m.reopen,
		ops.OpTaskDrop:             m.drop,
		ops.OpTaskDelete:           m.taskDelete,
		ops.OpTaskRestore:          m.taskRestore,
		ops.OpTaskMove:             m.move,
		ops.OpActorSave:            m.actorSave,
		ops.OpActorDisable:         m.actorDisable,
		ops.OpActorList:            m.actorReads,
		ops.OpActorMe:              m.actorReads,
		ops.OpLaneSave:             m.laneSave,
		ops.OpLaneArchive:          m.laneArchive,
		ops.OpLaneList:             m.laneList,
		ops.OpTagUpdate:            m.tagUpdate,
		ops.OpTagList:              m.tagList,
		ops.OpCredentialIssue:      m.credentialIssue,
		ops.OpCredentialList:       m.credentialList,
		ops.OpCredentialRevoke:     m.credentialRevoke,
		ops.OpMetaDescribe:         m.metaDescribe,
		ops.OpSettingSet:           m.settingSet,
		ops.OpAdminRedact:          m.adminRedact,
		ops.OpQueueClaim:           m.claim,
		"a claimable task":         m.claimableTask,
		ops.OpQueuePeek:            m.peek,
		ops.OpAttemptStart:         m.attemptStart,
		ops.OpAttemptHeartbeat:     m.heartbeat,
		ops.OpAttemptNudge:         m.nudge,
		ops.OpAttemptRecordUsage:   m.recordUsage,
		ops.OpActorHold:            m.actorHold,
		ops.OpActorUnhold:          m.actorUnhold,
		ops.OpAttemptRelease:       m.release,
		ops.OpAttemptFinish:        m.finish,
		ops.OpAttemptGet:           m.attemptReads,
		ops.OpAttemptList:          m.attemptReads,
		ops.OpQuestionAsk:          m.questionAsk,
		ops.OpQuestionAnswer:       m.questionAnswer,
		ops.OpQuestionWithdraw:     m.questionWithdraw,
		ops.OpQuestionList:         m.questionList,
		ops.OpRunReport:            m.runReport,
		ops.OpRunList:              m.listRuns,
		"clock":                    m.clock,
	}
	maps.Copy(a, m.viewActions())
	return a
}

// clock moves the model's clock on.
func (m *model) clock(rt *rapid.T) {
	m.h.Clock.Advance(rapid.SampledFrom([]time.Duration{time.Hour, 25 * time.Hour, time.Second, 23 * time.Hour}).Draw(rt, "advance"))
}

var (
	actorA = harness.CountingID(901)
	actorB = harness.CountingID(902)
)

// caller is a known actor or none (refused: forbidden), on REST or MCP.
func caller(rt *rapid.T) domain.Caller {
	return domain.Caller{
		ActorID: rapid.SampledFrom([]uuid.UUID{actorA, actorA, actorA, actorB, actorB, uuid.Nil}).Draw(rt, "actor"),
		Surface: rapid.SampledFrom([]domain.Surface{domain.SurfaceAPI, domain.SurfaceMCP}).Draw(rt, "surface"), RequestID: "r",
	}
}

// taskInput draws a task.create input: mostly good, sometimes missing, too long, blank, of a field
// Ergon sets, unknown, or with an external_ref another task holds.
func taskInput(rt *rapid.T) ops.TaskInput {
	in := ops.TaskInput{Fields: domain.Input{}}
	if title := rapid.SampledFrom([]string{"a", "file the report", "ünï", "a", "b", " ", strings.Repeat("x", domain.TitleMax+1), "-"}).Draw(rt, "title"); title != "-" {
		in.Fields["title"] = title
	}
	for _, f := range []struct {
		name, values string
		oneIn        int
	}{
		{"external_ref", "ext-1 ext-2", 3}, {"priority", "low normal urgent nope", 4}, {"version", "3", 12}, {"no_such_field", "x", 12},
	} {
		if sometimes(rt, f.oneIn, "with "+f.name) {
			in.Fields[f.name] = rapid.SampledFrom(strings.Fields(f.values)).Draw(rt, f.name)
		}
	}
	if sometimes(rt, 3, "with a lane") {
		in.Fields["lane"] = rapid.SampledFrom([]string{domain.LaneAny, "opus", "nope"}).Draw(rt, "lane")
	}
	if sometimes(rt, 2, "with a goal") {
		in.Fields["goal"] = "the goal"
	}
	if sometimes(rt, 3, "needing approval") {
		in.Fields["requires_approval"] = true
	}
	if sometimes(rt, 3, "with tags") {
		in.Fields["tags"] = rapid.SliceOfN(rapid.SampledFrom([]string{"bug", "ci", "Bug"}), 1, 2).Draw(rt, "tags")
	}
	laterFields(rt, in.Fields)
	if r := rapid.SampledFrom([]string{"", "why", "", "", " "}).Draw(rt, "reason"); r != "" {
		in.Reason = &r
	}
	return in
}

// sometimes is true about once in n draws. rapid leans to small values and to the ends of a
// range, so the middle one is the rare one.
func sometimes(rt *rapid.T, n int, label string) bool {
	return rapid.IntRange(0, n-1).Draw(rt, label) == n/2
}

// create sends a new task.create call; resend sends one already sent again, as a client retries.
func (m *model) create(rt *rapid.T) {
	c := caller(rt)
	c.IdempotencyKey = rapid.SampledFrom([]string{"k1", "", "k2", "k3", "k4", "k5", "k6", "bad\nkey", strings.Repeat("k", 201)}).Draw(rt, "key")
	in := taskInput(rt)
	m.withParent(rt, in.Fields)
	m.sent = append(m.sent, sent{c: c, in: in})
	m.send(rt, c, in)
}

func (m *model) resend(rt *rapid.T) {
	if len(m.sent) == 0 {
		rt.Skip("no call sent yet")
	}
	s := m.sent[rapid.IntRange(0, len(m.sent)-1).Draw(rt, "earlier call")]
	m.send(rt, s.c, s.in)
}

func (m *model) send(rt *rapid.T, c domain.Caller, in ops.TaskInput) {
	want, err := m.expectCreate(c, in)
	if err != nil {
		rt.Fatalf("the model: %v", err)
	}
	before := m.written()
	got, err := m.h.CreateTask(context.Background(), c, in)
	switch {
	case want.replay != nil:
		m.nothingWritten(rt, before, "a replayed task.create")
		m.same(rt, "a replayed task.create", *want.replay, got, err)
	case want.code != "":
		refusedWith(rt, "task.create", err, want.code)
		m.nothingWritten(rt, before, "a refused task.create")
	default:
		if err != nil {
			rt.Fatalf("task.create of %v was refused: %v", in, err)
		}
		m.filed(rt, before, got)
	}
	if want.keep {
		k := keyed{call: want.call, code: want.code, at: m.h.Clock.Now()}
		if err == nil {
			k.answer = &got
		}
		m.keys[keyID{c.ActorID, c.IdempotencyKey}] = k
	}
}

// outcome is what a write must do: be refused with code, replay an earlier answer, or be
// accepted; keep says the key remembers the answer.
type outcome struct {
	code   domain.Code
	replay *keyed
	keep   bool
	call   []byte
}

// expectCreate is the pipeline's order (01#6): capability, validation (the domain's checks, held
// by TS-1), the key, then in the unit the key's record and the external_ref.
func (m *model) expectCreate(c domain.Caller, in ops.TaskInput) (outcome, error) {
	if code, err := refusedBeforeTheUnit(c, in); code != "" || err != nil {
		return outcome{code: code}, err
	}
	k := c.IdempotencyKey
	call, err := json.Marshal(in)
	if err != nil {
		return outcome{}, err
	}
	if prev, ok := m.keys[keyID{c.ActorID, k}]; ok && m.h.Clock.Now().Sub(prev.at) < ops.IdempotencyRetention {
		if !bytes.Equal(prev.call, call) {
			return outcome{code: domain.CodeIdempotencyConflict}, nil
		}
		return outcome{replay: &prev}, nil
	}
	_, err = domain.NewTask(domain.Filing{}, in.Fields, domain.WriterProducer, m.h.Clock.Now())
	if code := cmp.Or(m.expectParent(domain.Task{Status: domain.StatusInbox}, in.Fields), codeOf(err)); code != "" {
		return outcome{code: code, keep: k != "", call: call}, nil // the times (P-21), checked in the unit
	}
	ref, _ := in.Fields["external_ref"].(string)
	if ref != "" && slices.ContainsFunc(m.tasks, func(t domain.Task) bool { return t.ExternalRef != nil && *t.ExternalRef == ref }) {
		return outcome{code: domain.CodeDuplicate, keep: k != "", call: call}, nil
	}
	if lane, ok := in.Fields["lane"].(string); ok {
		if l, known := m.lanes[lane]; !known || l.ArchivedAt != nil {
			return outcome{code: domain.CodeValidationFailed, keep: k != "", call: call}, nil
		}
	}
	return outcome{keep: k != "", call: call}, nil
}

// refusedBeforeTheUnit is the code of a refusal of steps 2 and 3, which no key keeps: no actor,
// an input that is not valid, or a key that is not.
func refusedBeforeTheUnit(c domain.Caller, in ops.TaskInput) (domain.Code, error) {
	if c.ActorID == uuid.Nil {
		return domain.CodeForbidden, nil
	}
	for _, err := range []error{domain.CheckNewTask(in.Fields, domain.WriterProducer), domain.CheckReason(in.Reason)} {
		if r, ok := domain.RefusalOf(err); ok {
			return r.Code, nil
		} else if err != nil {
			return "", err
		}
	}
	if k := c.IdempotencyKey; len(k) > 200 || strings.ContainsFunc(k, func(r rune) bool { return r < 0x20 || r > 0x7e }) {
		return domain.CodeValidationFailed, nil
	}
	return "", nil
}

// filed holds an accepted task.create to exactly one event, which files the task (T-01).
func (m *model) filed(rt *rapid.T, before written, t domain.Task) {
	after := m.written()
	if after.events != before.events+1 || after.signals != before.signals+1 {
		rt.Fatalf("task.create wrote %d events and %d signals for one change; want exactly one of each",
			after.events-before.events, after.signals-before.signals)
	}
	seq := after.events
	if t.Version != 1 || t.LastEventSeq != seq || t.Status != domain.StatusInbox {
		rt.Fatalf("task.create answered version %d, last_event_seq %d, status %s; want 1, %d, inbox", t.Version, t.LastEventSeq, t.Status, seq)
	}
	m.tasks = append(m.tasks, t)
	m.events = append(m.events, modelEvent{task: t.ID, action: ops.OpTaskCreate, entity: domain.EntityTask})
	for _, name := range t.Tags {
		if _, ok := m.tags[name]; !ok {
			m.tags[name] = domain.Tag{Name: name}
		}
	}
}

// written is what the store and the signals port hold: a call that writes nothing leaves it.
type written struct{ events, tasks, signals int64 }

func (m *model) written() written {
	ctx := context.Background()
	high, _ := m.h.Store.HighWaterSeq(ctx)
	n, _ := m.h.Store.CountTasks(ctx)
	var signals int64
	for _, b := range m.h.Signals.Batches() {
		signals += int64(len(b))
	}
	return written{events: high, tasks: int64(n), signals: signals}
}

func (m *model) nothingWritten(rt *rapid.T, before written, what string) {
	if after := m.written(); after != before {
		rt.Fatalf("%s wrote %d events, %d tasks and %d signals; want none", what,
			after.events-before.events, after.tasks-before.tasks, after.signals-before.signals)
	}
}

// same holds a replay to the first answer: the same task, or the same refusal.
func (m *model) same(rt *rapid.T, what string, first keyed, got domain.Task, err error) {
	if first.answer == nil {
		refusedWith(rt, what, err, first.code)
		return
	}
	if err != nil {
		rt.Fatalf("%s was refused (%v); the first call was answered", what, err)
	}
	if !reflect.DeepEqual(got, *first.answer) {
		rt.Fatalf("%s answered %+v; the first call answered %+v", what, got, *first.answer)
	}
}

func refusedWith(rt *rapid.T, what string, err error, code domain.Code) {
	if r, ok := domain.RefusalOf(err); !ok || r.Code != code {
		rt.Fatalf("%s: want refusal %s, got %v", what, code, err)
	}
}

func (m *model) count(rt *rapid.T) {
	c := caller(rt)
	before := m.written()
	n, err := m.h.CountTasks(context.Background(), c)
	m.nothingWritten(rt, before, "task.count")
	if c.ActorID == uuid.Nil {
		refusedWith(rt, "task.count", err, domain.CodeForbidden)
	} else if err != nil || n != m.live() {
		rt.Fatalf("task.count answered %d (error %v); want %d", n, err, m.live())
	}
}

// check is run after every step: the invariants of E2.3 over everything the store holds.
func (m *model) check(rt *rapid.T) {
	ctx := context.Background()
	if w := m.written(); w.events != int64(len(m.events)) || w.tasks != int64(m.live()) || w.signals != w.events {
		rt.Fatalf("the store holds %d events, %d tasks and %d signals; the model %d events and %d tasks, one signal per event",
			w.events, w.tasks, w.signals, len(m.events), len(m.tasks))
	}
	events, err := m.h.Store.Events(ctx, ops.EventQuery{Through: int64(len(m.events)), Limit: len(m.events) + 1})
	if err != nil {
		rt.Fatalf("reading the events: %v", err)
	}
	versions := map[uuid.UUID]int64{}
	for i, e := range events {
		if msg := checkEvent(e, int64(i+1), versions); msg != "" {
			rt.Fatalf("event %d (%s): %s", e.Seq, e.Action, msg)
		}
	}
	for _, want := range m.tasks {
		got, err := m.h.Store.Task(ctx, want.ID)
		if err != nil || got.Version != versions[want.ID] {
			rt.Fatalf("task %s is at version %d (error %v) with %d events; every change leaves exactly one event", want.Key, got.Version, err, versions[want.ID])
		}
	}
}

// checkEvent holds one event to the table and to the version rule: seq has no gap, a change of
// status is a row of 02#13 for the event's operation, and the events of a task carry its
// versions one by one (one event per change). versions keeps each task's last version.
func checkEvent(e domain.Event, seq int64, versions map[uuid.UUID]int64) string {
	if e.Seq != seq {
		return fmt.Sprintf("has seq %d at place %d: seq has a gap", e.Seq, seq)
	}
	if !byWrite(e.Action) {
		return "is not by a write operation of the catalogue"
	}
	if e.ToStatus != nil {
		from := domain.StatusNew
		if e.FromStatus != nil {
			from = *e.FromStatus
		}
		if !slices.ContainsFunc(domain.Transitions(), func(r domain.Transition) bool {
			return r.Op == e.Action && slices.Contains(r.From, from) && slices.Contains(r.To, *e.ToStatus)
		}) {
			return fmt.Sprintf("moves the task from %s to %s: a transition outside the table (02#13)", from, *e.ToStatus)
		}
	}
	if e.TaskID != nil {
		next := versions[*e.TaskID] + 1
		if e.Entity != domain.EntityTask { // a row on the task: its version stays (CM-4, 04#5)
			next = versions[*e.TaskID]
		}
		if e.TaskVersion == nil || *e.TaskVersion != next {
			return fmt.Sprintf("carries version %v after version %d: one event per change", e.TaskVersion, versions[*e.TaskID])
		}
		versions[*e.TaskID] = *e.TaskVersion
	}
	return ""
}

// byWrite reports whether action is a write operation of the catalogue, or attempt.stale_call, the
// one action that is not an operation (02#12, CL-9).
func byWrite(action string) bool {
	entry, ok := opEntry(action)
	return (ok && entry.Kind == ops.KindWrite) || action == ops.OpAttemptStaleCall
}

func opEntry(name string) (ops.Entry, bool) {
	i := slices.IndexFunc(ops.Catalogue(), func(e ops.Entry) bool { return e.Name == name })
	if i < 0 {
		return ops.Entry{}, false
	}
	return ops.Catalogue()[i], true
}

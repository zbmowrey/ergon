package harness_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport"
)

// agentToken is the token of agent-0, which each surface's core knows (harness.SignIn).
var agentToken = harness.TokenOf(harness.CountingID(900))

// call is one input of an operation as each surface takes it: the REST request and the tool's
// arguments. A write's idempotency key goes in REST's header and in the tool's arguments.
type call struct {
	op, method, path, body string
	args                   map[string]any
	key                    string
}

// row is one line of TS-6's table: an accepted call and, if the operation has input to refuse, a
// refused one; each row is also called with a token lacking its capability. ERG-1 exists first.
type row struct {
	accepted call
	refused  *call
	// before is made over both surfaces first, as its own operation (op): what the accepted call
	// needs, such as a closed task to reopen.
	before *call
}

// askedForGet is the question task.get's row lists with include=questions (ERG-2434).
func askedForGet() *call {
	c := questionRows()[ops.OpQuestionAsk].accepted
	c.key = "parity-get-ask"
	return &c
}

// moveRow is task.move's: ERG-2 just before ERG-1, then after a task that is not there.
func moveRow() row {
	return row{
		accepted: call{method: http.MethodPost, path: "/tasks/ERG-2/move", body: `{"before":"ERG-1","expected_version":1,"reason":"TS-6"}`, args: map[string]any{"task": "ERG-2", "before": "ERG-1", "expected_version": 1, "reason": "TS-6"}, key: "parity-move-1"},
		refused:  &call{method: http.MethodPost, path: "/tasks/ERG-2/move", body: `{"after":"ERG-404","expected_version":1}`, args: map[string]any{"task": "ERG-2", "after": "ERG-404", "expected_version": 1}, key: "parity-move-2"},
	}
}

// rows is TS-6's table, by operation (05#14: each operation on both surfaces has one).
func rows() map[string]row {
	get := func(path string, args map[string]any) call {
		return call{method: http.MethodGet, path: path, args: args}
	}
	r := map[string]row{
		ops.OpTaskCreate: {
			accepted: call{
				method: http.MethodPost, path: "/tasks", body: `{"title":"Parity","tags":["parity"],"reason":"TS-6"}`,
				args: map[string]any{"title": "Parity", "tags": []any{"parity"}, "reason": "TS-6"}, key: "parity-1",
			},
			refused: &call{method: http.MethodPost, path: "/tasks", body: `{"title":""}`, args: map[string]any{"title": ""}, key: "parity-2"},
		},
		ops.OpTaskUpdate: {
			accepted: call{
				method: http.MethodPatch, path: "/tasks/ERG-1", body: `{"title":"Parity","tags":["parity"],"owner_words":"words","expected_version":1,"reason":"TS-6"}`,
				args: map[string]any{"task": "ERG-1", "title": "Parity", "tags": []any{"parity"}, "owner_words": "words", "expected_version": 1, "reason": "TS-6"}, key: "parity-3",
			},
			refused: &call{
				method: http.MethodPatch, path: "/tasks/ERG-1", body: `{"status":"done","title":null}`,
				args: map[string]any{"task": "ERG-1", "status": "done", "title": nil}, key: "parity-4",
			},
		},
		ops.OpAttachmentAdd: {
			accepted: call{
				method: http.MethodPost, path: "/tasks/ERG-1/attachments", body: `{"kind":"commit","repo":"zbmowrey/ergon","ref":"0123abc","title":"Parity","reason":"TS-6"}`,
				args: map[string]any{"task": "ERG-1", "kind": "commit", "repo": "zbmowrey/ergon", "ref": "0123abc", "title": "Parity", "reason": "TS-6"}, key: "parity-5",
			},
			refused: &call{
				method: http.MethodPost, path: "/tasks/ERG-1/attachments", body: `{"kind":"commit","repo":"zbmowrey/ergon","ref":"main"}`,
				args: map[string]any{"task": "ERG-1", "kind": "commit", "repo": "zbmowrey/ergon", "ref": "main"}, key: "parity-6",
			},
		},
		ops.OpLinkAdd: {
			accepted: call{
				method: http.MethodPost, path: "/links", body: `{"from":"ERG-1","to":"ERG-2","kind":"supersedes","note":"v2","reason":"TS-6"}`,
				args: map[string]any{"from": "ERG-1", "to": "ERG-2", "kind": "supersedes", "note": "v2", "reason": "TS-6"}, key: "parity-link-1",
			},
			refused: &call{ // ERG-2 depends on ERG-1 (seed): the loop back is a cycle
				method: http.MethodPost, path: "/links", body: `{"from":"ERG-1","to":"ERG-2","kind":"depends_on"}`,
				args: map[string]any{"from": "ERG-1", "to": "ERG-2", "kind": "depends_on"}, key: "parity-link-2",
			},
		},
		ops.OpLinkRemove: {
			accepted: call{method: http.MethodDelete, path: "/links/{link}?reason=TS-6", args: map[string]any{"link": "{link}", "reason": "TS-6"}, key: "parity-link-3"},
			refused:  &call{method: http.MethodDelete, path: "/links/ERG-1", args: map[string]any{"link": "ERG-1"}, key: "parity-link-4"},
		},
		ops.OpTaskMove: moveRow(),
		ops.OpTaskDrop: {
			accepted: call{method: http.MethodPost, path: "/tasks/ERG-1/drop", body: `{"resolution":"duplicate","other_task":"ERG-2","reason":"TS-6"}`, args: map[string]any{"task": "ERG-1", "resolution": "duplicate", "other_task": "ERG-2", "reason": "TS-6"}, key: "parity-drop-1"},
			refused:  &call{method: http.MethodPost, path: "/tasks/ERG-1/drop", body: `{"resolution":"superseded","reason":"TS-6"}`, args: map[string]any{"task": "ERG-1", "resolution": "superseded", "reason": "TS-6"}, key: "parity-drop-2"},
		},
		ops.OpTaskGet: {
			before:   askedForGet(),
			accepted: get("/tasks/ERG-3?include=questions", map[string]any{"task": "ERG-3", "include": []any{"questions"}}),
			refused:  new(get("/tasks/ERG-404", map[string]any{"task": "ERG-404"})),
		},
		ops.OpTaskList: {
			accepted: get("/tasks?status_group=backlog&tag=parity&sort=-created_at&limit=5",
				map[string]any{"status_group": "backlog", "tags": []any{"parity"}, "order": "created_at", "direction": "desc", "limit": 5}),
			refused: new(get("/tasks?limit=-1", map[string]any{"limit": -1})),
		},
		ops.OpTaskHistory: {
			accepted: get("/tasks/ERG-1/history?limit=1", map[string]any{"task": "ERG-1", "limit": 1}),
			refused:  new(get("/tasks/ERG-404/history", map[string]any{"task": "ERG-404"})),
		},
		ops.OpEventList: {
			accepted: get("/events?after_seq=0&limit=2", map[string]any{"after_seq": 0, "limit": 2}),
			refused:  new(get("/events?after_seq=-1&limit=201", map[string]any{"after_seq": -1, "limit": 201})),
		},
		ops.OpActorList: {accepted: get("/actors", map[string]any{})},
		ops.OpActorMe:   {accepted: get("/actors/me", map[string]any{})},
		ops.OpLaneList:  {accepted: get("/lanes?include_archived=true", map[string]any{"include_archived": true})},
		ops.OpTagList: {
			accepted: get("/tags?limit=1", map[string]any{"limit": 1}),
			refused:  new(get("/tags?limit=201", map[string]any{"limit": 201})),
		},
		ops.OpMetaDescribe: {accepted: get("/meta", map[string]any{})},
	}
	for _, more := range []map[string]row{tagRows(), moveRows(), readyRows(), holdRows(), commentRows(), batchRows(), searchRows(), bundleRows(), attachmentRows(), queueRows(), questionRows(), flowRows()} {
		maps.Copy(r, more)
	}
	return r
}

// tagRows are task.tag's and task.untag's rows: a name in another case or with spaces is the
// task's tag (W2-27a).
func tagRows() map[string]row {
	return map[string]row{
		ops.OpTaskTag: {
			accepted: call{
				method: http.MethodPost, path: "/tasks/ERG-1/tag", body: `{"names":[" Parity","ui"],"reason":"TS-6"}`,
				args: map[string]any{"task": "ERG-1", "tags": []any{" Parity", "ui"}, "reason": "TS-6"}, key: "parity-tag-1",
			},
			refused: &call{
				method: http.MethodPost, path: "/tasks/ERG-1/tag", body: `{"names":["not ok"]}`,
				args: map[string]any{"task": "ERG-1", "tags": []any{"not ok"}}, key: "parity-tag-2",
			},
		},
		ops.OpTaskUntag: {
			accepted: call{
				method: http.MethodPost, path: "/tasks/ERG-1/untag", body: `{"names":["UI "],"reason":"TS-6"}`,
				args: map[string]any{"task": "ERG-1", "tags": []any{"UI "}, "reason": "TS-6"}, key: "parity-tag-3",
			},
			refused: &call{
				method: http.MethodPost, path: "/tasks/ERG-404/untag", body: `{"names":["ui"]}`,
				args: map[string]any{"task": "ERG-404", "tags": []any{"ui"}}, key: "parity-tag-4",
			},
		},
	}
}

// moveRows are task.close's and task.reopen's rows (T-23, T-24): ERG-1 is closed, then reopened;
// a close needs a reason, and an open task is not reopened.
func moveRows() map[string]row {
	closed := call{method: http.MethodPost, path: "/tasks/ERG-1/close", body: `{"reason":"TS-6"}`, args: map[string]any{"task": "ERG-1", "reason": "TS-6"}, key: "parity-close-1"}
	before := closed
	before.op, before.key = ops.OpTaskClose, "parity-close-0"
	return map[string]row{
		ops.OpTaskClose: {
			accepted: closed,
			refused:  &call{method: http.MethodPost, path: "/tasks/ERG-1/close", body: `{}`, args: map[string]any{"task": "ERG-1"}, key: "parity-close-2"},
		},
		ops.OpTaskReopen: {
			before:   &before,
			accepted: call{method: http.MethodPost, path: "/tasks/ERG-1/reopen", body: `{"ready":true,"reason":"TS-6"}`, args: map[string]any{"task": "ERG-1", "ready": true, "reason": "TS-6"}, key: "parity-reopen-1"},
			refused:  &call{method: http.MethodPost, path: "/tasks/ERG-2/reopen", body: `{}`, args: map[string]any{"task": "ERG-2"}, key: "parity-reopen-2"},
		},
	}
}

// readyRows are task.ready's and task.decide_approval's rows (T-03, T-13): ERG-2 needs approval, so
// it waits in needs_owner, and the owner's approval makes it ready; ERG-1 has no goal or lane.
func readyRows() map[string]row {
	readied := call{method: http.MethodPost, path: "/tasks/ERG-2/ready", body: `{"reason":"TS-6"}`, args: map[string]any{"task": "ERG-2", "reason": "TS-6"}, key: "parity-ready-1"}
	before := readied
	before.op, before.key = ops.OpTaskReady, "parity-ready-0"
	return map[string]row{
		ops.OpTaskReady: {
			accepted: readied,
			refused:  &call{method: http.MethodPost, path: "/tasks/ERG-1/ready", body: `{}`, args: map[string]any{"task": "ERG-1"}, key: "parity-ready-2"},
		},
		ops.OpTaskDecideApproval: {
			before:   &before,
			accepted: call{method: http.MethodPost, path: "/tasks/ERG-2/decide_approval", body: `{"decision":"approved","note":"TS-6","expected_version":2}`, args: map[string]any{"task": "ERG-2", "decision": "approved", "note": "TS-6", "expected_version": 2}, key: "parity-decide-1"},
			refused:  &call{method: http.MethodPost, path: "/tasks/ERG-1/decide_approval", body: `{"decision":"declined","expected_version":1}`, args: map[string]any{"task": "ERG-1", "decision": "declined", "expected_version": 1}, key: "parity-decide-2"},
		},
	}
}

// outcome is what TS-6 compares of an answer, never its bytes (MCP leaves nulls out, MCP-08).
type outcome struct {
	Accepted bool
	Code     string
	Fields   []string
}

// surface is one adapter over its own core: the cores start equal, so after the same calls
// their state must be equal too.
type surface struct {
	name domain.Surface
	h    harness.Core
	do   func(t *testing.T, token string, c call) outcome
	// ask is do with the answer too: the REST body or the tool's structured content, as JSON.
	ask func(t *testing.T, token string, c call) (outcome, map[string]any)
}

// TS-6 (03#5, 05#14) and S-09 criterion 2: each operation the catalogue offers on both REST and
// MCP, called by the same actor with the same input over each, makes the same change, writes the
// same events (apart from surface and request_id), sends the same signals and refuses with the
// same code and field codes, writing nothing; the answers may differ in shape.
func TestS09_AC2_BothSurfacesMakeTheSameChangeEventAndRefusal(t *testing.T) {
	table := rows()
	for _, e := range ops.Catalogue() {
		if !slices.Contains(e.Surfaces, domain.SurfaceAPI) || !slices.Contains(e.Surfaces, domain.SurfaceMCP) {
			if _, ok := table[e.Name]; ok {
				t.Errorf("TS-6 has a row for %s, which the catalogue does not offer on both REST and MCP", e.Name)
			}
			continue
		}
		r, ok := table[e.Name]
		if !ok {
			t.Errorf("TS-6 has no row for %s, which the catalogue offers on REST and MCP (PAR-no-row)", e.Name)
			continue
		}
		t.Run(e.Name, func(t *testing.T) { compare(t, e, r) })
	}
}

// step is one call of a row: what it is, the token it is made with, whether it is accepted, and
// whether it must leave the state as it was (a refusal, or a replay of the accepted call).
type step struct {
	what    string
	token   string
	c       *call
	want    bool
	nothing bool
}

// grantDispatch gives agent-0 the dispatch capability.
func grantDispatch(t *testing.T, h harness.Core) {
	t.Helper()
	caps := []domain.Capability{domain.CapRead, domain.CapProduce, domain.CapConsume, domain.CapDispatch}
	_, err := h.SaveActor(context.Background(), acceptOwner, ops.ActorSaveInput{Actor: domain.ActorSave{
		Handle: "agent-0", DisplayName: "Test agent", Kind: domain.ActorAgent, AgentKind: new("test"), Capabilities: caps,
	}})
	if err != nil {
		t.Fatalf("TS-6: grant dispatch: %v", err)
	}
}

// compare runs one row on a fresh pair of cores and compares them after each call.
func compare(t *testing.T, e ops.Entry, r row) {
	t.Helper()
	pair := [2]surface{restSurface(t), mcpSurface(t)}
	tokens, links, admins := [2]string{}, [2]seeded{}, [2]string{}
	for i, s := range pair {
		links[i] = seed(t, s.h)
		tokens[i] = harness.Token(t, s.h, "parity-lacks", domain.AllCapabilities(), harness.Without(e.Needs, e.Also))
		if e.Needs == domain.CapAdmin { // the owner's operations: agent-0 may produce, not decide
			admins[i] = harness.Token(t, s.h, domain.OwnerHandle, nil, domain.AllCapabilities())
		}
		if e.Needs == domain.CapDispatch { // the dispatcher's operations: agent-0 may dispatch too
			grantDispatch(t, s.h)
		}
	}
	token := agentToken
	if e.Needs == domain.CapAdmin {
		token = admins[0]
	}
	if tokens[0] != tokens[1] || links[0] != links[1] || admins[0] != admins[1] {
		t.Fatal("TS-6: the two cores issued different tokens or links; they no longer start equal")
	}
	r = r.naming(links[0])
	// A write's accepted call is sent again with its key: both surfaces replay the first answer
	// and write nothing (IK-4, P-02, W2-25).
	var replay *call
	if r.accepted.key != "" {
		replay = &r.accepted
	}
	for _, st := range []step{
		{"before", token, r.before, true, false},
		{"accepted", token, &r.accepted, true, false},
		{"replayed", token, replay, true, true},
		{"refused", token, r.refused, false, true},
		{"forbidden", tokens[0], &r.accepted, false, true},
	} {
		if st.c != nil {
			st.run(t, e.Name, pair)
		}
	}
}

// run makes the step's call over both surfaces and compares the answers and the state after.
func (st step) run(t *testing.T, op string, pair [2]surface) {
	t.Helper()
	before := [2]snapshot{snap(t, pair[0].h), snap(t, pair[1].h)}
	c := *st.c
	if c.op == "" {
		c.op = op
	}
	got := [2]outcome{pair[0].do(t, st.token, c), pair[1].do(t, st.token, c)}
	after := [2]snapshot{snap(t, pair[0].h), snap(t, pair[1].h)}
	if got[0].Accepted != st.want {
		t.Fatalf("%s %s over REST: %+v", st.what, op, got[0])
	}
	if !reflect.DeepEqual(got[0], got[1]) {
		t.Errorf("%s %s: REST answered %+v, MCP %+v", st.what, op, got[0], got[1])
	}
	for i, s := range pair {
		if st.nothing && !reflect.DeepEqual(before[i], after[i]) {
			t.Errorf("%s %s over %s changed something", st.what, op, s.name)
		}
	}
	for i, s := range pair {
		for _, ev := range after[i].events[len(before[i].events):] {
			if ev.Surface != s.name {
				t.Errorf("%s %s over %s wrote an event from surface %q", st.what, op, s.name, ev.Surface)
			}
		}
	}
	if a, b := after[0].lines(t), after[1].lines(t); !slices.Equal(a, b) {
		i := firstDiff(a, b)
		t.Fatalf("%s %s: the state differs after the call, first at line %d\nREST: %s\nMCP:  %s", st.what, op, i+1, lineAt(a, i), lineAt(b, i))
	}
}

// snapshot is a core's state as TS-6 compares it: every event, every task an event names, and
// every batch of signals.
type snapshot struct {
	events  []domain.Event
	tasks   []domain.Task
	signals [][]ops.Signal
}

// lines is the snapshot as JSON, one event, task or batch of signals a line, for a readable diff,
// without what differs by surface: the event's surface and request id.
func (s snapshot) lines(t *testing.T) []string {
	t.Helper()
	var out []string
	add := func(kind string, v any) {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, kind+" "+string(b))
	}
	for _, e := range s.events {
		e.Surface, e.RequestID = "", nil
		add("event", e)
	}
	for _, task := range s.tasks {
		add("task", task)
	}
	for _, b := range s.signals {
		add("signals", b)
	}
	return out
}

func firstDiff(a, b []string) int {
	i := 0
	for i < min(len(a), len(b)) && a[i] == b[i] {
		i++
	}
	return i
}

func lineAt(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "(nothing)"
}

var owner = domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI, RequestID: "ts6"}

func snap(t *testing.T, h harness.Core) snapshot {
	t.Helper()
	ctx := context.Background()
	var s snapshot
	page, err := h.ListEvents(ctx, owner, ops.EventFilter{Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	s.events = page.Events
	seen := map[string]bool{}
	for _, e := range s.events {
		if e.TaskID == nil || seen[e.TaskID.String()] {
			continue
		}
		seen[e.TaskID.String()] = true
		task, err := h.GetTask(ctx, owner, e.TaskID.String())
		if err != nil {
			t.Fatal(err)
		}
		s.tasks = append(s.tasks, task)
	}
	s.signals = h.Signals.Batches()
	return s
}

// configFor is the surfaces' config over h: the tokens h knows.
func configFor(h harness.Core) transport.Config { return transport.Config{Verify: h.Authenticate} }

// signedIn is a fresh core that knows agentToken.
func signedIn(t *testing.T) harness.Core {
	t.Helper()
	h := harness.NewCore(t)
	harness.SignIn(t, h, harness.CountingID(900))
	return h
}

// sessionHeaders is the session context sent on both surfaces, so the events carry it (A-2, MCP-13).
var sessionHeaders = map[string]string{transport.SessionRefHeader: "parity-session", transport.WorkerLabelHeader: "parity-worker"}

func restSurface(t *testing.T) surface {
	t.Helper()
	h := signedIn(t)
	api := rest.New(h.Core, configFor(h))
	ask := func(t *testing.T, token string, c call) (outcome, map[string]any) {
		t.Helper()
		res := restDo(t, api, token, c)
		var body map[string]any
		_ = json.Unmarshal(res.Body.Bytes(), &body) // a download's bytes are no JSON
		if res.Code < http.StatusBadRequest {
			return outcome{Accepted: true}, body
		}
		var p struct {
			Code   string      `json:"code"`
			Errors []fieldCode `json:"errors"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &p); err != nil {
			t.Fatalf("%s %s: not a problem document: %v", c.method, c.path, err)
		}
		return refusal(p.Code, p.Errors), body
	}
	return surface{name: domain.SurfaceAPI, h: h, ask: ask, do: outcomeOf(ask)}
}

// outcomeOf is a surface's do: its ask without the answer.
func outcomeOf(ask func(*testing.T, string, call) (outcome, map[string]any)) func(*testing.T, string, call) outcome {
	return func(t *testing.T, token string, c call) outcome {
		t.Helper()
		o, _ := ask(t, token, c)
		return o
	}
}

func restDo(t *testing.T, api http.Handler, token string, c call) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(c.method, rest.Prefix+c.path, strings.NewReader(c.body))
	req.Header.Set("Authorization", "Bearer "+token)
	if c.body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.key != "" {
		req.Header.Set("Idempotency-Key", c.key)
	}
	for k, v := range sessionHeaders {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	return rec
}

func mcpSurface(t *testing.T) surface {
	t.Helper()
	h := signedIn(t)
	srv := httptest.NewServer(mcp.New(h.Core, configFor(h)))
	t.Cleanup(srv.Close)
	sessions := map[string]*sdk.ClientSession{}
	ask := func(t *testing.T, token string, c call) (outcome, map[string]any) {
		t.Helper()
		cs, ok := sessions[token]
		if !ok {
			cs = connect(t, srv.URL, token)
			sessions[token] = cs
		}
		args := maps.Clone(c.args)
		if c.key != "" {
			args["idempotency_key"] = c.key
		}
		res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: mcp.ToolName(c.op), Arguments: args})
		if err != nil {
			t.Fatalf("%s: a protocol error: %v", c.op, err)
		}
		var body map[string]any
		if b, merr := json.Marshal(res.StructuredContent); merr == nil {
			_ = json.Unmarshal(b, &body)
		}
		return toolOutcome(t, res), body
	}
	return surface{name: domain.SurfaceMCP, h: h, ask: ask, do: outcomeOf(ask)}
}

// toolOutcome is a tool result as TS-6 compares it.
func toolOutcome(t *testing.T, res *sdk.CallToolResult) outcome {
	t.Helper()
	if !res.IsError {
		return outcome{Accepted: true}
	}
	var te struct {
		Code    string `json:"code"`
		Details struct {
			Fields []fieldCode `json:"fields"`
		} `json:"details"`
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &te); err != nil {
		t.Fatalf("%s: not a tool error: %v", b, err)
	}
	return refusal(te.Code, te.Details.Fields)
}

// fieldCode is one field a refusal names, as REST's errors and MCP's details.fields write it.
type fieldCode struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}

// refusal is a refused outcome: the code and the field codes, sorted.
func refusal(code string, fields []fieldCode) outcome {
	o := outcome{Code: code}
	for _, f := range fields {
		o.Fields = append(o.Fields, f.Field+":"+f.Code)
	}
	slices.Sort(o.Fields)
	return o
}

// bearer adds the token and the context headers to every request the SDK client sends.
type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	for k, v := range sessionHeaders {
		r.Header.Set(k, v)
	}
	return http.DefaultTransport.RoundTrip(r)
}

func connect(t *testing.T, url, token string) *sdk.ClientSession {
	t.Helper()
	client := sdk.NewClient(&sdk.Implementation{Name: "ts6", Version: "1"}, nil)
	cs, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint: url, HTTPClient: &http.Client{Transport: bearer{token: token}}, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

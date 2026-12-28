package noleak_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/tests"

	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/zbmowrey/ergon/bootstrap"
	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/rest"
)

// The no-leak suite (W2-43; S-20 criteria 1 and 2; E2.9; DOD-S-21), generated from the catalogue:
// every operation is called on each surface it is offered on, once accepted and several times
// refused, with marked owner's words in every text field and marked tokens as bearers. The log
// lines of the whole run (the framework's and the default logger's, at debug) and the body of
// every refusal must hold neither, and no event may hold a token. It reads no error format: it
// looks for the marks in the raw bytes.

// The marked owner's words: made up (DOD-S-21), and odd enough that wordsMark found anywhere means
// they leaked.
const (
	wordsMark   = "quince-ledger-of-ostrava"
	ownersWords = "Ask Mira about the " + wordsMark + " before Friday"
)

// leakBodies are the inputs an operation needs beyond its words to be accepted; every write also
// gets {"reason": words}. An operation not here is called with that alone; if that is refused,
// the suite fails until it is given a body.
func leakBodies() map[string]map[string]any {
	return map[string]map[string]any{
		ops.OpTaskCreate:         {"title": ownersWords, "description": ownersWords, "tags": []string{"leak-tag"}},
		ops.OpTaskUpdate:         {"description": ownersWords, "owner_words": ownersWords, "goal": ownersWords, "lane": "any", "requires_approval": true, "expected_version": 1},
		ops.OpTaskDecideApproval: {"decision": "approved", "note": ownersWords, "expected_version": 2},
		ops.OpReviewAccept:       {"note": ownersWords}, ops.OpReviewRequestChanges: {"note": ownersWords},
		ops.OpActorSave:          {"display_name": ownersWords, "kind": "agent", "agent_kind": "test", "capabilities": []string{"read"}},
		ops.OpLaneSave:           {"name": ownersWords, "description": ownersWords},
		ops.OpViewSave:           {"name": ownersWords, "kind": "list", "query": "q=" + url.QueryEscape(ownersWords)},
		ops.OpRunReport:          {"source": "leak", "run_id": "leak-1", "seq": 1, "job": ownersWords, "outcome": ownersWords, "state": "running", "started_at": "2026-01-05T09:00:00Z", "observed_at": "2026-01-05T09:00:00Z"},
		ops.OpAttachmentAdd:      {"kind": "link", "url": "https://example.com/leak", "title": ownersWords, "description": ownersWords},
		ops.OpTagUpdate:          {"description": ownersWords},
		ops.OpTaskTag:            {"names": []string{"leak-tag-2"}},
		ops.OpTaskUntag:          {"names": []string{"leak-tag"}},
		ops.OpCredentialIssue:    {"actor": "leak-reader", "name": ownersWords, "scopes": []string{"read"}},
		ops.OpEventList:          {"after_seq": 0},
		ops.OpSettingSet:         {"value": 45},
		ops.OpAdminRedact:        {"entity": "task", "id": "{task}", "field": "description"},
		ops.OpLinkAdd:            {"from": "{task}", "to": "{other}", "kind": "follow_up_of", "note": ownersWords},
		ops.OpAttemptFinish:      {"outcome": "partial", "summary": ownersWords, "next": ownersWords, "result_raw": ownersWords, "findings": []string{ownersWords}},
		ops.OpTaskDrop:           {"resolution": "duplicate", "other_task": "{other}"},
		ops.OpTaskMove:           {"after": "{other}", "expected_version": "{version}"},
		ops.OpCommentAdd:         {"kind": "learned", "body": ownersWords},
		ops.OpCommentEdit:        {"body": ownersWords, "expected_version": 1},
		ops.OpTaskCreateBatch:    {"items": []any{map[string]any{"local_name": "leak", "title": ownersWords, "description": ownersWords}}},
		ops.OpTaskSearch:         {"q": ownersWords},
		ops.OpAttachmentUpload:   {"file_name": "leak.txt", "text": ownersWords},
		ops.OpAttachmentUpdate:   {"title": ownersWords, "description": ownersWords},
		ops.OpQueueClaim:         {"task": "{ready}", "worker_label": ownersWords},
		ops.OpAttemptStart:       {"worker_label": ownersWords, "model": "leak"},
		ops.OpAttemptHeartbeat:   {"progress_note": ownersWords},
		ops.OpQuestionAsk:        {"body": ownersWords, "recommendation": ownersWords, "blocking": false},
		ops.OpQuestionAnswer:     {"answer": ownersWords, "revision": true},
		ops.OpQuestionWithdraw:   {"note": ownersWords},
		ops.OpAttemptNudge:       {"kind": "nudge", "note": ownersWords},
		ops.OpAttemptRecordUsage: {"input_tokens": 12, "cost_usd": "0.10", "usage_detail": map[string]any{"words": ownersWords}},
	}
}

// leakToolArgs are tool arguments, by the l.paths row they name, where REST's accepted call used up
// the row the body names: the link REST added, or removed.
func leakToolArgs() map[string]map[string]string {
	return map[string]map[string]string{
		ops.OpLinkAdd: {"to": "task", "from": "other"}, ops.OpLinkRemove: {"link": "link2"}, ops.OpTaskDrop: {"task": "other", "other_task": "task"},
		ops.OpTaskClose: {"task": "other"}, ops.OpTaskReopen: {"task": "other"}, ops.OpTaskReady: {"task": "other"}, ops.OpTaskDecideApproval: {"task": "other"},
		ops.OpTaskUnready: {"task": "other"}, ops.OpTaskBlock: {"task": "other"}, ops.OpTaskUnblock: {"task": "other"},
		ops.OpQueueClaim: {"task": "ready2"}, ops.OpAttemptRelease: {"attempt": "attempt2"}, ops.OpAttemptFinish: {"attempt": "attempt4"},
		ops.OpReviewAccept: {"task": "review2"}, ops.OpReviewRequestChanges: {"task": "review4"},
		ops.OpQuestionWithdraw: {"question": "question3"},
	}
}

// leakRestPaths are path values, by the l.paths row they name, for an operation whose REST call
// must not use the row another operation's call needs: a finish ends its attempt.
func leakRestPaths() map[string]map[string]string {
	return map[string]map[string]string{
		ops.OpAttemptFinish: {"attempt": "attempt3"}, ops.OpReviewAccept: {"task": "review1"}, ops.OpReviewRequestChanges: {"task": "review3"},
		ops.OpQuestionWithdraw: {"question": "question2"}, ops.OpTaskDelete: {"task": "gone"},
	}
}

// leakToolNames are body members a tool names otherwise, by operation: REST's names is MCP's
// tags (decision W2-27c).
func leakToolNames() map[string]map[string]string {
	return map[string]map[string]string{ops.OpTaskTag: {"names": "tags"}, ops.OpTaskUntag: {"names": "tags"}}
}

// leakUICalls call an operation offered on neither REST nor MCP the way the dashboard does. It
// takes no caller input, so it has no refusal to make.
func leakUICalls() map[string]func(l *leakRun) *webtest.Response {
	return map[string]func(l *leakRun) *webtest.Response{
		ops.OpTaskCount: func(l *leakRun) *webtest.Response {
			user := l.client.Create(factories.User)
			return l.client.ActingAs(&user).Get("/tasks")
		},
		// The views' dashboard-only writes (W6-03): each takes a different built-in view so the
		// order the suite calls them in does not matter. view.save is on REST (W6-03d, leakBodies).
		ops.OpViewDelete: func(l *leakRun) *webtest.Response {
			return l.dashboard("/views/00000000-0000-4000-8000-000000000201/delete", url.Values{})
		},
		ops.OpViewSetDefault: func(l *leakRun) *webtest.Response {
			return l.dashboard("/views/00000000-0000-4000-8000-000000000202/default", url.Values{})
		},
		ops.OpViewMove: func(l *leakRun) *webtest.Response {
			return l.dashboard("/views/00000000-0000-4000-8000-000000000203/move", url.Values{"position": {"5"}})
		},
	}
}

// dashboard posts a form as a signed-in user, the way the dashboard does.
func (l *leakRun) dashboard(path string, form url.Values) *webtest.Response {
	user := l.client.Create(factories.User)
	return l.client.ActingAs(&user).WithoutRedirects().Post(path, form)
}

var pathParam = regexp.MustCompile(`\{([a-z]+)\}`)

// leakRunSize is how many operations one run calls: each write costs its actor about eight writes,
// and one application's rate allows an actor 300 writes a minute (04#11), so the catalogue is called
// in parts, each part on its own application (W4-06).
const leakRunSize = 31

func TestS20_AC1_S20_AC2_NoTokenOrOwnersWordsInLogsOrErrors(t *testing.T) {
	for part := range slices.Chunk(ops.Catalogue(), leakRunSize) {
		t.Run(part[0].Name, func(t *testing.T) {
			l := newLeakRun(t)
			l.setUp()
			for _, e := range part {
				l.operation(e)
			}
			l.eventsHoldNoToken()
			l.logsHoldNothing()
			t.Logf("calls per operation (accepted, refused): %v; log lines: %d", l.got, len(l.sink.All(t)))
		})
	}
}

// leakRun is one run of the suite: the application, its captured log lines, the marked tokens and
// what each operation got.
type leakRun struct {
	t       *testing.T
	client  *laraveltest.Client
	sink    *tests.Lines
	owner   string
	secrets []string
	lacking map[domain.Capability]string
	paths   map[string]string
	tools   map[string][]string // each MCP tool's argument names
	got     map[string][2]int   // per operation: calls accepted, calls refused
	bearer  string              // who makes the operation under test: the owner, or the reviewer for a review
	setup   string              // the secret of the agent that hands work in for review, off the owner's write rate
}

func newLeakRun(t *testing.T) *leakRun {
	t.Helper()
	sink := &tests.Lines{}
	logger := slog.New(web.LogHandler(slog.NewJSONHandler(sink, &slog.HandlerOptions{Level: slog.LevelDebug})))
	previous := slog.Default()
	slog.SetDefault(logger) // as the served application does (App.Run)
	t.Cleanup(func() { slog.SetDefault(previous) })
	opts := bootstrap.Options()
	opts.Logger = logger
	client := laraveltest.New(t, opts,
		laraveltest.Env(map[string]string{
			"APP_ENV": "testing", "APP_DEBUG": "true", "BROADCAST_CONNECTION": "discard", "CACHE_STORE": "memory",
			"QUEUE_CONNECTION": "sync", "SESSION_DRIVER": "memory", "OTEL_SDK_DISABLED": "true", "BCRYPT_ROUNDS": "4",
		}),
		laraveltest.RefreshDatabase)
	owner := strings.TrimSpace(client.Command("credential:owner-token").AssertSuccessful().Stdout)
	return &leakRun{
		t: t, client: client, sink: sink, owner: owner,
		secrets: []string{owner, domain.NewSecret([32]byte{0x51, 0x4e})},
		lacking: map[domain.Capability]string{}, got: map[string][2]int{},
	}
}

// setUp makes, through the API, the rows the operations' paths name and the tokens that lack a
// capability; their text fields carry the words too.
// closedTask files a task and closes it, for task.delete, which takes only a closed task (DL-1).
func (l *leakRun) closedTask() string {
	key := fmt.Sprint(l.must(http.MethodPost, "/api/v1/tasks", map[string]any{"title": ownersWords})["key"])
	l.must(http.MethodPost, "/api/v1/tasks/"+key+"/close", map[string]any{"reason": ownersWords})
	return key
}

func (l *leakRun) setUp() {
	for _, a := range []struct {
		handle string
		caps   []string
	}{{"leak-reader", []string{"read"}}, {"leak-producer", []string{"produce"}}} { // the producer last: it lacks read
		handle, caps := a.handle, a.caps
		l.must(http.MethodPut, "/api/v1/actors/"+handle, map[string]any{
			"display_name": ownersWords, "kind": "agent", "agent_kind": "test", "capabilities": caps,
		})
		issued := l.must(http.MethodPost, "/api/v1/credentials", map[string]any{"actor": handle, "name": "leak", "scopes": caps, "reason": ownersWords})
		l.secrets = append(l.secrets, issued["secret"].(string)) //nolint:forcetypeassert // checked by the run: a panic names it
	}
	l.lacking[domain.CapRead] = l.secrets[len(l.secrets)-1]
	for _, c := range domain.AllCapabilities() {
		if c != domain.CapRead {
			l.lacking[c] = l.secrets[len(l.secrets)-2]
		}
	}
	spare := l.must(http.MethodPost, "/api/v1/credentials", map[string]any{"actor": domain.OwnerHandle, "name": "leak-spare", "scopes": []string{"read"}})
	task := l.must(http.MethodPost, "/api/v1/tasks", map[string]any{"title": ownersWords, "tags": []string{"leak-tag"}})
	other := l.must(http.MethodPost, "/api/v1/tasks", map[string]any{"title": ownersWords, "goal": ownersWords, "lane": "any", "requires_approval": true})
	link := l.must(http.MethodPost, "/api/v1/links", map[string]any{"from": task["key"], "to": other["key"], "kind": "depends_on", "note": ownersWords})
	link2 := l.must(http.MethodPost, "/api/v1/links", map[string]any{"from": task["key"], "to": other["key"], "kind": "supersedes"})
	stored := l.file(task["key"])
	comment := l.must(http.MethodPost, "/api/v1/tasks/"+task["key"].(string)+"/comments", map[string]any{"body": "to edit"}) //nolint:forcetypeassert // as above
	ready, ready2, held, held2 := l.readyTask(), l.readyTask(), l.heldAttempt(), l.heldAttempt()
	held3, held4 := l.heldAttempt(), l.heldAttempt()
	review1, review2, review3, review4 := l.reviewTask(), l.reviewTask(), l.reviewTask(), l.reviewTask()
	l.paths = map[string]string{"ready": ready, "ready2": ready2, "attempt": held, "attempt2": held2, "attempt3": held3, "attempt4": held4, "review1": review1, "review2": review2, "review3": review3, "review4": review4, "task": task["key"].(string), "other": other["key"].(string), "link": link["id"].(string), "link2": link2["id"].(string), "attachment": stored["id"].(string), "comment": comment["id"].(string), "actor": "leak-agent", "lane": "leak-lane", "tag": "leak-tag", "credential": spare["id"].(string), "key": "dashboard.refresh_seconds"} //nolint:forcetypeassert // as above
	l.paths["gone"] = l.closedTask()
	for _, name := range []string{"question", "question2", "question3"} { // not blocking: the task stays in the inbox
		asked := l.must(http.MethodPost, "/api/v1/tasks/"+l.paths["task"]+"/questions", map[string]any{"body": ownersWords, "blocking": false})
		l.paths[name] = fmt.Sprint(asked["key"])
	}
	l.tools = map[string][]string{}
	_, list := l.mcp(l.owner, "tools/list", map[string]any{})
	for _, tool := range list["result"].(map[string]any)["tools"].([]any) { //nolint:forcetypeassert // as above
		var def struct {
			Name   string `json:"name"`
			Schema struct {
				Required []string `json:"required"`
			} `json:"inputSchema"`
		}
		remarshal(l.t, tool, &def)
		// The arguments that name a row are required (a task's lane is optional, and is not one).
		l.tools[def.Name] = def.Schema.Required
	}
}

// operation calls e on each surface it is offered on and checks it was accepted and refused.
func (l *leakRun) operation(e ops.Entry) {
	l.bearer = l.bearerFor(e.Name)
	body := map[string]any{}
	maps.Copy(body, leakBodies()[e.Name])
	for name, v := range body { // "{task}" names a row setUp made, as a path does
		if v == "{version}" { // the version task holds now, for a write that must send it (04#5)
			body[name] = l.must(http.MethodGet, "/api/v1/tasks/"+l.paths["task"], nil)["version"]
			continue
		}
		if s, ok := v.(string); ok && pathParam.MatchString(s) {
			body[name] = l.paths[strings.Trim(s, "{}")]
		}
	}
	if e.Kind == ops.KindWrite {
		body["reason"] = ownersWords
	}
	i := slices.IndexFunc(rest.Routes(), func(r rest.Route) bool { return r.Op == e.Name })
	if i >= 0 {
		l.restCalls(e, rest.Routes()[i], body)
	}
	if slices.Contains(e.Surfaces, domain.SurfaceMCP) {
		l.toolCalls(e, body)
	}
	if call, ok := leakUICalls()[e.Name]; ok && i < 0 {
		l.count(e.Name, call(l), nil)
	}
	got := l.got[e.Name]
	if got[0] == 0 {
		l.t.Errorf("%s: no call was accepted; give it an input in leakBodies or leakUICalls", e.Name)
	}
	if got[1] == 0 && (i >= 0 || slices.Contains(e.Surfaces, domain.SurfaceMCP)) {
		l.t.Errorf("%s: no call was refused", e.Name)
	}
}

func (l *leakRun) restCalls(e ops.Entry, rt rest.Route, body map[string]any) {
	values := maps.Clone(l.paths)
	for p, v := range leakRestPaths()[e.Name] {
		values[p] = l.paths[v]
	}
	path := l.path(rt.Path, values)
	raw := jsonOf(l.t, body)
	if rt.Method == http.MethodGet {
		raw = nil
	}
	refusals := map[string][]byte{"wrong types": jsonOf(l.t, wrapped(body)), "too long": jsonOf(l.t, longer(body)), "not JSON": []byte(`{"reason": "` + ownersWords)}
	if rt.Method == http.MethodGet {
		refusals = map[string][]byte{}
	}
	refusals["over the limit"] = bytes.Repeat([]byte(ownersWords), int(rt.Limit.Body)/len(ownersWords)+1)
	l.count(e.Name, l.send(rt.Method, path, l.bearer, raw), raw)
	for _, bearer := range []string{l.secrets[2], "ergon_" + ownersWords, l.lacking[e.Needs]} {
		l.count(e.Name, l.send(rt.Method, path, bearer, raw), raw)
	}
	for _, b := range refusals {
		l.count(e.Name, l.send(rt.Method, path, l.bearer, b), b)
	}
	if missing := l.path(rt.Path, map[string]string{"task": "ERG-99999", "actor": "leak-none", "lane": "leak-none", "tag": "leak-none", "credential": domain.OwnerActorID().String(), "key": "leak.none", "link": domain.OwnerActorID().String(), "attachment": domain.OwnerActorID().String(), "attempt": domain.OwnerActorID().String(), "question": "Q-99999", "comment": domain.OwnerActorID().String()}); missing != path {
		l.count(e.Name, l.send(rt.Method, missing, l.bearer, raw), raw)
	}
}

func (l *leakRun) toolCalls(e ops.Entry, body map[string]any) {
	name := mcp.ToolName(e.Name)
	args := l.toolArgs(e, name, body)
	call := func(a map[string]any) map[string]any {
		if e.Kind == ops.KindWrite { // a fresh key for each new write (IK-1)
			a = maps.Clone(a)
			a["idempotency_key"] = tests.FreshKey()
		}
		return map[string]any{"name": name, "arguments": a}
	}
	if _, ok := args["expected_version"]; ok { // REST's accepted call moved the version on
		args["expected_version"] = l.must(http.MethodGet, l.path("/tasks/{task}", l.paths), nil)["version"]
		if e.Name == ops.OpTaskDecideApproval {
			args["expected_version"] = l.must(http.MethodGet, l.path("/tasks/{other}", l.paths), nil)["version"]
		}
		if e.Name == ops.OpCommentEdit { // the comment's own version: REST's edit made it 2
			args["expected_version"] = 2
		}
	}
	accepted, msg := l.mcp(l.bearer, "tools/call", call(args))
	if res, _ := msg["result"].(map[string]any); res == nil || res["isError"] == true {
		l.t.Errorf("%s: refused with %.300s", name, accepted.Body)
	} else {
		l.count(e.Name, accepted, nil)
	}
	for _, bearer := range []string{l.secrets[2], "ergon_" + ownersWords, l.lacking[e.Needs]} {
		res, _ := l.mcp(bearer, "tools/call", call(args))
		l.count(e.Name, res, nil)
	}
	for _, a := range []map[string]any{wrapped(args), longer(args)} {
		res, _ := l.mcp(l.bearer, "tools/call", call(a))
		l.count(e.Name, res, nil)
	}
	broken := `{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": "` + name + `", "arguments": {"reason": "` + ownersWords
	l.count(e.Name, l.send(http.MethodPost, "/mcp", l.bearer, []byte(broken)), nil)
}

// toolArgs is the body of REST's call as the tool takes it, on rows that call has not used up.
func (l *leakRun) toolArgs(e ops.Entry, name string, body map[string]any) map[string]any {
	args := maps.Clone(body)
	for _, p := range l.tools[name] {
		if v, ok := l.paths[p]; ok {
			args[p] = v
		}
	}
	for p, v := range leakToolArgs()[e.Name] { // where REST's accepted call used the row up
		args[p] = l.paths[v]
	}
	for rest, tool := range leakToolNames()[e.Name] {
		args[tool] = args[rest]
		delete(args, rest)
	}
	return args
}

// count records one call: a refusal (a 4xx or 5xx, or an MCP tool error) must hold no mark; an
// accepted answer may hold the words it was given, never a token.
func (l *leakRun) count(op string, res *webtest.Response, _ []byte) {
	got := l.got[op]
	refused := res.Status >= http.StatusBadRequest || strings.Contains(res.Body, `"isError":true`)
	marks := l.secrets
	if refused {
		got[1]++
		marks = append([]string{wordsMark}, marks...)
	} else if res.Status < http.StatusBadRequest {
		got[0]++
	}
	l.got[op] = got
	answer := fmt.Sprint(res.Header) + res.Body
	for _, m := range marks {
		if strings.Contains(answer, m) || strings.Contains(answer, strings.TrimPrefix(m, "ergon_")) {
			l.t.Errorf("%s: an answer (%d) holds a mark %.12s…: %.300s", op, res.Status, m, res.Body)
		}
	}
}

func (l *leakRun) eventsHoldNoToken() {
	res := l.send(http.MethodGet, "/api/v1/events?after=0", l.owner, nil)
	if res.Status != http.StatusOK || !strings.Contains(res.Body, wordsMark) {
		l.t.Fatalf("event.list: %d %.300s", res.Status, res.Body)
	}
	for _, s := range l.secrets {
		if strings.Contains(res.Body, strings.TrimPrefix(s, "ergon_")) {
			l.t.Errorf("an event holds a token %.12s…", s)
		}
	}
}

func (l *leakRun) logsHoldNothing() {
	all := l.sink.All(l.t)
	if len(all) < len(l.got)*5 {
		l.t.Fatalf("only %d log lines were captured: the suite would pass on nothing", len(all))
	}
	for _, line := range all {
		text := fmt.Sprint(line)
		for _, m := range append([]string{wordsMark}, l.secrets...) {
			if strings.Contains(text, strings.TrimPrefix(m, "ergon_")) {
				l.t.Errorf("a log line holds a mark %.12s…: %.300s", m, text)
			}
		}
	}
}

// waitRe finds how long the owner's rate says to wait.
var waitRe = regexp.MustCompile(`rate_limited.*?retry_after_seconds\\?":(\d+)`)

// send calls once. The owner's calls in a run fill most of its 300 writes a minute (S-08), so a call
// the owner makes over the rate waits as told and goes again: the suite keeps under the production
// rate and takes a window's wait when it is full (W4-09d).
func (l *leakRun) send(method, path, bearer string, body []byte) *webtest.Response {
	res := l.sendOnce(method, path, bearer, body)
	for range 2 {
		m := waitRe.FindStringSubmatch(res.Body)
		if bearer != l.owner || m == nil || !strings.Contains(res.Body, "write") {
			break
		}
		secs, _ := strconv.Atoi(m[1])
		time.Sleep(time.Duration(secs+1) * time.Second)
		res = l.sendOnce(method, path, bearer, body)
	}
	return res
}

func (l *leakRun) sendOnce(method, path, bearer string, body []byte) *webtest.Response {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", "2025-11-25")
	req.Header.Set("Authorization", "Bearer "+bearer)
	if method != http.MethodGet {
		req.Header.Set("Idempotency-Key", tests.FreshKey()) // a fresh key for each new write (IK-1)
	}
	return l.client.Do(req)
}

// must sends an owner's call that has to be accepted, and returns its answer.
func (l *leakRun) must(method, path string, body map[string]any) map[string]any {
	res := l.send(method, path, l.owner, jsonOf(l.t, body))
	if res.Status >= http.StatusBadRequest {
		l.t.Fatalf("set-up %s %s: %d %.300s", method, path, res.Status, res.Body)
	}
	return tests.Decode(l.t, res)
}

// readyTask is the key of a new ready task, for a claim to take (W4-01).
// leak-setup files and readies it, so the owner's writes stay under the write rate (W2-15h).
func (l *leakRun) readyTask() string {
	made := l.postAs(l.reviewer(), "/api/v1/tasks", map[string]any{"title": ownersWords, "goal": ownersWords, "lane": "any"})
	key := fmt.Sprint(made["key"])
	l.postAs(l.setup, "/api/v1/tasks/"+key+"/ready", map[string]any{"reason": ownersWords})
	return key
}

// postAs sends a set-up write as bearer, which must be accepted, and returns its answer.
func (l *leakRun) postAs(bearer, path string, body map[string]any) map[string]any {
	res := l.send(http.MethodPost, path, bearer, jsonOf(l.t, body))
	if res.Status >= http.StatusBadRequest {
		l.t.Fatalf("set-up %s: %d %.300s", path, res.Status, res.Body)
	}
	return tests.Decode(l.t, res)
}

// reviewTask is the key of a task handed in for review, for the review operations (W4-07). An agent
// of its own, leak-setup, files, claims and finishes it, and the review operations are called as
// that agent too (it holds admin, which lets it review its own work): rates count the actor, and
// the owner's writes sit near the write rate (W2-15h).
// bearerFor is who makes the calls of an operation: the owner, but leak-setup for a review (it holds
// admin), because the owner's writes sit near the write rate (W2-15h).
func (l *leakRun) bearerFor(op string) string {
	if op == ops.OpReviewAccept || op == ops.OpReviewRequestChanges {
		return l.reviewer()
	}
	return l.owner
}

// reviewer is the secret of leak-setup, made once.
func (l *leakRun) reviewer() string {
	if l.setup == "" {
		caps := []string{"read", "produce", "consume", "admin", "dispatch", "relay"}
		l.must(http.MethodPut, "/api/v1/actors/leak-setup", map[string]any{"display_name": "leak-setup", "kind": "agent", "agent_kind": "test", "capabilities": caps})
		l.setup = fmt.Sprint(l.must(http.MethodPost, "/api/v1/credentials", map[string]any{"actor": "leak-setup", "name": "leak", "scopes": caps})["secret"])
		l.secrets = append(l.secrets, l.setup)
	}
	return l.setup
}

func (l *leakRun) reviewTask() string {
	as := func(path string, body map[string]any) map[string]any { return l.postAs(l.reviewer(), path, body) }
	made := as("/api/v1/tasks", map[string]any{"title": ownersWords, "goal": ownersWords, "lane": "any", "review_required": true})
	as("/api/v1/tasks/"+fmt.Sprint(made["key"])+"/ready", map[string]any{})
	held, _ := as("/api/v1/queue/claim", map[string]any{"task": made["key"]})["attempt"].(map[string]any)
	as("/api/v1/attempts/"+fmt.Sprint(held["id"])+"/finish", map[string]any{"outcome": "done", "summary": ownersWords})
	return fmt.Sprint(made["key"])
}

// heldAttempt is the id of the owner's attempt on a new ready task, for the attempt operations.
func (l *leakRun) heldAttempt() string {
	held, _ := l.must(http.MethodPost, "/api/v1/queue/claim", map[string]any{"task": l.readyTask()})["attempt"].(map[string]any)
	return fmt.Sprint(held["id"])
}

// file stores the owner's words as a file on task, so the attachment operations have bytes to read.
func (l *leakRun) file(task any) map[string]any {
	res := l.send(http.MethodPost, fmt.Sprintf("/api/v1/tasks/%v/attachments/upload?file_name=leak.txt", task), l.owner, []byte(ownersWords))
	if res.Status != http.StatusCreated {
		l.t.Fatalf("set-up upload: %d %.300s", res.Status, res.Body)
	}
	return tests.Decode(l.t, res)
}

func (l *leakRun) mcp(bearer, method string, params any) (*webtest.Response, map[string]any) {
	res := l.send(http.MethodPost, "/mcp", bearer, jsonOf(l.t, map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}))
	if res.Status != http.StatusOK {
		return res, nil
	}
	return res, tests.Decode(l.t, res)
}

func (l *leakRun) path(route string, values map[string]string) string {
	return rest.Prefix + pathParam.ReplaceAllStringFunc(route, func(p string) string {
		v, ok := values[strings.Trim(p, "{}")]
		if !ok {
			l.t.Fatalf("%s: give the no-leak suite a value for %s", route, p)
		}
		return v
	})
}

// wrapped is body with each string put in a list: the wrong type, carrying the words.
func wrapped(body map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range body {
		if s, ok := v.(string); ok {
			v = []string{s}
		}
		out[k] = v
	}
	return out
}

// longer is body with each string made far longer than any field allows.
func longer(body map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range body {
		if s, ok := v.(string); ok {
			v = strings.Repeat(s+" ", 4000)
		}
		out[k] = v
	}
	return out
}

func jsonOf(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func remarshal(t *testing.T, from, to any) {
	t.Helper()
	if err := json.Unmarshal(jsonOf(t, from), to); err != nil {
		t.Fatal(err)
	}
}

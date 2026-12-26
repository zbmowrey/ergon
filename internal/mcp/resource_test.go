package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/transport"
)

// readJSON reads a resource and decodes its one JSON text.
func readJSON(t *testing.T, cs *sdk.ClientSession, uri string) (any, error) {
	t.Helper()
	res, err := cs.ReadResource(context.Background(), &sdk.ReadResourceParams{URI: uri})
	if err != nil {
		return nil, err
	}
	if len(res.Contents) != 1 || res.Contents[0].MIMEType != "application/json" || res.Contents[0].URI != uri {
		t.Fatalf("%s: %+v", uri, res.Contents)
	}
	var v any
	if err := json.Unmarshal([]byte(res.Contents[0].Text), &v); err != nil {
		t.Fatal(err)
	}
	return v, nil
}

// TestResourcesAnswerAsTheirTools: each resource of 05#11 built so far answers exactly what its
// read tool answers with default arguments (MCP-15); a task that is not there is the protocol's
// "Resource not found"; reading writes no event.
func TestResourcesAnswerAsTheirTools(t *testing.T) {
	cs, _, err := connect(t, agentToken)
	if err != nil {
		t.Fatal(err)
	}
	if res := call(t, cs, "task_create", map[string]any{"title": "Seen by URI", "scope": "This", "idempotency_key": "k-1"}); res.IsError {
		t.Fatal(res)
	}
	if res := call(t, cs, "question_ask", map[string]any{"task": "ERG-1", "body": "Which one?", "idempotency_key": "k-2"}); res.IsError {
		t.Fatal(res)
	}
	events := call(t, cs, "event_list", map[string]any{}).StructuredContent
	for _, c := range []struct {
		uri, tool string
		args      map[string]any
	}{
		{"ergon://tasks/ERG-1", "task_get", map[string]any{"task": "ERG-1", "view": "summary"}},
		{"ergon://tasks/ERG-1/bundle", "task_bundle", map[string]any{"task": "ERG-1"}},
		{"ergon://questions/open", "question_list", map[string]any{}},
		{"ergon://meta", "meta_describe", map[string]any{"part": "index"}},
	} {
		got, err := readJSON(t, cs, c.uri)
		if err != nil {
			t.Fatalf("%s: %v", c.uri, err)
		}
		var want any
		remarshal(t, call(t, cs, c.tool, c.args).StructuredContent, &want)
		if a, b := mustJSON(t, got), mustJSON(t, want); a != b {
			t.Errorf("%s\n got %s\nwant %s", c.uri, a, b)
		}
	}
	if after := call(t, cs, "event_list", map[string]any{}).StructuredContent; mustJSON(t, after) != mustJSON(t, events) {
		t.Error("reading resources wrote an event")
	}
	for _, uri := range []string{"ergon://tasks/ERG-9", "ergon://tasks/ERG-9/bundle"} {
		_, err := readJSON(t, cs, uri)
		var wire *jsonrpc.Error
		if !errors.As(err, &wire) || wire.Code != jsonrpc.CodeInvalidParams || wire.Message != "Resource not found" {
			t.Errorf("%s: %v", uri, err)
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestE3_3AWorkerTokenListsOnlyWhatAWorkerMayUse: E3.3 in process. A worker's token (read and
// consume, 05#15) lists exactly the tools those allow and none that need produce, dispatch, relay
// or admin, each within 64 characters with Claude Code's prefix (05#15); it sees the resources and
// the prompts to read and to work, not file_task, which it may not get, nor owner_queue. The owner
// sees every prompt and the resources of 05#11; a token that only consumes sees work_task alone.
func TestE3_3AWorkerTokenListsOnlyWhatAWorkerMayUse(t *testing.T) {
	h := harness.NewCore(t)
	c := transport.Config{Verify: h.Authenticate}
	srv := httptest.NewServer(mcp.New(h.Core, c))
	t.Cleanup(srv.Close)
	worker := []domain.Capability{domain.CapRead, domain.CapConsume}
	cs := session(t, srv.URL, harness.Token(t, h, "worker", worker, worker))
	if got, want := toolNames(t, cs), allowedTools(worker); !slices.Equal(got, want) {
		t.Errorf("a worker lists %v, want %v", got, want)
	}
	if names := promptNames(t, cs); !slices.Equal(names, []string{"brief", "triage", "work_task"}) {
		t.Errorf("a worker's prompts: %v", names)
	}
	_, err := cs.GetPrompt(context.Background(), &sdk.GetPromptParams{Name: "file_task", Arguments: map[string]string{"words": "x"}})
	if err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("file_task for a worker: %v", err)
	}
	owner := ownerSession(t)
	if names := promptNames(t, owner); !slices.Equal(names, []string{"brief", "file_task", "owner_queue", "triage", "work_task"}) {
		t.Errorf("the owner's prompts: %v", names)
	}
	for _, s := range []*sdk.ClientSession{cs, owner} {
		if uris := resourceURIs(t, s); !slices.Equal(uris, []string{"ergon://attachments/{id}", "ergon://meta", "ergon://questions/open", "ergon://tasks/{task}", "ergon://tasks/{task}/bundle"}) {
			t.Errorf("resources: %v", uris)
		}
	}
	consume := []domain.Capability{domain.CapConsume}
	nothing := session(t, srv.URL, harness.Token(t, h, "consumer", consume, consume))
	if uris, names := resourceURIs(t, nothing), promptNames(t, nothing); len(uris) != 0 || !slices.Equal(names, []string{"work_task"}) {
		t.Errorf("a token without read sees %v %v", uris, names)
	}
}

// toolNames is the sorted names cs lists, each checked against the client's 64-character limit.
func toolNames(t *testing.T, cs *sdk.ClientSession) []string {
	t.Helper()
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		if len("mcp__ergon__"+tool.Name) > 64 {
			t.Errorf("%s passes the client's 64-character limit", tool.Name)
		}
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	return names
}

// resourceURIs is the sorted URIs and URI templates cs lists.
func resourceURIs(t *testing.T, cs *sdk.ClientSession) []string {
	t.Helper()
	res, err := cs.ListResources(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := cs.ListResourceTemplates(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var uris []string
	for _, r := range res.Resources {
		uris = append(uris, r.URI)
	}
	for _, r := range tpl.ResourceTemplates {
		uris = append(uris, r.URITemplate)
	}
	slices.Sort(uris)
	return uris
}

func promptNames(t *testing.T, cs *sdk.ClientSession) []string {
	t.Helper()
	list, err := cs.ListPrompts(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range list.Prompts {
		names = append(names, p.Name)
	}
	slices.Sort(names)
	return names
}

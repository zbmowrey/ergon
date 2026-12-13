package mcp_test

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/transport"
)

// call calls a tool. A write's arguments without an idempotency key get a fresh one, as a
// client makes one for each new call (IK-1); a test of the key itself sends its own.
func call(t *testing.T, cs *sdk.ClientSession, tool string, args map[string]any) *sdk.CallToolResult {
	t.Helper()
	if e, ok := ops.EntryNamed(strings.Replace(tool, "_", ".", 1)); ok && e.Kind == ops.KindWrite {
		if _, sent := args["idempotency_key"]; !sent {
			args = maps.Clone(args)
			if args == nil {
				args = map[string]any{}
			}
			args["idempotency_key"] = uuid.NewString()
		}
	}
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: a protocol error: %v", tool, err)
	}
	return res
}

func toolCode(t *testing.T, res *sdk.CallToolResult) string {
	t.Helper()
	if !res.IsError {
		return ""
	}
	var te mcp.ToolError
	remarshal(t, res.StructuredContent, &te)
	return te.Code
}

func TestTaskCreateAndGetOverMCP(t *testing.T) {
	cs, h, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	res := call(t, cs, "task_create", map[string]any{"title": "Over MCP", "effort": 3, "tags": []string{"x"}, "idempotency_key": "k-1"})
	var created mcp.TaskCreated
	remarshal(t, res.StructuredContent, &created)
	if res.IsError || created.Task.Key != "ERG-1" || created.Task.Status != "inbox" || created.Task.Version != 1 || created.Task.LastEventSeq != 1 {
		t.Fatalf("task_create: %+v %+v", res, created)
	}
	again := call(t, cs, "task_create", map[string]any{"title": "Over MCP", "effort": 3, "tags": []string{"x"}, "idempotency_key": "k-1"})
	var replayed mcp.TaskCreated
	remarshal(t, again.StructuredContent, &replayed)
	if again.IsError || replayed.Task.ID != created.Task.ID || len(h.Signals.Batches()) != 1 {
		t.Errorf("the key argument did not replay: %+v, %d batches", replayed, len(h.Signals.Batches()))
	}
	got := call(t, cs, "task_get", map[string]any{"task": "ERG-1"})
	var task map[string]any
	remarshal(t, got.StructuredContent, &task)
	if got.IsError || task["id"] != created.Task.ID || task["title"] != "Over MCP" || task["effort"] != float64(3) {
		t.Errorf("task_get: %v", task)
	}
	if _, ok := task["description"]; ok {
		t.Error("task_get sent a null (MCP-08 leaves nulls out)")
	}
}

func TestTheSessionHeadersReachTheEvent(t *testing.T) {
	cs, h, err := connectWith(t, bearer{token: "t", extra: map[string]string{
		transport.SessionRefHeader: "session-9", transport.WorkerLabelHeader: "gamma",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if res := call(t, cs, "task_create", map[string]any{"title": "x"}); res.IsError {
		t.Fatalf("task_create: %+v", res)
	}
	events, err := h.Store.Events(context.Background(), ops.EventQuery{Through: 1, Limit: 1})
	if err != nil || len(events) != 1 || *events[0].SessionRef != "session-9" || *events[0].WorkerLabel != "gamma" {
		t.Fatalf("events: %+v %v", events, err)
	}
}

// disable turns the test token's agent off, so every tool call after it is refused.
func disable(t *testing.T, h harness.Core) {
	t.Helper()
	gone := harness.Agent(0)
	gone.DisabledAt = new(harness.Epoch)
	if err := h.Store.PutActor(context.Background(), gone); err != nil {
		t.Fatal(err)
	}
}

func TestActorReadsOverMCP(t *testing.T) {
	cs, h, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	var items mcp.Items
	remarshal(t, call(t, cs, "actor_list", nil).StructuredContent, &items)
	if len(items.Items) != 13 || items.Items[0]["handle"] != "agent-0" {
		t.Fatalf("actor_list: %v", items)
	}
	var answer struct {
		Actor      map[string]any `json:"actor"`
		Credential any            `json:"credential"`
	}
	remarshal(t, call(t, cs, "actor_me", nil).StructuredContent, &answer)
	me := answer.Actor
	if me["handle"] != "agent-0" || me["disabled_at"] != nil || answer.Credential != nil {
		t.Fatalf("actor_me: %+v", answer)
	}
	if _, ok := me["agent_kind"]; !ok {
		t.Error("actor_me left out a field that is set")
	}
	disable(t, h)
	for _, name := range []string{"actor_list", "actor_me"} {
		if code := toolCode(t, call(t, cs, name, nil)); code != "forbidden" {
			t.Errorf("%s as a disabled actor: %q", name, code)
		}
	}
}

func TestLaneListOverMCP(t *testing.T) {
	cs, h, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	var lanes mcp.Items
	remarshal(t, call(t, cs, "lane_list", map[string]any{"include_archived": true}).StructuredContent, &lanes)
	if len(lanes.Items) != 1 || lanes.Items[0]["key"] != "any" {
		t.Fatalf("lane_list: %v", lanes)
	}
	disable(t, h)
	if code := toolCode(t, call(t, cs, "lane_list", nil)); code != "forbidden" {
		t.Errorf("lane_list as a disabled actor: %q", code)
	}
}

func TestTagListOverMCP(t *testing.T) {
	cs, _, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	call(t, cs, "task_create", map[string]any{"title": "x", "tags": []string{"bug", "ci"}})
	var tags mcp.Items
	remarshal(t, call(t, cs, "tag_list", map[string]any{"limit": 1}).StructuredContent, &tags)
	if len(tags.Items) != 1 || tags.Items[0]["name"] != "bug" || tags.NextCursor != "bug" {
		t.Fatalf("tag_list: %v", tags)
	}
	if code := toolCode(t, call(t, cs, "tag_list", map[string]any{"limit": 500})); code != "validation_failed" {
		t.Errorf("tag_list with a limit too large: %q", code)
	}
}

func TestTaskToolsRefuseAsToolErrors(t *testing.T) {
	cs, _, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		tool string
		args map[string]any
		code string
	}{
		{"task_create", map[string]any{}, "validation_failed"},
		{"task_create", map[string]any{"title": "x", "effort": "high"}, "validation_failed"},
		{"task_create", map[string]any{"title": "x", "reason": 3}, "validation_failed"},
		{"task_create", map[string]any{"title": "x", "idempotency_key": 3}, "validation_failed"},
		{"task_get", map[string]any{"task": "ERG-9"}, "not_found"},
	} {
		if got := toolCode(t, call(t, cs, c.tool, c.args)); got != c.code {
			t.Errorf("%s %v: %q, want %s", c.tool, c.args, got, c.code)
		}
	}
}

type busyKeys struct{ ops.IdempotencyStore }

func (busyKeys) TryLockIdempotencyKey(context.Context, uuid.UUID, string) (bool, error) {
	return false, nil
}

func TestAKeyInFlightIsARetryableToolError(t *testing.T) {
	cs, _, err := connect(t, "t", func(p *ops.Ports) { p.Idempotency = busyKeys{p.Idempotency} })
	if err != nil {
		t.Fatal(err)
	}
	res := call(t, cs, "task_create", map[string]any{"title": "x", "idempotency_key": "k-1"})
	var te mcp.ToolError
	remarshal(t, res.StructuredContent, &te)
	if !res.IsError || te.Code != transport.CodeIdempotencyInProgress || !te.Retryable {
		t.Errorf("%+v", te)
	}
}

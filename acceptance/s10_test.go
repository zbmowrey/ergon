package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// S-10: MCP shows each caller only its tools and keeps answers small. S10_AC3 (a file over 1 MB
// is answered with where to fetch it) is TestS10_AC3_AFileOver1MBIsFetchedOverREST in p11_test.go.

// servedVersions are the protocol versions Ergon serves (MCP-02).
var servedVersions = []string{"2026-07-28", "2025-11-25"}

// toolsNeeding is the MCP tools, sorted, whose capability is one of caps, as meta_describe
// states them to the owner, who may call every tool.
func toolsNeeding(t *testing.T, caps ...string) []string {
	t.Helper()
	part, code := tool(t, mcpSession(t), "meta_describe", map[string]any{"part": "tools"})
	all, _ := part["tools"].([]any)
	if code != "" || len(all) == 0 {
		t.Fatalf("meta_describe tools: %s %v", code, part)
	}
	var out []string
	for _, v := range all {
		if m, _ := v.(map[string]any); slices.Contains(caps, str(m["needs"])) || slices.Contains(caps, str(m["also"])) {
			out = append(out, str(m["name"]))
		}
	}
	slices.Sort(out)
	return out
}

// toolNames is the names tools/list shows the bearer, sorted.
func toolNames(t *testing.T, bearer string) []string {
	t.Helper()
	cs := mcpSessionAs(t, bearer)
	if cs == nil {
		t.Fatal("could not connect to /mcp")
	}
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(list.Tools))
	for _, tl := range list.Tools {
		names = append(names, tl.Name)
	}
	slices.Sort(names)
	return names
}

func TestS10_AC1_AConsumerSeesOnlyTheConsumerTools(t *testing.T) {
	caps := []string{"read", "consume"}
	_, worker := agent(t, slug("s10-ac1-worker"), caps, caps)
	if got, want := toolNames(t, worker), toolsNeeding(t, caps...); !slices.Equal(got, want) || slices.Contains(got, "task_create") {
		t.Errorf("a read and consume token sees %v, want %v", got, want)
	}
	_, only := agent(t, slug("s10-ac1-only"), caps, []string{"consume"})
	if got, want := toolNames(t, only), toolsNeeding(t, "consume"); !slices.Equal(got, want) {
		t.Errorf("a token with only consume sees %v, want %v", got, want)
	}
}

// S10_AC2: over MCP a bundle past its budget is cut in the fixed order (comments, then links),
// each cut with where to read the rest; C06_AC2 holds the same on REST and the cap.
func TestS10_AC2_AnAnswerPastItsBudgetIsCutInOrderAndSaysWhatWasCut(t *testing.T) {
	key := fileFor(t, bundler(t), map[string]any{"title": unique("S10 AC2"), "goal": "Never cut"})
	other := fileFor(t, bundler(t), map[string]any{"title": unique("S10 AC2 related")})
	posted(t, "/links", map[string]any{"from": key, "to": other, "kind": "related_to"})
	posted(t, "/tasks/"+key+"/attachments", map[string]any{"kind": "link", "url": "https://example.com/big", "title": "listed, never fetched"})
	for i := range 30 {
		posted(t, "/tasks/"+key+"/comments", map[string]any{"body": strconv.Itoa(i) + " " + strings.Repeat("long ", 200)})
	}
	code, b := bundleOver(t, "mcp", key, 16384)
	if code != "" {
		t.Fatalf("task_bundle at 16 KB: %s %v", code, b)
	}
	checkCuts(t, "mcp", key, b)
}

// rpc posts one JSON-RPC message to /mcp as the suite's owner with the given headers, and returns
// the status and the body.
func rpc(t *testing.T, headers map[string]string, msg map[string]any) (int, string) {
	t.Helper()
	body, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/mcp", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(b)
}

// S10_AC4: a request in a version Ergon does not serve is refused naming the served ones, whether
// it names its version in the header (2025-11-25's way) or in its own _meta (2026-07-28's way,
// a JSON-RPC error -32022 with the list). An initialize asking for an older version is answered
// with a served one, which is the protocol's refusal: the client that cannot speak it stops.
func TestS10_AC4_AnUnservedProtocolVersionIsRefusedWithTheServedOnes(t *testing.T) {
	list := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}
	status, body := rpc(t, map[string]string{"Mcp-Protocol-Version": "2024-11-05"}, list)
	if status != http.StatusBadRequest || !strings.Contains(body, strings.Join(servedVersions, ",")) {
		t.Errorf("tools/list in 2024-11-05: %d %q", status, body)
	}
	const unserved = "2099-01-01"
	list["params"] = map[string]any{"_meta": map[string]any{
		"io.modelcontextprotocol/protocolVersion": unserved, "io.modelcontextprotocol/clientCapabilities": map[string]any{},
		"io.modelcontextprotocol/clientInfo": map[string]any{"name": "acceptance", "version": "1"},
	}}
	status, body = rpc(t, map[string]string{"Mcp-Protocol-Version": unserved, "Mcp-Method": "tools/list"}, list)
	var out struct {
		Error struct {
			Code int `json:"code"`
			Data struct {
				Supported []string `json:"supported"`
			} `json:"data"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil || out.Error.Code != -32022 || !slices.Equal(out.Error.Data.Supported, servedVersions) {
		t.Errorf("tools/list in %s: %d %q", unserved, status, body)
	}
	status, body = rpc(t, nil, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "initialize", "params": map[string]any{
		"protocolVersion": "2024-11-05", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "acceptance", "version": "1"},
	}})
	var init struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(body), &init); err != nil || status != http.StatusOK || !slices.Contains(servedVersions, init.Result.ProtocolVersion) {
		t.Errorf("initialize in 2024-11-05: %d %q", status, body)
	}
}

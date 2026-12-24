package feature_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// Over PostgreSQL, bad input on MCP and REST is a refusal, never an internal error, and is never
// stored changed (ERG-1784).
func TestMCPAndRESTRefuseUnstorableInput(t *testing.T) {
	client := surfaces(t)
	call := func(method, name, params string) string {
		c := authed(client).WithHeader("Accept", "application/json, text/event-stream").
			WithHeader("Mcp-Protocol-Version", "2025-11-25").WithHeader("Mcp-Method", method).WithHeader("Mcp-Name", name)
		return c.PostBody("/mcp", "application/json", []byte(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`)).Body
	}
	bs := string(rune(92))
	nul, lone := bs+"u0000", bs+"ud800"
	for _, c := range []struct{ tool, args string }{
		{"task_search", `{"q":"a` + nul + `"}`},
		{"event_list", `{"action":"a` + nul + `"}`},
		{"task_create", `{"idempotency_key":"erg1784","title":"a` + lone + `"}`},
		{"task_create", `{"idempotency_key":"erg1811","title":"t","due_at":"9999-12-31T23:59:59-01:00"}`},
	} {
		if got := call("tools/call", c.tool, `{"name":"`+c.tool+`","arguments":`+c.args+`}`); !strings.Contains(got, "validation_failed") {
			t.Errorf("%s %s: %.300s", c.tool, c.args, got)
		}
	}
	if got := call("prompts/get", "triage", `{"name":"triage","arguments":{"lane":"a`+nul+`"}}`); !strings.Contains(got, `"code":-32602`) {
		t.Errorf("prompts/get: %.300s", got)
	}
	if got := call("prompts/get", "file_task", `{"name":"file_task","arguments":{"words":"a`+lone+`"}}`); !strings.Contains(got, `"code":-32602`) {
		t.Errorf("prompts/get, half a pair: %.300s", got)
	}
	made := call("tools/call", "task_create", `{"name":"task_create","arguments":{"idempotency_key":"erg1794","title":"exact","custom":{"k":[9007199254740993,1e-400]}}}`)
	key := regexp.MustCompile(`ERG-[0-9]+`).FindString(made)
	if got := authed(client).Get("/api/v1/tasks/" + key).Body; !strings.Contains(got, `[9007199254740993,0.`+strings.Repeat("0", 399)+`1]`) {
		t.Errorf("custom over MCP: %.900s", got)
	}
	for _, body := range []string{`{"title":"a` + lone + `"}`, `{"title":"t","custom":{"k":1e200000}}`, `{"title":"t","due_at":"0000-01-01T00:00:00+01:00"}`, `{"title":"t","custom":{"k":[1e131071` + strings.Repeat(",1e131071", 1499) + `]}}`} {
		res := keyed(authed(client)).PostBody("/api/v1/tasks", "application/json", []byte(body))
		if res.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %.300s", body, res.Status, res.Body)
		}
	}
}

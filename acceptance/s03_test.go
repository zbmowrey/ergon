package acceptance_test

import (
	"net/http"
	"strings"
	"testing"
)

// S-03: every call needs an identity and the capability its operation needs. TS-14 walks every
// route and tool (internal/rest, internal/mcp); S03_AC3 (relay) and S03_AC4 (the catalogue) run
// in the core (internal/core/ops), since no shipped operation lists relay yet (W2-14f).

// writes are a call to each kind of write the surfaces offer, with no identity.
var writes = []struct{ method, path, body string }{
	{http.MethodPost, "/tasks", `{"title":"no identity"}`},
	{http.MethodPut, "/lanes/s03-no-identity", `{"name":"x"}`},
	{http.MethodPut, "/actors/s03-no-identity", `{"display_name":"x","kind":"agent","agent_kind":"x","capabilities":[]}`},
	{http.MethodPost, "/credentials", `{"actor":"owner","name":"x","scopes":["read"]}`},
}

func TestS03_AC1_NoIdentityIsRefusedAndChangesNothing(t *testing.T) {
	before := highWater(t)
	for _, w := range writes {
		var body any
		_ = jsonInto(w.body, &body)
		if status, out := apiAs(t, "", w.method, w.path, body); status != http.StatusUnauthorized || out["code"] != "unauthenticated" {
			t.Errorf("%s %s with no identity: %d %v", w.method, w.path, status, out)
		}
	}
	cs := mcpSessionAs(t, "")
	if cs != nil {
		t.Error("an MCP session opened with no identity")
	}
	if after := highWater(t); after != before {
		t.Errorf("refused calls wrote %d events", after-before)
	}
}

// C16_AC3: an unknown or missing identity can make no write.
func TestC16_AC3_AnUnknownIdentityWritesNothing(t *testing.T) {
	before := highWater(t)
	for _, w := range writes {
		var body any
		_ = jsonInto(w.body, &body)
		if status, _ := apiAs(t, "ergon_"+strings.Repeat("B", 43)+"_BBBBBB", w.method, w.path, body); status != http.StatusUnauthorized {
			t.Errorf("%s %s with an unknown token: %d", w.method, w.path, status)
		}
	}
	if after := highWater(t); after != before {
		t.Errorf("refused calls wrote %d events", after-before)
	}
}

func TestS03_AC2_AMissingCapabilityIsRefusedNamingIt(t *testing.T) {
	_, narrow := agent(t, "s03-ac2-reader", []string{"read", "produce"}, []string{"read"})
	_, weak := agent(t, "s03-ac2-weak", []string{"read"}, []string{"read"})
	for what, bearer := range map[string]string{"its scopes": narrow, "its actor": weak} {
		status, body := apiAs(t, bearer, http.MethodPost, "/tasks", map[string]any{"title": "x"})
		if status != http.StatusForbidden || body["code"] != "forbidden" || !strings.Contains(str(body["detail"]), "produce") {
			t.Errorf("task.create when %s lack produce: %d %v", what, status, body)
		}
		_, code := tool(t, mcpSessionAs(t, bearer), "task_create", map[string]any{"title": "x"})
		if code != "forbidden" {
			t.Errorf("task_create when %s lack produce: %q", what, code)
		}
	}
}

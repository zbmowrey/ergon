package acceptance_test

import (
	"maps"
	"net/http"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// P-03: record where a task came from (docs/requirements/producer.md). Each criterion runs
// through REST and through MCP.

// meID is the id of the actor a token belongs to.
func meID(t *testing.T, secret string) string {
	t.Helper()
	status, me := apiAs(t, secret, http.MethodGet, "/actors/me", nil)
	actor, _ := me["actor"].(map[string]any)
	if status != http.StatusOK || str(actor["id"]) == "" {
		t.Fatalf("actor.me: %d %v", status, me)
	}
	return str(actor["id"])
}

func TestP03_AC1_TheFilerIsTheCallerAndTheBodyCannotOverrideIt(t *testing.T) {
	_, secret := agent(t, slug("p03-filer"), []string{"read", "produce"}, []string{"read", "produce"})
	filer, owner := meID(t, secret), meID(t, token)
	cs := mcpSessionAs(t, secret)
	if cs == nil {
		t.Fatal("could not connect to /mcp as the agent")
	}
	before := highWater(t)
	status, problem := apiAs(t, secret, http.MethodPost, "/tasks", map[string]any{"title": unique("P03 AC1"), "created_by": owner})
	if status != http.StatusUnprocessableEntity || problem["code"] != "field_not_writable" || !contains(t, problem["errors"], `"field":"created_by"`) {
		t.Errorf("REST, created_by in the body: %d %v", status, problem)
	}
	if out, code := tool(t, cs, "task_create", map[string]any{"title": unique("P03 AC1"), "created_by": owner}); code == "" {
		t.Errorf("MCP, created_by in the arguments was accepted: %v", out)
	}
	if after := highWater(t); after != before {
		t.Errorf("%d events written by the refused filings; want none", after-before)
	}
	status, filed := apiAs(t, secret, http.MethodPost, "/tasks", map[string]any{"title": unique("P03 AC1")})
	out, code := tool(t, cs, "task_create", map[string]any{"title": unique("P03 AC1")})
	ref, _ := out["task"].(map[string]any)
	if status != http.StatusCreated || code != "" {
		t.Fatalf("filing as the agent: REST %d %v, MCP %s %v", status, filed, code, out)
	}
	for _, id := range []string{str(filed["id"]), str(ref["id"])} {
		if _, task := api(t, http.MethodGet, "/tasks/"+id, nil, ""); task["created_by"] != filer {
			t.Errorf("task %s: created_by %v, want the caller %s", id, task["created_by"], filer)
		}
		if status, problem := apiAs(t, secret, http.MethodPatch, "/tasks/"+id, map[string]any{"created_by": owner}); status != http.StatusUnprocessableEntity || problem["code"] != "field_not_writable" {
			t.Errorf("task %s: changing created_by later: %d %v", id, status, problem)
		}
	}
}

func TestP03_AC2_TheOriginIsStoredWhenSentAndEmptyWhenNot(t *testing.T) {
	origin := map[string]any{"source_kind": "conversation", "source_ref": "session 7f3c ü", "source_url": "https://example.test/c/7f3c"}
	none := map[string]any{"source_kind": nil, "source_ref": nil, "source_url": nil}
	cs := mcpSession(t)
	for _, s := range []string{"rest", "mcp"} {
		sent := map[string]any{"title": unique("P03 AC2")}
		maps.Copy(sent, origin)
		readsBack(t, s+", sent", cs, fileOn(t, s, cs, sent), origin)
		readsBack(t, s+", nothing sent", cs, fileOn(t, s, cs, map[string]any{"title": unique("P03 AC2")}), none)
	}
	// The session the call states in its headers goes on the event (C-16), not into the task's
	// origin: a source not sent is not guessed (decision W2-26a).
	readsBack(t, "the session header only", cs, fileAs(t, session{ref: "p03-header-session", label: "alpha"}, unique("P03 AC2")), none)
}

// readsBack checks that the task with id reads want over REST and over MCP (REST sends a null
// field as null; MCP leaves it out).
func readsBack(t *testing.T, what string, cs *sdk.ClientSession, id string, want map[string]any) {
	t.Helper()
	_, rest := api(t, http.MethodGet, "/tasks/"+id, nil, "")
	got, code := tool(t, cs, "task_get", map[string]any{"task": id})
	for k, v := range want {
		if _, present := rest[k]; !present || rest[k] != v || code != "" || got[k] != v {
			t.Errorf("%s: %s reads %v over REST and %v over MCP (%s); want %v", what, k, rest[k], got[k], code, v)
		}
	}
}

// fileOn files a task with args over one surface and returns its id.
func fileOn(t *testing.T, surface string, cs *sdk.ClientSession, args map[string]any) string {
	t.Helper()
	if surface == "rest" {
		status, body := api(t, http.MethodPost, "/tasks", args, "")
		if status != http.StatusCreated {
			t.Fatalf("task.create: %d %v", status, body)
		}
		return str(body["id"])
	}
	out, code := tool(t, cs, "task_create", args)
	if code != "" {
		t.Fatalf("task_create: %s %v", code, out)
	}
	ref, _ := out["task"].(map[string]any)
	return str(ref["id"])
}

func TestP03_AC3_ACallerWithNoValidIdentityIsRefusedAndNothingIsCreated(t *testing.T) {
	before := highWater(t)
	for _, bearer := range []string{"", "ergon_not-a-token"} {
		if status, p := apiAs(t, bearer, http.MethodPost, "/tasks", map[string]any{"title": unique("P03 AC3")}); status != http.StatusUnauthorized || p["code"] != "unauthenticated" {
			t.Errorf("REST, bearer %q: %d %v", bearer, status, p)
		}
		if cs := mcpSessionAs(t, bearer); cs != nil {
			if out, code := tool(t, cs, "task_create", map[string]any{"title": unique("P03 AC3")}); code == "" {
				t.Errorf("MCP, bearer %q: filed %v", bearer, out)
			}
		}
	}
	if after := highWater(t); after != before {
		t.Errorf("%d events written; want none", after-before)
	}
}

func contains(t *testing.T, v any, part string) bool {
	t.Helper()
	return strings.Contains(toJSON(t, v), part)
}

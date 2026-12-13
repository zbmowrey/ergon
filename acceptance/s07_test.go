package acceptance_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// S-07 black-box: one error format with stable codes, over REST and MCP.

// fieldCodes is a refusal's failing fields by name with their codes: REST's errors or MCP's fields.
func fieldCodes(entries any) map[string]string {
	list, _ := entries.([]any)
	out := map[string]string{}
	for _, e := range list {
		m, _ := e.(map[string]any)
		out[str(m["field"])] = str(m["code"])
	}
	return out
}

func TestS07_AC1_ARefusalHasTheSameCodeOnBothSurfaces(t *testing.T) {
	cs := mcpSession(t)
	status, p := api(t, http.MethodGet, "/tasks/ERG-999999999", nil, "")
	if _, code := tool(t, cs, "task_get", map[string]any{"task": "ERG-999999999"}); status != http.StatusNotFound || p["code"] != "not_found" ||
		code != "not_found" || p["type"] != "urn:ergon:problem:not_found" || str(p["request_id"]) == "" {
		t.Errorf("not_found: REST %d %v, MCP %s", status, p, code)
	}
	status, p = api(t, http.MethodPost, "/tasks", map[string]any{"title": ""}, "")
	if _, code := tool(t, cs, "task_create", map[string]any{"title": ""}); status != http.StatusUnprocessableEntity ||
		p["code"] != "validation_failed" || code != "validation_failed" {
		t.Errorf("validation_failed: REST %d %v, MCP %s", status, p, code)
	}
}

func TestS07_AC2_EachFailingFieldIsNamedWithItsCode(t *testing.T) {
	in := map[string]any{"title": strings.Repeat("x", 201), "type": "nope", "nope": 1}
	_, p := api(t, http.MethodPost, "/tasks", in, "")
	te, _ := tool(t, mcpSession(t), "task_create", in)
	details, _ := te["details"].(map[string]any)
	want := map[string]string{"title": "too_long", "type": "not_allowed", "nope": "unknown_field"}
	for name, got := range map[string]map[string]string{"REST": fieldCodes(p["errors"]), "MCP": fieldCodes(details["fields"])} {
		for field, code := range want {
			if got[field] != code {
				t.Errorf("%s: %s has code %q, want %q (%v)", name, field, got[field], code, got)
			}
		}
	}
}

// S-07 criterion 4 (C-15): a client tells "Ergon did not answer" (no connection, or its own
// timeout) from a refusal (a 4xx problem document): the first has no status and no code, and is
// retried with the same key; the second is final.
func TestS07_AC4_UnreachableOrTimedOutIsToldApartFromARefusal(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := "http://" + l.Addr().String()
	_ = l.Close()
	for name, do := range map[string]func() (*http.Response, error){
		"unreachable": func() (*http.Response, error) { return http.Get(closed + "/api/v1/actors/me") }, //nolint:noctx // the port is closed: nothing to wait for
		"timed out": func() (*http.Response, error) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/v1/actors/me", nil)
			return http.DefaultClient.Do(req)
		},
	} {
		res, err := do()
		if res != nil {
			_ = res.Body.Close()
		}
		var netErr net.Error
		if err == nil || !errors.As(err, &netErr) && !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s: %v, %v; want a failure with no answer", name, res, err)
		}
	}
	if status, p := apiAs(t, "ergon_not-a-token", http.MethodGet, "/actors/me", nil); status != http.StatusUnauthorized || p["code"] != "unauthenticated" {
		t.Errorf("a refusal is an answer with a code: %d %v", status, p)
	}
}

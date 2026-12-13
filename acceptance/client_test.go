package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// The two surfaces as a client sees them: REST under /api/v1 and MCP at /mcp, each with the
// bearer (TS-12: nothing from the implementation is imported).

// api sends one REST request with the bearer, and the idempotency key when key is not empty,
// and returns the status and the decoded JSON body.
func api(t *testing.T, method, path string, body any, key string) (int, map[string]any) {
	t.Helper()
	status, out, err := send(token, method, path, body, key)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return status, out
}

// apiAs is api with another bearer ("" sends none) and no idempotency key.
func apiAs(t *testing.T, bearer, method, path string, body any) (int, map[string]any) {
	t.Helper()
	status, out, err := send(bearer, method, path, body, "")
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return status, out
}

// call is a REST request with the suite's token, outside a test.
func call(method, path string, body any) (int, map[string]any) {
	status, out, err := send(token, method, path, body, "")
	if err != nil {
		return 0, map[string]any{"error": err.Error()}
	}
	return status, out
}

func send(bearer, method, path string, body any, key string) (int, map[string]any, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		r = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, baseURL+"/api/v1"+path, r)
	if err != nil {
		return 0, nil, err
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil && err != io.EOF {
		return resp.StatusCode, nil, fmt.Errorf("%d, the body is not JSON: %w", resp.StatusCode, err)
	}
	return resp.StatusCode, out, nil
}

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	if b.token != "" {
		r.Header.Set("Authorization", "Bearer "+b.token)
	}
	return http.DefaultTransport.RoundTrip(r)
}

// mcpSession connects an MCP client to /mcp with the suite's token.
func mcpSession(t *testing.T) *sdk.ClientSession {
	t.Helper()
	cs := mcpSessionAs(t, token)
	if cs == nil {
		t.Fatal("could not connect to /mcp")
	}
	return cs
}

// mcpSessionAs connects with another bearer ("" sends none); nil when the connection is refused.
func mcpSessionAs(t *testing.T, secret string) *sdk.ClientSession {
	t.Helper()
	client := sdk.NewClient(&sdk.Implementation{Name: "acceptance", Version: "1"}, nil)
	cs, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint: baseURL + "/mcp", HTTPClient: &http.Client{Transport: bearer{token: secret}}, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		return nil
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func jsonInto(s string, v any) error { return json.Unmarshal([]byte(s), v) }

// tool calls one tool and returns its structured result, and the tool error's code when it
// refused ("" when it did not).
func tool(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any) (map[string]any, string) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: a protocol error: %v", name, err)
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("%s: %s: %v", name, b, err)
	}
	if res.IsError {
		code, _ := out["code"].(string)
		return out, code
	}
	return out, ""
}

// highWater is the highest seq Ergon hands out now.
func highWater(t *testing.T) int64 {
	t.Helper()
	status, page := api(t, http.MethodGet, "/events?limit=1", nil, "")
	if status != http.StatusOK {
		t.Fatalf("event.list: %d %v", status, page)
	}
	return int64(num(page["high_water_seq"]))
}

// eventsAfter reads every event after seq, page by page, following next_cursor.
func eventsAfter(t *testing.T, seq int64, limit int) []map[string]any {
	t.Helper()
	var out []map[string]any
	path := "/events?after_seq=" + strconv.FormatInt(seq, 10) + "&limit=" + strconv.Itoa(limit)
	for {
		status, page := api(t, http.MethodGet, path, nil, "")
		if status != http.StatusOK {
			t.Fatalf("event.list %s: %d %v", path, status, page)
		}
		items, _ := page["items"].([]any)
		for _, item := range items {
			e, _ := item.(map[string]any)
			out = append(out, e)
		}
		next, _ := page["next_cursor"].(string)
		if next == "" {
			return out
		}
		path = "/events?cursor=" + next + "&limit=" + strconv.Itoa(limit)
	}
}

func num(v any) float64 {
	n, _ := v.(float64)
	return n
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

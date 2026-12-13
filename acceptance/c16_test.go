package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// C-16: act under my own identity (docs/requirements/consumer.md). Criterion 2: a worker tab that
// starts a new session states its new session reference, and the audit trail tells the two
// sessions apart (04#3.3: Ergon-Session-Ref and Ergon-Worker-Label on any call). Criteria 1 and 3
// come with credentials (W2-14).

// session is a worker's stated session context.
type session struct{ ref, label string }

func (s session) set(h http.Header) {
	h.Set("Ergon-Session-Ref", s.ref)
	h.Set("Ergon-Worker-Label", s.label)
}

// fileAs files a task over REST stating s, and returns its id.
func fileAs(t *testing.T, s session, title string) string {
	t.Helper()
	b, err := json.Marshal(map[string]string{"title": title})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v1/tasks", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", freshKey())
	s.set(req.Header)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("task.create as %v: %d %v %v", s, resp.StatusCode, out, err)
	}
	return str(out["id"])
}

// stating adds s to every request an MCP client sends, beside the bearer.
type stating struct{ s session }

func (st stating) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+token)
	st.s.set(r.Header)
	return http.DefaultTransport.RoundTrip(r)
}

func fileOverMCPAs(t *testing.T, s session, title string) string {
	t.Helper()
	client := sdk.NewClient(&sdk.Implementation{Name: "acceptance", Version: "1"}, nil)
	cs, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint: baseURL + "/mcp", HTTPClient: &http.Client{Transport: stating{s}}, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	got := fileOverMCP(t, cs, map[string]any{"title": title})
	if got.code != "" {
		t.Fatalf("task_create as %v: %s", s, got.code)
	}
	return got.id
}

func TestC16_AC2_ANewSessionIsToldApartInTheAuditTrail(t *testing.T) {
	after := highWater(t)
	first, second := session{slug("session"), "beta"}, session{slug("session"), "beta"}
	ids := map[string]session{
		fileAs(t, first, unique("C16 first session")):               first,
		fileAs(t, second, unique("C16 second session")):             second,
		fileOverMCPAs(t, first, unique("C16 first session, mcp")):   first,
		fileOverMCPAs(t, second, unique("C16 second session, mcp")): second,
	}
	actors := map[string]bool{}
	seen := 0
	for _, e := range eventsAfter(t, after, 100) {
		s, ok := ids[str(e["task_id"])]
		if !ok {
			continue
		}
		seen++
		actors[str(e["actor"])] = true
		if e["session_ref"] != s.ref || e["worker_label"] != s.label {
			t.Errorf("event %v of %v says session %v, worker %v", e["seq"], s, e["session_ref"], e["worker_label"])
		}
	}
	if seen != len(ids) || len(actors) != 1 {
		t.Errorf("%d events for %d calls, by %d actors; want one each, by one actor", seen, len(ids), len(actors))
	}
}

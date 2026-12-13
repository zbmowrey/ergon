package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// S-08 black-box: limits named in the refusal and stated in one read.

// limitOf is the limit and max a REST refusal names: the problem's own, or its one field's.
func limitOf(p map[string]any) (string, float64) {
	if errs, _ := p["errors"].([]any); len(errs) == 1 {
		e, _ := errs[0].(map[string]any)
		return str(e["field"]), num(e["max"])
	}
	return str(p["limit"]), num(p["max"])
}

func TestS08_AC1_OverALimitIsRefusedNamingItAndNothingIsStored(t *testing.T) {
	before := highWater(t)
	tags := make([]string, 31)
	for i := range tags {
		tags[i] = "t" + strconv.Itoa(i)
	}
	for _, c := range []struct {
		name, limit string
		body        any
		status      int
		max         float64
	}{
		{"a field", "title", map[string]any{"title": strings.Repeat("x", 201)}, http.StatusUnprocessableEntity, 200},
		{"a list", "tags", map[string]any{"title": "t", "tags": tags}, http.StatusUnprocessableEntity, 30},
	} {
		status, p := api(t, http.MethodPost, "/tasks", c.body, "")
		if limit, maxValue := limitOf(p); status != c.status || limit != c.limit || maxValue != c.max {
			t.Errorf("%s over its limit: %d %v", c.name, status, p)
		}
	}
	if status, p := api(t, http.MethodGet, "/events?limit=201", nil, ""); status != http.StatusUnprocessableEntity || p["code"] != "validation_failed" {
		t.Errorf("a page over its limit: %d %v", status, p)
	}
	if status, p := bodyOver(t); status != http.StatusRequestEntityTooLarge || p["code"] != "limit_exceeded" || p["limit"] != "body" || num(p["max"]) != 2<<20 {
		t.Errorf("a body over its limit: %d %v", status, p)
	}
	if _, code := tool(t, mcpSession(t), "task_create", map[string]any{"title": strings.Repeat("x", 201)}); code != "validation_failed" {
		t.Errorf("a field over its limit over MCP: %s", code)
	}
	if after := highWater(t); after != before {
		t.Errorf("refused calls wrote %d events", after-before)
	}
}

// bodyOver sends task.create a body one byte over 2 MiB.
func bodyOver(t *testing.T) (int, map[string]any) {
	t.Helper()
	body := append([]byte(`{"title":"`), bytes.Repeat([]byte("x"), 2<<20)...)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v1/tasks", bytes.NewReader(append(body, `"}`...)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var p map[string]any
	_ = json.NewDecoder(res.Body).Decode(&p)
	return res.StatusCode, p
}

func TestS08_AC4_OneReadReturnsAllTheLimits(t *testing.T) {
	status, m := api(t, http.MethodGet, "/meta", nil, "")
	limits, _ := m["limits"].(map[string]any)
	for name, want := range map[string]float64{"title": 200, "tags_per_task": 30, "body": 2 << 20, "file": 25_000_000, "request_time": 30, "rate_reads": 600, "rate_writes": 300, "rate_uploads": 30} {
		l, _ := limits[name].(map[string]any)
		if num(l["value"]) != want {
			t.Errorf("limit %s: %v, want %v", name, l, want)
		}
	}
	if settings, _ := m["settings"].([]any); status != http.StatusOK || len(settings) < 20 {
		t.Errorf("GET /meta: %d, %d settings", status, len(settings))
	}
	part, _ := tool(t, mcpSession(t), "meta_describe", map[string]any{"part": "limits"})
	if l, _ := part["limits"].(map[string]any); len(l) != len(limits) {
		t.Errorf("meta_describe's limits: %d, REST's %d", len(l), len(limits))
	}
}

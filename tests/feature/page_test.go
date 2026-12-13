package feature_test

import (
	"encoding/json"
	"html"
	"regexp"
	"testing"
)

// inertiaPage is the part of an Inertia page object these tests read.
type inertiaPage struct {
	Component string         `json:"component"`
	Props     map[string]any `json:"props"`
	Flash     map[string]any `json:"flash"`
	LiveProps map[string]struct {
		Listeners []struct {
			Channel struct {
				Name string `json:"name"`
				Type string `json:"type"`
			} `json:"channel"`
			Events []string `json:"events"`
		} `json:"listeners"`
	} `json:"liveProps"`
}

var pageJSON = regexp.MustCompile(`(?s)<script[^>]*data-page="app"[^>]*>(.*?)</script>|data-page="([^"]*)"`)

// pageObject reads the page object from a first visit's HTML.
func pageObject(t *testing.T, body string) inertiaPage {
	t.Helper()
	m := pageJSON.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no Inertia page object in the response:\n%.400s", body)
	}
	raw := m[1]
	if raw == "" {
		raw = html.UnescapeString(m[2])
	}
	var p inertiaPage
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("page object: %v\n%.400s", err, raw)
	}
	return p
}

// tasksOn is the live page's tasks prop on a first visit. Tests that commit outside the test
// client's transaction (B5) leave tasks behind, so a count is read, not assumed.
func tasksOn(t *testing.T, body string) int {
	t.Helper()
	n, ok := pageObject(t, body).Props["tasks"].(float64)
	if !ok {
		t.Fatalf("the page has no tasks prop: %v", pageObject(t, body).Props)
	}
	return int(n)
}

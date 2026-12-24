package feature_test

import (
	"encoding/json"
	"html"
	"regexp"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/vite"

	"github.com/zbmowrey/ergon/services"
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

// partialReload makes the partial reload a browser would make of the page at path, asking for
// only the named props. It sends the asset version the application has: with a front-end build
// in public/build the version is not empty, and a visit without it gets a 409.
func partialReload(t *testing.T, client *laraveltest.Client, path, component, only string) inertiaPage {
	t.Helper()
	// No build means no manifest and an empty version, as the Inertia middleware reads it.
	version, _ := vite.From(client.Context()).ManifestHash()
	res := client.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", version).
		WithHeader("X-Inertia-Partial-Component", component).WithHeader("X-Inertia-Partial-Data", only).
		Get(path)
	var page inertiaPage
	if err := json.Unmarshal([]byte(res.AssertOK().Body), &page); err != nil {
		t.Fatalf("the partial reload is not JSON: %v", err)
	}
	return page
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

// taskCount is the number of tasks, read through the core as the owner. Tests that commit outside
// the test client's transaction (B5) leave tasks behind, so a count is read, not assumed.
func taskCount(t *testing.T, client *laraveltest.Client) int {
	t.Helper()
	n, err := services.From(client.Context()).Core.CountTasks(client.Context(), ownerCaller)
	if err != nil {
		t.Fatalf("CountTasks: %v", err)
	}
	return n
}

package rest_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// GET /tasks/{task}/bundle (W3-04, 04#8): the bundle as JSON within max_bytes, the oldest comments
// cut and listed in truncated with the route of the rest; format=brief as text/markdown with the
// cuts under "## Left out".
func TestTaskBundleRoute(t *testing.T) {
	a := newAPI(t)
	a.create(`{"title":"Bundle me","goal":"Read it in one go"}`)
	for range 40 {
		a.do(http.MethodPost, "/api/v1/tasks/ERG-1/comments", "application/json", strings.NewReader(`{"body":"`+strings.Repeat("words ", 60)+`"}`))
	}
	res := a.do(http.MethodGet, "/api/v1/tasks/ERG-1/bundle", "", nil)
	got := decode(t, res)
	if comments, _ := got["comments"].([]any); res.StatusCode != http.StatusOK || len(comments) != 40 || got["truncated"] != nil {
		t.Errorf("whole: %d, %d comments, truncated %v", res.StatusCode, len(comments), got["truncated"])
	}
	res = a.do(http.MethodGet, "/api/v1/tasks/ERG-1/bundle?max_bytes=16384", "", nil)
	got = decode(t, res)
	cuts, _ := got["truncated"].([]any)
	if cut, _ := cuts[0].(map[string]any); len(res.Body) > 16384 || len(cuts) != 1 || cut["section"] != "comments" || cut["fetch"] != "GET /api/v1/tasks/ERG-1/comments" {
		t.Errorf("cut: %d bytes, %v", len(res.Body), got["truncated"])
	}
	res = a.do(http.MethodGet, "/api/v1/tasks/ERG-1/bundle?format=brief&max_bytes=16384", "", nil)
	body := string(res.Body)
	if res.Header.Get("Content-Type") != "text/markdown; charset=utf-8" || len(body) > 16384 || !strings.HasPrefix(body, "# ERG-1 · Bundle me\n") ||
		!strings.Contains(body, "## Goal\nRead it in one go\n") || !strings.Contains(body, "\n## Left out\n- comments: the oldest ") {
		t.Errorf("brief: %d %s, %d bytes\n%s", res.StatusCode, res.Header.Get("Content-Type"), len(body), body)
	}
}

// GET /tasks/{task}/bundle's refusals: a parameter it cannot take is named, an unknown task is
// 404, and format=brief with an Accept that excludes text/markdown is 406 (FX-20).
func TestTaskBundleRouteRefusals(t *testing.T) {
	a := newAPI(t)
	a.create(`{"title":"Bundle me"}`)
	for query, field := range map[string]string{"max_bytes=1": "max_bytes", "max_bytes=lots": "max_bytes", "format=html": "format", "view=full": "view"} {
		if res := a.do(http.MethodGet, "/api/v1/tasks/ERG-1/bundle?"+query, "", nil); res.StatusCode < 400 || !strings.Contains(string(res.Body), `"`+field+`"`) {
			t.Errorf("%s: %d %s, want a refusal naming %s", query, res.StatusCode, res.Body, field)
		}
	}
	if res := a.do(http.MethodGet, "/api/v1/tasks/ERG-404/bundle", "", nil); res.StatusCode != http.StatusNotFound {
		t.Errorf("an unknown task: %d %s", res.StatusCode, res.Body)
	}
	for accept, want := range map[string]int{"application/json": http.StatusNotAcceptable, "text/*": http.StatusOK, "text/markdown;q=0": http.StatusNotAcceptable, "*/*": http.StatusOK} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/ERG-1/bundle?format=brief", nil)
		req.Header.Set("Authorization", "Bearer t")
		req.Header.Set("Accept", accept)
		rec := httptest.NewRecorder()
		a.h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("Accept %s: %d, want %d", accept, rec.Code, want)
		}
	}
}

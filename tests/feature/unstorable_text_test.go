package feature_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/zbmowrey/ergon/tests"
)

// Text no store can hold, a NUL character or bytes that are not UTF-8, is refused with a 4xx
// wherever the dashboard takes it in: the address's path and query, and a form's body (ERG-1748).
func TestDashboardRefusesUnstorableText(t *testing.T) {
	for _, path := range []string{
		"/tasks?project=a%FFb",
		"/tasks?q=a%FFb",
		"/tasks?lane=a%FFb",
		"/tasks?created_by=a%FFb",
		"/board?project=a%FFb",
		"/board?lane=%C3",
		"/flow?tag=a%FFb",
		"/flow?created_by=a%ED%A0%80",
		"/tasks?a%FFb=1",
		"/flow?a%FFb=1",
		"/tasks?a%00b=1",
		"/t/a%FFb",
		"/t/a%00b",
		"/views/a%FFb",
		"/views/a%00b",
	} {
		t.Run(path, func(t *testing.T) {
			ownerOnList(t).Get(path).AssertStatus(http.StatusBadRequest)
		})
	}
}

func TestDashboardRefusesUnstorableTextInAForm(t *testing.T) {
	for name, bad := range map[string]string{"nul": "a\x00b", "not utf-8": "a\xffb"} {
		t.Run(name, func(t *testing.T) {
			client := ownerOnList(t)
			for _, field := range []string{"title", "owner_words", "description"} {
				form := url.Values{"title": {"ERG1748 refused"}}
				form.Set(field, bad)
				client.Post("/tasks", form).AssertStatus(http.StatusBadRequest)
			}
			client.Post("/views", url.Values{"name": {bad}, "query": {""}}).AssertStatus(http.StatusBadRequest)
			client.Post("/workers/"+url.PathEscape(bad)+"/hold", url.Values{}).AssertStatus(http.StatusBadRequest)
			if got := titles(t, listPage(t, client, url.Values{"q": {"ERG1748"}})); len(got) != 0 {
				t.Errorf("a refused form wrote tasks: %q", got)
			}
		})
	}
}

// The other two encodings a form can arrive in. JSON cannot carry bytes that are not UTF-8, so the
// framework already refuses those; it does carry an escaped NUL.
func TestDashboardRefusesUnstorableTextInJSONAndMultipartBodies(t *testing.T) {
	multipart := func(title string) []byte {
		return []byte("--edge\r\nContent-Disposition: form-data; name=\"title\"\r\n\r\n" + title + "\r\n--edge--\r\n")
	}
	client := ownerOnList(t)
	client.PostBody("/tasks", "multipart/form-data; boundary=edge", multipart("a\x00b")).AssertStatus(http.StatusBadRequest)
	client.PostBody("/tasks", "multipart/form-data; boundary=edge", multipart("a\xffb")).AssertStatus(http.StatusBadRequest)
	client.PostBody("/tasks", "application/json", []byte(`{"title":"a\u0000b"}`)).AssertStatus(http.StatusBadRequest)
	client.PostBody("/tasks", "application/json", []byte("{\"title\":\"a\xffb\"}")).AssertStatus(http.StatusBadRequest)
	lone := `{"title":"a` + string(rune(92)) + `ud800b"}`
	client.PostBody("/tasks", "application/json", []byte(lone)).AssertStatus(http.StatusBadRequest)
}

func TestSignInRefusesUnstorableText(t *testing.T) {
	for name, bad := range map[string]string{"nul": "a\x00b@example.com", "not utf-8": "a\xffb@example.com"} {
		t.Run(name, func(t *testing.T) {
			tests.New(t).Post("/login", url.Values{"email": {bad}, "password": {"not-a-password"}}).AssertStatus(http.StatusBadRequest)
		})
	}
}

func TestDashboardAcceptsAccentsAndEmoji(t *testing.T) {
	const title = "Café déjà vu 🚀 naïve"
	client := ownerOnList(t)
	client.WithoutRedirects().Post("/tasks", url.Values{"title": {title}}).AssertStatus(http.StatusFound)
	got := titles(t, listPage(t, client, url.Values{"q": {"déjà"}}))
	if len(got) != 1 || got[0] != title {
		t.Errorf("want the task found by an accented word, got %q", got)
	}
	client.Get("/tasks?q=%F0%9F%9A%80&project=%C3%A9t%C3%A9").AssertStatus(http.StatusOK)
}

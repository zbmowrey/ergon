package rest_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestLinkRoutes(t *testing.T) {
	a := newAPI(t)
	post := func(body string) *reply {
		return a.do(http.MethodPost, "/api/v1/links", "application/json", strings.NewReader(body))
	}
	from, to := fmt.Sprint(decode(t, a.create(`{"title":"from"}`))["key"]), fmt.Sprint(decode(t, a.create(`{"title":"to"}`))["key"])
	for _, body := range []string{`{"from":"x","to":"y","kind":"related_to","weight":3}`, `{"from":7,"to":"y","kind":"related_to"}`} {
		if res := post(body); res.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", body, res.StatusCode, res.Body)
		}
	}
	res := post(`{"from":"` + from + `","to":"` + to + `","kind":"depends_on","note":null}`)
	got := decode(t, res)
	if res.StatusCode != http.StatusCreated || got["from_task"] != from || got["to_task"] != to || got["note"] != nil {
		t.Fatalf("add: %d %v", res.StatusCode, got)
	}
	if res := post(`{"from":"` + to + `","to":"` + from + `","kind":"depends_on"}`); res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(res.Body), `"cycle"`) {
		t.Errorf("the loop back: %d %s", res.StatusCode, res.Body)
	}
	for _, key := range []string{from, to} { // both ends list it (P-14 criterion 1)
		res := a.do(http.MethodGet, "/api/v1/tasks/"+key+"?include=links", "", nil)
		if links, _ := decode(t, res)["links"].([]any); res.StatusCode != http.StatusOK || len(links) != 1 {
			t.Errorf("%s include=links: %d %s", key, res.StatusCode, res.Body)
		}
	}
	path := "/api/v1/links/" + fmt.Sprint(got["id"])
	if res := a.do(http.MethodDelete, path+"?why=x", "", nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("an unknown query parameter: %d", res.StatusCode)
	}
	if res := a.do(http.MethodDelete, path+"?reason=done", "", nil); res.StatusCode != http.StatusOK || decode(t, res)["kind"] != "depends_on" {
		t.Errorf("remove: %d %s", res.StatusCode, res.Body)
	}
}

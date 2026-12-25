package rest_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestTaskDropRoute(t *testing.T) {
	a := newAPI(t)
	key := fmt.Sprint(decode(t, a.create(`{"title":"dropped"}`))["key"])
	post := func(body string) *reply {
		return a.do(http.MethodPost, "/api/v1/tasks/"+key+"/drop", "application/json", strings.NewReader(body))
	}
	if res := post(`{"resolution":7}`); res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("a resolution of the wrong type: %d %s", res.StatusCode, res.Body)
	}
	res := post(`{"resolution":"obsolete","reason":"not needed"}`)
	if got := decode(t, res); res.StatusCode != http.StatusOK || got["status"] != "dropped" || got["resolution"] != "obsolete" {
		t.Errorf("drop: %d %v", res.StatusCode, got)
	} else if _, ok := got["cascaded"]; ok {
		t.Errorf("a drop without cascade answers cascaded: %v", got["cascaded"])
	}
}

func TestTaskDropCascadeRoute(t *testing.T) {
	a := newAPI(t)
	parent := decode(t, a.create(`{"title":"parent"}`))
	kid := fmt.Sprint(decode(t, a.create(fmt.Sprintf(`{"title":"kid","parent_id":%q}`, parent["id"])))["key"])
	path := fmt.Sprintf("/api/v1/tasks/%s/drop", parent["key"])
	for body, want := range map[string]int{`{"resolution":"obsolete","reason":"x"}`: http.StatusConflict, `{"cascade":1}`: http.StatusUnprocessableEntity} {
		if res := a.do(http.MethodPost, path, "application/json", strings.NewReader(body)); res.StatusCode != want {
			t.Errorf("%s: %d %s; want %d", body, res.StatusCode, res.Body, want)
		}
	}
	res := a.do(http.MethodPost, path, "application/json", strings.NewReader(`{"resolution":"obsolete","reason":"x","cascade":true}`))
	if got := decode(t, res); got["status"] != "dropped" || fmt.Sprint(got["cascaded"]) != "["+kid+"]" {
		t.Errorf("cascade: %d %v %v; want %s dropped too", res.StatusCode, got["status"], got["cascaded"], kid)
	}
}

package rest_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestTaskCloseRoute(t *testing.T) {
	a := newAPI(t)
	key := fmt.Sprint(decode(t, a.create(`{"title":"closed"}`))["key"])
	post := func(body string) *reply {
		return a.do(http.MethodPost, "/api/v1/tasks/"+key+"/close", "application/json", strings.NewReader(body))
	}
	for _, body := range []string{`{"reason":7}`, `{}`, `{"hurry":true,"reason":"x"}`} {
		if res := post(body); res.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("close %s: %d %s", body, res.StatusCode, res.Body)
		}
	}
	res := post(`{"reason":"done outside Ergon"}`)
	if got := decode(t, res); res.StatusCode != http.StatusOK || got["status"] != "done" || got["resolution"] != "completed" {
		t.Errorf("close: %d %v", res.StatusCode, got)
	}
}

func TestTaskReopenRoute(t *testing.T) {
	a := newAPI(t)
	key := fmt.Sprint(decode(t, a.create(`{"title":"reopened"}`))["key"])
	post := func(op, body string) *reply {
		return a.do(http.MethodPost, "/api/v1/tasks/"+key+"/"+op, "application/json", strings.NewReader(body))
	}
	if res := post("reopen", `{"ready":"yes"}`); res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("reopen with ready of the wrong type: %d %s", res.StatusCode, res.Body)
	}
	post("close", `{"reason":"done"}`)
	res := post("reopen", `{"ready":true,"reason":"more to do"}`)
	if got := decode(t, res); res.StatusCode != http.StatusOK || got["status"] != "inbox" || got["resolution"] != nil {
		t.Errorf("reopen (no goal, so not ready): %d %v", res.StatusCode, got)
	}
}

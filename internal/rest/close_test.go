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
	for _, body := range []string{`{"reason":7}`, `{}`, `{"force":true,"reason":"x"}`} {
		if res := post(body); res.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("close %s: %d %s", body, res.StatusCode, res.Body)
		}
	}
	res := post(`{"reason":"done outside Ergon"}`)
	if got := decode(t, res); res.StatusCode != http.StatusOK || got["status"] != "done" || got["resolution"] != "completed" {
		t.Errorf("close: %d %v", res.StatusCode, got)
	}
}

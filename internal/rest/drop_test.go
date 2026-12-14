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
	}
}

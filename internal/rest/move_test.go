package rest_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestTaskMoveRoute(t *testing.T) {
	a := newAPI(t)
	first := fmt.Sprint(decode(t, a.create(`{"title":"first"}`))["key"])
	second := fmt.Sprint(decode(t, a.create(`{"title":"second"}`))["key"])
	post := func(body string) *reply {
		return a.do(http.MethodPost, "/api/v1/tasks/"+second+"/move", "application/json", strings.NewReader(body))
	}
	if res := post(`{"before":7,"expected_version":1}`); res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("a task of the wrong type: %d %s", res.StatusCode, res.Body)
	}
	if res := post(`{"before":"` + first + `"}`); res.StatusCode != http.StatusPreconditionRequired {
		t.Errorf("no version: %d %s", res.StatusCode, res.Body)
	}
	res := post(`{"before":"` + first + `","expected_version":1}`)
	if got := decode(t, res); res.StatusCode != http.StatusOK || got["version"] != float64(2) {
		t.Errorf("move: %d %v", res.StatusCode, got)
	}
}

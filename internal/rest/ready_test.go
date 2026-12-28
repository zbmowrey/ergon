package rest_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestTaskReadyRoute(t *testing.T) {
	a := asOwner(t)
	post := func(key, op, body string) *reply {
		return a.do(http.MethodPost, "/api/v1/tasks/"+key+"/"+op, "application/json", strings.NewReader(body))
	}
	bare := fmt.Sprint(decode(t, a.create(`{"title":"no goal"}`))["key"])
	if res := post(bare, "ready", `{"force":true}`); res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("ready with a member it does not take: %d %s", res.StatusCode, res.Body)
	}
	if res := post(bare, "ready", `{}`); res.StatusCode != http.StatusConflict || !strings.Contains(string(res.Body), `"goal"`) {
		t.Errorf("ready without a goal or lane: %d %s", res.StatusCode, res.Body)
	}
	key := fmt.Sprint(decode(t, a.create(`{"title":"approve me","goal":"g","lane":"any","requires_approval":true}`))["key"])
	if got := decode(t, post(key, "ready", `{"reason":"filed"}`)); got["status"] != "needs_owner" || got["status_reason"] != "approval" {
		t.Errorf("ready of a task needing approval: %v", got)
	}
	for _, body := range []string{`{"decision":"perhaps"}`, `{"decision":true}`, `{"decision":"approved","note":3}`, `{"decision":"approved","force":true}`} {
		if res := post(key, "decide_approval", body); res.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("decide_approval %s: %d %s", body, res.StatusCode, res.Body)
		}
	}
	for body, status := range map[string]int{
		`{"decision":"declined"}`:                      http.StatusPreconditionRequired,
		`{"decision":"approved","expected_version":1}`: http.StatusConflict,
	} {
		if got := post(key, "decide_approval", body); got.StatusCode != status || !strings.Contains(string(got.Body), "Review the current brief") {
			t.Errorf("decision %s: %d %s", body, got.StatusCode, got.Body)
		}
	}
	res := post(key, "decide_approval", `{"decision":"approved","note":"go ahead","expected_version":2,"on_behalf_of":null}`)
	if got := decode(t, res); res.StatusCode != http.StatusOK || got["status"] != "ready" || got["approved_at"] == nil {
		t.Errorf("decide_approval approved: %d %v", res.StatusCode, got)
	}
}

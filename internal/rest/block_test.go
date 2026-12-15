package rest_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestTaskBlockRoutes(t *testing.T) {
	a := asOwner(t)
	post := func(key, op, body string) *reply {
		return a.do(http.MethodPost, "/api/v1/tasks/"+key+"/"+op, "application/json", strings.NewReader(body))
	}
	key := fmt.Sprint(decode(t, a.create(`{"title":"block me"}`))["key"])
	if res := post(key, "block", `{"reason":"why","hurry":true}`); res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("block with a member it does not take: %d %s", res.StatusCode, res.Body)
	}
	if res := post(key, "block", `{"reason":"why","force":"yes"}`); res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("block with text for force: %d %s", res.StatusCode, res.Body)
	}
	if res := post(key, "block", `{"reason":1}`); res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("block with a number for reason: %d %s", res.StatusCode, res.Body)
	}
	if res := post(key, "unready", `{}`); res.StatusCode != http.StatusConflict {
		t.Errorf("unready of an inbox task: %d %s", res.StatusCode, res.Body)
	}
	if got := decode(t, post(key, "block", `{"reason":"waits","blocked_on":"a reply"}`)); got["status"] != "blocked" || got["blocked_on"] != "a reply" {
		t.Errorf("block: %v", got)
	}
	if got := decode(t, post(key, "unblock", `{"reason":"answered"}`)); got["status"] != "inbox" || got["status_reason"] != "unblocked" {
		t.Errorf("unblock: %v", got)
	}
}

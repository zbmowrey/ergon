package rest_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/rest"
)

// CL-2: a claim that finds nothing is 200 {claimed: false}, not a refusal; a peek's query is read
// as the contract says, and a bad one is a problem naming the parameter.
func TestQueueAnswersNothingAndRefusesABadPeek(t *testing.T) {
	a := asOwner(t)
	res := a.do(http.MethodPost, rest.Prefix+"/queue/claim", "application/json", strings.NewReader(`{"lane":"any"}`))
	if res.StatusCode != http.StatusOK || !strings.Contains(string(res.Body), `"claimed":false`) {
		t.Errorf("a claim of nothing: %d %s", res.StatusCode, res.Body)
	}
	for _, q := range []string{"limit=x", "status=lost"} {
		res = a.do(http.MethodGet, rest.Prefix+"/flow/summary?"+q, "", nil)
		if res.StatusCode != http.StatusBadRequest || !strings.Contains(string(res.Body), strings.Split(q, "=")[0]) {
			t.Errorf("flow summary ?%s: %d %s", q, res.StatusCode, res.Body)
		}
	}
	for _, q := range []string{"limit=x", "include_accepted=yes"} {
		res = a.do(http.MethodGet, rest.Prefix+"/queue/peek?"+q, "", nil)
		if res.StatusCode != http.StatusBadRequest || !strings.Contains(string(res.Body), strings.Split(q, "=")[0]) {
			t.Errorf("peek ?%s: %d %s", q, res.StatusCode, res.Body)
		}
	}
}

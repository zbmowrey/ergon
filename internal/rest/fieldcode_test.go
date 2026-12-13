package rest_test

import (
	"strings"
	"testing"
)

// S-07 criterion 2 over REST: errors names each failing field with its code, a field over its
// limit with the limit, and a parameter the route cannot read the same way (invalid_parameter).
func TestS07_AC2_EachFailingFieldHasItsCode(t *testing.T) {
	a := newAPI(t)
	body := `{"title":"` + strings.Repeat("x", 201) + `","type":"nope","nope":1}`
	p := wantProblem(t, a.do("POST", "/api/v1/tasks", "application/json", strings.NewReader(body)), 422, "validation_failed")
	got := map[string]map[string]any{}
	errs, _ := p["errors"].([]any)
	for _, e := range errs {
		m, _ := e.(map[string]any)
		name, _ := m["field"].(string)
		got[name] = m
	}
	if got["title"]["code"] != "too_long" || got["title"]["max"] != float64(200) || got["type"]["code"] != "not_allowed" ||
		got["nope"]["code"] != "unknown_field" || len(errs) != 3 {
		t.Errorf("errors: %v", errs)
	}
	p = wantProblem(t, a.do("GET", "/api/v1/events?limit=many", "", nil), 400, "invalid_parameter")
	errs, _ = p["errors"].([]any)
	var first map[string]any
	if len(errs) == 1 {
		first, _ = errs[0].(map[string]any)
	}
	if first["field"] != "limit" || first["code"] != "wrong_type" {
		t.Errorf("invalid_parameter errors: %v", p["errors"])
	}
}

package rest_test

import (
	"net/http"
	"strings"
	"testing"
)

// Every row saved with PUT names the member of its body that it cannot read (ERG-2321): a whole
// number past what the row can hold is out_of_range, like one past the field's own bound, and
// anything else is wrong_type.
func TestAPutRowNamesTheFieldItCannotRead(t *testing.T) {
	a := asOwner(t)
	const tooBig = "99999999999999999999"
	for _, c := range []struct{ path, body, field, code string }{
		{"/lanes/fable", `{"name":"Fable","lease_seconds":` + tooBig + `}`, "lease_seconds", "out_of_range"},
		{"/lanes/fable", `{"name":"Fable","position":` + tooBig + `}`, "position", "out_of_range"},
		{"/lanes/fable", `{"name":"Fable","lease_seconds":1.5}`, "lease_seconds", "wrong_type"},
		{"/lanes/fable", `{"name":"Fable","lease_seconds":"1800"}`, "lease_seconds", "wrong_type"},
		{"/lanes/fable", `{"name":` + tooBig + `}`, "name", "wrong_type"},
		{"/lanes/fable", `{"name":"Fable","accepts_from":[7]}`, "accepts_from", "wrong_type"},
		{"/actors/w", `{"display_name":"W","kind":7}`, "kind", "wrong_type"},
	} {
		status, code := http.StatusBadRequest, "invalid_parameter"
		if c.code == "out_of_range" {
			status, code = http.StatusUnprocessableEntity, "validation_failed"
		}
		p := wantProblem(t, a.do(http.MethodPut, "/api/v1"+c.path, "application/json", strings.NewReader(c.body)), status, code)
		errs, _ := p["errors"].([]any)
		if len(errs) != 1 {
			t.Errorf("%s %s: %v", c.path, c.body, p)
			continue
		}
		if first, _ := errs[0].(map[string]any); first["field"] != c.field || first["code"] != c.code {
			t.Errorf("%s %s: %v, want %s %s", c.path, c.body, first, c.field, c.code)
		}
	}
}

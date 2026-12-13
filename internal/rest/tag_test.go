package rest_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestTagRoutes(t *testing.T) {
	a := newAPI(t)
	patch := func(name, body string) *reply {
		return a.do(http.MethodPatch, "/api/v1/tags/"+name, "application/json", strings.NewReader(body))
	}
	if res := patch("bug", `{"color":"#ff0000"}`); res.StatusCode != http.StatusNotFound {
		t.Fatalf("a tag no task used: %d %s", res.StatusCode, res.Body)
	}
	a.create(`{"title":"x","tags":["bug","ci"]}`)
	res := patch("bug", `{"color":"#ff0000","description":"Broken","reason":"style"}`)
	got := decode(t, res)
	if _, hasUses := got["uses"]; res.StatusCode != http.StatusOK || got["color"] != "#ff0000" || hasUses {
		t.Fatalf("update: %d %v", res.StatusCode, got)
	}
	if res := patch("bug", `{"color":7}`); res.StatusCode != http.StatusBadRequest {
		t.Errorf("a number: %d", res.StatusCode)
	}
	if res := patch("bug", "{"); res.StatusCode != http.StatusBadRequest {
		t.Errorf("bad JSON: %d", res.StatusCode)
	}
}

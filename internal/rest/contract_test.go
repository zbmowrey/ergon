package rest_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport/contract"
)

// TestTheContractNamesEveryRoute: the generated document has one operation per route, its
// operationId the catalogue's name (04#6), beside the contract's own route.
func TestTheContractNamesEveryRoute(t *testing.T) {
	t.Parallel()
	spec, err := rest.Contract()
	if err != nil {
		t.Fatal(err)
	}
	for _, rt := range append(rest.Routes(), rest.Route{Op: "contract.get"}) {
		if !bytes.Contains(spec, []byte("operationId: "+rt.Op+"\n")) {
			t.Errorf("openapi.yaml has no operation %s", rt.Op)
		}
	}
}

// TestTheContractIsServedWithoutAToken: GET /api/v1/openapi.yaml answers the file to anyone (04#6).
func TestTheContractIsServedWithoutAToken(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	rest.New(harness.NewCore(t).Core, cfg).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, rest.ContractPath, nil))
	res := replyOf(t, rec)
	want, err := rest.Contract()
	if err != nil || res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "application/yaml" || !bytes.Equal(res.Body, want) {
		t.Errorf("%d %s, %d bytes; want 200 application/yaml and the contract", res.StatusCode, res.Header.Get("Content-Type"), len(res.Body))
	}
}

// S-09 criterion 4: the contract tells a client to ignore an answer field it does not know, and
// no answer's schema forbids one (04#12, API-17).
func TestS09_AC4_TheContractSaysToIgnoreUnknownFields(t *testing.T) {
	t.Parallel()
	spec, err := rest.Contract()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(spec, []byte("A client must ignore answer fields it does not know (API-17).")) {
		t.Error("openapi.yaml does not tell a client to ignore fields it does not know")
	}
	for _, o := range contract.Operations() {
		for _, s := range []*contract.Schema{o.Result, o.ToolResult()} {
			if s.AdditionalProperties != nil {
				t.Errorf("%s: an answer's schema limits the fields it may carry", o.Name)
			}
		}
	}
}

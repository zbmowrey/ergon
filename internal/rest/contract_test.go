package rest_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport"
	"github.com/zbmowrey/ergon/internal/transport/contract"
)

// contractFile is the committed REST contract (04#12).
const contractFile = "../../docs/openapi.yaml"

// TestTheContractFileIsGenerated is G8's regenerate-and-diff: docs/openapi.yaml is what the
// catalogue generates, byte for byte, so a hand edit or a change to an operation without the file
// fails. Only `just contract` writes it (ERGON_WRITE_CONTRACT), never CI.
func TestTheContractFileIsGenerated(t *testing.T) {
	t.Parallel()
	got, err := rest.Contract()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("ERGON_WRITE_CONTRACT") == "1" {
		if werr := os.WriteFile(contractFile, got, 0o600); werr != nil {
			t.Fatal(werr)
		}
	}
	want, err := os.ReadFile(contractFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("docs/openapi.yaml is not what the catalogue generates: run just contract, and do not edit the file by hand")
	}
}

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
	rest.New(harness.NewCore(t).Core, transport.Config{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, rest.ContractPath, nil))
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

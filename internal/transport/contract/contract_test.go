package contract_test

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
	"github.com/zbmowrey/ergon/internal/transport/contract"
)

// TestEveryOperationOnRESTOrMCPHasAContract: the contract and the catalogue name the same
// operations (PL-6, PL-7), so neither surface can offer an operation the contract does not state.
func TestEveryOperationOnRESTOrMCPHasAContract(t *testing.T) {
	t.Parallel()
	var offered, stated []string
	for _, e := range ops.Catalogue() {
		if slices.Contains(e.Surfaces, domain.SurfaceAPI) || slices.Contains(e.Surfaces, domain.SurfaceMCP) {
			offered = append(offered, e.Name)
		}
	}
	for _, o := range contract.Operations() {
		stated = append(stated, o.Name)
	}
	if !slices.Equal(offered, stated) {
		t.Fatalf("catalogue offers %v on REST or MCP, the contract states %v", offered, stated)
	}
}

// A caller of OperationNamed may change what it gets; SharedOperation hands out the contract itself,
// so it copies nothing (ERG-2373).
func TestOnlyOperationNamedCopiesTheSchemas(t *testing.T) {
	t.Parallel()
	shared, ok := contract.SharedOperation(ops.OpTaskCreate)
	again, _ := contract.SharedOperation(ops.OpTaskCreate)
	if !ok || shared.Result != again.Result || shared.Tool != again.Tool {
		t.Error("SharedOperation copied the schemas")
	}
	own, _ := contract.OperationNamed(ops.OpTaskCreate)
	own.Result.Description = "changed"
	own.Args(domain.SurfaceMCP).Properties["title"].Description = "changed"
	if shared.Result.Description == "changed" || shared.Args(domain.SurfaceMCP).Properties["title"].Description == "changed" {
		t.Error("a change to OperationNamed's answer reached the contract")
	}
	if _, ok := contract.SharedOperation("no.such"); ok {
		t.Error("SharedOperation found an operation that is not there")
	}
}

// An estimate stored before its upper bound is still shown, so only the arguments state the bound
// (ERG-2321).
func TestOnlyTheArgumentsBoundAnEstimate(t *testing.T) {
	t.Parallel()
	if most := contract.Task().Properties["expected_minutes"].Maximum; most != nil {
		t.Errorf("a task's estimate is shown up to %.0f only", *most)
	}
	if most := contract.TaskCreate().Properties["expected_minutes"].Maximum; most == nil || *most != domain.ExpectedMinutesMax {
		t.Errorf("task.create takes an estimate up to %v", most)
	}
}

// TestEverySchemaResolves: each argument and result schema is valid JSON Schema 2020-12.
func TestEverySchemaResolves(t *testing.T) {
	t.Parallel()
	for _, o := range contract.Operations() {
		for name, s := range map[string]*contract.Schema{
			"rest args": o.Args(domain.SurfaceAPI), "mcp args": o.Args(domain.SurfaceMCP),
			"result": o.Result, "tool result": o.ToolResult(),
		} {
			if _, err := s.Resolve(nil); err != nil {
				t.Errorf("%s %s: %v", o.Name, name, err)
			}
		}
	}
}

// TestTaskOnTheWireIsValid: a new task, written as REST sends it (nulls) and as MCP sends it
// (nulls left out), is valid against the task schema; a wrong status is not.
func TestTaskOnTheWireIsValid(t *testing.T) {
	t.Parallel()
	task, err := domain.NewTask(domain.Filing{ID: uuid.New(), Number: 7, By: uuid.New()},
		domain.Input{"title": "Fix the build"}, domain.WriterProducer, time.Unix(1_800_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	rs := resolved(t, contract.Task())
	for name, m := range map[string]map[string]any{"rest": transport.TaskJSON(task), "mcp": transport.Compact(transport.TaskJSON(task))} {
		if err := rs.Validate(asJSON(t, m)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	bad := transport.TaskJSON(task)
	bad["status"] = "lost"
	if rs.Validate(asJSON(t, bad)) == nil {
		t.Error("a status outside the enum is valid")
	}
}

// TestTaskCreateNeedsOnlyTheTitle: of the fields a Producer writes, only the title has neither a
// default nor null; the system's fields are not arguments.
func TestTaskCreateNeedsOnlyTheTitle(t *testing.T) {
	t.Parallel()
	s := contract.TaskCreate()
	if !slices.Equal(s.Required, []string{"title"}) {
		t.Errorf("required = %v, want [title]", s.Required)
	}
	for _, name := range []string{"id", "status", "version", "created_by"} {
		if _, ok := s.Properties[name]; ok {
			t.Errorf("%s is an argument of task.create; only Ergon writes it", name)
		}
	}
	if _, ok := s.Properties["reason"]; !ok {
		t.Error("task.create takes no reason")
	}
}

// TestWritesTakeTheIdempotencyKeyOnMCPOnly: on REST the key is a header (04#4), on MCP an
// argument of every write (05#5.3), and never of a read.
func TestWritesTakeTheIdempotencyKeyOnMCPOnly(t *testing.T) {
	t.Parallel()
	for _, o := range contract.Operations() {
		e, _ := ops.EntryNamed(o.Name)
		_, onMCP := o.Args(domain.SurfaceMCP).Properties["idempotency_key"]
		_, onREST := o.Args(domain.SurfaceAPI).Properties["idempotency_key"]
		if onREST || onMCP != (e.Kind == ops.KindWrite) {
			t.Errorf("%s (%s): idempotency_key on REST %v, on MCP %v", o.Name, e.Kind, onREST, onMCP)
		}
	}
	meta, _ := contract.OperationNamed(ops.OpMetaDescribe)
	if _, ok := meta.Args(domain.SurfaceAPI).Properties["part"]; ok {
		t.Error("part is meta_describe's argument on MCP; GET /meta answers every part")
	}
}

func resolved(t *testing.T, s *contract.Schema) *jsonschema.Resolved {
	t.Helper()
	rs, err := s.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// asJSON is v as a JSON document decodes: what a client reads.
func asJSON(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

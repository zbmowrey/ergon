package contract_test

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
	"github.com/zbmowrey/ergon/internal/transport/contract"
)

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
	resolved(t, s)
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

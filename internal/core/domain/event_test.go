package domain_test

import (
	"encoding/json"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func changesByField(cs []domain.Change) map[string]domain.Change {
	m := map[string]domain.Change{}
	for _, c := range cs {
		m[c.Field] = c
	}
	return m
}

func TestTaskChangesOfANewTaskListEveryValueWithBeforeNull(t *testing.T) {
	task, err := domain.NewTask(filing(3),
		domain.Input{"title": "One", "goal": "Do it"}, domain.WriterProducer, filedAt)
	if err != nil {
		t.Fatal(err)
	}
	task.Ordinal = domain.OrdinalAfter("")
	got := changesByField(domain.TaskChanges(nil, &task))
	for _, f := range domain.TaskFields() {
		c, listed := got[f.Name]
		hasValue := f.Get(&task) != nil
		switch {
		case f.Meta || f.Name == "key":
			if listed {
				t.Errorf("%s is listed; meta fields and the key are not changes", f.Name)
			}
		case hasValue != listed:
			t.Errorf("%s: has a value %v, listed %v", f.Name, hasValue, listed)
		case listed && string(c.Before) != "null":
			t.Errorf("%s: before %s, want null for a new row", f.Name, c.Before)
		}
	}
	if string(got["title"].After) != `"One"` || string(got["status"].After) != `"inbox"` || string(got["number"].After) != "3" {
		t.Errorf("after values: %s %s %s", got["title"].After, got["status"].After, got["number"].After)
	}
	if _, ok := got["description"]; ok {
		t.Error("a null field of a new task is listed")
	}
}

func TestTaskChangesListOnlyTheFieldsThatDiffer(t *testing.T) {
	before, err := domain.NewTask(filing(1),
		domain.Input{"title": "One", "tags": []string{"a"}}, domain.WriterProducer, filedAt)
	if err != nil {
		t.Fatal(err)
	}
	after := before
	after.Tags = []string{"a", "b"}
	after.Version++
	after.Description = new("now described")
	got := domain.TaskChanges(&before, &after)
	if len(got) != 2 || got[0].Field != "description" || got[1].Field != "tags" {
		t.Fatalf("changes %+v, want description then tags (table order; version is meta)", got)
	}
	var tags []string
	if err := json.Unmarshal(got[1].After, &tags); err != nil || len(tags) != 2 || string(got[1].Before) != `["a"]` {
		t.Errorf("tags change %s -> %s", got[1].Before, got[1].After)
	}
	if string(got[0].Before) != "null" {
		t.Errorf("description before %s, want null", got[0].Before)
	}
	if len(domain.TaskChanges(&before, &before)) != 0 {
		t.Error("a task compared with itself has changes")
	}
}

func TestEntityEnumListsEveryEntity(t *testing.T) {
	e, ok := domain.EnumNamed("entity")
	if !ok || len(e.Values) != 13 || !e.Has(string(domain.EntityTask)) || !e.Has(string(domain.EntityCredential)) {
		t.Fatalf("entity enum: %+v", e)
	}
}

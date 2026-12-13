package domain

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Event is one audit event (docs/02-domain-model.md section 12): one change, when, who, what
// and why. A nullable field is a pointer and nil is null. Events are never changed (E-3).
type Event struct {
	Seq            int64
	ID             uuid.UUID
	OccurredAt     time.Time
	Actor          uuid.UUID
	OnBehalfOf     *uuid.UUID
	SessionRef     *string
	WorkerLabel    *string
	Surface        Surface
	Action         string
	Entity         Entity
	EntityID       uuid.UUID
	TaskID         *uuid.UUID
	AttemptID      *uuid.UUID
	Changes        []Change
	Reason         *string
	FromStatus     *Status
	ToStatus       *Status
	TaskVersion    *int64
	RequestID      *string
	IdempotencyKey *string
}

// Change is one field an event changed, with its whole value before and after as JSON; null
// stands for no value (02#12, changes).
type Change struct {
	Field  string          `json:"field"`
	Before json.RawMessage `json:"before"`
	After  json.RawMessage `json:"after"`
}

// TaskChanges is what an event about a task records (E-1): one item per field whose value
// differs between before and after, in table order, leaving out the meta fields (the event
// carries the version itself) and the key, which is derived. A nil before is a new task: one
// item for each field it holds a value in, with before null (02#12).
func TaskChanges(before, after *Task) []Change {
	var out []Change
	for _, f := range TaskFields() {
		if f.Meta || f.Name == fieldKey {
			continue
		}
		var was any
		if before != nil {
			was = f.Get(before)
		}
		now := f.Get(after)
		if (before == nil && now == nil) || (before != nil && sameValue(was, now)) {
			continue
		}
		out = append(out, Change{Field: f.Name, Before: jsonOf(was), After: jsonOf(now)})
	}
	return out
}

// jsonOf encodes one value a field's Get returns; each of those types has a JSON form.
func jsonOf(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("domain: a field value has no JSON form: %v", err))
	}
	return b
}

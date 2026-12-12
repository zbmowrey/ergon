package domain

import (
	"encoding/json"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Probe is the walking skeleton's one row (docs/11-roadmap.md section 4.2, PH-03). It holds
// one field of each column type Ergon will use (01#13 B6) and implements no story. Everything
// named probe is deleted by the first task of phase 2 (E2.7).
type Probe struct {
	ID        uuid.UUID
	Label     string          // text with a length check
	Tags      []string        // text[]
	Payload   json.RawMessage // jsonb
	Bytes     []byte          // bytea
	CreatedAt time.Time       // timestamptz
	SeenAt    *time.Time      // nullable timestamptz
}

// ProbeInput is what a caller gives probe.write.
type ProbeInput struct {
	Label   string
	Tags    []string
	Payload json.RawMessage
	Bytes   []byte
	SeenAt  *time.Time
}

// Limits of the probe's fields.
const (
	ProbeLabelMax = 200
	ProbeTagsMax  = 20
	ProbeTagMax   = 64
	ProbeBytesMax = 64 << 10
)

// ValidateProbe checks a probe input with pure rules. It names every field that fails.
func ValidateProbe(in ProbeInput) error {
	var fields []FieldProblem
	add := func(field, problem string) { fields = append(fields, FieldProblem{field, problem}) }

	switch n := utf8.RuneCountInString(in.Label); {
	case !utf8.ValidString(in.Label):
		add("label", "is not valid UTF-8")
	case n == 0:
		add("label", "is required")
	case n > ProbeLabelMax:
		add("label", fmt.Sprintf("is longer than %d characters", ProbeLabelMax))
	}
	if len(in.Tags) > ProbeTagsMax {
		add("tags", fmt.Sprintf("has more than %d tags", ProbeTagsMax))
	}
	for i, tag := range in.Tags {
		if tag == "" || utf8.RuneCountInString(tag) > ProbeTagMax || !utf8.ValidString(tag) {
			add(fmt.Sprintf("tags[%d]", i), fmt.Sprintf("must be 1 to %d characters of UTF-8", ProbeTagMax))
		}
	}
	if len(in.Payload) > 0 && !json.Valid(in.Payload) {
		add("payload", "is not valid JSON")
	}
	if len(in.Bytes) > ProbeBytesMax {
		add("bytes", fmt.Sprintf("is larger than %d bytes", ProbeBytesMax))
	}
	if len(fields) == 0 {
		return nil
	}
	return &RefusalError{Code: CodeValidationFailed, Detail: "the probe input is not valid", Fields: fields}
}

// NewProbe builds the row for a valid input. Empty values are stored as empty, never as null:
// no tags is an empty list, no payload is {} and no bytes is an empty byte string. Times are
// UTC to the microsecond, PostgreSQL's precision, so a stored row reads back equal.
func NewProbe(id uuid.UUID, now time.Time, in ProbeInput) Probe {
	payload := json.RawMessage("{}")
	if len(in.Payload) > 0 {
		payload = append(json.RawMessage(nil), in.Payload...)
	}
	p := Probe{
		ID:        id,
		Label:     in.Label,
		Tags:      append([]string{}, in.Tags...),
		Payload:   payload,
		Bytes:     append([]byte{}, in.Bytes...),
		CreatedAt: StorageTime(now),
	}
	if in.SeenAt != nil {
		seen := StorageTime(*in.SeenAt)
		p.SeenAt = &seen
	}
	return p
}

// StorageTime is t in UTC, cut to the microsecond.
func StorageTime(t time.Time) time.Time {
	return t.UTC().Truncate(time.Microsecond)
}

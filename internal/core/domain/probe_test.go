package domain_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestValidateProbeAcceptsAFullInput(t *testing.T) {
	in := domain.ProbeInput{Label: "ok", Tags: []string{"a"}, Payload: json.RawMessage(`{"k":1}`), Bytes: []byte{0, 1}}
	if err := domain.ValidateProbe(in); err != nil {
		t.Fatalf("ValidateProbe: %v", err)
	}
}

func TestValidateProbeNamesEveryBadField(t *testing.T) {
	in := domain.ProbeInput{
		Label:   strings.Repeat("x", domain.ProbeLabelMax+1),
		Tags:    []string{"", strings.Repeat("t", domain.ProbeTagMax+1)},
		Payload: json.RawMessage("{"),
		Bytes:   make([]byte, domain.ProbeBytesMax+1),
	}
	r, ok := domain.RefusalOf(domain.ValidateProbe(in))
	if !ok || r.Code != domain.CodeValidationFailed {
		t.Fatalf("want validation_failed, got %v", r)
	}
	got := map[string]bool{}
	for _, f := range r.Fields {
		got[f.Field] = true
	}
	for _, want := range []string{"label", "tags[0]", "tags[1]", "payload", "bytes"} {
		if !got[want] {
			t.Errorf("field %s not named; refusal: %v", want, r)
		}
	}
}

func TestValidateProbeRequiresALabel(t *testing.T) {
	r, ok := domain.RefusalOf(domain.ValidateProbe(domain.ProbeInput{}))
	if !ok || len(r.Fields) != 1 || r.Fields[0].Field != "label" {
		t.Fatalf("want one refusal for label, got %v", r)
	}
}

func TestNewProbeStoresEmptyValuesAsEmptyAndTimesInUTCMicroseconds(t *testing.T) {
	now := time.Date(2026, 12, 12, 3, 4, 5, 123456789, time.FixedZone("x", 3600))
	p := domain.NewProbe(uuid.Nil, now, domain.ProbeInput{Label: "l"})
	if p.Tags == nil || len(p.Tags) != 0 {
		t.Errorf("tags: want empty, not nil: %#v", p.Tags)
	}
	if string(p.Payload) != "{}" {
		t.Errorf("payload: want {}, got %s", p.Payload)
	}
	if p.Bytes == nil || len(p.Bytes) != 0 {
		t.Errorf("bytes: want empty, not nil: %#v", p.Bytes)
	}
	if p.CreatedAt.Location() != time.UTC || p.CreatedAt.Nanosecond() != 123456000 {
		t.Errorf("created_at: want UTC to the microsecond, got %v", p.CreatedAt)
	}
	if p.SeenAt != nil {
		t.Errorf("seen_at: want nil, got %v", p.SeenAt)
	}
}

func TestNewProbeCopiesItsInput(t *testing.T) {
	in := domain.ProbeInput{Label: "l", Tags: []string{"a"}, Bytes: []byte{1}}
	p := domain.NewProbe(uuid.Nil, time.Now(), in)
	in.Tags[0], in.Bytes[0] = "changed", 9
	if p.Tags[0] != "a" || p.Bytes[0] != 1 {
		t.Fatal("NewProbe shares memory with its input")
	}
}

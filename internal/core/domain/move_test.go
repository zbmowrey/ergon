package domain_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestCheckMove(t *testing.T) {
	high, odd := domain.PriorityHigh, domain.Priority("soon")
	cases := []struct {
		in     domain.MoveInput
		fields []string // the fields the refusal names, in order; none when accepted
	}{
		{domain.MoveInput{Before: new("ERG-1")}, nil},
		{domain.MoveInput{After: new("ERG-1")}, nil},
		{domain.MoveInput{Top: &high}, nil},
		{domain.MoveInput{Bottom: &high}, nil},
		{domain.MoveInput{}, []string{"before"}},
		{domain.MoveInput{Before: new("")}, []string{"before"}},
		{domain.MoveInput{Top: &odd}, []string{"top"}},
		{domain.MoveInput{After: new("ERG-1"), Bottom: &high}, []string{"after", "bottom"}},
	}
	for _, c := range cases {
		err := domain.CheckMove(c.in)
		r, _ := domain.RefusalOf(err)
		var got []string
		if r != nil {
			for _, f := range r.Fields {
				got = append(got, f.Field)
			}
		}
		if (err == nil) != (c.fields == nil) || len(got) != len(c.fields) {
			t.Errorf("CheckMove(%+v) = %v; want problems on %v", c.in, err, c.fields)
			continue
		}
		for i := range got {
			if got[i] != c.fields[i] || r.Code != domain.CodeValidationFailed {
				t.Errorf("CheckMove(%+v) names %v; want %v", c.in, got, c.fields)
			}
		}
	}
}

func TestATaskIsNotPlacedNextToItself(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	if err := domain.CheckMoveNextTo(a, b, domain.MoveInput{Before: new("x")}); err != nil {
		t.Errorf("two tasks: %v", err)
	}
	for _, in := range []domain.MoveInput{{Before: new("x")}, {After: new("x")}} {
		r, ok := domain.RefusalOf(domain.CheckMoveNextTo(a, a, in))
		want := "before"
		if in.After != nil {
			want = "after"
		}
		if !ok || r.Code != domain.CodeValidationFailed || r.Fields[0].Field != want {
			t.Errorf("itself (%+v): %v", in, r)
		}
	}
}

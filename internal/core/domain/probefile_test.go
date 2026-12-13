package domain_test

import (
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The probe's upload check outlives probe.upload by one step and goes with the probe's domain
// types (decision W2-12f); until then it keeps its refusals.
func TestTheProbeUploadCheckRefusesTooLargeAndEmpty(t *testing.T) {
	for _, c := range []struct {
		in   domain.ProbeUploadInput
		code domain.Code
	}{
		{domain.ProbeUploadInput{Declared: domain.FileMax + 1, Body: strings.NewReader("")}, domain.CodeLimitExceeded},
		{domain.ProbeUploadInput{Declared: -1}, domain.CodeValidationFailed},
	} {
		if r, ok := domain.RefusalOf(domain.ValidateProbeUpload(c.in)); !ok || r.Code != c.code {
			t.Errorf("%+v: got %v, want %s", c.in, r, c.code)
		}
	}
	if err := domain.ValidateProbeUpload(domain.ProbeUploadInput{Declared: 1, Body: strings.NewReader("x")}); err != nil {
		t.Errorf("a good upload: %v", err)
	}
}

package domain_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// usage_detail has custom's limit, counted the same way (ERG-1794).
func TestUsageDetailIsJudgedWithItsNumbersWrittenOut(t *testing.T) {
	for detail, code := range map[string]domain.FieldCode{
		`{"k":1e300}`:   "",
		`{"k":1e20000}`: domain.FieldTooLong,
		`{"k":[` + strings.Repeat("1e308,", 99) + `1e308]}`:     domain.FieldTooLong,
		`{"k":"` + strings.Repeat("x", domain.CustomMax) + `"}`: domain.FieldTooLong,
		`{"k":1e200000}`: domain.FieldOutOfRange,
	} {
		ref, refused := domain.RefusalOf(domain.CheckUsage(domain.Usage{Detail: json.RawMessage(detail)}))
		if refused != (code != "") || refused && ref.Fields[0].Code != code {
			t.Errorf("%.40s: %+v, want %q", detail, ref, code)
		}
	}
}

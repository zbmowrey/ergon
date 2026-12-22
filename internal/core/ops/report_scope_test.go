package ops_test

import (
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestReportAllowsNothingElse: a scheduler's token that only reports may call nothing but the run
// family (02#22): no read, no claim, no task.
func TestReportAllowsNothingElse(t *testing.T) {
	for _, e := range ops.Catalogue() {
		if e.Allows([]domain.Capability{domain.CapReport}) && !strings.HasPrefix(e.Name, "run.") {
			t.Errorf("report alone allows %s", e.Name)
		}
	}
}

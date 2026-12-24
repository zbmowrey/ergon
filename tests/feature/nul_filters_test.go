package feature_test

import (
	"net/http"
	"testing"
)

// A NUL character in a dashboard address's query is refused with 400 before any read (ERG-1698):
// PostgreSQL cannot store or compare one, and answered such a filter with an error.
func TestDashboardRefusesNULInAQuery(t *testing.T) {
	for _, path := range []string{
		"/tasks?project=a%00b",
		"/tasks?q=a%00b",
		"/tasks?tag=a%00b",
		"/tasks?keys=a%00b",
		"/tasks?task=a%00b",
		"/board?project=a%00b",
		"/flow?lane=a%00b",
		"/tasks?lane=a%00b",
		"/tasks?created_by=a%00b",
		"/board?tag=a%00b",
		"/flow?tag=a%00b",
		"/board?lane=a%00b",
		"/flow?project=a%00b",
		"/flow?created_by=a%00b",
	} {
		t.Run(path, func(t *testing.T) {
			ownerOnList(t).Get(path).AssertStatus(http.StatusBadRequest)
		})
	}
}

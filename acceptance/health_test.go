package acceptance_test

import (
	"net/http"
	"testing"
)

// The frame's own test: the built Ergon is up and reached over HTTP only. Story tests join it
// with the story id and criterion in their names (C04_AC2, DOD-S-7).
func TestTheBuiltErgonAnswersHealth(t *testing.T) {
	if code, _ := get(t, "/up"); code != http.StatusOK {
		t.Fatalf("GET /up = %d, want 200", code)
	}
}

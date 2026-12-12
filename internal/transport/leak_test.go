package transport_test

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain fails the package when a test leaves a goroutine running (03#6 T6).
func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

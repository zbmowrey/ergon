package panics_test

import (
	"errors"
	"runtime"
	"strings"
	"testing"

	"go.uber.org/goleak"

	"github.com/zbmowrey/ergon/internal/core/domain/panics"
)

const secret = "made-up-secret-7f3a"

// TestMain fails the package if a test leaves a goroutine running (T6-leak, 03#6).
func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

func TestCauseNeverShowsTheValue(t *testing.T) {
	for want, p := range map[string]any{
		"a string, not shown":              secret,
		"a *errors.errorString, not shown": errors.New(secret),
	} {
		if got := panics.Cause(p).Error(); got != want {
			t.Errorf("Cause = %q; want %q", got, want)
		}
	}
}

func TestCauseKeepsTheRuntimesMessage(t *testing.T) {
	defer func() {
		p := recover()
		err := panics.Cause(p)
		var re runtime.Error
		if !errors.As(err, &re) || !strings.Contains(err.Error(), "index out of range") {
			t.Errorf("Cause = %v; want the runtime's error", err)
		}
	}()
	_ = strings.Fields("")[len(secret)]
}

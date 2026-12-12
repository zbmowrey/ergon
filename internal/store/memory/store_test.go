package memory_test

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/store/memory"
	"github.com/zbmowrey/ergon/internal/store/storetest"
)

func TestMemoryStorePassesTheContract(t *testing.T) {
	storetest.Run(t, func(*testing.T) storetest.Subject {
		s := memory.New()
		return storetest.Subject{
			Probes: s, Files: s, Blobs: s, Unit: s, Tasks: s, Events: s, Idempotency: s, Settings: s,
		}
	})
}

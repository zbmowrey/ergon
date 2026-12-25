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
			Unit: s, Tasks: s, Actors: s, Lanes: s, Tags: s, Attachments: s, Blobs: s, Links: s, Comments: s, Attempts: s, Questions: s, Queue: s, Events: s, Idempotency: s, Settings: s, Credentials: s, Views: s, Runs: s, Passkeys: s,
		}
	})
}

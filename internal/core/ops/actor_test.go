package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

var ownerCaller = domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceAPI, RequestID: "r"}

// TestActorWritesRefuseAndSkipNoChange: each refusal, and no event for no change (E-2).
func TestActorWritesRefuseAndSkipNoChange(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	save := func(handle string, kind domain.ActorKind, agentKind *string) error {
		_, err := h.SaveActor(ctx, ownerCaller, ops.ActorSaveInput{Actor: domain.ActorSave{
			Handle: handle, DisplayName: "W", Kind: kind, AgentKind: agentKind, Capabilities: []domain.Capability{domain.CapRead},
		}})
		return err
	}
	disable := func(handle string) error {
		_, err := h.DisableActor(ctx, ownerCaller, ops.ActorDisableInput{Handle: handle})
		return err
	}
	agent := new("claude-code")
	for i, err := range []error{save("worker-1", domain.ActorAgent, agent), save("worker-1", domain.ActorAgent, agent), disable("worker-1"), disable("worker-1")} {
		if err != nil {
			t.Errorf("step %d: %v", i, err)
		}
	}
	for i, c := range []struct {
		err  error
		code domain.Code
	}{
		{save("second", domain.ActorHuman, nil), domain.CodeValidationFailed},
		{disable("nobody"), domain.CodeNotFound},
		{disable(domain.OwnerHandle), domain.CodeValidationFailed},
	} {
		if !isCode(c.err, c.code) {
			t.Errorf("refusal %d: want %s, got %v", i, c.code, c.err)
		}
	}
	if high, _ := h.Store.HighWaterSeq(ctx); high != 2 {
		t.Errorf("%d events; want one save and one disable", high)
	}
}

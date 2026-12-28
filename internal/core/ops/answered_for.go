package ops

import (
	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// answeredFor is the owner when a caller answers on their behalf; the pipeline's step 2 lets only
// the owner be named (A-3).
func answeredFor(caller domain.Caller) *uuid.UUID {
	if caller.OnBehalfOf == "" {
		return nil
	}
	return new(domain.OwnerActorID())
}

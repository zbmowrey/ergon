package ops

import "context"

// PruneBatch is how many idempotency records one statement of a prune deletes, so a long backlog
// never holds its locks for long.
const PruneBatch = 1000

// PruneIdempotency deletes the idempotency records past IdempotencyRetention (IK-7) and returns how
// many. No call replays them any more, but their answers may hold text that was redacted since
// (E-7). Only the housekeeping tick calls it: it is on no surface, and it writes no event (01#3).
func (c *Core) PruneIdempotency(ctx context.Context) (int, error) {
	through, pruned := c.now().Add(-IdempotencyRetention), 0
	for {
		n, err := c.ports.Idempotency.DeleteIdempotencyRecords(ctx, through, PruneBatch)
		pruned += n
		if err != nil || n < PruneBatch {
			return pruned, err
		}
	}
}

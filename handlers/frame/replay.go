package frame

import (
	"context"
	"math"
	"strconv"

	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// Replay on reconnect (07#6 LV-5, W5-13: FT-m's full form). Every view carries the seq it was
// read at (the frame's seq prop). After the socket comes back, the page asks what happened
// after that seq: nothing means nothing to do, a few events mean refetch the view, and more than
// ReplayLimit means reload the whole page, since the gap is too large to trust a refetch.

// ReplayLimit is the largest gap the page catches up on with a refetch (LV-5: 500 events).
const ReplayLimit = 500

// Gap is what the page hears about the events after its seq.
type Gap struct {
	Events int   `json:"events"`
	High   int64 `json:"high"`
	Reload bool  `json:"reload"`
}

// Seq is the highest seq committed now: the seq a view's props were read at.
func Seq(ctx context.Context, core *ops.Core, caller domain.Caller) (int64, error) {
	page, err := core.ListEvents(ctx, caller, ops.EventFilter{After: math.MaxInt64, Limit: 1})
	return page.HighWaterSeq, err
}

// Since answers GET /frame/since?seq=N: how many events came after N, up to ReplayLimit + 1.
func Since(r *web.Request) *web.Response {
	after, err := strconv.ParseInt(r.URL.Query().Get("seq"), 10, 64)
	if err != nil || after < 0 {
		return web.JSON(Gap{Reload: true})
	}
	core, caller, ctx := services.From(r).Core, Caller(r), r.Context()
	gap := Gap{High: after}
	for gap.Events <= ReplayLimit {
		page, err := core.ListEvents(ctx, caller, ops.EventFilter{After: after, Limit: ops.PageMax})
		if err != nil {
			return web.Fail(err)
		}
		gap.Events += len(page.Events)
		gap.High = page.HighWaterSeq
		if !page.More || len(page.Events) == 0 {
			break
		}
		after = page.Events[len(page.Events)-1].Seq
	}
	gap.Reload = gap.Events > ReplayLimit
	return web.JSON(gap)
}

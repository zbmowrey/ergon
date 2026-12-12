// Package live is the signed-in page with one live prop (docs/11-roadmap.md section 4.2, PH-04):
// the standing proof that realtime works. In phase 1 its prop is the number of probes; from
// phase 2 it is the number of tasks.
package live

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/realtime"
	"github.com/zbmowrey/ergon/services"
)

// Probe is what the page shows of one probe: no payload, no bytes.
type Probe struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"created_at"`
}

// Show renders the page. Its live prop, probes, reloads on every signal on the instance
// channel. With ?probe=<id> it also shows that probe, reloaded only by signals on the probe's
// own channel (R2; the detail pane of phase 5 takes its place).
func Show(r *web.Request) *web.Response {
	core := services.From(r).Core
	caller := services.UserCaller(models.CurrentUser(r).ID, "")

	props := inertia.Props{
		"probes": inertia.Lazy(func(ctx context.Context) (int, error) {
			return core.ProbeCount(ctx, caller)
		}).LiveOn(realtime.Instance, realtime.Signal{}),
	}

	if raw := r.URL.Query().Get("probe"); raw != "" {
		id, err := services.ParseID(raw)
		if err != nil {
			return web.Abort(http.StatusNotFound)
		}
		props["probe"] = inertia.Lazy(func(ctx context.Context) (*Probe, error) {
			p, err := core.ProbeRead(ctx, caller, id)
			if err != nil {
				return nil, nil //nolint:nilerr // a probe not written yet shows as none
			}
			return &Probe{ID: p.ID.String(), Label: p.Label, CreatedAt: p.CreatedAt}, nil
		}).LiveOn(realtime.TaskChannel(id.String()), realtime.Signal{})
	}

	return inertia.Render("Live", props)
}

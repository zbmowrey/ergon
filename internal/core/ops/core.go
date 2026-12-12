package ops

import (
	"errors"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Ports is everything the core needs from outside, given once when it is built.
type Ports struct {
	Clock       Clock
	IDs         IDs
	Unit        UnitOfWork
	Signals     Signals
	Tasks       TaskStore
	Events      EventStore
	Idempotency IdempotencyStore
	Settings    SettingStore
	Probes      ProbeStore
	ProbeFiles  ProbeFileStore
	Blobs       Blobs
	Media       MediaTypes
}

// Core is the task core: the operations, each run through the pipeline (01#6).
type Core struct {
	ports Ports
}

// New builds the core. Every port is required.
func New(p Ports) (*Core, error) {
	var missing []error
	for name, set := range map[string]bool{
		"Clock": p.Clock != nil, "IDs": p.IDs != nil, "Unit": p.Unit != nil,
		"Signals": p.Signals != nil, "Tasks": p.Tasks != nil, "Events": p.Events != nil,
		"Idempotency": p.Idempotency != nil, "Settings": p.Settings != nil,
		"Probes": p.Probes != nil, "ProbeFiles": p.ProbeFiles != nil,
		"Blobs": p.Blobs != nil, "Media": p.Media != nil,
	} {
		if !set {
			missing = append(missing, errors.New("ops.New: port "+name+" is not set"))
		}
	}
	if len(missing) > 0 {
		return nil, errors.Join(missing...)
	}
	return &Core{ports: p}, nil
}

// now is the clock's time as the store keeps it.
func (c *Core) now() time.Time {
	return domain.StorageTime(c.ports.Clock.Now())
}

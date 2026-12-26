package ops

import (
	"errors"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Ports is everything the core needs from outside, given once when it is built.
type Ports struct {
	// LeaseExpired, when set, is told after each lease the sweep ends, with the lane's state at the
	// time (lane_live or lane_quiet, 10#7 FX-30). It feeds ergon_lease_expiries_total.
	LeaseExpired func(laneState string)

	// PasskeyRequired is the setting ERGON_APPROVAL_PASSKEY (02#11.1): approvals and risky answers need
	// the owner's passkey. It comes from the process's environment and not from the stored settings,
	// since an admin token may change those. PasskeyParty is the site passkeys are made for.
	PasskeyRequired bool
	PasskeyParty    domain.RelyingParty

	Clock       Clock
	IDs         IDs
	Unit        UnitOfWork
	Signals     Signals
	Tasks       TaskStore
	Actors      ActorStore
	Lanes       LaneStore
	Tags        TagStore
	Attachments AttachmentStore
	Blobs       Blobs
	Media       MediaTypes
	Comments    CommentStore
	Attempts    AttemptStore
	Questions   QuestionStore
	Queue       Queue
	Links       LinkStore
	Events      EventStore
	Idempotency IdempotencyStore
	Settings    SettingStore
	Credentials CredentialStore
	Views       ViewStore
	Runs        RunStore
	Passkeys    PasskeyStore
	Secrets     Secrets
}

// Core is the task core: the operations, each run through the pipeline (01#6).
type Core struct {
	ports Ports
	aging *agingCache
}

// New builds the core. Every port is required.
func New(p Ports) (*Core, error) {
	var missing []error
	for name, set := range map[string]bool{
		"Clock": p.Clock != nil, "IDs": p.IDs != nil, "Unit": p.Unit != nil,
		"Signals": p.Signals != nil, "Tasks": p.Tasks != nil, "Events": p.Events != nil,
		"Actors": p.Actors != nil, "Lanes": p.Lanes != nil, "Tags": p.Tags != nil, "Attachments": p.Attachments != nil, "Blobs": p.Blobs != nil, "Media": p.Media != nil, "Links": p.Links != nil,
		"Comments": p.Comments != nil, "Attempts": p.Attempts != nil, "Questions": p.Questions != nil, "Queue": p.Queue != nil, "Idempotency": p.Idempotency != nil, "Settings": p.Settings != nil,
		"Credentials": p.Credentials != nil, "Views": p.Views != nil, "Runs": p.Runs != nil, "Passkeys": p.Passkeys != nil, "Secrets": p.Secrets != nil,
	} {
		if !set {
			missing = append(missing, errors.New("ops.New: port "+name+" is not set"))
		}
	}
	if p.PasskeyRequired && p.PasskeyParty == (domain.RelyingParty{}) {
		missing = append(missing, domain.ErrNoRelyingParty)
	}
	if len(missing) > 0 {
		return nil, errors.Join(missing...)
	}
	return &Core{ports: p, aging: &agingCache{}}, nil
}

// now is the clock's time as the store keeps it.
func (c *Core) now() time.Time {
	return domain.StorageTime(c.ports.Clock.Now())
}

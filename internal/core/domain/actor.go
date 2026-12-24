package domain

import (
	"slices"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// ActorKind is what an actor is (02#5, actor_kind).
type ActorKind string

// The actor kinds.
const (
	ActorHuman  ActorKind = "human"
	ActorAgent  ActorKind = "agent"
	ActorSystem ActorKind = "system"
)

// Actor is an authenticated identity and what it may do (docs/02-domain-model.md section 3). A
// nullable field is a pointer and nil is null. An actor is never deleted: events point at it.
// HeldAt, HeldBy and HeldReason are the hold (C-18): set while the owner has borrowed the worker.
type Actor struct {
	ID           uuid.UUID
	Handle       string
	DisplayName  string
	Kind         ActorKind
	AgentKind    *string
	Capabilities []Capability // in the enum's order, no duplicates
	IsOwner      bool
	CreatedAt    time.Time
	DisabledAt   *time.Time
	LastSeenAt   *time.Time
	HeldAt       *time.Time
	HeldBy       *uuid.UUID
	HeldReason   *string
}

// Can says whether the actor holds capability c.
func (a Actor) Can(c Capability) bool {
	return slices.Contains(a.Capabilities, c)
}

// The built-in actors' handles and ids. Every instance has them from its first migration
// (decision W2-13a): system, for what Ergon does by itself (A-4), and owner, the one human with
// every capability (A-5, D-10). Their ids are fixed so the migration and the shell agree.
const (
	SystemHandle = "system"
	OwnerHandle  = "owner"
	systemID     = "00000000-0000-4000-8000-000000000001"
	ownerID      = "00000000-0000-4000-8000-000000000002"
)

// The smoke actor (P2-h): the deploy smoke's credential speaks as it, reading only (W2-19b). A
// migration writes it, and the memory store starts with it.
const (
	SmokeHandle = "smoke"
	smokeID     = "00000000-0000-4000-8000-000000000003"
)

// SmokeActorID is the smoke actor's id.
func SmokeActorID() uuid.UUID { return uuid.MustParse(smokeID) }

// SmokeActor is the smoke actor as of at: an agent that only reads.
func SmokeActor(at time.Time) Actor {
	return Actor{
		ID: SmokeActorID(), Handle: SmokeHandle, DisplayName: "Deploy smoke", Kind: ActorAgent, AgentKind: new("ergon-smoke"),
		Capabilities: []Capability{CapRead}, CreatedAt: at,
	}
}

// SystemActorID is the system actor's id.
func SystemActorID() uuid.UUID { return uuid.MustParse(systemID) }

// OwnerActorID is the owner actor's id.
func OwnerActorID() uuid.UUID { return uuid.MustParse(ownerID) }

// AllCapabilities is every capability, in the enum's order.
func AllCapabilities() []Capability {
	return []Capability{CapRead, CapProduce, CapConsume, CapDispatch, CapRelay, CapAdmin, CapReport}
}

// BuiltinActors are the actors the first migration writes, as of at. The system actor reads
// only: its writes (the lease sweep, phase 4) bring their own capability.
func BuiltinActors(at time.Time) []Actor {
	return []Actor{
		{
			ID: SystemActorID(), Handle: SystemHandle, DisplayName: "Ergon", Kind: ActorSystem,
			Capabilities: []Capability{CapRead}, CreatedAt: at,
		},
		{
			ID: OwnerActorID(), Handle: OwnerHandle, DisplayName: "Owner", Kind: ActorHuman,
			Capabilities: AllCapabilities(), IsOwner: true, CreatedAt: at,
		},
	}
}

// ActorSave is what actor.save takes: the actor's writable fields (02#3, Writes O). It is an
// upsert keyed by handle, which never changes (04#6.1).
type ActorSave struct {
	Handle       string       `json:"handle"`
	DisplayName  string       `json:"display_name"`
	Kind         ActorKind    `json:"kind"`
	AgentKind    *string      `json:"agent_kind,omitempty"`
	Capabilities []Capability `json:"capabilities"`
}

// CheckActorSave is the pure validation of actor.save's input: the handle's slug rule, a display
// name of one line, a kind of human or agent (A-4: system is built in), an agent_kind slug for an
// agent and null for a human, and capabilities from the enum.
func CheckActorSave(in ActorSave) error {
	var p problems
	if !SlugValid(in.Handle) {
		p.add("handle", bad(FieldMalformed, slugRule))
	} else if in.Handle == "me" {
		p.add("handle", bad(FieldNotAllowed, "me is reserved (04#5)"))
	}
	p.add("display_name", lineProblem(&in.DisplayName, TitleMax))
	switch in.Kind {
	case ActorHuman:
		if in.AgentKind != nil {
			p.add("agent_kind", bad(FieldNotAllowed, "must be null for a human"))
		}
	case ActorAgent:
		if in.AgentKind == nil || !SlugValid(*in.AgentKind) {
			p.add("agent_kind", bad(FieldRequired, "an agent needs the slug of what runs it, such as claude-code"))
		}
	case ActorSystem:
		p.add("kind", bad(FieldNotAllowed, "must be human or agent; the system actor is built in (A-4)"))
	default:
		p.add("kind", bad(FieldNotAllowed, "must be human or agent"))
	}
	if in.Capabilities == nil {
		p.add("capabilities", bad(FieldRequired, "is required; send [] for none"))
	}
	for _, c := range in.Capabilities {
		if !slices.Contains(AllCapabilities(), c) {
			p.add("capabilities", bad(FieldNotAllowed, "holds "+string(c)+", which is not a capability"))
			break
		}
	}
	return p.refusal("actor")
}

// SaveActor applies a checked actor.save to the stored actor before (nil for a new one, which
// takes id and now). It refuses what the model forbids: changing the system actor (A-4), a second
// human (A-5), changing an actor's kind, and the owner without every capability.
func SaveActor(before *Actor, in ActorSave, id uuid.UUID, now time.Time) (Actor, error) {
	caps := capabilitySet(in.Capabilities)
	if before == nil {
		if in.Kind == ActorHuman {
			return Actor{}, invalid("kind", "v1 has one human actor, the owner (A-5)")
		}
		return Actor{
			ID: id, Handle: in.Handle, DisplayName: in.DisplayName, Kind: in.Kind, AgentKind: in.AgentKind,
			Capabilities: caps, CreatedAt: now,
		}, nil
	}
	switch {
	case before.Kind == ActorSystem:
		return Actor{}, invalid("handle", "the system actor is built in and cannot be changed (A-4)")
	case before.Kind != in.Kind:
		return Actor{}, invalid("kind", "an actor's kind cannot change")
	case before.IsOwner && len(caps) != len(AllCapabilities()):
		return Actor{}, invalid("capabilities", "the owner keeps every capability (A-5)")
	}
	after := *before
	after.DisplayName, after.AgentKind, after.Capabilities = in.DisplayName, in.AgentKind, caps
	return after, nil
}

// DisableActor sets disabled_at on a, and reports whether it changed: an actor disabled already
// stays as it was (E-2). The owner and the system actor cannot be disabled.
func DisableActor(a Actor, now time.Time) (Actor, bool, error) {
	switch {
	case a.IsOwner || a.Kind == ActorSystem:
		return Actor{}, false, invalid("actor", a.Handle+" is built in and cannot be disabled")
	case a.DisabledAt != nil:
		return a, false, nil
	}
	a.DisabledAt = &now
	return a, true, nil
}

// OpActorHold and OpActorUnhold are the operations that set and clear an actor's hold (C-18).
const (
	OpActorHold   = "actor.hold"
	OpActorUnhold = "actor.unhold"
)

// holdable refuses the actors that cannot be borrowed: the owner and the system actor.
func holdable(a Actor) error {
	if a.IsOwner || a.Kind == ActorSystem {
		return invalid("actor", a.Handle+" is built in and cannot be held")
	}
	return nil
}

// HoldActor sets the hold on a by who, with the reason (C-18), and reports whether anything changed:
// a hold with the same reason changes nothing (E-2); a new reason replaces the old one and keeps the
// time and who first held it.
func HoldActor(a Actor, by uuid.UUID, reason string, now time.Time) (Actor, bool, error) {
	if err := holdable(a); err != nil {
		return Actor{}, false, err
	}
	if a.HeldAt != nil && a.HeldReason != nil && *a.HeldReason == reason {
		return a, false, nil
	}
	if a.HeldAt == nil {
		a.HeldAt, a.HeldBy = new(StorageTime(now)), &by
	}
	a.HeldReason = &reason
	return a, true, nil
}

// UnholdActor clears the hold on a, and reports whether it changed: an actor not held stays as it was (E-2).
func UnholdActor(a Actor) (Actor, bool) {
	if a.HeldAt == nil {
		return a, false
	}
	a.HeldAt, a.HeldBy, a.HeldReason = nil, nil, nil
	return a, true
}

// CheckHeldReason is the limit of a checked hold reason: a refused claim answers with it, so it is
// shorter than the reason of other writes (ERG-1811).
func CheckHeldReason(reason string) error {
	var p problems
	if utf8.RuneCountInString(reason) > LineMax {
		p.add("reason", tooLong(LineMax, "is longer than %d characters"))
	}
	return p.refusal("hold")
}

// HoldChanges is what an event about a hold records (E-1): the hold's three fields that differ.
func HoldChanges(before, after Actor) []Change {
	values := func(a Actor) row {
		var by any
		if a.HeldBy != nil {
			by = a.HeldBy.String()
		}
		return row{
			names:  []string{"held_at", "held_by", "held_reason"},
			values: map[string]any{"held_at": optional(a.HeldAt), "held_by": by, "held_reason": optional(a.HeldReason)},
		}
	}
	was := values(before)
	return rowChanges(&was, values(after))
}

// invalid is the validation_failed refusal of one field of a set-up row.
func invalid(field, problem string) error {
	p := problems{{Field: field, Problem: problem}}
	return p.refusal("input")
}

// capabilitySet is caps in the enum's order, each once.
func capabilitySet(caps []Capability) []Capability {
	out := []Capability{}
	for _, c := range AllCapabilities() {
		if slices.Contains(caps, c) {
			out = append(out, c)
		}
	}
	return out
}

// ActorChanges is what an event about an actor records (E-1): the fields that differ.
func ActorChanges(before *Actor, after Actor) []Change {
	if before == nil {
		return rowChanges(nil, actorRow(after))
	}
	b := actorRow(*before)
	return rowChanges(&b, actorRow(after))
}

func actorRow(a Actor) row {
	caps := make([]string, 0, len(a.Capabilities))
	for _, c := range a.Capabilities {
		caps = append(caps, string(c))
	}
	return row{
		names: []string{"handle", "display_name", "kind", "agent_kind", "capabilities", "is_owner", "disabled_at"},
		values: map[string]any{
			"handle": a.Handle, "display_name": a.DisplayName, "kind": string(a.Kind), "agent_kind": optional(a.AgentKind),
			"capabilities": caps, "is_owner": a.IsOwner, "disabled_at": optional(a.DisabledAt),
		},
	}
}

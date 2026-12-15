package transport

import (
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// DecodeActorHold reads actor.hold's and actor.unhold's arguments on MCP: the actor's handle and the reason.
func DecodeActorHold(args map[string]any) (ops.ActorHoldInput, error) {
	var in ops.ActorHoldInput
	var bad []domain.FieldProblem
	for name, v := range args {
		s, isText := v.(string)
		switch {
		case name == fieldActor && isText:
			in.Handle = s
		case name == fieldReason && (isText || v == nil):
			if isText {
				in.Reason = &s
			}
		case name == fieldActor || name == fieldReason:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: mustBeString})
		default:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: "actor_hold takes actor and reason"})
		}
	}
	if _, given := args[fieldActor]; !given {
		bad = append(bad, domain.FieldProblem{Field: fieldActor, Code: domain.FieldRequired, Problem: "is required: the actor's handle"})
	}
	return in, refusal(bad)
}

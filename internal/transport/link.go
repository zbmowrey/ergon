package transport

import "github.com/zbmowrey/ergon/internal/core/domain"

// fieldCreatedBy is the member naming who made a row.
const fieldCreatedBy = "created_by"

// LinkJSON is a link on REST (02#7, the contract's Link): its id, both tasks by key and by id, the
// kind, the note (null when none), who made it and when.
func LinkJSON(l domain.Link, from, to domain.Task) map[string]any {
	return map[string]any{
		"id": l.ID.String(), "from_task": from.Key, "to_task": to.Key, "from_task_id": l.From.String(), "to_task_id": l.To.String(),
		fieldKind: l.Kind, "note": orNil(l.Note), fieldCreatedBy: l.CreatedBy.String(), fieldCreatedAt: wire(l.CreatedAt),
	}
}

// DecodeLinkAdd reads link.add's body: from, to, kind and note, and the reason. A member of the
// wrong type, or one link.add does not take, is the refusal validation_failed naming it.
func DecodeLinkAdd(body map[string]any) (domain.LinkInput, *string, error) {
	var (
		in     domain.LinkInput
		reason *string
		bad    []domain.FieldProblem
	)
	text := func(name string, v any) *string {
		s, ok := v.(string)
		if !ok && v != nil {
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: "must be a string"})
		}
		if !ok {
			return nil
		}
		return &s
	}
	for name, v := range body {
		switch name {
		case "from", "to", fieldKind:
			if s := text(name, v); s != nil {
				*map[string]*string{"from": &in.From, "to": &in.To, fieldKind: &in.Kind}[name] = *s
			}
		case "note":
			in.Note = text(name, v)
		case fieldReason:
			reason = text(name, v)
		default:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: "link.add takes from, to, kind, note and reason"})
		}
	}
	if len(bad) > 0 {
		return in, nil, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the link is not valid", Fields: bad}
	}
	return in, reason, nil
}

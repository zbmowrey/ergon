package domain

import (
	"encoding/json"
	"slices"
	"time"
)

// RedactedMarker replaces redacted content in the row and in every event that held it (E-7).
const RedactedMarker = "[redacted]"

// fieldFileName is a file's name, set by Ergon from the upload (02#9); argField names admin.redact's
// field argument in a refusal.
const (
	fieldFileName = "file_name"
	argField      = "field"
)

// RedactedMarkerJSON is the marker as a JSON value, as an event's changes hold it.
func RedactedMarkerJSON() json.RawMessage { return jsonOf(RedactedMarker) }

// FieldContent is the field of a file attachment that names its bytes: redacting it deletes them
// (E-7, 01#8).
const FieldContent = "content"

// redactableAttachmentFields are an attachment's text fields a redaction may replace, with the
// field that holds each; content is the bytes.
func redactableAttachmentFields(a *Attachment) map[string]**string {
	return map[string]**string{
		fieldTitle: &a.Title, fieldDescription: &a.Description, fieldURL: &a.URL, fieldRepo: &a.Repo,
		fieldPath: &a.Path, fieldRef: &a.Ref, fieldLocator: &a.Locator, fieldExternalSystem: &a.ExternalSystem,
		fieldExternalID: &a.ExternalID, fieldFileName: &a.FileName,
	}
}

// RedactableTaskField is the task's field a redaction may replace: free text a caller wrote.
// Ergon's own fields, enums, references and external_ref (an identifier, changed by task.update)
// are not.
func RedactableTaskField(name string) (Field, bool) {
	i := slices.IndexFunc(TaskFields(), func(f Field) bool {
		return f.Name == name && (f.Kind == KindText || f.Kind == KindMarkdown) && f.Writers != WriterSystem && name != "external_ref"
	})
	if i < 0 {
		return Field{}, false
	}
	return TaskFields()[i], true
}

// redactableRunFields are a run's texts that may be null and that a redaction may replace; the job,
// which is never null, is the other one.
func redactableRunFields(r *RunReport) map[string]**string {
	return map[string]**string{fieldTitle: &r.Title, fieldModel: &r.Model, fieldOutcome: &r.Outcome}
}

// CheckRedaction validates what admin.redact names before anything is read: an entity it covers,
// a field of that entity it may replace, and the reason E-4 requires.
func CheckRedaction(entity Entity, field string, reason *string) error {
	if p := redactionProblem(entity, field); p != nil {
		return &RefusalError{Code: CodeValidationFailed, Detail: "nothing to redact there", Fields: []FieldProblem{*p}}
	}
	if reason == nil {
		return &RefusalError{Code: CodeValidationFailed, Detail: "a redaction needs a reason (E-4)", Fields: []FieldProblem{{
			Field: "reason", Code: FieldRequired, Problem: "is required for admin.redact",
		}}}
	}
	return CheckReason(reason)
}

// redactionProblem says what is wrong with the entity and field admin.redact names, or nil.
func redactionProblem(entity Entity, field string) *FieldProblem {
	_, taskField := RedactableTaskField(field)
	_, attachmentField := redactableAttachmentFields(&Attachment{})[field]
	_, runField := redactableRunFields(&RunReport{})[field]
	switch {
	case entity == EntityTask && !taskField:
		return &FieldProblem{Field: argField, Code: FieldNotAllowed, Problem: "must be a text field of the task a caller wrote"}
	case entity == EntityComment && field != fieldBody:
		return &FieldProblem{Field: argField, Code: FieldNotAllowed, Problem: "must be body"}
	case entity == EntityAttachment && !attachmentField && field != FieldContent:
		return &FieldProblem{Field: argField, Code: FieldNotAllowed, Problem: "must be content or a text field of the attachment"}
	case entity == EntityRun && !runField && field != fieldJob:
		return &FieldProblem{Field: argField, Code: FieldNotAllowed, Problem: "must be job, title, model or outcome"}
	case !slices.Contains([]Entity{EntityTask, EntityComment, EntityAttachment, EntityRun}, entity):
		return &FieldProblem{Field: "entity", Code: FieldNotAllowed, Problem: "must be task, comment, attachment or run"}
	}
	return nil
}

// RedactTask replaces the field's value on t with the marker; a field with no value stays null.
// The field must be one RedactableTaskField allows.
func RedactTask(t *Task, field string) {
	f, _ := RedactableTaskField(field)
	if f.Get(t) != nil {
		f.store(t, RedactedMarker)
	}
}

// RedactAttachment is a with the field replaced by the marker (a field with no value stays null),
// or, for content, its bytes marked redacted at the time given.
func RedactAttachment(a Attachment, field string, at time.Time) Attachment {
	if field == FieldContent {
		if a.Kind == AttachmentFile && a.RedactedAt == nil {
			t := StorageTime(at)
			a.RedactedAt = &t
		}
		return a
	}
	if p := redactableAttachmentFields(&a)[field]; *p != nil {
		*p = new(RedactedMarker)
	}
	return a
}

// RedactRun is r with the field replaced by the marker, a field with no value too: the marker is what
// keeps a later report from bringing the text back (RU-7).
func RedactRun(r ScheduledRun, field string) ScheduledRun {
	if field == fieldJob {
		r.Job = RedactedMarker
	} else {
		*redactableRunFields(&r.RunReport)[field] = new(RedactedMarker)
	}
	return r
}

// RedactionChanges is what the admin.redact event records (E-7): which field, never its value.
func RedactionChanges(field string) []Change {
	return []Change{{Field: field, Before: json.RawMessage("null"), After: jsonOf(RedactedMarker)}}
}

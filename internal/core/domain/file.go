package domain

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// FileNameMax is the longest file name a file attachment keeps (the column's limit).
const FileNameMax = 255

// The limits of MCP's file road (05#10, MCP-14): text up to MCPTextMax bytes, other bytes up to
// MCPBytesMax once decoded, on upload and on one download call.
const (
	MCPTextMax  = 256 << 10
	MCPBytesMax = 1 << 20
)

// TextMediaType says a file of mediaType is text (05#10.2): a text/* type, JSON, YAML or Markdown.
// MCP sends such a file as text, and the bundle shows a short one's text in place (C-06).
func TextMediaType(mediaType string) bool {
	t, _, _ := strings.Cut(mediaType, ";")
	switch t = strings.ToLower(strings.TrimSpace(t)); t {
	case "application/json", "application/yaml", "application/x-yaml", "text/markdown":
		return true
	}
	return strings.HasPrefix(t, "text/")
}

// LimitFilesTotal names the setting attachments.max_total_bytes in a limit_exceeded refusal.
const LimitFilesTotal = "attachments.max_total_bytes"

var sha256Hex = regexp.MustCompile("^[0-9a-f]{64}$")

// FileInput is what attachment.upload takes beside the bytes (02#9): the file's name, role,
// title and description, the length the caller declared (-1: none) and the checksum it says the
// bytes have (lower-case hex), when it gives one.
type FileInput struct {
	FileName    string
	Role        *string
	Title       *string
	Description *string
	Size        int64
	Digest      *string
}

// FileTooLarge is the refusal of a file over AT-1's limit, the limit named (S-08 criterion 1).
func FileTooLarge() *RefusalError {
	return &RefusalError{Code: CodeLimitExceeded, Detail: "the file is larger than 25 MB", Limit: LimitFile, Max: FileMax}
}

// CheckFile is the pure validation of attachment.upload's input: a file name of one line, the
// role of its enum, the title and description of their forms, a declared length within AT-1 and
// a checksum of its form. The bytes are checked as they arrive.
func CheckFile(in FileInput) error {
	if in.Size > FileMax {
		return FileTooLarge()
	}
	var p problems
	if strings.TrimSpace(in.FileName) == "" {
		p.add("file_name", bad(FieldRequired, "is required: the file's name"))
	} else {
		p.add("file_name", lineProblem(&in.FileName, FileNameMax))
	}
	if in.Role != nil && !roleValid(*in.Role) {
		p.add(fieldRole, bad(FieldNotAllowed, "must be one of context, evidence or other"))
	}
	p.add(fieldTitle, lineProblem(in.Title, TitleMax))
	p.add(fieldDescription, textProblem(in.Description))
	if in.Digest != nil && !sha256Hex.MatchString(*in.Digest) {
		p.add("digest", bad(FieldMalformed, "must be the SHA-256 of the bytes, 64 lower-case hexadecimal digits"))
	}
	return p.refusal("file")
}

// StoredFile is what Ergon learned of a file's bytes as they arrived, under the blob id ID: its
// type, size and checksum.
type StoredFile struct {
	ID        uuid.UUID
	MediaType string
	Size      int64
	SHA256    string
}

// titleFrom is a file name as a title: one longer than a title loses the spaces around it, so that
// what is left is never blank, and is cut to a title's length.
func titleFrom(name string) string {
	if utf8.RuneCountInString(name) <= TitleMax {
		return name
	}
	r := []rune(strings.TrimSpace(name))
	return string(r[:min(len(r), TitleMax)])
}

// NewFile is a checked file input and its stored bytes as the attachment they make: the title
// defaults to the file name, cut to a title's length, and the role to context (02#9).
func NewFile(task, by uuid.UUID, in FileInput, f StoredFile, now time.Time) Attachment {
	role, title := RoleContext, in.Title
	if in.Role != nil {
		role = *in.Role
	}
	if title == nil {
		title = new(titleFrom(in.FileName))
	}
	return Attachment{
		ID: f.ID, TaskID: task, Kind: AttachmentFile, Role: role, Title: title, Description: in.Description,
		AddedBy: by, CreatedAt: StorageTime(now), FileName: &in.FileName, MediaType: &f.MediaType,
		SizeBytes: &f.Size, SHA256: &f.SHA256,
	}
}

// AttachmentEdit is what attachment.update takes: for each of title, description and role that
// is given, its new value; a nil title or description clears it. Role cannot be cleared.
type AttachmentEdit struct {
	Set map[string]*string
}

// CheckAttachmentEdit is the pure validation of attachment.update's fields.
func CheckAttachmentEdit(e AttachmentEdit) error {
	var p problems
	if len(e.Set) == 0 {
		p.add("attachment", bad(FieldRequired, "name at least one of title, description or role"))
	}
	for name, v := range e.Set {
		switch name {
		case fieldTitle:
			p.add(name, lineProblem(v, TitleMax))
		case fieldDescription:
			p.add(name, textProblem(v))
		case fieldRole:
			if v == nil || !roleValid(*v) {
				p.add(name, bad(FieldNotAllowed, "must be one of context, evidence or other"))
			}
		default:
			p.add(name, bad(FieldNotAllowed, "is not changed by attachment.update: only title, description and role are"))
		}
	}
	return p.refusal("attachment")
}

// Edited is a with the edit's fields set.
func (e AttachmentEdit) Edited(a Attachment) Attachment {
	for name, v := range e.Set {
		switch name {
		case fieldTitle:
			a.Title = v
		case fieldDescription:
			a.Description = v
		case fieldRole:
			a.Role = *v
		}
	}
	return a
}

// AttachmentEditChanges is what an event about an attachment's change records: each of role,
// title, description and removal whose value differs.
func AttachmentEditChanges(before, after Attachment) []Change {
	r := func(a Attachment) row {
		return row{
			names: []string{fieldRole, fieldTitle, fieldDescription, "removed_at"},
			values: map[string]any{
				fieldRole: a.Role, fieldTitle: optional(a.Title), fieldDescription: optional(a.Description), "removed_at": optional(a.RemovedAt),
			},
		}
	}
	was := r(before)
	return rowChanges(&was, r(after))
}

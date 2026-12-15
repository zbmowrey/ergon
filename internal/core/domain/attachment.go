package domain

import (
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// The attachment kinds of 02#5. attachment.add takes every kind but file, whose bytes come with
// attachment.upload (phase 3).
const (
	AttachmentFile        = "file"
	AttachmentLink        = "link"
	AttachmentPath        = "path"
	AttachmentCommit      = "commit"
	AttachmentPullRequest = "pull_request"
	AttachmentKnowledge   = "knowledge"
)

// The attachment roles of 02#5. The default is context: evidence is the default of an attachment
// added while working an attempt, and attempts come in phase 4.
const (
	RoleContext  = "context"
	RoleEvidence = "evidence"
	RoleOther    = "other"
)

// The names of an attachment's fields (02#9), as the wire and the events carry them.
const (
	fieldKind           = "kind"
	fieldRole           = "role"
	fieldTitle          = "title"
	fieldURL            = "url"
	fieldRepo           = "repo"
	fieldPath           = "path"
	fieldRef            = "ref"
	fieldLocator        = "locator"
	fieldExternalSystem = "external_system"
	fieldExternalID     = "external_id"
)

// Attachment is kept on a task (02#9): a pointer to something outside Ergon (P-12), which is
// never fetched, or a file whose bytes Ergon stores (P-11). A nullable field is a pointer.
type Attachment struct {
	ID             uuid.UUID
	TaskID         uuid.UUID
	Kind           string
	Role           string
	Title          *string
	Description    *string
	URL            *string
	Repo           *string
	Path           *string
	Ref            *string
	Locator        *string
	ExternalSystem *string
	ExternalID     *string
	AddedBy        uuid.UUID
	CreatedAt      time.Time
	// The fields of a file, set by Ergon from the bytes (02#9); nil for the other kinds.
	FileName  *string
	MediaType *string
	SizeBytes *int64
	SHA256    *string // lower-case hex
	// RemovedAt and RemovedBy are set by attachment.remove; the row and the bytes stay.
	RemovedAt *time.Time
	RemovedBy *uuid.UUID
	// RedactedAt is set when admin.redact destroyed a file's bytes (E-7): download answers 410.
	RedactedAt *time.Time
}

// AttachmentInput is what attachment.add takes: the kind, the fields that kind needs and the
// optional ones. A nil field is not given.
type AttachmentInput struct {
	Kind           string
	Role           *string
	Title          *string
	Description    *string
	URL            *string
	Repo           *string
	Path           *string
	Ref            *string
	Locator        *string
	ExternalSystem *string
	ExternalID     *string
}

// The forms the kinds ask for (decision W2-32b).
var (
	commitHash = regexp.MustCompile("^[0-9a-fA-F]{7,64}$")
	prNumber   = regexp.MustCompile("^[1-9][0-9]{0,17}$")
)

const (
	formURL    = "must be a web address with a scheme and a host, such as https://example.com/page"
	formCommit = "must be a commit hash: 7 to 64 hexadecimal digits"
	formNumber = "must be the pull request's number, digits only, such as 42"
	formNeeded = "is required for a "
)

// CheckAttachment is the pure validation of attachment.add's input: the kind and role are values
// of their enums, each field is of its form, and the kind has the fields it needs (02#9). It
// reaches nothing outside the input: a web address is never fetched (P-12 criterion 3).
func CheckAttachment(in AttachmentInput) error {
	var p problems
	switch in.Kind {
	case AttachmentLink, AttachmentPath, AttachmentCommit, AttachmentPullRequest, AttachmentKnowledge:
	case AttachmentFile:
		p.add(fieldKind, bad(FieldNotAllowed, "file is added with attachment.upload, which sends the bytes"))
	case "":
		p.add(fieldKind, bad(FieldRequired, "is required"))
	default:
		p.add(fieldKind, bad(FieldNotAllowed, "must be one of link, path, commit, pull_request or knowledge"))
	}
	if in.Role != nil && !roleValid(*in.Role) {
		p.add(fieldRole, bad(FieldNotAllowed, "must be one of context, evidence or other"))
	}
	p.add(fieldTitle, lineProblem(in.Title, TitleMax))
	p.add("description", textProblem(in.Description))
	for _, f := range []struct {
		name string
		v    *string
	}{{fieldRepo, in.Repo}, {fieldPath, in.Path}, {fieldRef, in.Ref}, {fieldLocator, in.Locator}, {fieldExternalSystem, in.ExternalSystem}, {fieldExternalID, in.ExternalID}} {
		p.add(f.name, lineProblem(f.v, LineMax))
	}
	p.add(fieldURL, urlProblem(in.URL))
	checkKindForm(&p, in)
	return p.refusal("attachment")
}

// checkKindForm adds what each kind needs and the form of the fields that carry its meaning; a
// field already found wrong is not reported twice.
func checkKindForm(p *problems, in AttachmentInput) {
	need := func(name string, v *string) {
		if v == nil && !p.has(name) {
			p.add(name, bad(FieldRequired, formNeeded+in.Kind))
		}
	}
	switch in.Kind {
	case AttachmentLink:
		need(fieldURL, in.URL)
	case AttachmentPath:
		need(fieldPath, in.Path)
	case AttachmentCommit:
		need(fieldRepo, in.Repo)
		need(fieldRef, in.Ref)
		if in.Ref != nil && !p.has(fieldRef) && !commitHash.MatchString(*in.Ref) {
			p.add(fieldRef, bad(FieldMalformed, formCommit))
		}
	case AttachmentPullRequest:
		if in.URL == nil { // repo and number, or the address alone
			need(fieldRepo, in.Repo)
			need(fieldExternalID, in.ExternalID)
		}
		if in.ExternalID != nil && !p.has(fieldExternalID) && !prNumber.MatchString(*in.ExternalID) {
			p.add(fieldExternalID, bad(FieldMalformed, formNumber))
		}
	case AttachmentKnowledge:
		need(fieldExternalSystem, in.ExternalSystem)
		need(fieldExternalID, in.ExternalID)
	}
}

func (p *problems) has(field string) bool {
	for _, f := range *p {
		if f.Field == field {
			return true
		}
	}
	return false
}

func roleValid(s string) bool { return s == RoleContext || s == RoleEvidence || s == RoleOther }

// AttachmentRoleValid reports whether s is an attachment role (02#5).
func AttachmentRoleValid(s string) bool { return roleValid(s) }

// AttachmentKindValid reports whether s is an attachment kind (02#5).
func AttachmentKindValid(s string) bool {
	switch s {
	case AttachmentFile, AttachmentLink, AttachmentPath, AttachmentCommit, AttachmentPullRequest, AttachmentKnowledge:
		return true
	}
	return false
}

// urlProblem checks that a given web address has a scheme (http or https) and a host and holds
// no space; it is one line of at most LineMax characters.
func urlProblem(s *string) issue {
	if i := lineProblem(s, LineMax); i.text != "" || s == nil {
		return i
	}
	u, err := url.Parse(*s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || strings.ContainsAny(*s, " \t") {
		return bad(FieldMalformed, formURL)
	}
	return issue{}
}

// textProblem checks a description: valid UTF-8, not blank, at most MarkdownMax bytes.
func textProblem(s *string) issue {
	switch {
	case s == nil:
		return issue{}
	case !utf8.ValidString(*s):
		return bad(FieldMalformed, notUTF8)
	case strings.TrimSpace(*s) == "":
		return bad(FieldMalformed, "is empty; leave it out for no value")
	case len(*s) > MarkdownMax:
		return tooLong(MarkdownMax, "is longer than %d bytes")
	}
	return issue{}
}

// NewAttachment is a checked input as the attachment it makes: the role defaults to context.
func NewAttachment(id, task, by uuid.UUID, in AttachmentInput, now time.Time) Attachment {
	role := RoleContext
	if in.Role != nil {
		role = *in.Role
	}
	return Attachment{
		ID: id, TaskID: task, Kind: in.Kind, Role: role, Title: in.Title, Description: in.Description,
		URL: in.URL, Repo: in.Repo, Path: in.Path, Ref: in.Ref, Locator: in.Locator,
		ExternalSystem: in.ExternalSystem, ExternalID: in.ExternalID, AddedBy: by, CreatedAt: StorageTime(now),
	}
}

// AttachmentChanges is what an event about a new attachment records (E-1): each field it holds a
// value in, with before null.
func AttachmentChanges(a Attachment) []Change {
	return rowChanges(nil, row{
		names: []string{
			fieldKind, fieldRole, fieldTitle, fieldDescription, fieldURL, fieldRepo, fieldPath, fieldRef, fieldLocator, fieldExternalSystem, fieldExternalID,
			fieldFileName, "media_type", "size_bytes", "sha256",
		},
		values: map[string]any{
			fieldKind: a.Kind, fieldRole: a.Role, fieldTitle: optional(a.Title), "description": optional(a.Description),
			fieldURL: optional(a.URL), fieldRepo: optional(a.Repo), fieldPath: optional(a.Path), fieldRef: optional(a.Ref),
			fieldLocator: optional(a.Locator), fieldExternalSystem: optional(a.ExternalSystem), fieldExternalID: optional(a.ExternalID),
			"file_name": optional(a.FileName), "media_type": optional(a.MediaType), "size_bytes": optional(a.SizeBytes), "sha256": optional(a.SHA256),
		},
	})
}

package domain

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Kind is a field's logical type (docs/02-domain-model.md section 1).
type Kind string

// The kinds of 02#1 that a task's fields use.
const (
	KindUUID     Kind = "uuid"
	KindText     Kind = "text"
	KindMarkdown Kind = "markdown"
	KindInt      Kind = "int"
	KindBool     Kind = "bool"
	KindTime     Kind = "time"
	KindEnum     Kind = "enum"
	KindRef      Kind = "ref"
	KindTextSet  Kind = "set<text>"
	KindJSON     Kind = "json"
)

// Null is a field's null rule (02#1).
type Null string

// The null rules: never null, may be null, may be null under a rule an operation keeps.
const (
	NullNever Null = "req"
	NullOK    Null = "null"
	NullRule  Null = "null*"
)

// Writer is a set of the writers of 02#1: the Producer, the Consumer, the Observer and Ergon
// itself (the Writes column).
type Writer uint8

// The writers.
const (
	WriterProducer Writer = 1 << iota
	WriterConsumer
	WriterObserver
	WriterSystem
)

// The limits of 02#18 on a task's fields. Every one-line text field without a tighter limit
// takes the 500 characters of status_note (decision W2-10b). Bytes are 2^10 to the KB.
const (
	TitleMax    = 200
	LineMax     = 500
	MarkdownMax = 64 << 10
	CustomMax   = 16 << 10
	TagsMax     = 30
	TagMax      = 50
	// ExpectedMinutesMax is 365 days, as for a setting that is a time: times the largest
	// flow.over_expected_factor it is still a duration (decision ERG-2321).
	ExpectedMinutesMax = daysMax * 24 * 60
)

// Field is one row of the task's field table (decision P2-j): what the field is, its null rule,
// who may write it and its limit. task.create and task.update are generic over this table.
type Field struct {
	Name    string
	Section string // of 02#4, "4.1" to "4.10"
	Kind    Kind
	Of      string // the enum of a KindEnum, the entity of a KindRef
	Null    Null
	Writers Writer
	// Min and Max bound an int; Max is the length of a text in characters, of markdown and
	// json in bytes, of a set in members. Zero Max means no limit.
	Min, Max int64
	// Scale says what the numbers of an int field mean (02#4.5); a refusal for a value outside the
	// range names it (P-08 criterion 2). Empty for a field with no scale.
	Scale string
	// Default is the value a new task gets when the caller gives none (nil: null).
	Default any
	// Meta marks the fields that move with every event (version, updated_at, last_activity_at,
	// last_event_seq): their change is not itself a change of the task (decision W2-10c).
	Meta bool
	slot func(*Task) slot
}

// WritableBy reports whether a caller acting as w may write the field: the field lists w, or w
// is the Observer and the field is the Producer's (break-glass, 02#1). Fields of Ergon's
// (WriterSystem) are written by no caller (OP-6).
func (f Field) WritableBy(w Writer) bool {
	if w == WriterSystem || w == 0 {
		return false
	}
	return f.Writers&w == w || (w == WriterObserver && f.Writers&WriterProducer != 0)
}

// Get returns the field's value on t: nil for null, else a string (text, markdown, enum, the
// lane's key), int64, bool, time.Time, uuid.UUID, []string or json.RawMessage. Slices are copies.
func (f Field) Get(t *Task) any { return f.slot(t).get() }

// Set checks v against the field's rule and writes it to t. Times are stored in UTC to the
// microsecond; a tag set is stored lower case, sorted and without repeats.
func (f Field) Set(t *Task, v any) error {
	if p := f.Check(v); p != nil {
		return &RefusalError{Code: CodeValidationFailed, Detail: "the field is not valid", Fields: []FieldProblem{*p}}
	}
	f.store(t, v)
	return nil
}

// store writes a checked value.
func (f Field) store(t *Task, v any) {
	switch x := v.(type) {
	case time.Time:
		v = StorageTime(x)
	case []string:
		v = tagSet(x)
	}
	f.slot(t).set(v)
}

// Check validates v against the field's type, null rule, enum and limit, and says what is wrong.
func (f Field) Check(v any) *FieldProblem {
	var i issue
	switch {
	case v == nil && f.Null == NullNever:
		i = bad(FieldRequired, "may not be null")
	case v == nil:
	case !f.slot(new(Task)).set(v):
		i = bad(FieldWrongType, fmt.Sprintf("must be of type %s", f.Kind))
	default:
		i = f.checkValue(v)
	}
	if i.text == "" {
		return nil
	}
	p := i.of(f.Name)
	return &p
}

func (f Field) checkValue(v any) issue {
	switch x := v.(type) {
	case string:
		return f.checkString(x)
	case int64:
		if x < f.Min || (f.Max != 0 && x > f.Max) {
			return bad(FieldOutOfRange, f.rangeProblem())
		}
	case time.Time:
		if x.IsZero() {
			return bad(FieldMalformed, "may not be the zero time")
		}
		return timeProblem(x)
	case uuid.UUID:
		if x == uuid.Nil {
			return bad(FieldMalformed, "may not be the nil id")
		}
	case []string:
		return checkTags(x, f.Max)
	case json.RawMessage:
		if len(x) > int(f.Max) {
			return tooLong(f.Max, "is larger than %d bytes")
		}
		var object map[string]json.RawMessage
		if json.Unmarshal(x, &object) != nil || object == nil {
			return bad(FieldWrongType, "must be a JSON object")
		}
		return checkCustom(x, object)
	}
	return issue{}
}

// scaleNote is the scale in brackets, or nothing.
func (f Field) scaleNote() string {
	if f.Scale == "" {
		return ""
	}
	return " (" + f.Scale + ")"
}

func (f Field) rangeProblem() string {
	if f.Max == 0 {
		return fmt.Sprintf("must be at least %d", f.Min) + f.scaleNote()
	}
	return fmt.Sprintf("must be from %d to %d", f.Min, f.Max) + f.scaleNote()
}

func (f Field) checkString(s string) issue {
	switch {
	case !utf8.ValidString(s):
		return bad(FieldMalformed, notUTF8)
	case strings.ContainsRune(s, 0):
		return bad(FieldMalformed, hasNUL)
	case strings.TrimSpace(s) == "":
		return bad(FieldMalformed, "is empty; send null for no value")
	case f.Kind == KindEnum:
		if e, _ := EnumNamed(f.Of); !e.Has(s) {
			return bad(FieldNotAllowed, "is not a value of "+f.Of+": one of "+strings.Join(e.Values, ", "))
		}
	case f.Kind == KindMarkdown:
		if len(s) > int(f.Max) {
			return tooLong(f.Max, "is larger than %d bytes")
		}
	case strings.ContainsAny(s, "\r\n"):
		return bad(FieldMalformed, "must be one line")
	case utf8.RuneCountInString(s) > int(f.Max):
		return tooLong(f.Max, "is longer than %d characters")
	}
	return issue{}
}

// TagValid is the tag name rule of 02#6: lower-case letters, digits and "- _ . : /", starting
// with a letter or a digit, at most 50 characters. Upper case is read as lower case and the
// spaces around a name are dropped (P-06 criterion 2), as TagName stores it.
func TagValid(name string) bool {
	name = TagName(name)
	if name == "" || utf8.RuneCountInString(name) > TagMax {
		return false
	}
	for i, r := range name {
		alnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if !alnum && (i == 0 || !strings.ContainsRune("-_.:/", r)) {
			return false
		}
	}
	return true
}

func checkTags(tags []string, maxCount int64) issue {
	for i, tag := range tags {
		if !TagValid(tag) {
			return bad(FieldMalformed, fmt.Sprintf("tag %d is not a valid tag name", i))
		}
	}
	if n := len(tagSet(tags)); n > int(maxCount) {
		return issue{code: FieldTooLong, text: fmt.Sprintf("has %d tags; at most %d are allowed", n, maxCount), max: maxCount}
	}
	return issue{}
}

func tagSet(tags []string) []string {
	set := make([]string, 0, len(tags))
	for _, tag := range tags {
		set = append(set, TagName(tag))
	}
	slices.Sort(set)
	return slices.Compact(set)
}

// FieldNamed returns the field of the task's table with the given name.
func FieldNamed(name string) (Field, bool) {
	all := TaskFields()
	i := slices.IndexFunc(all, func(f Field) bool { return f.Name == name })
	if i < 0 {
		return Field{}, false
	}
	return all[i], true
}

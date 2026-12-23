package domain

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// The setting a task's key reads, and its default (02#18).
const (
	SettingKeyPrefix = "instance.key_prefix"
	DefaultKeyPrefix = "ERG"
)

// TaskKey is a task's key: the prefix setting, a hyphen and the number, such as ERG-142
// (02#4.1). It is derived, never stored.
func TaskKey(prefix string, number int64) string {
	return prefix + "-" + strconv.FormatInt(number, 10)
}

// TaskNumberOf reads the number out of a key made with prefix (OP-2: a key is accepted wherever a
// task id is). The prefix is matched without regard to case; the number must be written as
// TaskKey writes it.
func TaskNumberOf(prefix, key string) (int64, bool) {
	head, digits, ok := strings.Cut(key, "-")
	if !ok || !strings.EqualFold(head, prefix) {
		return 0, false
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || n < 1 || strconv.FormatInt(n, 10) != digits {
		return 0, false
	}
	return n, true
}

// CheckReason validates the reason a caller gave with a write (OP-7): nil, or text that is not
// blank, at most the size of a markdown field.
func CheckReason(reason *string) error {
	if reason == nil {
		return nil
	}
	var i issue
	switch {
	case !utf8.ValidString(*reason):
		i = bad(FieldMalformed, notUTF8)
	case strings.ContainsRune(*reason, 0):
		i = bad(FieldMalformed, hasNUL)
	case strings.TrimSpace(*reason) == "":
		i = bad(FieldMalformed, "is empty; send null for no reason")
	case len(*reason) > MarkdownMax:
		i = tooLong(MarkdownMax, "is larger than %d bytes")
	default:
		return nil
	}
	return &RefusalError{Code: CodeValidationFailed, Detail: "the reason is not valid", Fields: []FieldProblem{i.of("reason")}}
}

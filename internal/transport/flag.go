package transport

import "github.com/zbmowrey/ergon/internal/core/domain"

// The derived members a task read carries beside the task's fields (02#15, P6-a).
const (
	KeyFlags     = "flags"
	KeyAttention = "attention"
)

// WithFlags is a task's JSON with its flags, each code, level, since and message (the reason in
// words, O-08 criterion 3), and its attention.
func WithFlags(task map[string]any, s domain.FlagSet) map[string]any {
	flags := make([]map[string]any, 0, len(s.Flags))
	for _, f := range s.Flags {
		flags = append(flags, map[string]any{"code": string(f.Code), "level": string(f.Level), "since": wire(f.Since), "message": f.Message})
	}
	task[KeyFlags], task[KeyAttention] = flags, string(cmpOr(s.Attention, domain.AttentionNone))
	return task
}

func cmpOr[T comparable](v, otherwise T) T {
	var zero T
	if v == zero {
		return otherwise
	}
	return v
}

// FlagsAt is the i-th task's flags of a page, none when the page carries no flags.
func FlagsAt(flags []domain.FlagSet, i int) domain.FlagSet {
	if i < len(flags) {
		return flags[i]
	}
	return domain.FlagSet{}
}

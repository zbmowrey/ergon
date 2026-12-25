package transport

import (
	"encoding/json"
	"math"
	"net/url"
	"slices"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// SearchBudget is what a search's hits may take when the caller names no limit: under 4,000
// characters with the answer's own members (P-04 criterion 2). A limit asks for more.
const SearchBudget = 3900

const fieldKey = "key"

// ParseTaskSearch reads task.search's query on REST (04#7.6): q, and task.list's filters and limit
// but deleted (FX-26), attention and flag; a search has no sort, cursor or view.
func ParseTaskSearch(values url.Values) (string, TaskListArgs, error) {
	rest := url.Values{}
	for name, v := range values {
		switch {
		case name == "q":
		case slices.Contains([]string{"deleted", "sort", "cursor", "view", KeyAttention, ArgFlag}, name):
			return "", TaskListArgs{}, &ParamError{Name: name, Code: domain.FieldUnknown, Problem: "is not an argument of task.search"}
		default:
			rest[name] = v
		}
	}
	args, err := ParseTaskList(rest)
	return values.Get("q"), args, err
}

// SearchRow is one hit as one line (P-04 criterion 2): the key, title, status, project, lane and
// last change, the score, the first field that matched and a snippet of it; nulls left out.
func SearchRow(h domain.SearchHit) map[string]any {
	t, lane := TaskJSON(h.Task), string(domain.EntityLane)
	return Compact(map[string]any{
		fieldKey: t[fieldKey], fieldTitle: t[fieldTitle], fieldStatus: t[fieldStatus], "project": t["project"], lane: t[lane],
		"updated_at": t["updated_at"], "score": math.Round(h.Score*1000) / 1000, "matched_field": h.Field, "snippet": h.Snippet,
		KeyAttention: string(cmpOr(h.Flags.Attention, domain.AttentionNone)),
	})
}

// SearchRows are the hits as rows, best first, ended early once the next would take the rows past
// budget bytes (the first is always kept); truncated says some were left out.
func SearchRows(hits []domain.SearchHit, budget int) ([]map[string]any, bool) {
	out := make([]map[string]any, 0, len(hits))
	size := 0
	for i, h := range hits {
		row := SearchRow(h)
		b, _ := json.Marshal(row) //nolint:errchkjson // a row of strings and a number always encodes
		if size += len(b) + 1; i > 0 && size > budget {
			return out, true
		}
		out = append(out, row)
	}
	return out, false
}

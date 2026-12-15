package tasks

import (
	"context"
	"fmt"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// KeysParam is the address's list of task keys, comma separated: the List then shows exactly those
// tasks, open or closed, in the order given. The Flow page links each number to the tasks it counted
// this way (O-20 criterion 3, W6-08); no other filter applies.
const KeysParam = "keys"

// KeysMax is the most keys one address holds: a page of task.list (04#7.1).
const KeysMax = ops.PageMax

// failed is the page's sentence for a refusal or an address it cannot read, else the error.
func failed(err error) (Page, error) {
	problem, ok := services.Problem(err)
	if !ok {
		return Page{}, err
	}
	return Page{Items: []map[string]any{}, Problem: problem}, nil
}

// keyList is the distinct keys of a comma separated list, in order.
func keyList(keys string) []string {
	var refs []string
	seen := map[string]bool{}
	for k := range strings.SplitSeq(keys, ",") {
		if k = strings.TrimSpace(k); k != "" && !seen[k] {
			seen[k] = true
			refs = append(refs, k)
		}
	}
	return refs
}

// readKeys reads the tasks the keys name, each with its flags. A key that names no task is
// skipped, and an address of more than KeysMax keys is a sentence, not a partial list.
func readKeys(ctx context.Context, core *ops.Core, caller domain.Caller, keys string) (Page, error) {
	out := Page{Items: []map[string]any{}}
	refs := keyList(keys)
	if len(refs) > KeysMax {
		out.Problem = fmt.Sprintf("That number counts %d tasks; the List shows at most %d at once. Pick a shorter period.", len(refs), KeysMax)
		return out, nil
	}
	holds := services.ReadHolds(ctx, core, caller)
	for _, ref := range refs {
		got, err := core.GetTaskWith(ctx, caller, ref, nil)
		// task.get falls back to the closest key; the List shows only what was named.
		switch r, _ := domain.RefusalOf(err); {
		case r != nil && r.Code == domain.CodeNotFound, err == nil && got.Task.Key != ref:
			continue
		case err != nil:
			return failed(err)
		}
		out.Items = append(out.Items, holds.Row(got.Task, got.Flags))
	}
	return out, nil
}

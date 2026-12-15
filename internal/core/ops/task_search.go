package ops

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpTaskSearch finds tasks by words before filing (02#16.3, 04#7.6, P-04).
const OpTaskSearch = "task.search"

// How many hits a search answers: SearchDefault unless asked, at most SearchMax (P-04 criterion 1
// looks in the first 10; 05#9 caps a tool's answer at 25).
const (
	SearchDefault = 10
	SearchMax     = 25
)

// TaskSearch is what task.search takes once the adapter has read it: the phrase (q), task.list's
// filters but deleted (FX-26), the parent and the filer by reference, and how many (0: SearchDefault).
type TaskSearch struct {
	Phrase            string
	Filter            domain.TaskFilter
	Parent, CreatedBy *string
	Limit             int
}

// SearchTasks finds the tasks whose words hold the phrase, best first, each with its key. Deleted
// tasks are always left out; closed ones unless the filters name them. A phrase that matches
// nothing answers no hits, not a refusal (P-04 criterion 4).
func (c *Core) SearchTasks(ctx context.Context, caller domain.Caller, in TaskSearch) ([]domain.SearchHit, error) {
	return read(ctx, c, caller, OpTaskSearch, func(ctx context.Context) ([]domain.SearchHit, error) {
		limit, err := checkSearch(in)
		list := TaskList{Query: domain.TaskQuery{Filter: in.Filter}, Parent: in.Parent, CreatedBy: in.CreatedBy}
		if err == nil {
			err = c.resolveListRefs(ctx, &list)
		}
		if err != nil {
			return nil, err
		}
		list.Query.Filter.Deleted = domain.DeletedExclude
		hits, err := c.ports.Tasks.SearchTasks(ctx, TaskSearchQuery{Phrase: strings.TrimSpace(in.Phrase), Filter: list.Query.Filter, Limit: limit})
		prefix, perr := c.keyPrefix(ctx)
		if err = errors.Join(err, perr); err != nil {
			return nil, err
		}
		tasks := make([]domain.Task, len(hits))
		for i := range hits {
			hits[i].Task.Key = domain.TaskKey(prefix, hits[i].Task.Number)
			tasks[i] = hits[i].Task
		}
		flags, err := c.flagsOf(ctx, tasks)
		for i := range flags {
			hits[i].Flags = flags[i]
		}
		return hits, err
	})
}

// checkSearch refuses a phrase outside 2 to 200 characters and a limit outside 1 to SearchMax,
// naming the argument (P-04 criterion 5).
func checkSearch(in TaskSearch) (int, error) {
	bad := func(field string, code domain.FieldCode, problem string) error {
		return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the search is not valid", Fields: []domain.FieldProblem{{Field: field, Code: code, Problem: problem}}}
	}
	switch n := utf8.RuneCountInString(strings.TrimSpace(in.Phrase)); {
	case n == 0:
		return 0, bad("q", domain.FieldRequired, "is required: the words to look for")
	case n < domain.SearchPhraseMin || n > domain.SearchPhraseMax:
		return 0, bad("q", domain.FieldOutOfRange, "must be from 2 to 200 characters")
	case in.Limit < 0 || in.Limit > SearchMax:
		return 0, bad("limit", domain.FieldOutOfRange, "must be from 1 to 25")
	case in.Limit == 0:
		return SearchDefault, nil
	}
	return in.Limit, nil
}

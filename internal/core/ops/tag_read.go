package ops

import (
	"context"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpTagList reads a page of tags (02#16.3), on REST and MCP.
const OpTagList = "tag.list"

// TagPageQuery asks for the tags whose name sorts after After, at most Limit (0 for PageDefault).
type TagPageQuery struct {
	After string `json:"after"`
	Limit int    `json:"limit"`
}

// TagPage is a page of tags by name with their use; More says a later page has more.
type TagPage struct {
	Tags []TagUse
	More bool
}

// ListTags reads a page of tags by name, each with how many tasks hold it (04#6.2).
func (c *Core) ListTags(ctx context.Context, caller domain.Caller, q TagPageQuery) (TagPage, error) {
	return read(ctx, c, caller, OpTagList, func(ctx context.Context) (TagPage, error) {
		limit, err := Page{Limit: q.Limit}.check()
		if err != nil {
			return TagPage{}, err
		}
		tags, err := c.ports.Tags.Tags(ctx, TagQuery{After: q.After, Limit: limit + 1})
		if err != nil {
			return TagPage{}, err
		}
		more := len(tags) > limit
		return TagPage{Tags: tags[:min(len(tags), limit)], More: more}, nil
	})
}

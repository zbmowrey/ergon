package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// commentAdd is POST /tasks/{task}/comments (04#6.1): kind, body, reply_to, reason and
// on_behalf_of. It answers 201 with the comment.
func (a *api) commentAdd(w http.ResponseWriter, r *http.Request) {
	relayed[ops.CommentAdd, ops.CommentAdded]{
		decode: transport.DecodeCommentAdd, call: a.core.AddComment, status: http.StatusCreated,
		answer: func(got ops.CommentAdded) map[string]any { return transport.CommentJSON(got.Comment) },
	}.serve(w, r)
}

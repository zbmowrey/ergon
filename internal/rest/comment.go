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

// commentEdit is PATCH /comments/{comment} (04#6.1): body, expected_version, reason and
// on_behalf_of. It answers 200 with the comment as edited.
func (a *api) commentEdit(w http.ResponseWriter, r *http.Request) {
	relayed[ops.CommentEdit, ops.CommentEdited]{
		param: "comment", decode: transport.DecodeCommentEdit, call: a.core.EditComment, status: http.StatusOK,
		answer: func(got ops.CommentEdited) map[string]any { return transport.CommentJSON(got.Comment) },
	}.serve(w, r)
}

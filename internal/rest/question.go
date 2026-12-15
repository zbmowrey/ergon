package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// questionAsk is POST /tasks/{task}/questions (04#6): 201 with the question.
func (a *api) questionAsk(w http.ResponseWriter, r *http.Request) {
	relayed[ops.QuestionAsk, ops.QuestionResult]{
		decode: transport.DecodeQuestionAsk, call: a.core.AskQuestion, status: http.StatusCreated, answer: questionAnswer,
	}.serve(w, r)
}

// questionAnswer is POST /questions/{question}/answer: 200 with the question.
func (a *api) questionAnswer(w http.ResponseWriter, r *http.Request) {
	relayed[ops.QuestionAnswer, ops.QuestionResult]{
		param: "question", decode: transport.DecodeQuestionAnswer, call: a.core.AnswerQuestion, status: http.StatusOK, answer: questionAnswer,
	}.serve(w, r)
}

// questionWithdraw is POST /questions/{question}/withdraw: 200 with the question.
func (a *api) questionWithdraw(w http.ResponseWriter, r *http.Request) {
	relayed[ops.QuestionWithdraw, ops.QuestionResult]{
		param: "question", decode: transport.DecodeQuestionWithdraw, call: a.core.WithdrawQuestion, status: http.StatusOK, answer: questionAnswer,
	}.serve(w, r)
}

// questionList is GET /questions?state=&task=&blocking=&limit=&cursor= (04#7): a page, oldest first.
func (a *api) questionList(w http.ResponseWriter, r *http.Request) {
	in, perr := transport.ParseQuestionList(r.URL.Query())
	if perr != nil {
		badParameter(w, r, perr.Name, perr.Code, perr.Name+" "+perr.Problem+".")
		return
	}
	page, err := a.core.ListQuestions(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.QuestionPageJSON(page))
}

func questionAnswer(got ops.QuestionResult) map[string]any {
	return transport.QuestionJSON(got.Question)
}

package storetest

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var commentCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"CommentsAreKeptByTaskOldestFirstInPages", commentsByTask},
	{"CommentsOfOneTimePageBothWaysPastAFullPage", commentsOfOneTime},
	{"ACommentKeepsItsAttemptAndIsFoundByIt", commentAttempt},
	{"AnEditedCommentKeepsItsBodyEditTimeAndVersion", commentEdited},
}

func commentsByTask(t *testing.T, s Subject) {
	ctx := context.Background()
	one, two := newTask(t, 1, domain.Input{}), newTask(t, 2, domain.Input{})
	owner := domain.OwnerActorID()
	note := domain.Comment{
		ID: uuid.Must(uuid.NewV7()), TaskID: one.ID, Author: owner, Kind: domain.CommentNote, Body: "First", CreatedAt: at, Version: 1,
	}
	tried := domain.Comment{
		ID: uuid.Must(uuid.NewV7()), TaskID: one.ID, Author: owner, Kind: domain.CommentTried, Body: "Tried it", CreatedAt: at.Add(1000), Version: 1,
	}
	fix := domain.Comment{
		ID: uuid.Must(uuid.NewV7()), TaskID: one.ID, Author: owner, OnBehalfOf: &owner, Kind: domain.CommentNote, Body: "First, corrected",
		ReplyTo: &note.ID, CreatedAt: at.Add(2000), Version: 1,
	}
	elsewhere := domain.Comment{
		ID: uuid.Must(uuid.NewV7()), TaskID: two.ID, Author: owner, Kind: domain.CommentNext, Body: "Then", CreatedAt: at, Version: 1,
	}
	insertComments(t, s, []domain.Task{one, two}, []domain.Comment{note, tried, fix, elsewhere})
	pages := []struct {
		q    ops.CommentQuery
		want []domain.Comment
	}{
		{ops.CommentQuery{Task: one.ID, Limit: 50}, []domain.Comment{note, tried, fix}},
		{ops.CommentQuery{Task: one.ID, Limit: 2}, []domain.Comment{note, tried}},
		{ops.CommentQuery{Task: one.ID, After: &tried, Limit: 2}, []domain.Comment{fix}},
		{ops.CommentQuery{Task: one.ID, Kinds: []string{domain.CommentNote, domain.CommentNext}, Limit: 50}, []domain.Comment{note, fix}},
		{ops.CommentQuery{Task: one.ID, Since: &tried.CreatedAt, Limit: 50}, []domain.Comment{fix}},
		{ops.CommentQuery{Task: one.ID, Newest: true, Limit: 2}, []domain.Comment{fix, tried}},
		{ops.CommentQuery{Task: one.ID, Newest: true, After: &tried, Limit: 2}, []domain.Comment{note}},
		{ops.CommentQuery{Task: one.ID, Newest: true, Since: &note.CreatedAt, After: &fix, Limit: 2}, []domain.Comment{tried}},
		{ops.CommentQuery{Task: uuid.Must(uuid.NewV7()), Limit: 50}, []domain.Comment{}},
	}
	for i, p := range pages {
		got, err := s.Comments.TaskComments(ctx, p.q)
		if err != nil || !reflect.DeepEqual(got, p.want) {
			t.Errorf("TaskComments %d:\n got %+v %v\nwant %+v", i, got, err, p.want)
		}
	}
	if got, err := s.Comments.Comment(ctx, fix.ID); err != nil || !reflect.DeepEqual(got, fix) {
		t.Errorf("Comment: %+v %v", got, err)
	}
	if _, err := s.Comments.Comment(ctx, uuid.Must(uuid.NewV7())); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("Comment of an unknown id: %v", err)
	}
}

// commentsOfOneTime: more comments than a page holds, three to each time, come back whole and once
// each in pages that end inside a time, in both orders; a full page still tells of the one after it.
func commentsOfOneTime(t *testing.T, s Subject) {
	one := newTask(t, 1, domain.Input{})
	all := make([]domain.Comment, domain.PageMax+1)
	for i := range all {
		all[i] = domain.Comment{
			ID: uuid.Must(uuid.NewV7()), TaskID: one.ID, Author: domain.OwnerActorID(), Kind: domain.CommentNote,
			Body: "x", CreatedAt: at.Add(time.Duration(i/3) * time.Second), Version: 1,
		}
	}
	insertComments(t, s, []domain.Task{one}, all)
	for _, limit := range []int{domain.PageMax + 1, 100} {
		oldest := everyPage(t, s, ops.CommentQuery{Task: one.ID, Limit: limit}, len(all))
		newest := everyPage(t, s, ops.CommentQuery{Task: one.ID, Newest: true, Limit: limit}, len(all))
		slices.Reverse(newest)
		if !reflect.DeepEqual(oldest, all) || !reflect.DeepEqual(newest, all) {
			t.Errorf("limit %d: %d oldest first and %d newest first, want the %d added, each once and in order", limit, len(oldest), len(newest), len(all))
		}
	}
}

func commentAttempt(t *testing.T, s Subject) {
	ctx := context.Background()
	one := newTask(t, 1, domain.Input{})
	first, second := newAttempt(one, 1, laneOpus), newAttempt(one, 2, laneOpus)
	first.End(domain.OutcomeReleased, domain.OwnerActorID(), new("again"), at)
	if err := insertAttempts(t, s, []domain.Task{one}, first, second); err != nil {
		t.Fatalf("insert: %v", err)
	}
	all := make([]domain.Comment, 0, 4)
	for i, attempt := range []*uuid.UUID{nil, &first.ID, &second.ID, &first.ID} {
		all = append(all, domain.Comment{
			ID: uuid.Must(uuid.NewV7()), TaskID: one.ID, AttemptID: attempt, Author: domain.OwnerActorID(), Kind: domain.CommentNote,
			Body: "x", CreatedAt: at.Add(time.Duration(i) * time.Second), Version: 1,
		})
	}
	insertComments(t, s, nil, all)
	for _, p := range []struct {
		q    ops.CommentQuery
		want []domain.Comment
	}{
		{ops.CommentQuery{Task: one.ID, Limit: 9}, all},
		{ops.CommentQuery{Task: one.ID, Attempt: &first.ID, Limit: 9}, []domain.Comment{all[1], all[3]}},
		{ops.CommentQuery{Task: one.ID, Attempt: &first.ID, Newest: true, Limit: 1}, []domain.Comment{all[3]}},
		{ops.CommentQuery{Task: one.ID, Attempt: &first.ID, Newest: true, After: &all[3], Limit: 9}, []domain.Comment{all[1]}},
	} {
		if got, err := s.Comments.TaskComments(ctx, p.q); err != nil || !reflect.DeepEqual(got, p.want) {
			t.Errorf("TaskComments of attempt %v:\n got %+v %v\nwant %+v", p.q.Attempt, got, err, p.want)
		}
	}
}

// everyPage reads q's pages one after the other, until one is not full or more than most came back.
func everyPage(t *testing.T, s Subject, q ops.CommentQuery, most int) []domain.Comment {
	t.Helper()
	got := []domain.Comment{}
	for {
		page, err := s.Comments.TaskComments(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, page...)
		if len(page) < q.Limit || len(got) > most {
			return got
		}
		q.After = &page[len(page)-1]
	}
}

func commentEdited(t *testing.T, s Subject) {
	ctx := context.Background()
	one := newTask(t, 1, domain.Input{})
	note := domain.Comment{ID: uuid.Must(uuid.NewV7()), TaskID: one.ID, Author: domain.OwnerActorID(), Kind: domain.CommentNote, Body: "Original", CreatedAt: at, Version: 1}
	insertComments(t, s, []domain.Task{one}, []domain.Comment{note})
	edited := domain.EditedComment(note, "Original, edited", at.Add(5000))
	if err := unit(t, s, func(ctx context.Context) error { return s.Comments.UpdateComment(ctx, edited) }); err != nil {
		t.Fatalf("UpdateComment: %v", err)
	}
	if got, err := s.Comments.Comment(ctx, note.ID); err != nil || !reflect.DeepEqual(got, edited) || got.EditedAt == nil || got.Version != 2 {
		t.Errorf("Comment after an edit:\n got %+v %v\nwant %+v", got, err, edited)
	}
}

func insertComments(t *testing.T, s Subject, tasks []domain.Task, comments []domain.Comment) {
	t.Helper()
	if err := unit(t, s, func(ctx context.Context) error {
		for _, tk := range tasks {
			if err := s.Tasks.InsertTask(ctx, tk); err != nil {
				return err
			}
		}
		for _, c := range comments {
			if err := s.Comments.InsertComment(ctx, c); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("InsertComment: %v", err)
	}
}

package storetest

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// summaryCases are the reads behind task.get's summary view and its closest keys (P-20).
var summaryCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"LastCommentsAreTheNewestOldestFirst", lastComments},
	{"NearestTaskNumbersComeNearestFirstAndLiveOnly", nearestNumbers},
}

func lastComments(t *testing.T, s Subject) {
	one, two := newTask(t, 1, domain.Input{}), newTask(t, 2, domain.Input{})
	owner := domain.OwnerActorID()
	var all []domain.Comment
	for i := range 5 {
		all = append(all, domain.Comment{
			ID: uuid.Must(uuid.NewV7()), TaskID: one.ID, Author: owner, Kind: domain.CommentNote,
			Body: string(rune('a' + i)), CreatedAt: at.Add(time.Duration(i) * time.Second), Version: 1,
		})
	}
	other := domain.Comment{ID: uuid.Must(uuid.NewV7()), TaskID: two.ID, Author: owner, Kind: domain.CommentNote, Body: "z", CreatedAt: at.Add(time.Hour), Version: 1}
	insertComments(t, s, []domain.Task{one, two}, append(slices.Clone(all), other))
	for _, c := range []struct {
		task uuid.UUID
		n    int
		want []domain.Comment
	}{
		{one.ID, 3, all[2:]},
		{one.ID, 9, all},
		{two.ID, 3, []domain.Comment{other}},
		{uuid.Must(uuid.NewV7()), 3, []domain.Comment{}},
	} {
		got, err := s.Comments.LastComments(context.Background(), c.task, c.n)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("LastComments(%d):\n got %+v %v\nwant %+v", c.n, got, err, c.want)
		}
	}
}

func nearestNumbers(t *testing.T, s Subject) {
	var tasks []domain.Task
	for _, n := range []int64{2, 5, 6, 9, 20} {
		tasks = append(tasks, newTask(t, n, domain.Input{}))
	}
	gone := at
	tasks[2].DeletedAt = &gone // 6 is deleted: never suggested
	insertComments(t, s, tasks, nil)
	for _, c := range []struct {
		n     int64
		limit int
		want  []int64
	}{
		{7, 3, []int64{5, 9, 2}},
		{4, 2, []int64{5, 2}},
		{1000, 3, []int64{20, 9, 5}},
		{0, 1, []int64{2}},
		{7, 0, []int64{}},
	} {
		got, err := s.Tasks.NearestTaskNumbers(context.Background(), c.n, c.limit)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("NearestTaskNumbers(%d, %d) = %v %v, want %v", c.n, c.limit, got, err, c.want)
		}
	}
}

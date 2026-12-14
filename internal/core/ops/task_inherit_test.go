package ops_test

import (
	"context"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func inheriting(h harness.Core, parent domain.Task, fields domain.Input, groups ...string) (domain.Task, error) {
	fields["parent_id"] = parent.ID
	return h.CreateTask(context.Background(), filer, ops.TaskInput{Fields: fields, Inherit: groups})
}

// copiedAsAsked: classification and contract from the parent, its own repo kept, no tags or lane.
func copiedAsAsked(got domain.Task) bool {
	same := func(p *string, want string) bool { return p != nil && *p == want }
	return same(got.Project, "ergon") && same(got.Repo, "own") && same(got.Area, "a") && same(got.Goal, "g") && same(got.Scope, "s") &&
		len(got.Tags) == 0 && got.Lane == nil
}

// PC-6: the groups asked for are copied from the parent where the call sets none; others are not;
// a later edit of either does not reach the other.
func TestSplitInheritCopiesTheGroupsOnce(t *testing.T) {
	h := harness.NewCore(t)
	parent := filed(t, h, filer, domain.Input{"title": "big", "project": "ergon", "repo": "r", "area": "a", "tags": []string{"x"}, "lane": domain.LaneAny, "goal": "g", "scope": "s"})
	got, err := inheriting(h, parent, domain.Input{"title": "piece", "repo": "own"}, ops.InheritClassification, ops.InheritContract)
	if err != nil {
		t.Fatal(err)
	}
	if !copiedAsAsked(got) {
		t.Errorf("child: project %v repo %v area %v goal %v scope %v tags %v lane %v", got.Project, got.Repo, got.Area, got.Goal, got.Scope, got.Tags, got.Lane)
	}
	tagged, err := inheriting(h, parent, domain.Input{"title": "tagged"}, ops.InheritTags, ops.InheritLane)
	if err != nil || !slices.Equal(tagged.Tags, []string{"x"}) || tagged.Lane == nil || *tagged.Lane != domain.LaneAny {
		t.Fatalf("tags and lane: %+v %v", tagged, err)
	}
	if _, err = update(h, filer, parent.Key, parent.Version, domain.Input{"goal": "changed"}); err != nil {
		t.Fatal(err)
	}
	again, err := h.GetTask(context.Background(), filer, got.Key)
	if err != nil || *again.Goal != "g" {
		t.Errorf("the parent's edit reached the child: %v %v", again.Goal, err)
	}
}

func TestSplitInheritIsRefusedWithoutAParentOrForAnUnknownGroup(t *testing.T) {
	h := harness.NewCore(t)
	parent := filed(t, h, filer, domain.Input{"title": "p"})
	_, err := h.CreateTask(context.Background(), filer, ops.TaskInput{Fields: domain.Input{"title": "orphan"}, Inherit: []string{ops.InheritTags}})
	if fieldOf(err) != "inherit not_allowed" {
		t.Errorf("inherit without a parent: %v", err)
	}
	if _, err = inheriting(h, parent, domain.Input{"title": "c"}, "colour"); fieldOf(err) != "inherit not_allowed" {
		t.Errorf("an unknown group: %v", err)
	}
}

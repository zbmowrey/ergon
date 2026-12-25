package transport_test

import (
	"errors"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

func parse(t *testing.T, query string) (transport.TaskListArgs, error) {
	t.Helper()
	values, err := url.ParseQuery(query)
	if err != nil {
		t.Fatal(err)
	}
	return transport.ParseTaskList(values)
}

func TestParseTaskListReadsEachArgument(t *testing.T) {
	a, err := parse(t, "status_group=queued&status=inbox,done&priority=urgent&priority=low&tag=A&tag=b&any_tag=c"+
		"&parent=none&created_by=agent-1&due_before=2026-12-13T10:00:00%2B01:00&deleted=include&sort=-due_at&limit=3&view=full"+
		"&reasoning_effort=high,max&agent_kind=claude-code&attention=stuck,slow"+
		"&holder=agent-1,agent-2&flag=aging&flag=overdue&waiting_on_owner=false")
	due := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	want := transport.TaskListArgs{
		Query: domain.TaskQuery{Filter: domain.TaskFilter{
			Statuses: []domain.Status{"inbox", "done", "ready"}, Priorities: []domain.Priority{"urgent", "low"},
			Tags: []string{"a", "b"}, AnyTags: []string{"c"}, TopLevel: true, DueBefore: &due, Deleted: domain.DeletedInclude,
			Efforts: []domain.ReasoningEffort{"high", "max"}, AgentKinds: []string{"claude-code"},
			Holders: []string{"agent-1", "agent-2"}, WaitingOnOwner: new(false),
		}, Sort: domain.TaskSort{Key: domain.SortDueAt, Desc: true}},
		CreatedBy: new("agent-1"), Limit: 3, Full: true, QueryID: a.QueryID,
		Attention: []domain.Attention{domain.AttentionStuck, domain.AttentionSlow},
		FlagCodes: []domain.FlagCode{domain.FlagAging, domain.FlagOverdue},
	}
	if err != nil || !reflect.DeepEqual(a, want) {
		t.Fatalf("parsed %+v, %v; want %+v", a, err, want)
	}
	if a, err = parse(t, ""); err != nil || a.Query.Sort.Key != domain.SortOrder || a.Query.Filter.Deleted != domain.DeletedExclude || a.Full {
		t.Errorf("no arguments: %+v, %v; want the one order, deleted excluded, the summary", a, err)
	}
}

func TestParseTaskListRefusesWhatItDoesNotTake(t *testing.T) {
	for query, name := range map[string]string{
		"holder=": "holder", "flag=late": "flag", "waiting_on_owner=maybe": "waiting_on_owner", "eligible=true": "eligible", "status=open": "status", "status_group=later": "status_group", "tag=a,,b": "tag",
		"include_closed=yes": "include_closed", "created_after=today": "created_after", "sort=title": "sort",
		"limit=ten": "limit", "parent=a&parent=b": "parent", "cursor=x": "cursor", "deleted=all": "deleted",
		"reasoning_effort=huge": "reasoning_effort", "attention=none": "attention", "attention=late": "attention",
	} {
		_, err := parse(t, query)
		var p *transport.ParamError
		if !errors.As(err, &p) || p.Name != name {
			t.Errorf("%s: %v; want a parameter error naming %s", query, err, name)
		}
	}
}

func TestTaskListCursorHoldsOnlyForItsQuery(t *testing.T) {
	a, _ := parse(t, "lane=b,a&sort=number")
	c := domain.EncodeCursor(a.QueryID, domain.Position{Number: 4})
	if b, err := parse(t, "lane=a&lane=b&sort=number&limit=2&cursor="+c); err != nil || b.After == nil || b.After.Number != 4 {
		t.Errorf("the same query, its lists in another order: %+v, %v", b, err)
	}
	if _, err := parse(t, "lane=a&sort=number&cursor="+c); err == nil {
		t.Error("another filter took the cursor")
	}
}

// FuzzParseTaskList (TS-13): any query string is read or refused with a parameter error, never a
// panic or another error; the same arguments always name the same query.
func FuzzParseTaskList(f *testing.F) {
	for _, seed := range []string{"", "status=inbox,ready&sort=-order", "tag=a&tag=b&limit=2", "parent=none&due_before=2026-12-13T10:00:00Z", "cursor=eyJ9", "x=1&status_group=open"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, query string) {
		values, err := url.ParseQuery(query)
		if err != nil {
			return
		}
		a, err := transport.ParseTaskList(values)
		var p *transport.ParamError
		switch {
		case err != nil && !errors.As(err, &p):
			t.Fatalf("%q: %v is not a parameter error", query, err)
		case err == nil:
			again, _ := transport.ParseTaskList(values)
			if again.QueryID != a.QueryID {
				t.Fatalf("%q named two queries", query)
			}
		}
	})
}

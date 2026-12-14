package acceptance_test

import (
	"maps"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// P-16: route a task to the right worker (docs/requirements/producer.md). Criterion 3's "cannot be
// pulled" is owed to phase 4 (P2-e); here the task shows requires_approval and stays out of ready.
// Each criterion runs through REST and through MCP, as Producer agents of their own (the owner's
// writes are near their rate already).

var (
	routerOnce            sync.Once
	routerSecret          string
	openLane, guardedLane string
)

// router is the P-16 Producer: an agent of its own that may also relay for the owner (A-3), so
// one agent serves both sides of LN-3. Lanes open and guarded are saved once (the owner's writes
// are near their rate: four in all here).
func router(t *testing.T) string {
	t.Helper()
	routerOnce.Do(func() {
		_, routerSecret = agent(t, slug("p16-producer"), []string{"read", "produce", "relay"}, []string{"read", "produce", "relay"})
		openLane, guardedLane = lane(t, "p16-open", false), lane(t, "p16-fable", true)
	})
	return routerSecret
}

// fileToRoute files a task in project as the P-16 producer, with more fields when given, and
// returns its id.
func fileToRoute(t *testing.T, project string, more map[string]any) string {
	t.Helper()
	producer := router(t)
	in := map[string]any{"title": unique("P16"), "project": project}
	maps.Copy(in, more)
	code, body := apiAs(t, producer, http.MethodPost, "/tasks", in)
	if code != http.StatusCreated {
		t.Fatalf("task.create: %d %v", code, body)
	}
	return str(body["id"])
}

// routed reads the task as the P-16 producer.
func routed(t *testing.T, id string) map[string]any {
	t.Helper()
	producer := router(t)
	code, body := apiAs(t, producer, http.MethodGet, "/tasks/"+id, nil)
	if code != http.StatusOK {
		t.Fatalf("task.get: %d %v", code, body)
	}
	return body
}

// lists says whether task.list over REST with the query holds the task with id.
func lists(t *testing.T, query url.Values, id string) bool {
	t.Helper()
	producer := router(t)
	query.Set("limit", "200")
	code, body := apiAs(t, producer, http.MethodGet, "/tasks?"+query.Encode(), nil)
	if code != http.StatusOK {
		t.Fatalf("task.list %s: %d %v", query.Encode(), code, body)
	}
	return listed(body, "id", id) != nil
}

// lane saves a lane as the owner and returns its key.
func lane(t *testing.T, prefix string, guarded bool) string {
	t.Helper()
	key := slug(prefix)
	if status, body := put(t, "/lanes/"+key, map[string]any{"name": key, "guarded": guarded}); status != http.StatusCreated {
		t.Fatalf("lane.save %s: %d %v", key, status, body)
	}
	return key
}

func TestP16_AC1_LaneEffortAndAgentKindAreStoredAndFilterable(t *testing.T) {
	router(t)
	for _, s := range []string{"rest", "mcp"} {
		project := strings.ReplaceAll(unique("p16-"+s), " ", "-")
		for _, l := range []string{openLane, "any"} {
			route(t, s, project, l)
		}
	}
}

// route files a task in project, sets its lane, effort and agent kind over one surface, reads
// them back and finds the task by each filter.
func route(t *testing.T, surface, project, l string) {
	t.Helper()
	producer := router(t)
	id := fileToRoute(t, project, nil)
	set := map[string]any{"lane": l, "reasoning_effort": "high", "agent_kind": "acceptance", "expected_version": 1}
	if code, out := updateAsOver(t, producer, surface, id, set); code != "" {
		t.Fatalf("%s: task.update refused %s %v", surface, code, out)
	}
	got := routed(t, id)
	for _, f := range []string{"lane", "reasoning_effort", "agent_kind"} {
		if got[f] != set[f] {
			t.Errorf("%s: %s is %v, want %v", surface, f, got[f], set[f])
		}
	}
	for _, q := range []url.Values{{"lane": {l}}, {"reasoning_effort": {"high"}}, {"agent_kind": {"acceptance"}}} {
		if q.Set("project", project); !lists(t, q, id) {
			t.Errorf("%s: task.list %s does not hold the task", surface, q.Encode())
		}
	}
	if lists(t, url.Values{"project": {project}, "reasoning_effort": {"low"}}, id) {
		t.Errorf("%s: a filter on another effort holds the task", surface)
	}
}

func TestP16_AC2_AnUnknownLaneOrAgentKindIsRefusedListingTheKnownValues(t *testing.T) {
	producer := router(t)
	for _, s := range []string{"rest", "mcp"} {
		id := fileToRoute(t, "p16", nil)
		for _, c := range []struct{ field, value, lists string }{
			{"lane", slug("p16-nowhere"), "one of any"},
			{"agent_kind", "p16-no-such-kind", "acceptance"},
		} {
			code, out := updateAsOver(t, producer, s, id, map[string]any{c.field: c.value, "expected_version": 1})
			if code != "validation_failed" || !strings.Contains(toJSON(t, out), c.lists) {
				t.Errorf("%s: %s %q: %s %v; want validation_failed listing %q", s, c.field, c.value, code, out, c.lists)
			}
		}
		if got := routed(t, id); num(got["version"]) != 1 {
			t.Errorf("%s: a refused route changed the task: %v", s, got)
		}
	}
}

func TestP16_AC3_RequiresApprovalIsShownAndTheTaskStaysOutOfReady(t *testing.T) {
	producer := router(t)
	for _, s := range []string{"rest", "mcp"} {
		id := fileToRoute(t, "p16", nil)
		if code, out := updateAsOver(t, producer, s, id, map[string]any{"requires_approval": true, "expected_version": 1}); code != "" {
			t.Fatalf("%s: task.update refused %s %v", s, code, out)
		}
		got := routed(t, id)
		if got["requires_approval"] != true || got["approved_at"] != nil || got["status"] != "inbox" {
			t.Errorf("%s: requires_approval %v, approved_at %v, status %v; want true, null, inbox", s, got["requires_approval"], got["approved_at"], got["status"])
		}
	}
}

func TestP16_AC4_AMoveIntoAGuardedLaneWithoutTheOwnersConsentIsRefused(t *testing.T) {
	producer := router(t)
	fable, opus := guardedLane, openLane
	for _, s := range []string{"rest", "mcp"} {
		id := fileToRoute(t, "p16", map[string]any{"lane": opus})
		if code, out := updateAsOver(t, producer, s, id, map[string]any{"lane": fable, "expected_version": 1}); code != "forbidden" {
			t.Errorf("%s: a move into %s without consent: %s %v; want forbidden", s, fable, code, out)
		}
		if got := routed(t, id); got["lane"] != opus || num(got["version"]) != 1 {
			t.Errorf("%s: the refused move changed the task: %v", s, got)
		}
		before := highWater(t)
		consent := map[string]any{"lane": fable, "expected_version": 1, "on_behalf_of": "owner", "reason": "the owner said fable"}
		if code, out := updateAsOver(t, producer, s, id, consent); code != "" {
			t.Fatalf("%s: the move on behalf of the owner: %s %v", s, code, out)
		}
		events := eventsOf(t, before, id)
		if len(events) != 1 || events[0]["on_behalf_of"] == nil {
			t.Errorf("%s: the move's events %v; want one, on behalf of the owner", s, events)
		}
	}
	if id := fileToRoute(t, "p16", map[string]any{"lane": fable}); routed(t, id)["lane"] != fable {
		t.Errorf("filing a new task straight into a guarded lane was not allowed")
	}
}
